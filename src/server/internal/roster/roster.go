// Package roster stores each unit's monthly roster and its shifts (AC-13 to
// AC-16): a Draft a Roster Manager imports and edits, then publishes. A
// shift's times are instants worked out in the organisation's time zone
// (AC-57).
package roster

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	// The organisation's time zone is looked up by name wherever the server
	// runs, with or without the system's zone files.
	_ "time/tzdata"

	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// Status is where a roster is in its life.
type Status string

// The statuses of a roster. A month with no roster yet is StatusNone in
// what the API answers; no row holds it.
const (
	StatusNone      Status = "none"
	StatusDraft     Status = "draft"
	StatusPublished Status = "published"
)

// Month is a calendar month.
type Month struct {
	Year  int
	Month time.Month
}

// The months a roster may be for, as rosters_month_check bounds them.
const (
	FirstYear = 2000
	LastYear  = 2099
)

// Errors returned by the package, besides db.ErrNotFound.
var (
	ErrInvalidMonth = errors.New("a month is YYYY-MM, from 2000-01 to 2099-12")
	ErrInvalidDate  = errors.New("a date is YYYY-MM-DD, in the roster's month")
	ErrInvalidZone  = errors.New("the organisation's time zone is unknown")
)

// ParseMonth reads a month written YYYY-MM, or returns ErrInvalidMonth.
func ParseMonth(s string) (Month, error) {
	if len(s) != 7 || s[4] != '-' {
		return Month{}, ErrInvalidMonth
	}
	y, err1 := strconv.Atoi(s[:4])
	m, err2 := strconv.Atoi(s[5:])
	if err1 != nil || err2 != nil || s[0] == '+' || s[5] == '+' || y < FirstYear || y > LastYear || m < 1 || m > 12 {
		return Month{}, ErrInvalidMonth
	}
	return Month{Year: y, Month: time.Month(m)}, nil
}

// String writes m as YYYY-MM.
func (m Month) String() string { return fmt.Sprintf("%04d-%02d", m.Year, int(m.Month)) }

// First returns the month's first day, written YYYY-MM-DD.
func (m Month) First() string { return m.Date(1) }

// Days returns how many days the month has.
func (m Month) Days() int {
	return time.Date(m.Year, m.Month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// Date returns day day of the month written YYYY-MM-DD; day must be from 1
// to m.Days().
func (m Month) Date(day int) string { return fmt.Sprintf("%04d-%02d-%02d", m.Year, int(m.Month), day) }

// Day returns the day of the month that date, written YYYY-MM-DD, is, or
// ErrInvalidDate if it is not a date of m.
func (m Month) Day(date string) (int, error) {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil || t.Year() != m.Year || t.Month() != m.Month {
		return 0, ErrInvalidDate
	}
	return t.Day(), nil
}

// Next returns the month after m.
func (m Month) Next() Month { return monthOf(time.Date(m.Year, m.Month+1, 1, 0, 0, 0, 0, time.UTC)) }

// Prev returns the month before m.
func (m Month) Prev() Month { return monthOf(time.Date(m.Year, m.Month-1, 1, 0, 0, 0, 0, time.UTC)) }

func monthOf(t time.Time) Month { return Month{Year: t.Year(), Month: t.Month()} }

// MonthAt returns the month that instant t falls in, in time zone loc.
func MonthAt(t time.Time, loc *time.Location) Month { return monthOf(t.In(loc)) }

// Location returns the time zone named zone, such as Asia/Bangkok, or an
// error wrapping ErrInvalidZone. It refuses "", "Local" and "localtime",
// which name the zone of whichever host reads them, and "posixrules", zic's
// default-rules file: none is an IANA zone (AC-66).
func Location(zone string) (*time.Location, error) {
	switch zone {
	case "", "Local", "localtime", "posixrules":
		return nil, fmt.Errorf("%w: %q", ErrInvalidZone, zone)
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return nil, fmt.Errorf("%w: %q", ErrInvalidZone, zone)
	}
	return loc, nil
}

// Times returns when a shift of type t on date, written YYYY-MM-DD, starts
// and ends (AC-57): it starts at t's local start time on that date in time
// zone loc, and ends t's length later, which may be on the next day. The
// length is elapsed time: a shift across a clock change lasts its length, so
// it ends an hour earlier or later on the clock. On a day a clock change
// skips the start time, the start time is read at the offset in force after
// the change: in New York, 02:30 on the day the clock goes forward is 06:30
// UTC, which the clock shows as 01:30 EST.
func Times(loc *time.Location, date string, t shifttype.Type) (start, end time.Time, err error) {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return time.Time{}, time.Time{}, ErrInvalidDate
	}
	start = time.Date(d.Year(), d.Month(), d.Day(), t.Start/60, t.Start%60, 0, 0, loc)
	return start, start.Add(time.Duration(t.Length) * time.Minute), nil
}

// Overlap reports whether the times [aStart, aEnd) and [bStart, bEnd) share
// a moment: a shift that ends as another starts does not overlap it.
func Overlap(aStart, aEnd, bStart, bEnd time.Time) bool {
	return aStart.Before(bEnd) && bStart.Before(aEnd)
}
