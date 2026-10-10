package rules_test

// QA acceptance tests for VEIN-073 (AC-45, AC-46): the edges of measuring a
// schedule that measure_test.go does not reach, and a brute-force reference
// check of every measure on random, unsorted schedules.

import (
	"math/rand"
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

const qaMin = time.Minute

// qaAt is y-m-d hh:mm in Bangkok.
func qaAt(y int, m time.Month, d, hh, mm int) time.Time {
	return time.Date(y, m, d, hh, mm, 0, 0, bangkok)
}

// qaSpan is the shift from start to end.
func qaSpan(start, end time.Time) rules.Span { return rules.Span{Start: start, End: end} }

// AC-46: rest is exact to the minute either side of 11h, before and after
// the shift, across midnight and the new year, and from a joined duty.
func TestAC46QARestToTheMinuteAround11Hours(t *testing.T) {
	nightEnd := at(10, 8, 0) // a night 20:00 on the 9th to 08:00 on the 10th
	night := qaSpan(at(9, 20, 0), nightEnd)
	cases := []struct {
		name   string
		others []rules.Span
		s      rules.Span
		want   time.Duration
	}{
		{"AC-46/rest before the shift of 11h00", []rules.Span{night}, span(nightEnd.Add(11*h), 8*h), 11 * h},
		{"AC-46/rest before the shift of 10h59", []rules.Span{night}, span(nightEnd.Add(11*h-qaMin), 8*h), 11*h - qaMin},
		{"AC-46/rest before the shift of 11h01", []rules.Span{night}, span(nightEnd.Add(11*h+qaMin), 8*h), 11*h + qaMin},
		// The shift ends 08:00 on the 10th; the next starts 11h00 or 10h59 later.
		{"AC-46/rest after the shift of 11h00", []rules.Span{span(at(10, 19, 0), 8*h)}, night, 11 * h},
		{"AC-46/rest after the shift of 10h59", []rules.Span{span(at(10, 18, 59), 8*h)}, night, 11*h - qaMin},
		{"AC-46/the shorter side wins at 10h59 after and 11h00 before",
			[]rules.Span{qaSpan(at(9, 0, 0), at(9, 9, 0)), span(at(10, 18, 59), 8*h)}, night, 11*h - qaMin},
		{"AC-46/rest across the new year of 11h00",
			[]rules.Span{qaSpan(qaAt(2026, 12, 31, 20, 0), qaAt(2027, 1, 1, 8, 0))},
			qaSpan(qaAt(2027, 1, 1, 19, 0), qaAt(2027, 1, 2, 3, 0)), 11 * h},
		{"AC-46/rest across the new year of 10h59",
			[]rules.Span{qaSpan(qaAt(2026, 12, 31, 20, 0), qaAt(2027, 1, 1, 8, 0))},
			qaSpan(qaAt(2027, 1, 1, 18, 59), qaAt(2027, 1, 2, 3, 0)), 11*h - qaMin},
		// 07:00–15:00 and 15:30–19:30 are one duty; rest runs from 19:30.
		{"AC-46/rest from a joined duty runs from its last shift's end",
			[]rules.Span{qaSpan(at(10, 15, 30), at(10, 19, 30)), span(at(11, 6, 30), 8*h)},
			span(at(10, 7, 0), 8*h), 11 * h},
		{"AC-46/rest from a joined duty one minute short",
			[]rules.Span{qaSpan(at(10, 15, 30), at(10, 19, 30)), span(at(11, 6, 29), 8*h)},
			span(at(10, 7, 0), 8*h), 11*h - qaMin},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			schedule := append(slices.Clone(c.others), c.s)
			rest, ok := rules.RestAround(schedule, c.s)
			if !ok || rest != c.want {
				t.Errorf("RestAround = %v, %v; want %v, true", rest, ok, c.want)
			}
		})
	}
}

