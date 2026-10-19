package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/addrlimit"
	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// requestTimeout bounds every API request, so a handler waiting on the
// database ends, and serve's pool close is never held up for long.
const requestTimeout = 15 * time.Second

// maxBodyBytes is the largest request body the API reads.
const maxBodyBytes = 64 << 10

// defaultBodyTimeout is how long a request's body may take to arrive when
// Deps.BodyTimeout is zero.
const defaultBodyTimeout = 10 * time.Second

// maxPrepares is how many request bodies may be prepared, such as an
// uploaded workbook read, at once; a request waits for a turn.
const maxPrepares = 4

// The names of the cookie that holds the session token. Over HTTPS it is
// __Host-vein_session, which a browser keeps only if it is Secure, has
// Path=/ and no Domain, so it is bound to the organisation's exact host and
// no sibling subdomain can set or read it (AC-70). Over plain HTTP, in
// development, a browser refuses a __Host- cookie, so it is
// vein_dev_session. The server reads only the name it sets, so a cookie
// under M1's name, vein_session, is not honoured: each person signs in once
// after the change.
const (
	hostSessionCookie = "__Host-vein_session"
	devSessionCookie  = "vein_dev_session"
)

// sessionCookie returns the name of the cookie that holds the session
// token: hostSessionCookie when cookies are Secure, else devSessionCookie.
func (s *server) sessionCookie() string {
	if s.SecureCookies {
		return hostSessionCookie
	}
	return devSessionCookie
}

// Deps are what the server needs.
type Deps struct {
	// Pool is the application role's pool.
	Pool *db.AppPool
	// BaseDomain is the domain each organisation is a subdomain of, such as
	// vein.example for wattana.vein.example, or localhost in development.
	BaseDomain string
	// SecureCookies marks the session cookie Secure. Set it whenever the
	// server is reached over HTTPS, which is everywhere but development.
	SecureCookies bool
	// Hasher hashes passwords and one-time codes.
	Hasher auth.Hasher
	// Now returns the current time; nil means time.Now.
	Now func() time.Time
	// BodyTimeout bounds reading a request body, which happens before the
	// request takes a database connection; zero means defaultBodyTimeout.
	BodyTimeout time.Duration
	// LINE is LINE Login for linking accounts at an organisation that has
	// not connected its own channel (AC-08); nil answers linking there with
	// 503 line_unavailable.
	LINE line.Provider
	// NewLINE returns LINE Login for an organisation's own channel; nil
	// means a line.LoginClient.
	NewLINE func(channelID, channelSecret string) line.Provider
	// Web answers every path the API and /healthz do not take: the app,
	// from NewWebApp or, in development, NewWebDevProxy. nil serves no app.
	Web http.Handler
	// SignInLimit and SignInWindow refuse sign-in from a client address
	// once it has had SignInLimit failed sign-ins within SignInWindow,
	// until the window ends (AC-68); zero means addrlimit.DefaultLimit and
	// addrlimit.DefaultWindow.
	SignInLimit  int
	SignInWindow time.Duration
	// TrustedProxies are the proxies in front of the server whose
	// X-Forwarded-For names the client (see addrlimit.ClientAddr); none,
	// the default, when the server faces the internet itself.
	TrustedProxies []netip.Prefix
}

// NewServer returns the handler for all of Vein: GET /healthz, the JSON API
// under /api/v1, and the app, d.Web, at every other path. It panics if d has
// no pool or no base domain, because that is a wiring bug that must surface
// at startup.
func NewServer(d Deps) http.Handler {
	return newServer(d, routes)
}

// server serves the routes of one route table.
type server struct {
	Deps
	routes []route
	mux    *http.ServeMux
	// prepareSlots holds a token for each body being prepared, so at most
	// maxPrepares are prepared at once.
	prepareSlots chan struct{}
	// channelOf reads the organisation's own LINE channel: line.GetChannel,
	// which a test may replace to make the read fail.
	channelOf func(ctx context.Context, tx pgx.Tx) (line.Channel, error)
	// signInLimit counts failed sign-ins per client address (AC-68).
	signInLimit *addrlimit.Limiter
}

