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
		{name: "AC-45/the shorter rest of the two sides counts, after the shift",
			// 8h before (from 23:00 on the 9th), 7h after (to 22:00).
			others: []rules.Span{span(at(9, 15, 0), 8*h), span(at(10, 22, 0), 8*h)}, rest: 7 * h, hasRest: true, duty: 8 * h, duties: 3},
		{name: "AC-45/the shorter rest of the two sides counts, before the shift",
			// 6h before (from 01:00 on the 10th), 8h after (to 23:00).
			others: []rules.Span{span(at(9, 17, 0), 8*h), span(at(10, 23, 0), 8*h)}, rest: 6 * h, hasRest: true, duty: 8 * h, duties: 3},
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
	} {
		t.Run(c.name, func(t *testing.T) {
			schedule := append([]rules.Span{c.shift}, c.others...)
			if got := rules.DaysInARow(schedule, c.shift, bangkok); got != c.want {
				t.Errorf("DaysInARow = %d, want %d", got, c.want)
			}
		})
	}
	t.Run("AC-45/the days are Bangkok's, not UTC's", func(t *testing.T) {
		// 01:00–05:00 Bangkok on the 10th is 18:00–22:00 UTC on the 9th, and
		// 07:00–09:00 Bangkok on the 11th is 00:00–02:00 UTC on the 11th: the
		// 10th and 11th in Bangkok, the 9th and 11th in UTC.
		s := span(at(10, 1, 0), 4*h)
		schedule := []rules.Span{s, span(at(11, 7, 0), 2*h)}
		if got := rules.DaysInARow(schedule, s, bangkok); got != 2 {
			t.Errorf("DaysInARow in Bangkok = %d, want 2", got)
		}
		if got := rules.DaysInARow(schedule, s, time.UTC); got != 1 {
			t.Errorf("DaysInARow in UTC = %d, want 1", got)
		}
	})
	t.Run("AC-45/a nil zone counts days in UTC", func(t *testing.T) {
		s := span(at(10, 1, 0), 4*h)
		schedule := []rules.Span{s, span(at(11, 7, 0), 2*h)}
		if got := rules.DaysInARow(schedule, s, nil); got != 1 {
			t.Errorf("DaysInARow with a nil zone = %d, want 1 (UTC)", got)
		}
	})
}

// AC-45: across a daylight-saving change, days are the zone's calendar
// days and rest is elapsed time.
func TestAC45DaysAndRestAcrossDaylightSaving(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	local := func(m time.Month, d, hh int) time.Time { return time.Date(2026, m, d, hh, 0, 0, 0, ny) }
	for _, c := range []struct {
		name   string
		others []rules.Span
		shift  rules.Span
		days   int
	}{
		{"AC-45/a 23-hour day in March is one day",
			nil, rules.Span{Start: local(time.March, 8, 0), End: local(time.March, 9, 0)}, 1},
		{"AC-45/a 25-hour day in November is one day",
			nil, rules.Span{Start: local(time.November, 1, 0), End: local(time.November, 2, 0)}, 1},
		{"AC-45/a night across the spring change touches two days",
			nil, rules.Span{Start: local(time.March, 7, 22), End: local(time.March, 8, 8)}, 2},
		{"AC-45/a night across the autumn change touches two days",
			nil, rules.Span{Start: local(time.October, 31, 22), End: local(time.November, 1, 7)}, 2},
		{"AC-45/a run across the spring change counts each date once",
			[]rules.Span{
				{Start: local(time.March, 6, 9), End: local(time.March, 6, 17)},
				{Start: local(time.March, 7, 22), End: local(time.March, 8, 8)},
			}, rules.Span{Start: local(time.March, 9, 9), End: local(time.March, 9, 17)}, 4},
		{"AC-45/a run across the autumn change counts each date once",
			[]rules.Span{
				{Start: local(time.October, 31, 9), End: local(time.October, 31, 17)},
				{Start: local(time.November, 1, 9), End: local(time.November, 1, 17)},
			}, rules.Span{Start: local(time.November, 2, 9), End: local(time.November, 2, 17)}, 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			schedule := append([]rules.Span{c.shift}, c.others...)
			if got := rules.DaysInARow(schedule, c.shift, ny); got != c.days {
				t.Errorf("DaysInARow = %d, want %d", got, c.days)
			}
		})
	}
	for _, c := range []struct {
		name      string
		before, s rules.Span
		rest      time.Duration
	}{
		// 01:00 EST to 13:00 EDT is 11 hours elapsed, 12 on the clock.
		{"AC-45/rest across the spring change is elapsed time",
			rules.Span{Start: local(time.March, 7, 17), End: local(time.March, 8, 1)},
			rules.Span{Start: local(time.March, 8, 13), End: local(time.March, 8, 21)}, 11 * h},
		// 01:00 EDT to 11:00 EST is 11 hours elapsed, 10 on the clock.
		{"AC-45/rest across the autumn change is elapsed time",
			rules.Span{Start: local(time.October, 31, 17), End: local(time.November, 1, 1)},
			rules.Span{Start: local(time.November, 1, 11), End: local(time.November, 1, 19)}, 11 * h},
	} {
		t.Run(c.name, func(t *testing.T) {
			rest, ok := rules.RestAround([]rules.Span{c.before, c.s}, c.s)
			if !ok || rest != c.rest {
				t.Errorf("RestAround = %v, %v; want %v, true", rest, ok, c.rest)
			}
		})
	}
}

