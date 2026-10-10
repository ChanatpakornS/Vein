package rules_test

import (
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// bangkok is the organisations' default zone (AC-57).
var bangkok = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		panic(err)
	}
	return loc
}()

// at is 2026-11-<day> hh:mm in Bangkok.
func at(day, hh, mm int) time.Time { return time.Date(2026, time.November, day, hh, mm, 0, 0, bangkok) }

// span is a shift starting at start and lasting d.
func span(start time.Time, d time.Duration) rules.Span {
	return rules.Span{Start: start, End: start.Add(d)}
}

const h = time.Hour

// AC-45: rest is the gap between one duty's end and the next one's start,
// and shifts with a gap under one hour are one continuous duty.
func TestAC45RestAndContinuousDuty(t *testing.T) {
	morning := span(at(10, 7, 0), 8*h) // 07:00–15:00
	for _, c := range []struct {
		name     string
		others   []rules.Span
		rest     time.Duration
		hasRest  bool
		duty     time.Duration
		duties   int
		forShift rules.Span
	}{
		{name: "AC-45/a shift alone has no rest to measure", duty: 8 * h, duties: 1, forShift: morning},
		{name: "AC-45/rest runs from the end of the shift before to the start",
			others: []rules.Span{span(at(9, 20, 0), 10*h)}, rest: h, hasRest: true, duty: 8 * h, duties: 2},
		{name: "AC-45/the shorter rest of the two sides counts",
			others: []rules.Span{span(at(9, 15, 0), 8*h), span(at(10, 23, 0), 8*h)}, rest: 8 * h, hasRest: true, duty: 8 * h, duties: 3},
		{name: "AC-45/a gap of 59 minutes joins two shifts into one duty",
			others: []rules.Span{span(at(10, 15, 59), 8*h)}, duty: 16*h + 59*time.Minute, duties: 1},
		{name: "AC-45/a gap of exactly one hour is rest between two duties",
			others: []rules.Span{span(at(10, 16, 0), 8*h)}, rest: h, hasRest: true, duty: 8 * h, duties: 2},
		{name: "AC-45/a night shift across midnight is measured in elapsed time",
			others: []rules.Span{span(at(9, 20, 0), 12*h)}, rest: 23 * h, hasRest: true, duty: 8 * h, duties: 2,
			forShift: span(at(11, 7, 0), 8*h)},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := morning
			if c.forShift != (rules.Span{}) {
				s = c.forShift
			}
			schedule := append([]rules.Span{s}, c.others...)
			rest, ok := rules.RestAround(schedule, s)
			if ok != c.hasRest || rest != c.rest {
				t.Errorf("RestAround = %v, %v; want %v, %v", rest, ok, c.rest, c.hasRest)
			}
			if got := rules.DutyAround(schedule, s); got != c.duty {
				t.Errorf("DutyAround = %v, want %v", got, c.duty)
			}
			if got := len(rules.Duties(schedule)); got != c.duties {
				t.Errorf("Duties = %d, want %d", got, c.duties)
			}
		})
	}
}

// AC-46: with a minimum rest of 11 hours, a gap of exactly 11h00 is rest
// enough and 10h59 is not; the measure is exact to the minute.
func TestAC46RestIsMeasuredToTheMinute(t *testing.T) {
	night := span(at(9, 20, 0), 12*h) // ends 08:00 on the 10th
	for _, c := range []struct {
		name  string
		start time.Time
		rest  time.Duration
	}{
		{"AC-46/a gap of 11h00", at(10, 19, 0), 11 * h},
		{"AC-46/a gap of 10h59", at(10, 18, 59), 10*h + 59*time.Minute},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := span(c.start, 8*h)
			rest, ok := rules.RestAround([]rules.Span{night, s}, s)
			if !ok || rest != c.rest {
				t.Errorf("RestAround = %v, %v; want %v", rest, ok, c.rest)
			}
		})
	}
}

// AC-45: "any 7 days" is every rolling 168-hour window that holds part of
// the shift, wherever it starts, not calendar weeks.
func TestAC45AnySevenDaysIsEveryRolling168HourWindow(t *testing.T) {
	// Seven 12-hour nights, the 1st to the 7th, then a day off.
	var nights []rules.Span
	for d := 1; d <= 7; d++ {
		nights = append(nights, span(at(d, 20, 0), 12*h))
	}
	for _, c := range []struct {
		name  string
		shift rules.Span
		most  time.Duration
	}{
		// The window from 20:00 on the 1st holds all seven nights (84h) and
		// the first 8 hours of a shift from 12:00 on the 8th.
		{"AC-45/a window across a calendar week boundary counts both sides", span(at(8, 12, 0), 12*h), 84*h + 8*h},
		{"AC-45/a window that cannot reach the first night leaves it out", span(at(9, 9, 0), 8*h), 72*h + 8*h},
		{"AC-45/a shift a whole window after the last one is alone", span(at(15, 8, 0), 8*h), 8 * h},
	} {
		t.Run(c.name, func(t *testing.T) {
			schedule := append([]rules.Span{c.shift}, nights...)
			if got := rules.MostInWindow(schedule, c.shift); got != c.most {
				t.Errorf("MostInWindow = %v, want %v", got, c.most)
			}
		})
	}
	t.Run("AC-45/time two shifts share counts once", func(t *testing.T) {
		a, b := span(at(10, 7, 0), 8*h), span(at(10, 11, 0), 8*h)
		if got := rules.MostInWindow([]rules.Span{a, b}, b); got != 12*h {
			t.Errorf("MostInWindow = %v, want 12h", got)
		}
	})
}

// AC-45: consecutive working days count calendar days with any shift time,
// in the organisation's zone; a night shift touches two days.
func TestAC45ConsecutiveDaysCountCalendarDaysWithShiftTime(t *testing.T) {
	for _, c := range []struct {
		name   string
		others []rules.Span
		shift  rules.Span
		want   int
	}{
		{"AC-45/a day shift alone is one day", nil, span(at(10, 7, 0), 8*h), 1},
		{"AC-45/a night shift counts on both days it touches", nil, span(at(10, 20, 0), 12*h), 2},
		{"AC-45/a shift that ends at midnight does not touch the next day", nil, span(at(10, 16, 0), 8*h), 1},
		{"AC-45/days before and after the shift join its run",
			[]rules.Span{span(at(8, 7, 0), 8*h), span(at(9, 7, 0), 8*h), span(at(11, 7, 0), 8*h)}, span(at(10, 7, 0), 8*h), 4},
		{"AC-45/a day off ends the run",
			[]rules.Span{span(at(7, 7, 0), 8*h), span(at(9, 7, 0), 8*h)}, span(at(10, 7, 0), 8*h), 2},
		{"AC-45/the days are Bangkok's, not UTC's",
			// 06:00 Bangkok on the 11th is 23:00 UTC on the 10th.
			[]rules.Span{span(at(11, 6, 0), 2*h)}, span(at(10, 7, 0), 8*h), 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			schedule := append([]rules.Span{c.shift}, c.others...)
			if got := rules.DaysInARow(schedule, c.shift, bangkok); got != c.want {
				t.Errorf("DaysInARow = %d, want %d", got, c.want)
			}
		})
	}
}