// ServeHTTP answers r with the route its method and path match. Each
// request gets a new ID, sent back in the X-Request-ID header and carried
// by every line logged for it; an ID the client sends is ignored, so a
// client cannot fake or reuse one.
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := logging.NewRequestID()
	w.Header().Set(logging.RequestIDHeader, id)
	ctx := logging.Scope(r.Context())
	logging.Set(ctx, logging.RequestIDKey, id)
	s.mux.ServeHTTP(w, r.WithContext(ctx))
}

func newServer(d Deps, table []route) *server {
	if d.Pool == nil || d.BaseDomain == "" {
		panic("httpapi.NewServer: Pool and BaseDomain are required")
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.BodyTimeout == 0 {
		d.BodyTimeout = defaultBodyTimeout
	}
	if d.NewLINE == nil {
		d.NewLINE = func(id, secret string) line.Provider { return &line.LoginClient{ChannelID: id, ChannelSecret: secret} }
	}
	if d.SignInLimit < 0 || d.SignInWindow < 0 {
		panic("httpapi.NewServer: SignInLimit and SignInWindow must not be negative")
	}
	if d.SignInLimit == 0 {
		d.SignInLimit = addrlimit.DefaultLimit
	}
	if d.SignInWindow == 0 {
		d.SignInWindow = addrlimit.DefaultWindow
	}
	d.BaseDomain = strings.ToLower(d.BaseDomain)
	mux := http.NewServeMux()
	s := &server{Deps: d, routes: table, mux: mux, prepareSlots: make(chan struct{}, maxPrepares),
		channelOf: line.GetChannel, signInLimit: addrlimit.New(d.SignInLimit, d.SignInWindow)}
	mux.HandleFunc("GET /healthz", healthz(d.Pool))
	for i := range table {
		rt := &table[i]
		mux.HandleFunc(rt.method+" "+rt.path, func(w http.ResponseWriter, r *http.Request) { s.serve(w, r, rt) })
	}
	// Any other path under /api answers as a missing thing does.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		writeError(w, errNotFound)
	})
	if d.Web != nil {
		// "/" with no method, so the patterns above stay the more specific
		// ones: "GET /" would conflict with "/api/", and ServeMux panics on
		// conflicting patterns. The app refuses methods other than GET and
		// HEAD itself.
		mux.Handle("/", d.Web)
	}
	return s
}

// access says who may call a route.
type access string

// The access levels, from the most open.
const (
	// public needs no session: the organisation page and signing in.
	public access = "public"
	// signedIn needs a live session, even one whose person must still set a
	// password.
	signedIn access = "signedIn"
	// member needs a live session whose person has set a password.
	member access = "member"
	// permitted is member plus one permission at the unit the handler acts
	// on, which it names by calling call.authorize.
	permitted access = "permitted"
)

// route is one endpoint.
type route struct {
	method, path string
	access       access
	// perm is the permission a permitted route needs.
	perm rbac.Permission
	// body returns a pointer to a new value of the route's request body, a
	// JSON object, for a route that reads one; serve decodes it into
	// call.body before the transaction begins.
	body func() any
	// maxBody is the largest body the route reads, in bytes; zero means
	// maxBodyBytes.
	maxBody int64
	handle  func(c *call) (status int, body any, err error)
	// failTo, for a route a browser navigates to, is the app page a caller
	// the route's access refuses is sent to, with 303, instead of a JSON
	// error.
	failTo string
	// limited, for a sign-in route, refuses a client address past the
	// sign-in limit before the body is read, and lets the handler count a
	// refused sign-in against it with signInFailed (AC-68).
	limited bool
}

// call is one request to a route, inside the transaction db.InOrg scoped to
// the organisation the host names.
type call struct {
	ctx       context.Context
	w         http.ResponseWriter
	r         *http.Request
	tx        pgx.Tx
	srv       *server
	route     *route
	orgID     string
	host      string // the host orgID was found by: lowercase, no trailing dot, with any port
	now       time.Time
	principal auth.Principal // zero without a session
	addr      netip.Addr     // the client's address, on a limited route
	grants    rbac.Grants    // a permitted route's caller's grants
	tree      *org.Tree      // loaded by the first loadTree
	body      any            // the decoded request body, if the route reads one

	authorized  bool           // authorize allowed the call
	keepOnError bool           // commit even though the handler failed
	cookies     []*http.Cookie // sent once the transaction commits

	// after, when the handler sets it, runs once the handler's transaction
	// has committed, holding no transaction or connection, for work that
	// waits on another service; its answer replaces the handler's. It opens
	// any transaction it needs itself.
	after func() (status int, body any, err error)
}

