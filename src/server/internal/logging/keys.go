package logging

import (
	"log/slog"
	"time"
)

// The helpers below make the fields many lines share, so each is spelled,
// and typed, the same everywhere a log search looks for it. A key that one
// line alone uses stays a plain string, in snake_case, like every key.

// Route is the route an API request matched, such as /api/v1/trades.
func Route(path string) slog.Attr { return slog.String("route", path) }

// Method is an HTTP request's method.
func Method(m string) slog.Attr { return slog.String("method", m) }

// Org is an organisation's ID, under the key a request's lines carry it.
func Org(id string) slog.Attr { return slog.String(OrgKey, id) }

// TimeZone is a time zone's name as stored, such as Asia/Bangkok.
func TimeZone(zone string) slog.Attr { return slog.String("time_zone", zone) }

// Person is a person's internal ID: the only way a line names a person.
func Person(id string) slog.Attr { return slog.String("person", id) }

// Count is how many things a line reports, such as listings expired.
func Count(n int) slog.Attr { return slog.Int("count", n) }

// Host is the host a request or a certificate was for.
func Host(h string) slog.Attr { return slog.String("host", h) }

// Addr is an address the server listens on.
func Addr(a string) slog.Attr { return slog.String("addr", a) }

// Interval is how often a background job runs.
func Interval(d time.Duration) slog.Attr { return slog.Duration("interval", d) }
