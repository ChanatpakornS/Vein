package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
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
// Messaging API token. The event records the channel IDs only: the one
// replaced, if any, and the new one. Connecting the channel already
// connected, with the same secret and token, changes nothing and records
// no event.
func connectLine(c *call) (int, any, error) {
	in := c.body.(*lineConnectBody)
	root, err := c.authorizeRoot()
	if err != nil {
		return 0, nil, err
	}
	ev := audit.Event{Action: "org.line_connected", TargetType: "org", TargetID: c.orgID,
		TargetLabel: c.tree.Root().Name, ScopeUnitID: root,
		After: map[string]string{"loginChannelId": in.LoginChannelID}}
	old, err := line.GetChannel(c.ctx, c.tx)
	switch {
	case err == nil:
		if old.LoginChannelID == in.LoginChannelID && old.LoginChannelSecret == in.LoginChannelSecret &&
			old.MessagingToken == in.MessagingAccessToken {
			return c.settingsAnswer()
		}
		ev.Before = map[string]string{"loginChannelId": old.LoginChannelID}
	case !errors.Is(err, line.ErrNoChannel):
		return 0, nil, err
	}
	if err := line.SaveChannel(c.ctx, c.tx, line.Channel{LoginChannelID: in.LoginChannelID,
		LoginChannelSecret: in.LoginChannelSecret, MessagingToken: in.MessagingAccessToken, ConnectedAt: c.now}); err != nil {
		return 0, nil, err
	}
	if err := c.record(ev); err != nil {
		return 0, nil, err
	}
	return c.settingsAnswer()
}

// settingsAnswer answers 200 with the organisation's settings.
func (c *call) settingsAnswer() (int, any, error) {
	b, err := c.settings()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}

// disconnectLine forgets the organisation's LINE channels.
func disconnectLine(c *call) (int, any, error) {
	root, err := c.authorizeRoot()
	if err != nil {
		return 0, nil, err
	}
	ch, err := line.GetChannel(c.ctx, c.tx)
	if errors.Is(err, line.ErrNoChannel) {
		return http.StatusNoContent, nil, nil
	}
	if err != nil {
		return 0, nil, err
	}
	if _, err := line.RemoveChannel(c.ctx, c.tx); err != nil {
		return 0, nil, err
	}
	if err := c.record(audit.Event{Action: "org.line_disconnected", TargetType: "org", TargetID: c.orgID,
		TargetLabel: c.tree.Root().Name, ScopeUnitID: root,
		Before: map[string]string{"loginChannelId": ch.LoginChannelID}}); err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, nil
}

// lineProvider returns LINE Login for this organisation: its own channel
// once it has connected one, otherwise the server's channel, if it has one,
// otherwise nil.
func (c *call) lineProvider() (line.Provider, error) {
	ch, err := line.GetChannel(c.ctx, c.tx)
	switch {
	case errors.Is(err, line.ErrNoChannel):
		return c.srv.LINE, nil
	case err != nil:
		return nil, err
	}
	return c.srv.NewLINE(ch.LoginChannelID, ch.LoginChannelSecret), nil
}
