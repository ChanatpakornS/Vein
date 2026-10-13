package rules

import (
	"slices"
	"time"
)

// Span is one stretch of work, from Start up to but not including End.
type Span struct {
	Start, End time.Time
}

// ContinuousGap is the shortest break that ends a duty: shifts with a gap
// under it count as one continuous duty (AC-45).
const ContinuousGap = time.Hour

// Window is the length of the rolling window "any 7 days" means: every
// 168-hour stretch, wherever it starts (AC-45).
const Window = 168 * time.Hour

// valid reports whether s holds any time: a span whose End is not after its
// Start is not work, and every measure leaves it out.
func valid(s Span) bool { return s.End.After(s.Start) }

// sorted returns a copy of the valid spans by start, then end.
func sorted(spans []Span) []Span {
	out := slices.DeleteFunc(slices.Clone(spans), func(s Span) bool { return !valid(s) })
	slices.SortFunc(out, func(a, b Span) int {
		if c := a.Start.Compare(b.Start); c != 0 {
			return c
		}
		return a.End.Compare(b.End)
	})
	return out
}

// merge joins the valid spans whose gap is under gap into one, in time order.
// A gap of zero joins only spans that overlap; spans that touch stay
// separate.
func merge(spans []Span, gap time.Duration) []Span {
	var out []Span
	for _, s := range sorted(spans) {
		if n := len(out); n > 0 && s.Start.Sub(out[n-1].End) < gap {
			if s.End.After(out[n-1].End) {
				out[n-1].End = s.End
			}
			continue
		}
		out = append(out, s)
	}
	return out
}

// Duties returns the continuous duties of schedule, in time order: its
// shifts joined wherever the gap between one's end and the next one's start
// is under ContinuousGap (AC-45). Spans whose End is not after their Start
// are left out.
func Duties(schedule []Span) []Span { return merge(schedule, ContinuousGap) }

// with returns schedule with s added, without touching the caller's slice.
// Time two spans share counts once, so adding s when schedule already holds
// it changes nothing.
func with(schedule []Span, s Span) []Span {
	return append(slices.Clip(schedule), s)
}

// dutyOf returns the duties of schedule with s added and the index of the
// one that holds s, or -1 when s is not valid.
func dutyOf(schedule []Span, s Span) ([]Span, int) {
	if !valid(s) {
		return nil, -1
	}
	duties := Duties(with(schedule, s))
	for i, d := range duties {
		if !d.Start.After(s.Start) && !d.End.Before(s.End) {
			return duties, i
		}
	}
	return duties, -1 // unreachable: s is valid and in the schedule
}

// RestAround returns the shortest rest next to the duty that holds s: the
// gap from the end of the duty before it to its start, or from its end to
// the start of the duty after it (AC-45). ok is false when schedule has no
// other duty, or when s is not valid (its End is not after its Start). s
// counts whether or not schedule holds it.
func RestAround(schedule []Span, s Span) (rest time.Duration, ok bool) {
	duties, i := dutyOf(schedule, s)
	if i < 0 {
		return 0, false
	}
	if i > 0 {
		rest, ok = duties[i].Start.Sub(duties[i-1].End), true
	}
	if i+1 < len(duties) {
		if after := duties[i+1].Start.Sub(duties[i].End); !ok || after < rest {
			rest, ok = after, true
		}
	}
	return rest, ok
}

// DutyAround returns the length of the continuous duty that holds s, from
// its first shift's start to its last one's end, short gaps included
// (AC-45). It is 0 when s is not valid. s counts whether or not schedule
// holds it.
func DutyAround(schedule []Span, s Span) time.Duration {
	duties, i := dutyOf(schedule, s)
	if i < 0 {
		return 0
	}
	return duties[i].End.Sub(duties[i].Start)
}

// worked returns how much of [from, to) busy covers; busy is merged, so no
// time counts twice.
func worked(busy []Span, from, to time.Time) time.Duration {
	var d time.Duration
	for _, b := range busy {
		start, end := b.Start, b.End
		if start.Before(from) {
			start = from
		}
		if end.After(to) {
			end = to
		}
		if end.After(start) {
			d += end.Sub(start)
		}
	}
	return d
}

// MostInWindow returns the most work in any rolling Window that holds part
// of s (AC-45). Time two shifts share counts once. The most is reached by a
// window that starts as some work starts or ends as some work ends, so only
// those windows are measured. It is 0 when s is not valid. s counts whether
// or not schedule holds it.
func MostInWindow(schedule []Span, s Span) time.Duration {
	if !valid(s) {
		return 0
	}
	busy := merge(with(schedule, s), 0)
	var most time.Duration
	measure := func(from time.Time) {
		to := from.Add(Window)
		if !from.Before(s.End) || !to.After(s.Start) {
			return // the window holds no part of s
		}
		if w := worked(busy, from, to); w > most {
			most = w
		}
	}
	for _, b := range busy {
		measure(b.Start)
		measure(b.End.Add(-Window))
	}
	return most
}

// days returns the local dates, at midnight UTC, on which span s has any
// time in loc: from the date it starts on to the date of its last moment.
// A span that is not valid has none.
func days(s Span, loc *time.Location) []time.Time {
	if !valid(s) {
		return nil
	}
	day := func(t time.Time) time.Time {
		y, m, d := t.In(loc).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	var out []time.Time
	last := day(s.End.Add(-time.Nanosecond))
	for d := day(s.Start); !d.After(last); d = d.AddDate(0, 0, 1) {
		out = append(out, d)
	}
	return out
}

// DaysInARow returns the longest run of consecutive calendar days in loc
// with any shift time that includes a day of s (AC-45): a night shift
// counts on both days it touches. A nil loc means UTC. It is 0 when s is not
// valid. s counts whether or not schedule holds it.
func DaysInARow(schedule []Span, s Span, loc *time.Location) int {
	if loc == nil {
		loc = time.UTC
	}
	worked := map[time.Time]bool{}
	for _, sp := range with(schedule, s) {
		for _, d := range days(sp, loc) {
			worked[d] = true
		}
	}
	most := 0
	for _, d := range days(s, loc) {
		first, last := d, d
		for worked[first.AddDate(0, 0, -1)] {
			first = first.AddDate(0, 0, -1)
		}
		for worked[last.AddDate(0, 0, 1)] {
			last = last.AddDate(0, 0, 1)
		}
		if n := int(last.Sub(first).Hours()/24) + 1; n > most {
			most = n
		}
	}
	return most
}