// AC-45: a gap under 1h joins shifts into one duty; time shifts share is
// counted once, in the duty and in the 168-hour window.
func TestAC45QAContinuousDutyAndOverlap(t *testing.T) {
	morning := span(at(10, 7, 0), 8*h) // 07:00–15:00
	for _, c := range []struct {
		name    string
		others  []rules.Span
		duty    time.Duration
		duties  int
		rest    time.Duration
		hasRest bool
		most    time.Duration
	}{
		{"AC-45/a gap of 59m59s joins two shifts",
			[]rules.Span{span(at(10, 15, 59).Add(59*time.Second), 8*h)},
			16*h + 59*qaMin + 59*time.Second, 1, 0, false, 16 * h},
		{"AC-45/a gap of 1h is rest, not duty",
			[]rules.Span{span(at(10, 16, 0), 8*h)}, 8 * h, 2, h, true, 16 * h},
		{"AC-45/shifts that touch are one duty",
			[]rules.Span{span(at(10, 15, 0), 8*h)}, 16 * h, 1, 0, false, 16 * h},
		{"AC-45/a chain of 30-minute gaps is one duty, first start to last end",
			[]rules.Span{span(at(10, 15, 30), 4*h), span(at(10, 20, 0), 4*h)}, 17 * h, 1, 0, false, 16 * h},
		{"AC-45/overlapping shifts count their shared time once",
			[]rules.Span{span(at(10, 11, 0), 8*h)}, 12 * h, 1, 0, false, 12 * h},
		{"AC-45/a shift inside another adds nothing",
			[]rules.Span{span(at(10, 9, 0), 2*h)}, 8 * h, 1, 0, false, 8 * h},
		{"AC-45/the same shift twice counts once",
			[]rules.Span{morning}, 8 * h, 1, 0, false, 8 * h},
		{"AC-45/rest after an overlap runs from the later end",
			[]rules.Span{span(at(10, 10, 0), 8*h), span(at(11, 5, 0), 8*h)}, 11 * h, 2, 11 * h, true, 19 * h},
	} {
		t.Run(c.name, func(t *testing.T) {
			schedule := append([]rules.Span{morning}, c.others...)
			if got := rules.DutyAround(schedule, morning); got != c.duty {
				t.Errorf("DutyAround = %v, want %v", got, c.duty)
			}
			if got := len(rules.Duties(schedule)); got != c.duties {
				t.Errorf("len(Duties) = %d, want %d", got, c.duties)
			}
			rest, ok := rules.RestAround(schedule, morning)
			if ok != c.hasRest || rest != c.rest {
				t.Errorf("RestAround = %v, %v; want %v, %v", rest, ok, c.rest, c.hasRest)
			}
			if got := rules.MostInWindow(schedule, morning); got != c.most {
				t.Errorf("MostInWindow = %v, want %v", got, c.most)
			}
		})
	}
}