// AC-45: a window is 168 hours, half-open, so a shift that ends exactly a
// window before another's start, or before the end of the window that holds
// all of it, shares no window time with it.
func TestAC45WindowEdgeBeforeTheShift(t *testing.T) {
	s := span(at(10, 7, 0), 8*h)
	for _, c := range []struct {
		name  string
		prior rules.Span
		most  time.Duration
	}{
		{"AC-45/a prior shift ending exactly 168h before the shift starts is left out",
			rules.Span{Start: s.Start.Add(-rules.Window - 8*h), End: s.Start.Add(-rules.Window)}, 8 * h},
		{"AC-45/a prior shift ending exactly 168h before the shift ends is left out",
			rules.Span{Start: s.End.Add(-rules.Window - 8*h), End: s.End.Add(-rules.Window)}, 8 * h},
		{"AC-45/a prior shift ending 1ns after that is counted for 1ns",
			rules.Span{Start: s.End.Add(-rules.Window - 8*h), End: s.End.Add(-rules.Window + time.Nanosecond)}, 8*h + time.Nanosecond},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := rules.MostInWindow([]rules.Span{c.prior, s}, s); got != c.most {
				t.Errorf("MostInWindow = %v, want %v", got, c.most)
			}
		})
	}
}

// AC-45: a span whose end is not after its start is not work. It is left
// out of every measure, and as the shift measured it measures as nothing.
func TestAC45EmptyAndInvertedSpansAreIgnored(t *testing.T) {
	morning := span(at(10, 7, 0), 8*h) // 07:00–15:00
	later := span(at(10, 16, 30), 8*h) // 16:30, 1h30 after
	before := span(at(9, 20, 0), 10*h) // ends 06:00, 1h before
	zeroNoon := rules.Span{Start: at(11, 12, 0), End: at(11, 12, 0)}
	zeroMidnight := rules.Span{Start: at(11, 0, 0), End: at(11, 0, 0)}
	bridge := rules.Span{Start: at(10, 15, 30), End: at(10, 15, 30)}
	inverted := rules.Span{Start: at(10, 23, 0), End: at(10, 15, 0)}
	invertedLong := rules.Span{Start: at(11, 7, 0), End: at(10, 7, 0)}

	t.Run("AC-45/Duties leaves out empty and inverted spans", func(t *testing.T) {
		got := rules.Duties([]rules.Span{zeroNoon, morning, inverted, bridge})
		if len(got) != 1 || got[0] != morning {
			t.Errorf("Duties = %v, want only %v", got, morning)
		}
	})
	t.Run("AC-45/an empty span does not bridge two shifts into one duty", func(t *testing.T) {
		schedule := []rules.Span{morning, bridge, later}
		if got := rules.DutyAround(schedule, morning); got != 8*h {
			t.Errorf("DutyAround = %v, want 8h", got)
		}
		if rest, ok := rules.RestAround(schedule, morning); !ok || rest != 90*time.Minute {
			t.Errorf("RestAround = %v, %v; want 1h30m, true", rest, ok)
		}
	})
	t.Run("AC-45/an empty or inverted span makes no rest", func(t *testing.T) {
		for _, bad := range []rules.Span{zeroNoon, inverted, invertedLong} {
			if rest, ok := rules.RestAround([]rules.Span{morning, bad}, morning); ok {
				t.Errorf("RestAround with %v = %v, true; want no rest", bad, rest)
			}
			if rest, ok := rules.RestAround([]rules.Span{before, morning, bad}, morning); !ok || rest != h {
				t.Errorf("RestAround with %v = %v, %v; want 1h, true", bad, rest, ok)
			}
		}
	})
	t.Run("AC-45/an empty or inverted span adds no window time", func(t *testing.T) {
		for _, bad := range []rules.Span{zeroNoon, inverted, invertedLong} {
			if got := rules.MostInWindow([]rules.Span{morning, bad}, morning); got != 8*h {
				t.Errorf("MostInWindow with %v = %v, want 8h", bad, got)
			}
		}
	})
	t.Run("AC-45/an empty span counts no day, at noon or at midnight", func(t *testing.T) {
		for _, bad := range []rules.Span{zeroNoon, zeroMidnight, invertedLong} {
			if got := rules.DaysInARow([]rules.Span{morning, bad}, morning, bangkok); got != 1 {
				t.Errorf("DaysInARow with %v = %d, want 1", bad, got)
			}
		}
	})
	t.Run("AC-45/an invalid shift measures as nothing", func(t *testing.T) {
		schedule := []rules.Span{before, morning, later}
		for _, bad := range []rules.Span{zeroNoon, zeroMidnight, bridge, inverted, invertedLong} {
			if rest, ok := rules.RestAround(append(schedule, bad), bad); ok || rest != 0 {
				t.Errorf("RestAround(%v) = %v, %v; want 0, false", bad, rest, ok)
			}
			if got := rules.DutyAround(append(schedule, bad), bad); got != 0 {
				t.Errorf("DutyAround(%v) = %v, want 0", bad, got)
			}
			if got := rules.MostInWindow(append(schedule, bad), bad); got != 0 {
				t.Errorf("MostInWindow(%v) = %v, want 0", bad, got)
			}
			if got := rules.DaysInARow(append(schedule, bad), bad, bangkok); got != 0 {
				t.Errorf("DaysInARow(%v) = %d, want 0", bad, got)
			}
		}
	})
}

