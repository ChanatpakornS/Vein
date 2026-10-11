package httpapi

import (
	"net/http"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
)

// digestBody is the caller's choice about the daily digest (AC-49):
// whether they opted in, and when it comes, HH:MM in the organisation's
// time zone.
type digestBody struct {
	Subscribed bool   `json:"subscribed"`
	SendAt     string `json:"sendAt"`
}

// getDigest answers the caller's digest subscription.
func getDigest(c *call) (int, any, error) {
	s, err := notice.GetSubscription(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, digestBody{Subscribed: s.Subscribed, SendAt: s.At}, nil
}

// setDigest opts the caller in to the daily digest at sendAt, changes its
// time, or opts them out (AC-49). sendAt is checked even when opting out,
// so the app never sends a time it could not show again.
func setDigest(c *call) (int, any, error) {
	in := c.body.(*digestBody)
	var err error
	if in.Subscribed {
		err = notice.Subscribe(c.ctx, c.tx, c.principal.PersonID, in.SendAt, c.now)
	} else if err = notice.CheckDigestTime(in.SendAt); err == nil {
		_, err = notice.Unsubscribe(c.ctx, c.tx, c.principal.PersonID)
	}
	if err != nil {
		return 0, nil, err
	}
	return getDigest(c)
}