// AC-45: every rolling 168-hour window that holds part of the shift, whether
// its best position starts or ends at the shift's edge or another shift's.
func TestAC45QARolling168HourWindowEdges(t *testing.T) {
	t0 := at(2, 0, 0)
	rel := func(from, to time.Duration) rules.Span { return qaSpan(t0.Add(from), t0.Add(to)) }
	for _, c := range []struct {
		name   string
		s      rules.Span
		others []rules.Span
		want   time.Duration
	}{
		{"AC-45/a shift ending exactly 168h after another's start shares the window",
			rel(0, 8*h), []rules.Span{rel(160*h, 168*h)}, 16 * h},
		{"AC-45/a shift starting exactly 168h after another's start never shares all of it",
			rel(0, 8*h), []rules.Span{rel(168*h, 176*h)}, 8 * h},
		{"AC-45/a window from the shift's start clips the far shift by one hour",
			rel(0, 8*h), []rules.Span{rel(167*h, 175*h)}, 9 * h},
		{"AC-45/the best window ends at the shift's end",
			// [0h,168h) holds 2h of the first shift and all of s.
			rel(160*h, 168*h), []rules.Span{rel(-10*h, 2*h)}, 2*h + 8*h},
		{"AC-45/the best window starts at an earlier shift's start",
			// [-30h,138h) holds all three shifts.
			rel(100*h, 108*h), []rules.Span{rel(0, 12*h), rel(-30*h, -20*h)}, 10*h + 12*h + 8*h},
		{"AC-45/the best window ends at a later shift's end and clips the shift",
			// [10h,178h) holds 6h of s, all of the 12h shift and the 2h one.
			rel(4*h, 16*h), []rules.Span{rel(166*h, 178*h), rel(-6*h, -4*h)}, 6*h + 12*h},
		{"AC-45/a shift longer than the window measures the window",
			rel(0, 200*h), nil, 168 * h},
		{"AC-45/a heavy week elsewhere does not count against the shift",
			rel(400*h, 408*h), []rules.Span{rel(0, 60*h), rel(100*h, 160*h)}, 8 * h},
	} {
		t.Run(c.name, func(t *testing.T) {
			schedule := append(slices.Clone(c.others), c.s)
			if got := rules.MostInWindow(schedule, c.s); got != c.want {
				t.Errorf("MostInWindow = %v, want %v", got, c.want)
			}
			if want := qaRefMost(schedule, c.s, 5*qaMin); want != c.want {
				t.Errorf("reference = %v, want %v (bad case)", want, c.want)
			}
		})
	}
}

// AC-45: calendar days in Bangkok with any shift time, around midnight and
// across month and year boundaries.
func TestAC45QAConsecutiveDaysInBangkok(t *testing.T) {
	day := func(y int, m time.Month, d int) rules.Span {
		return qaSpan(qaAt(y, m, d, 7, 0), qaAt(y, m, d, 15, 0))
	}
	nightOf := func(y int, m time.Month, d int) rules.Span {
		start := qaAt(y, m, d, 20, 0)
		return span(start, 12*h)
	}
	utc := func(y int, m time.Month, d, hh int) time.Time { return time.Date(y, m, d, hh, 0, 0, 0, time.UTC) }
	var longRun []rules.Span
	for d := qaAt(2026, 12, 15, 7, 0); d.Before(qaAt(2027, 1, 15, 0, 0)); d = d.AddDate(0, 0, 1) {
		longRun = append(longRun, span(d, 8*h))
	}
	for _, c := range []struct {
		name   string
		others []rules.Span
		s      rules.Span
		want   int
	}{
		{"AC-45/a shift ending at midnight leaves a gap before the day after next",
			[]rules.Span{day(2026, 11, 12)}, qaSpan(at(10, 16, 0), at(11, 0, 0)), 1},
		{"AC-45/a shift ending at midnight joins a shift the next morning",
			[]rules.Span{day(2026, 11, 11), day(2026, 11, 12)}, qaSpan(at(10, 16, 0), at(11, 0, 0)), 3},
		{"AC-45/a shift starting at midnight counts on that day only",
			[]rules.Span{qaSpan(at(10, 16, 0), at(11, 0, 0))}, qaSpan(at(11, 0, 0), at(11, 8, 0)), 2},
		{"AC-45/a shift ending one minute after midnight touches the next day",
			nil, qaSpan(at(10, 16, 0), at(11, 0, 1)), 2},
		{"AC-45/seven nights touch eight days",
			[]rules.Span{nightOf(2026, 11, 1), nightOf(2026, 11, 2), nightOf(2026, 11, 3),
				nightOf(2026, 11, 5), nightOf(2026, 11, 6), nightOf(2026, 11, 7)},
			nightOf(2026, 11, 4), 8},
		{"AC-45/a night across the month end joins the days either side",
			[]rules.Span{day(2026, 11, 29), day(2026, 12, 2)}, nightOf(2026, 11, 30), 4},
		{"AC-45/day shifts across the month end",
			[]rules.Span{day(2026, 11, 28), day(2026, 11, 29), day(2026, 11, 30), day(2026, 12, 2), day(2026, 12, 3)},
			day(2026, 12, 1), 6},
		{"AC-45/a night across the new year joins the days either side",
			[]rules.Span{day(2026, 12, 30), day(2027, 1, 2)}, nightOf(2026, 12, 31), 4},
		{"AC-45/day shifts across the new year",
			[]rules.Span{day(2026, 12, 29), day(2026, 12, 30), day(2026, 12, 31), day(2027, 1, 2)},
			day(2027, 1, 1), 5},
		{"AC-45/a leap day is a calendar day",
			[]rules.Span{day(2028, 2, 28), day(2028, 3, 1)}, day(2028, 2, 29), 3},
		{"AC-45/a 31-day run across the new year",
			longRun[1:], longRun[0], 31},
		{"AC-45/a UTC shift ending at Bangkok midnight does not touch the next Bangkok day",
			// 09:00–17:00 UTC is 16:00–00:00 Bangkok on the 10th.
			[]rules.Span{qaSpan(utc(2026, 11, 11, 1), utc(2026, 11, 11, 9))},
			qaSpan(utc(2026, 11, 10, 9), utc(2026, 11, 10, 17)), 2},
		{"AC-45/a UTC shift from 17:00 is the next Bangkok day",
			nil, qaSpan(utc(2026, 11, 10, 17), utc(2026, 11, 10, 20)), 1},
		{"AC-45/a run not touching the shift does not count",
			[]rules.Span{day(2026, 11, 1), day(2026, 11, 2), day(2026, 11, 3), day(2026, 11, 4)},
			day(2026, 11, 6), 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			schedule := append(slices.Clone(c.others), c.s)
			if got := rules.DaysInARow(schedule, c.s, bangkok); got != c.want {
				t.Errorf("DaysInARow = %d, want %d", got, c.want)
			}
			if want := qaRefDays(schedule, c.s); want != c.want {
				t.Errorf("reference = %d, want %d (bad case)", want, c.want)
			}
		})
	}
}