// serve runs rt for one request. The response, and any cookie, is written
// only after the transaction commits, so a client never sees success for a
// change that was rolled back.
func (s *server) serve(w http.ResponseWriter, r *http.Request, rt *route) {
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	w.Header().Set("Cache-Control", "no-store")
	if refused := checkUnsafe(r, rt); refused != nil {
		writeError(w, refused)
		return
	}
	host, name := normalHost(r.Host)
	orgID, err := s.orgOf(ctx, name)
	if err != nil {
		s.fail(ctx, w, r, rt, err)
		return
	}
	if orgID != "" {
		logging.Set(ctx, logging.OrgKey, orgID)
	}
	// One reading of the clock serves the whole request.
	c := &call{ctx: ctx, w: w, r: r, srv: s, route: rt, orgID: orgID, host: host}
	if rt.limited {
		// After the organisation lookup, before the body and the
		// transaction: a refused address costs neither, and its answer
		// cannot depend on the staff ID it sent. The count is per address
		// across all organisations. The clock is read here, so the limit
		// is checked and counted at the same moment.
		c.now = s.Now()
		c.addr = addrlimit.ClientAddr(r, s.TrustedProxies)
		if until, refused := s.signInLimit.Refused(c.addr, c.now); refused {
			s.fail(ctx, w, r, rt, &auth.LockedError{Until: until})
			return
		}
	}
	if rt.body != nil {
		// Read the whole body before taking a database connection, so a
		// client that sends it slowly holds none.
		c.body = rt.body()
		p, prepares := c.body.(preparer)
		if prepares && rt.access != public {
			// Preparing costs CPU and memory, so a caller with no session
			// at all is refused first, as run would refuse them.
			if _, err := r.Cookie(s.sessionCookie()); err != nil {
				writeError(w, errNoSession)
				return
			}
		}
		limit := rt.maxBody
		if limit == 0 {
			limit = maxBodyBytes
		}
		if err := s.decode(w, r, c.body, limit); err != nil {
			s.fail(ctx, w, r, rt, err)
			return
		}
		if prepares {
			if err := s.prepare(ctx, p); err != nil {
				s.fail(ctx, w, r, rt, err)
				return
			}
		}
	}
	if c.now.IsZero() {
		// Every other route reads the clock after the body and the
		// prepare, so a client that sends its body slowly cannot make the
		// handler, or the session lookup, work from an earlier time.
		c.now = s.Now()
	}
	var status int
	var body any
	var refusal error // a refusal kept with a committed transaction
	err = db.InOrg(ctx, s.Pool, orgID, func(tx pgx.Tx) error {
		c.tx = tx
		st, b, err := c.run()
		if err != nil && !c.keepOnError {
			return err
		}
		status, body, refusal = st, b, err
		return nil
	})
	if err != nil {
		s.fail(ctx, w, r, rt, err)
		return
	}
	for _, ck := range c.cookies {
		http.SetCookie(w, ck)
	}
	if refusal != nil {
		s.fail(ctx, w, r, rt, refusal)
		return
	}
	if c.after != nil {
		c.tx = nil
		if status, body, err = c.after(); err != nil {
			s.fail(ctx, w, r, rt, err)
			return
		}
	}
	switch b := body.(type) {
	case nil:
		w.WriteHeader(status)
	case redirect:
		w.Header().Set("Location", b.location)
		w.WriteHeader(status)
	default:
		writeJSON(w, status, body)
	}
}

// redirect is a handler's answer that sends the browser to location, a path
// of the app, with the handler's status.
type redirect struct{ location string }

