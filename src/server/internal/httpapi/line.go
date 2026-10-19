package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
)

// The answers the LINE callback sends the browser back to the app with.
const (
	lineLinked    = "/link-line?result=linked"
	lineCancelled = "/link-line?result=cancelled"
	lineTaken     = "/link-line?result=taken"
	lineFailed    = "/link-line?result=failed"
)

type startLinkBody struct {
	// Consent must be true: the person ticked "I agree" (AC-09).
	Consent bool `json:"consent"`
}

type authorizeBody struct {
	AuthorizeURL string `json:"authorizeUrl"`
}

// startLineLink records the person's consent and returns LINE's consent
// screen to send them to. Without consent nothing starts.
func startLineLink(c *call) (int, any, error) {
	in := c.body.(*startLinkBody)
	if !in.Consent {
		return 0, nil, errConsentRequired
	}
	provider, _, err := c.lineProvider()
	if err != nil {
		return 0, nil, err
	}
	if provider == nil {
		return 0, nil, errLINEUnavailable
	}
	state, err := line.Begin(c.ctx, c.tx, c.principal.PersonID, c.principal.SessionID, c.now)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, authorizeBody{AuthorizeURL: provider.AuthorizeURL(state, line.Nonce(state), c.lineRedirectURI())}, nil
}

// finishLineLink is where LINE sends the browser back. It claims the
// session's request by its state and commits, so the state works once and
// only for the session that consented; then, holding no transaction, has
// LINE confirm the code, refusing an ID token not issued for this request
// (AC-69); then links the person in a new transaction. A failure between
// the two leaves the state used, which is safe: a refused answer cannot be
// retried with another. Every outcome sends the browser back to the app's
// LINE page; a failure's cause goes to the log, a failure to read the
// organisation's channel included.
func finishLineLink(c *call) (int, any, error) {
	q := c.r.URL.Query()
	provider, own, err := c.lineProvider()
	if err != nil {
		logging.Error(c.ctx, "api: could not read the organisation's LINE channel", err,
			logging.Route(c.route.path), logging.Person(c.principal.PersonID))
		return back(lineFailed)
	}
	if provider == nil {
		return back(lineFailed)
	}
	req, err := line.Claim(c.ctx, c.tx, c.principal.SessionID, q.Get("state"), c.now)
	if errors.Is(err, line.ErrUnknownState) {
		// The state is a credential until it expires; it is never logged.
		logging.Warn(c.ctx, "api: LINE callback with an unknown or expired state",
			logging.Route(c.route.path), logging.Person(c.principal.PersonID))
		return back(lineFailed)
	}
	if err != nil {
		return 0, nil, err
	}
	// LINE sends error=access_denied when the person declines there.
	if q.Get("error") != "" || q.Get("code") == "" {
		return back(lineCancelled)
	}
	// Whether the organisation's channel changed after the person
	// consented, which makes LINE refuse a code issued for the old one. A
	// link request names no channel, so with the server's channel, which
	// may follow a disconnect, it is unknown.
	changed := "unknown"
	if own != nil {
		changed = strconv.FormatBool(own.ConnectedAt.After(req.ConsentedAt))
	}
	c.after = func() (int, any, error) { return c.confirmLink(provider, changed, req, q.Get("code")) }
	return back(lineFailed) // replaced by after's answer
}

// back sends the browser to the app page to.
func back(to string) (int, any, error) { return http.StatusSeeOther, redirect{location: to}, nil }

// confirmLink has LINE turn code into the person's LINE user ID, with no
// transaction held, checking the ID token against req's nonce, then links
// them under the consent req records and audits it in a transaction of its
// own. channelChanged, for the log, says whether the organisation's channel
// changed since the person consented.
func (c *call) confirmLink(provider line.Provider, channelChanged string, req line.Request, code string) (int, any, error) {
	userID, err := provider.UserID(c.ctx, code, c.lineRedirectURI(), req.Nonce)
	if err != nil {
		logging.Warn(c.ctx, "api: LINE did not confirm a link", logging.Route(c.route.path), logging.Person(req.PersonID),
			"channel_changed", channelChanged, "err", err)
		return back(lineFailed)
	}
	taken := false
	err = db.InOrg(c.ctx, c.srv.Pool, c.orgID, func(tx pgx.Tx) error {
		c.tx = tx
		defer func() { c.tx = nil }()
		replaced, err := line.Link(c.ctx, tx, req.PersonID, userID, req.ConsentedAt, c.now)
		if errors.Is(err, line.ErrAlreadyLinked) {
			taken = true
			return nil
		}
		if err != nil {
			return err
		}
		// The LINE user ID is personal data; the event records the consent
		// only, and a relink the consent it replaced.
		ev := audit.Event{Action: "person.line_linked", TargetType: "person", TargetID: req.PersonID,
			TargetLabel: c.principal.Name, After: consentOf(req.ConsentedAt)}
		if !replaced.IsZero() {
			ev.Before = consentOf(replaced)
		}
		return c.record(ev)
	})
	switch {
	case err != nil:
		return 0, nil, err
	case taken:
		return back(lineTaken)
	}
	return back(lineLinked)
}

// consentOf is an audit event's record of a consent given at at.
func consentOf(at time.Time) map[string]string {
	return map[string]string{"consentedAt": at.UTC().Format(time.RFC3339)}
}

// unlinkLine removes the person's LINE link, if they have one.
func unlinkLine(c *call) (int, any, error) {
	removed, err := line.Unlink(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return 0, nil, err
	}
	if removed {
		if err := c.record(audit.Event{Action: "person.line_unlinked", TargetType: "person", TargetID: c.principal.PersonID,
			TargetLabel: c.principal.Name}); err != nil {
			return 0, nil, err
		}
	}
	return http.StatusNoContent, nil, nil
}

// lineRedirectURI is where LINE sends the browser back: the callback on the
// organisation's own host, normalised as it was when the organisation was
// found, so the authorize and token calls send LINE the same URI, over
// HTTPS wherever cookies are Secure.
func (c *call) lineRedirectURI() string {
	scheme := "http"
	if c.srv.SecureCookies {
		scheme = "https"
	}
	return scheme + "://" + c.host + "/api/v1/line/callback"
}

// lineAvailable reports whether LINE can be linked at the organisation: it
// has connected its own channel, or the server has one (AC-10). A failure
// to read the organisation's channel is logged and reads as false, so that
// the session, which says it, still answers.
func (c *call) lineAvailable() bool {
	provider, _, err := c.lineProvider()
	if err != nil {
		logging.Error(c.ctx, "api: could not read the organisation's LINE channel", err, logging.Route(c.route.path))
		return false
	}
	return provider != nil
}