// AC-45: an empty schedule has no duty; a schedule of one shift measures that
// shift alone.
func TestAC45QAEmptyAndSingleShiftSchedules(t *testing.T) {
	t.Run("AC-45/an empty schedule has no duties", func(t *testing.T) {
		if got := rules.Duties(nil); len(got) != 0 {
			t.Errorf("Duties(nil) = %v, want none", got)
		}
		if got := rules.Duties([]rules.Span{}); len(got) != 0 {
			t.Errorf("Duties(empty) = %v, want none", got)
		}
	})
	for _, c := range []struct {
		name string
		s    rules.Span
		days int
	}{
		{"AC-45/a single day shift", span(at(10, 7, 0), 8*h), 1},
		{"AC-45/a single night shift", span(at(10, 20, 0), 12*h), 2},
		{"AC-45/a single 24-hour shift from midnight", span(at(10, 0, 0), 24*h), 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			schedule := []rules.Span{c.s}
			length := c.s.End.Sub(c.s.Start)
			if rest, ok := rules.RestAround(schedule, c.s); ok || rest != 0 {
				t.Errorf("RestAround = %v, %v; want 0, false", rest, ok)
			}
			if got := rules.DutyAround(schedule, c.s); got != length {
				t.Errorf("DutyAround = %v, want %v", got, length)
			}
			if got := rules.Duties(schedule); len(got) != 1 || got[0] != c.s {
				t.Errorf("Duties = %v, want [%v]", got, c.s)
			}
			if got := rules.MostInWindow(schedule, c.s); got != length {
				t.Errorf("MostInWindow = %v, want %v", got, length)
			}
			if got := rules.DaysInARow(schedule, c.s, bangkok); got != c.days {
				t.Errorf("DaysInARow = %d, want %d", got, c.days)
			}
		})
	}
}