// run checks the caller's access and runs the handler.
func (c *call) run() (int, any, error) {
	if ck, err := c.r.Cookie(c.srv.sessionCookie()); err == nil {
		p, err := auth.Lookup(c.ctx, c.tx, ck.Value, c.now)
		switch {
		case err == nil:
			c.principal = p
			// The session's row ID, never its token, traces the session.
			logging.Set(c.ctx, logging.UserKey, p.PersonID, logging.CorrelationIDKey, p.SessionID)
		case !errors.Is(err, auth.ErrNoSession):
			return 0, nil, err
		}
	}
	if c.route.access != public {
		if c.principal.PersonID == "" {
			c.clearSession()
			if c.route.failTo != "" {
				return http.StatusSeeOther, redirect{location: c.route.failTo}, nil
			}
			// The response clears the stale cookie; keep the transaction,
			// which changed nothing, so the clearing is sent.
			c.keepOnError = true
			return 0, nil, errNoSession
		}
		if c.route.access != signedIn && !c.principal.PasswordSet {
			if c.route.failTo != "" {
				return http.StatusSeeOther, redirect{location: c.route.failTo}, nil
			}
			return 0, nil, errPasswordRequired
		}
	}
	if c.route.access == permitted {
		var err error
		if c.grants, err = rbac.GrantsOf(c.ctx, c.tx, c.principal.PersonID); err != nil {
			return 0, nil, err
		}
		if len(c.grants) == 0 {
			// A deactivation that committed after the session was looked
			// up leaves the person no grants and ends their session. Look
			// again, so they answer as signed out, not as forbidden: each
			// statement sees every commit the one before it saw.
			if ck, err := c.r.Cookie(c.srv.sessionCookie()); err == nil {
				_, err := auth.Lookup(c.ctx, c.tx, ck.Value, c.now)
				if errors.Is(err, auth.ErrNoSession) {
					c.clearSession()
					c.keepOnError = true
					return 0, nil, errNoSession
				}
				if err != nil {
					return 0, nil, err
				}
			}
		}
	}
	status, body, err := c.route.handle(c)
	if err == nil && c.route.access == permitted && !c.authorized {
		return 0, nil, fmt.Errorf("route %s %s returned without calling authorize", c.route.method, c.route.path)
	}
	return status, body, err
}

// authorize returns nil if the caller holds the route's permission at unit
// unitID, which must be a unit of the organisation; a unit that is not
// returns an error wrapping db.ErrNotFound, and a unit where the caller lacks
// the permission, errForbidden. Every permitted route's handler calls it, or
// authorizeAnywhere, before it reads or changes what the permission guards.
func (c *call) authorize(unitID string) error {
	if c.route.access != permitted {
		return fmt.Errorf("authorize on route %s %s, which is %s, not permitted", c.route.method, c.route.path, c.route.access)
	}
	tree, err := c.loadTree()
	if err != nil {
		return err
	}
	ok, err := c.grants.Allows(tree, c.route.perm, strings.ToLower(unitID))
	if errors.Is(err, org.ErrUnknownUnit) {
		return fmt.Errorf("unit: %w", db.ErrNotFound)
	}
	if err != nil {
		return err
	}
	if !ok {
		return errForbidden
	}
	c.authorized = true
	return nil
}

// loadTree returns the organisation's unit tree, loading it on the first
// call.
func (c *call) loadTree() (*org.Tree, error) {
	if c.tree == nil {
		tree, err := org.LoadTree(c.ctx, c.tx)
		if err != nil {
			return nil, err
		}
		c.tree = tree
	}
	return c.tree, nil
}

// authorizeAnywhere returns nil if the caller holds the route's permission
// at some unit, for a route that lists what any holder may see, and
// errForbidden otherwise.
func (c *call) authorizeAnywhere() error {
	if c.route.access != permitted {
		return fmt.Errorf("authorizeAnywhere on route %s %s, which is %s, not permitted", c.route.method, c.route.path, c.route.access)
	}
	if !c.grants.Anywhere(c.route.perm) {
		return errForbidden
	}
	c.authorized = true
	return nil
}

// preparer is a request body with work to do once it is decoded, before the
// transaction begins, such as reading an uploaded file, so that the work
// holds no database connection. The handler reports any failure of it, once
// it has checked the caller's access.
type preparer interface{ prepare() }

// prepare runs p.prepare once one of the maxPrepares slots is free. A
// request whose ctx ends while it waits returns an error wrapping ctx's.
func (s *server) prepare(ctx context.Context, p preparer) error {
	select {
	case s.prepareSlots <- struct{}{}:
	case <-ctx.Done():
		return fmt.Errorf("wait to prepare the request body: %w", ctx.Err())
	}
	defer func() { <-s.prepareSlots }()
	p.prepare()
	return nil
}

