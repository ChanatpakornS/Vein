package logging

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

// Redacted is what a secret, or a field whose key is on the denylist, is
// logged as.
const Redacted = "[REDACTED]"

// Omitted is what a person's personal data is logged as.
const Omitted = "[omitted]"

// Secret returns what a secret, such as a password, token or one-time code,
// is logged as: Redacted, never the value. It takes the value only so the
// call reads as what it hides.
func Secret(any) slog.Value { return slog.StringValue(Redacted) }

// PII returns what a person's personal data, such as their staff ID, name,
// phone, email or LINE user ID, is logged as: Omitted, never the value. To
// trace a person, log their internal ID instead.
func PII(any) slog.Value { return slog.StringValue(Omitted) }

// DefaultRedactKeys are the keys whose fields New's handler always logs as
// Redacted. Keys match ignoring case, '_' and '-', so "line_user_id" also
// matches "lineUserID".
var DefaultRedactKeys = []string{
	"password", "passwd", "secret", "token", "accessToken", "refreshToken", "idToken",
	"authorization", "cookie", "setCookie", "apiKey", "code", "otp",
	"staffID", "phone", "email", "lineUserID",
}

// Options configures the logger New returns.
type Options struct {
	// Format is "text", for a terminal, or "json", one object per line, for
	// a log collector. Empty is "text".
	Format string
	// Level is the least level logged.
	Level slog.Level
	// RedactKeys are keys logged as Redacted on top of DefaultRedactKeys,
	// which they cannot remove.
	RedactKeys []string
}

// New returns a logger writing to w as o says, whose handler logs as
// Redacted every field, at any depth of group, whose key is on the
// denylist. It returns an error for an unknown format.
func New(w io.Writer, o Options) (*slog.Logger, error) {
	deny := map[string]bool{}
	for _, k := range append(DefaultRedactKeys[:len(DefaultRedactKeys):len(DefaultRedactKeys)], o.RedactKeys...) {
		if k := normalKey(k); k != "" {
			deny[k] = true
		}
	}
	ho := &slog.HandlerOptions{
		Level: o.Level,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if deny[normalKey(a.Key)] {
				return slog.String(a.Key, Redacted)
			}
			return a
		},
	}
	switch o.Format {
	case "", "text":
		return slog.New(slog.NewTextHandler(w, ho)), nil
	case "json":
		return slog.New(slog.NewJSONHandler(w, ho)), nil
	}
	return nil, fmt.Errorf("unknown log format %q", o.Format)
}

// normalKey is k lowercased, without '_', '-' or spaces, as the denylist
// compares keys.
func normalKey(k string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '_', '-', ' ':
			return -1
		}
		return r
	}, strings.ToLower(k))
}

// ErrLevel is returned by ParseLevel for a name it does not know.
var ErrLevel = errors.New(`log level must be "debug", "info", "warn" or "error"`)

// ParseLevel returns the level s names: "debug", "info", "warn" or "error",
// in any case. Empty is "info".
func ParseLevel(s string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug, nil
	case "", "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	}
	return 0, ErrLevel
}

// SplitKeys returns the keys a comma-separated list s names, trimmed, with
// empty ones dropped.
func SplitKeys(s string) []string {
	var keys []string
	for _, k := range strings.Split(s, ",") {
		if k = strings.TrimSpace(k); k != "" {
			keys = append(keys, k)
		}
	}
	return keys
}