// AC-45: the order of the schedule does not matter, and measuring does not
// reorder the caller's slice.
func TestAC45QAUnsortedInput(t *testing.T) {
	var sortedSchedule []rules.Span
	for d := 1; d <= 9; d++ {
		sortedSchedule = append(sortedSchedule, span(at(d, 20, 0), 12*h))
	}
	sortedSchedule = append(sortedSchedule, span(at(10, 19, 0), 8*h), span(at(11, 3, 30), 4*h))
	s := sortedSchedule[4]
	want := struct {
		duties []rules.Span
		rest   time.Duration
		duty   time.Duration
		most   time.Duration
		days   int
	}{rules.Duties(sortedSchedule), 0, rules.DutyAround(sortedSchedule, s),
		rules.MostInWindow(sortedSchedule, s), rules.DaysInARow(sortedSchedule, s, bangkok)}
	want.rest, _ = rules.RestAround(sortedSchedule, s)

	rnd := rand.New(rand.NewSource(73))
	for i := 0; i < 20; i++ {
		shuffled := slices.Clone(sortedSchedule)
		rnd.Shuffle(len(shuffled), func(a, b int) { shuffled[a], shuffled[b] = shuffled[b], shuffled[a] })
		before := slices.Clone(shuffled)
		t.Run("AC-45/a shuffled schedule measures the same", func(t *testing.T) {
			if got := rules.Duties(shuffled); !slices.Equal(got, want.duties) {
				t.Errorf("Duties = %v, want %v", got, want.duties)
			}
			if got, _ := rules.RestAround(shuffled, s); got != want.rest {
				t.Errorf("RestAround = %v, want %v", got, want.rest)
			}
			if got := rules.DutyAround(shuffled, s); got != want.duty {
				t.Errorf("DutyAround = %v, want %v", got, want.duty)
			}
			if got := rules.MostInWindow(shuffled, s); got != want.most {
				t.Errorf("MostInWindow = %v, want %v", got, want.most)
			}
			if got := rules.DaysInARow(shuffled, s, bangkok); got != want.days {
				t.Errorf("DaysInARow = %d, want %d", got, want.days)
			}
			if !slices.Equal(shuffled, before) {
				t.Errorf("the caller's schedule was reordered")
			}
		})
	}
}

// AC-45: on random unsorted, overlapping schedules every measure agrees with
// a brute-force reference that sweeps the clock in 5-minute steps.
func TestAC45QAMeasuresAgreeWithBruteForce(t *testing.T) {
	const step = 5 * qaMin
	rnd := rand.New(rand.NewSource(2026))
	base := qaAt(2026, 12, 20, 0, 0) // spans the new year
	for i := 0; i < 60; i++ {
		n := 1 + rnd.Intn(20)
		var schedule []rules.Span
		for j := 0; j < n; j++ {
			start := base.Add(time.Duration(rnd.Intn(20*24*12)) * step)
			schedule = append(schedule, span(start, time.Duration(12+rnd.Intn(16*12))*step))
		}
		for k := 0; k < 3; k++ {
			s := schedule[rnd.Intn(n)]
			t.Run("AC-45/random schedule agrees with the reference", func(t *testing.T) {
				duties := qaRefDuties(schedule)
				if got := rules.Duties(schedule); !slices.Equal(got, duties) {
					t.Fatalf("Duties = %v, want %v\nschedule %v", got, duties, schedule)
				}
				d := qaRefDutyOf(duties, s)
				if got := rules.DutyAround(schedule, s); got != d.End.Sub(d.Start) {
					t.Errorf("DutyAround = %v, want %v", got, d.End.Sub(d.Start))
				}
				wantRest, wantOK := qaRefRest(duties, d)
				if got, ok := rules.RestAround(schedule, s); got != wantRest || ok != wantOK {
					t.Errorf("RestAround = %v, %v; want %v, %v", got, ok, wantRest, wantOK)
				}
				if got, want := rules.MostInWindow(schedule, s), qaRefMost(schedule, s, step); got != want {
					t.Errorf("MostInWindow = %v, want %v\ns %v\nschedule %v", got, want, s, schedule)
				}
				if got, want := rules.DaysInARow(schedule, s, bangkok), qaRefDays(schedule, s); got != want {
					t.Errorf("DaysInARow = %d, want %d\ns %v\nschedule %v", got, want, s, schedule)
				}
			})
		}
	}
}