// decode reads r's body, a JSON object, into v, within BodyTimeout. A body
// over limit bytes returns errPayloadTooLarge; one that is not a single JSON
// object, with no unknown field, errBadRequest. A failure to read it, such
// as the deadline passing, is returned as it is.
func (s *server) decode(w http.ResponseWriter, r *http.Request, v any, limit int64) error {
	// A ResponseWriter that is not a connection's, as in tests, has no read
	// deadline to set; any other failure is the server's.
	err := http.NewResponseController(w).SetReadDeadline(time.Now().Add(s.BodyTimeout))
	if err != nil && !errors.Is(err, http.ErrNotSupported) {
		return fmt.Errorf("set the body's read deadline: %w", err)
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return errPayloadTooLarge
	}
	if err != nil {
		return fmt.Errorf("read the request body: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errBadRequest
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errBadRequest
	}
	return nil
}

// setSession sets the session cookie for s when the response is written.
// Domain stays empty, so the cookie is host-only, as the __Host- prefix
// needs.
func (c *call) setSession(s auth.Session) {
	c.cookies = append(c.cookies, &http.Cookie{
		Name: c.srv.sessionCookie(), Value: s.Token, Path: "/", Expires: s.ExpiresAt,
		MaxAge: int(s.ExpiresAt.Sub(c.now).Seconds()), HttpOnly: true, Secure: c.srv.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

// clearSession clears the session cookie when the response is written,
// with the attributes it was set with: a browser ignores a __Host- cookie,
// even one that clears, without them.
func (c *call) clearSession() {
	c.cookies = append(c.cookies, &http.Cookie{
		Name: c.srv.sessionCookie(), Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: c.srv.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

// normalHost returns host, a request's Host, in the form Vein names it by:
// lowercase, without the one trailing dot that names the DNS root and the
// same host, with any port kept; and name, the same without the port.
func normalHost(host string) (normal, name string) {
	name, port, err := net.SplitHostPort(host)
	if err != nil {
		name, port = host, ""
	}
	name = strings.TrimSuffix(strings.ToLower(name), ".")
	if port == "" {
		return name, name
	}
	return net.JoinHostPort(name, port), name
}

// orgOf returns the ID of the organisation host, a name normalHost
// returned, names: <slug>.<BaseDomain>. Any other host, and a slug no
// organisation has, return an error wrapping db.ErrNotFound.
func (s *server) orgOf(ctx context.Context, host string) (string, error) {
	slug, ok := strings.CutSuffix(host, "."+s.BaseDomain)
	if !ok || slug == "" || strings.Contains(slug, ".") {
		return "", fmt.Errorf("organisation address: %w", db.ErrNotFound)
	}
	return org.IDBySlug(ctx, s.Pool, slug)
}

// checkUnsafe refuses a request that changes something unless it can only
// have come from Vein's own pages: a body that is JSON, which a form on
// another site cannot send without a preflight the server never answers,
// and no Origin or Sec-Fetch-Site naming another origin. same-site is
// refused too: a sibling subdomain is another organisation. A route that
// reads no body takes an empty request whatever its Content-Type, leaning
// on the origin checks and the Lax session cookie; a route that reads one
// still needs JSON.
func checkUnsafe(r *http.Request, rt *route) *apiError {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return nil
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "cross-site", "same-site":
		return errBadOrigin
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			return errBadOrigin
		}
	}
	if rt.body == nil && r.ContentLength == 0 {
		return nil
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return errUnsupportedMediaType
	}
	return nil
}

// fail writes err's response. An error the API does not know is logged with
// the route and never shown: its text may carry a row's values. A request
// whose deadline passed is logged too, since a slow database is the
// server's to fix; one whose client went away is not.
func (s *server) fail(ctx context.Context, w http.ResponseWriter, r *http.Request, rt *route, err error) {
	ae, known := toAPIError(err)
	if !known || errors.Is(err, context.DeadlineExceeded) {
		logging.Error(ctx, "api: internal error", err, logging.Method(r.Method), logging.Route(rt.path))
	}
	writeError(w, ae)
}
