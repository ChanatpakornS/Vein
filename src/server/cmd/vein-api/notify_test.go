package main

import (
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
)

func TestNotifyIntervalIsReadFromVEIN_NOTIFY_INTERVAL(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		want        time.Duration
	}{
		{"unset, every 30 seconds", "", notify.Every},
		{"0 turns the notifier off", "0", 0},
		{"a duration", "1m", time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := notifyInterval(func(string) string { return tc.value })
			if err != nil || got != tc.want {
				t.Errorf("notifyInterval(%q) = %v, %v; want %v", tc.value, got, err, tc.want)
			}
		})
	}
	for _, bad := range []string{"often", "-30s", "30"} {
		t.Run("refuses "+bad, func(t *testing.T) {
			if _, err := notifyInterval(func(string) string { return bad }); err == nil ||
				!strings.Contains(err.Error(), "VEIN_NOTIFY_INTERVAL") {
				t.Errorf("notifyInterval(%q) = %v, want an error naming VEIN_NOTIFY_INTERVAL", bad, err)
			}
		})
	}
}

// AC-47: serve pushes to LINE only when VEIN_LINE_PUSH says on, so no test
// or development server ever sends LINE a message.
func TestAC47LINEPushIsOffUnlessTurnedOn(t *testing.T) {
	for _, v := range []string{"", "off", " off "} {
		if m, err := linePush(func(string) string { return v }); err != nil || m != nil {
			t.Errorf("AC-47: linePush(%q) = %v, %v; want off", v, m, err)
		}
	}
	m, err := linePush(func(string) string { return "on" })
	if c, ok := m.(*line.MessagingClient); err != nil || !ok || c.Endpoint != "" {
		t.Errorf("AC-47: linePush(on) = %#v, %v; want LINE's Messaging API", m, err)
	}
	if _, err := linePush(func(string) string { return "yes" }); err == nil || !strings.Contains(err.Error(), "VEIN_LINE_PUSH") {
		t.Errorf("AC-47: linePush(yes) = %v, want an error naming VEIN_LINE_PUSH", err)
	}
}

// AC-47: a LINE message links to the organisation's own address.
func TestAC47MessagesLinkToTheOrganisationsAddress(t *testing.T) {
	for _, c := range []struct{ domain, addr, want string }{
		{"vein.example", ":80", "https://wattana.vein.example"},
		{"vein.example", "127.0.0.1:8080", "https://wattana.vein.example"},
		{"localhost", ":8080", "http://wattana.localhost:8080"},
		{"localhost", ":80", "http://wattana.localhost"},
	} {
		if got := appURLFor(c.domain, c.addr)("wattana"); got != c.want {
			t.Errorf("AC-47: appURLFor(%q, %q) = %q, want %q", c.domain, c.addr, got, c.want)
		}
	}
}

// serve refuses a bad notifier setting before it connects or listens.
func TestServeRefusesBadNotifierSettingsAtStartup(t *testing.T) {
	for key, bad := range map[string]string{"VEIN_NOTIFY_INTERVAL": "often", "VEIN_LINE_PUSH": "yes"} {
		err := serveRefused(t, envOf(map[string]string{
			"VEIN_DATABASE_URL": "postgres://nobody@127.0.0.1:1/none",
			"VEIN_ADDR":         "127.0.0.1:0",
			key:                 bad,
		}))
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("serve = %v, want an error naming %s", err, key)
		}
	}
}
