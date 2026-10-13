package httpapi

import (
	"net/http"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
)

// digestBody is the caller's choice about the daily digest (AC-49), as
// the app reads it: whether they opted in, and when it comes, HH:MM in the
// organisation's time zone.
type digestBody struct {
	Subscribed bool   `json:"subscribed"`
	SendAt     string `json:"sendAt"`
}

// setDigestBody is the caller's choice about the daily digest, as they
// set it. subscribed is required: a body without it, or with null, is a
// bad request, never read as opting out. sendAt is needed only to opt in.
type setDigestBody struct {
	Subscribed *bool  `json:"subscribed"`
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
// time, or opts them out (AC-49). Opting out ignores sendAt.
func setDigest(c *call) (int, any, error) {
	in := c.body.(*setDigestBody)
	if in.Subscribed == nil {
		return 0, nil, errBadRequest
	}
	var err error
	if *in.Subscribed {
		err = notice.Subscribe(c.ctx, c.tx, c.principal.PersonID, in.SendAt, c.now)
	} else {
		_, err = notice.Unsubscribe(c.ctx, c.tx, c.principal.PersonID)
	}
	if err != nil {
		return 0, nil, err
	}
	return getDigest(c)
}
