package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// settingsBody is the organisation's settings (AC-08). Line says whether
// the LINE Official Account is connected, never its secret or token.
type settingsBody struct {
	TradeCutoffHours int             `json:"tradeCutoffHours"`
	DefaultLanguage  string          `json:"defaultLanguage"`
	Line             lineChannelBody `json:"line"`
}

type lineChannelBody struct {
	Connected      bool       `json:"connected"`
	LoginChannelID string     `json:"loginChannelId,omitempty"`
	ConnectedAt    *time.Time `json:"connectedAt,omitempty"`
}

type settingsChangeBody struct {
	TradeCutoffHours int    `json:"tradeCutoffHours"`
	DefaultLanguage  string `json:"defaultLanguage"`
}

type lineConnectBody struct {
	LoginChannelID       string `json:"loginChannelId"`
	LoginChannelSecret   string `json:"loginChannelSecret"`
	MessagingAccessToken string `json:"messagingAccessToken"`
}

// authorizeRoot authorizes the call at the root: settings are the whole
// organisation's.
func (c *call) authorizeRoot() (string, error) {
	root, err := c.root()
	if err != nil {
		return "", err
	}
	return root, c.authorize(root)
}

// settings returns the body for the organisation's settings.
func (c *call) settings() (settingsBody, error) {
	s, err := org.GetSettings(c.ctx, c.tx)
	if err != nil {
		return settingsBody{}, err
	}
	b := settingsBody{TradeCutoffHours: s.TradeCutoffHours, DefaultLanguage: s.DefaultLanguage}
	ch, err := line.GetChannel(c.ctx, c.tx)
	switch {
	case err == nil:
		at := ch.ConnectedAt.UTC()
		b.Line = lineChannelBody{Connected: true, LoginChannelID: ch.LoginChannelID, ConnectedAt: &at}
	case !errors.Is(err, line.ErrNoChannel):
		return settingsBody{}, err
	}
	return b, nil
}

// getSettings answers the organisation's settings (AC-08).
func getSettings(c *call) (int, any, error) {
	if _, err := c.authorizeRoot(); err != nil {
		return 0, nil, err
	}
	return c.settingsAnswer()
}

