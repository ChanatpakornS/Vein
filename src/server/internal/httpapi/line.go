package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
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
	if c.srv.LINE == nil {
		return 0, nil, errLINEUnavailable
	}
	state, err := line.Begin(c.ctx, c.tx, c.principal.PersonID, c.principal.SessionID, c.now)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, authorizeBody{AuthorizeURL: c.srv.LINE.AuthorizeURL(state, c.lineRedirectURI())}, nil
}

// finishLineLink is where LINE sends the browser back. It claims the
// session's request by its state, so the state works once and only for the
// session that consented, has LINE confirm the code, and links the person.
// Every outcome sends the browser back to the app's LINE page; a failure's
// cause goes to the log.
func finishLineLink(c *call) (int, any, error) {
	q := c.r.URL.Query()
	back := func(to string) (int, any, error) { return http.StatusSeeOther, redirect{location: to}, nil }
	if c.srv.LINE == nil {
		return back(lineFailed)
	}
	req, err := line.Claim(c.ctx, c.tx, c.principal.SessionID, q.Get("state"), c.now)
	if errors.Is(err, line.ErrUnknownState) {
		return back(lineFailed)
	}
	if err != nil {
		return 0, nil, err
	}
	// LINE sends error=access_denied when the person declines there.
	if q.Get("error") != "" || q.Get("code") == "" {
		return back(lineCancelled)
	}
	userID, err := c.srv.LINE.UserID(c.ctx, q.Get("code"), c.lineRedirectURI())
	if err != nil {
		slog.WarnContext(c.ctx, "api: LINE did not confirm a link", "err", err)
		return back(lineFailed)
	}
	if err := line.Link(c.ctx, c.tx, req.PersonID, userID, req.ConsentedAt, c.now); errors.Is(err, line.ErrAlreadyLinked) {
		return back(lineTaken)
	} else if err != nil {
		return 0, nil, err
	}
	// The LINE user ID is personal data; the event records the consent only.
	if err := c.record(audit.Event{Action: "person.line_linked", TargetType: "person", TargetID: req.PersonID,
		TargetLabel: c.principal.Name, After: map[string]string{"consentedAt": req.ConsentedAt.UTC().Format(time.RFC3339)}}); err != nil {
		return 0, nil, err
	}
	return back(lineLinked)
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
// organisation's own host, over HTTPS wherever cookies are Secure.
func (c *call) lineRedirectURI() string {
	scheme := "http"
	if c.srv.SecureCookies {
		scheme = "https"
	}
	return scheme + "://" + c.r.Host + "/api/v1/line/callback"
}