// AC-45: the measures hold the shift even when the caller's schedule does
// not, so a schedule without s measures the same as one with it.
func TestAC45ShiftMissingFromTheScheduleIsMeasuredAsIfIncluded(t *testing.T) {
	var nights []rules.Span
	for d := 1; d <= 6; d++ {
		nights = append(nights, span(at(d, 20, 0), 12*h))
	}
	for _, c := range []struct {
		name   string
		others []rules.Span
		shift  rules.Span
	}{
		{"AC-45/a shift alone", nil, span(at(10, 7, 0), 8*h)},
		{"AC-45/a shift after a run of nights", nights, span(at(7, 19, 0), 8*h)},
		{"AC-45/a shift joined to the next by a short gap",
			[]rules.Span{span(at(10, 15, 30), 4*h), span(at(11, 9, 0), 8*h)}, span(at(10, 7, 0), 8*h)},
		{"AC-45/a shift between two others",
			[]rules.Span{span(at(9, 15, 0), 8*h), span(at(10, 22, 0), 8*h)}, span(at(10, 7, 0), 8*h)},
	} {
		t.Run(c.name, func(t *testing.T) {
			with := append([]rules.Span{c.shift}, c.others...)
			without := c.others
			restW, okW := rules.RestAround(with, c.shift)
			restO, okO := rules.RestAround(without, c.shift)
			if restW != restO || okW != okO {
				t.Errorf("RestAround without s = %v, %v; with s = %v, %v", restO, okO, restW, okW)
			}
			if w, o := rules.DutyAround(with, c.shift), rules.DutyAround(without, c.shift); w != o {
				t.Errorf("DutyAround without s = %v; with s = %v", o, w)
			}
			if w, o := rules.MostInWindow(with, c.shift), rules.MostInWindow(without, c.shift); w != o || w == 0 {
				t.Errorf("MostInWindow without s = %v; with s = %v", o, w)
			}
			if w, o := rules.DaysInARow(with, c.shift, bangkok), rules.DaysInARow(without, c.shift, bangkok); w != o || w == 0 {
				t.Errorf("DaysInARow without s = %d; with s = %d", o, w)
			}
		})
	}
}