// updateSettings sets the trade cutoff and the default language (AC-08).
func updateSettings(c *call) (int, any, error) {
	in := c.body.(*settingsChangeBody)
	root, err := c.authorizeRoot()
	if err != nil {
		return 0, nil, err
	}
	if err := org.LockSettings(c.ctx, c.tx); err != nil {
		return 0, nil, err
	}
	before, err := org.GetSettings(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	after := org.Settings{TradeCutoffHours: in.TradeCutoffHours, DefaultLanguage: in.DefaultLanguage}
	if err := org.UpdateSettings(c.ctx, c.tx, after); err != nil {
		return 0, nil, err
	}
	if before != after {
		if err := c.record(audit.Event{Action: "org.settings_changed", TargetType: "org", TargetID: c.orgID,
			TargetLabel: c.tree.Root().Name, ScopeUnitID: root, Before: settingsValues(before), After: settingsValues(after)}); err != nil {
			return 0, nil, err
		}
	}
	return c.settingsAnswer()
}

func settingsValues(s org.Settings) map[string]string {
	return map[string]string{"tradeCutoffHours": strconv.Itoa(s.TradeCutoffHours), "defaultLanguage": s.DefaultLanguage}
}

// connectLine connects the organisation's LINE Official Account (AC-08):
// its LINE Login channel, which linking uses from then on, and its
// Messaging API token. Connecting the channel already connected, with the
// same secret and token, changes nothing and records no event.
//
// The event records channel IDs, never a credential: the one replaced, if
// any, and the new one; for a new secret or token of the same channel,
// which ones changed (credentialsChanged, by name); and, when the login
// channel ID in use changes, how many LINE links it cleared (linksCleared).
func connectLine(c *call) (int, any, error) {
	in := c.body.(*lineConnectBody)
	root, err := c.authorizeRoot()
	if err != nil {
		return 0, nil, err
	}
	if err := org.LockSettings(c.ctx, c.tx); err != nil {
		return 0, nil, err
	}
	ev := audit.Event{Action: "org.line_connected", TargetType: "org", TargetID: c.orgID,
		TargetLabel: c.tree.Root().Name, ScopeUnitID: root,
		After: map[string]string{"loginChannelId": in.LoginChannelID}}
	inUse := c.srv.serverChannelID()
	old, err := line.GetChannel(c.ctx, c.tx)
	switch {
	case err == nil:
		inUse = old.LoginChannelID
		ev.Before = map[string]string{"loginChannelId": old.LoginChannelID}
		if old.LoginChannelID == in.LoginChannelID {
			var changed []string
			if old.LoginChannelSecret != in.LoginChannelSecret {
				changed = append(changed, "secret")
			}
			if old.MessagingToken != in.MessagingAccessToken {
				changed = append(changed, "token")
			}
			if len(changed) == 0 {
				return c.settingsAnswer()
			}
			ev.After["credentialsChanged"] = strings.Join(changed, ",")
		}
	case !errors.Is(err, line.ErrNoChannel):
		return 0, nil, err
	}
	if err := line.SaveChannel(c.ctx, c.tx, line.Channel{LoginChannelID: in.LoginChannelID,
		LoginChannelSecret: in.LoginChannelSecret, MessagingToken: in.MessagingAccessToken, ConnectedAt: c.now}); err != nil {
		return 0, nil, err
	}
	if inUse != in.LoginChannelID {
		if err := c.clearLinks(ev.After); err != nil {
			return 0, nil, err
		}
	}
	if err := c.record(ev); err != nil {
		return 0, nil, err
	}
	return c.settingsAnswer()
}

// clearLinks removes the organisation's LINE links, whose user IDs belong
// to the provider of a login channel it no longer uses, and, if there were
// any, records how many in values as linksCleared.
func (c *call) clearLinks(values map[string]string) error {
	n, err := line.ClearLinks(c.ctx, c.tx)
	if err != nil {
		return err
	}
	if n > 0 {
		values["linksCleared"] = strconv.FormatInt(n, 10)
	}
	return nil
}

// settingsAnswer answers 200 with the organisation's settings.
func (c *call) settingsAnswer() (int, any, error) {
	b, err := c.settings()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}

// disconnectLine forgets the organisation's LINE channels; linking falls
// back to the server's channel. Unless that has the same login channel ID,
// the organisation's LINE links are cleared, and the event says how many.
// With nothing connected it records nothing.
func disconnectLine(c *call) (int, any, error) {
	root, err := c.authorizeRoot()
	if err != nil {
		return 0, nil, err
	}
	if err := org.LockSettings(c.ctx, c.tx); err != nil {
		return 0, nil, err
	}
	id, removed, err := line.RemoveChannel(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	if !removed {
		return http.StatusNoContent, nil, nil
	}
	after := map[string]string{}
	if id != c.srv.serverChannelID() {
		if err := c.clearLinks(after); err != nil {
			return 0, nil, err
		}
	}
	ev := audit.Event{Action: "org.line_disconnected", TargetType: "org", TargetID: c.orgID,
		TargetLabel: c.tree.Root().Name, ScopeUnitID: root, Before: map[string]string{"loginChannelId": id}}
	if len(after) > 0 {
		ev.After = after
	}
	if err := c.record(ev); err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, nil
}

// serverChannelID returns the login channel ID of the server's own LINE
// channel (VEIN_LINE_CHANNEL_ID), or "" when it has none it can name.
func (s *server) serverChannelID() string {
	if lc, ok := s.LINE.(*line.LoginClient); ok && lc != nil {
		return lc.ChannelID
	}
	return ""
}

// lineProvider returns LINE Login for this organisation: its own channel
// once it has connected one, otherwise the server's channel, if it has one,
// otherwise nil. ch is the organisation's channel, or nil with the
// server's. It reads in a savepoint, so a failure leaves the transaction
// usable.
func (c *call) lineProvider() (provider line.Provider, ch *line.Channel, err error) {
	var own line.Channel
	err = db.InSavepoint(c.ctx, c.tx, func(sp pgx.Tx) error {
		var err error
		own, err = c.srv.channelOf(c.ctx, sp)
		return err
	})
	switch {
	case errors.Is(err, line.ErrNoChannel):
		return c.srv.LINE, nil, nil
	case err != nil:
		return nil, nil, err
	}
	return c.srv.NewLINE(own.LoginChannelID, own.LoginChannelSecret), &own, nil
}