// qaRefDuties joins spans whose gap is under one hour, by a sort and a
// running end.
func qaRefDuties(schedule []rules.Span) []rules.Span {
	in := slices.Clone(schedule)
	sort.Slice(in, func(a, b int) bool { return in[a].Start.Before(in[b].Start) })
	var out []rules.Span
	for _, s := range in {
		if n := len(out); n > 0 && s.Start.Sub(out[n-1].End) < time.Hour {
			if s.End.After(out[n-1].End) {
				out[n-1].End = s.End
			}
			continue
		}
		out = append(out, s)
	}
	return out
}

func qaRefDutyOf(duties []rules.Span, s rules.Span) rules.Span {
	for _, d := range duties {
		if !s.Start.Before(d.Start) && !s.End.After(d.End) {
			return d
		}
	}
	panic("span not in its schedule")
}

func qaRefRest(duties []rules.Span, d rules.Span) (time.Duration, bool) {
	var best time.Duration
	ok := false
	for _, o := range duties {
		var gap time.Duration
		switch {
		case !o.End.After(d.Start):
			gap = d.Start.Sub(o.End)
		case !o.Start.Before(d.End):
			gap = o.Start.Sub(d.End)
		default:
			continue // d itself
		}
		if !ok || gap < best {
			best, ok = gap, true
		}
	}
	return best, ok
}

// qaRefMost tries every window start on the step grid whose window holds
// part of s, counting each step of time once.
func qaRefMost(schedule []rules.Span, s rules.Span, step time.Duration) time.Duration {
	window := int(168 * time.Hour / step)
	origin := s.Start.Add(-168 * time.Hour)
	n := int(s.End.Sub(origin)/step) + window
	// covered[i] is whether the step from origin+i*step is shift time.
	covered := make([]bool, n)
	for _, sp := range schedule {
		for t := sp.Start; t.Before(sp.End); t = t.Add(step) {
			if i := int(t.Sub(origin) / step); i >= 0 && i < n {
				covered[i] = true
			}
		}
	}
	prefix := make([]int, n+1)
	for i, c := range covered {
		prefix[i+1] = prefix[i]
		if c {
			prefix[i+1]++
		}
	}
	most := 0
	// Window starts strictly after s.Start-168h and strictly before s.End.
	for i := 1; origin.Add(time.Duration(i) * step).Before(s.End); i++ {
		most = max(most, prefix[min(i+window, n)]-prefix[i])
	}
	return time.Duration(most) * step
}

// qaRefDays marks every Bangkok date a 5-minute step of shift time falls on,
// then walks from the dates of s by parsing date strings.
func qaRefDays(schedule []rules.Span, s rules.Span) int {
	const layout = "2006-01-02"
	marks := func(sp rules.Span) []string {
		var out []string
		for t := sp.Start; t.Before(sp.End); t = t.Add(qaMin) {
			out = append(out, t.In(bangkok).Format(layout))
		}
		return out
	}
	worked := map[string]bool{}
	for _, sp := range schedule {
		for _, d := range marks(sp) {
			worked[d] = true
		}
	}
	shift := func(d string, n int) string {
		t, _ := time.Parse(layout, d)
		return t.AddDate(0, 0, n).Format(layout)
	}
	most := 0
	for _, d := range marks(s) {
		n := 1
		for x := shift(d, -1); worked[x]; x = shift(x, -1) {
			n++
		}
		for x := shift(d, 1); worked[x]; x = shift(x, 1) {
			n++
		}
		most = max(most, n)
	}
	return most
}
