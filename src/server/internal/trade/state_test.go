package trade_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// The story's listing states: every allowed move, and every other move of
// every kind, state and event refused.
func TestListingStates(t *testing.T) {
	allowed := []struct {
		ac    string
		kind  trade.Kind
		from  trade.State
		event trade.Event
		to    trade.State
	}{
		{"AC-29", trade.KindRelease, trade.Open, trade.EventPick, trade.Pending},
		{"AC-36", trade.KindRelease, trade.Pending, trade.EventApprove, trade.Approved},
		{"AC-39", trade.KindRelease, trade.Pending, trade.EventReject, trade.Open},
		{"AC-28", trade.KindRelease, trade.Pending, trade.EventDrop, trade.Open},
		{"AC-30", trade.KindRelease, trade.Open, trade.EventCancel, trade.Cancelled},
		{"AC-30", trade.KindRelease, trade.Pending, trade.EventCancel, trade.Cancelled},
		{"AC-31", trade.KindRelease, trade.Open, trade.EventExpire, trade.Expired},
		{"AC-31", trade.KindRelease, trade.Pending, trade.EventExpire, trade.Expired},
		{"AC-32", trade.KindVacancy, trade.Open, trade.EventApprove, trade.Approved},
		{"AC-17", trade.KindVacancy, trade.Open, trade.EventCancel, trade.Cancelled},
		{"AC-56", trade.KindVacancy, trade.Open, trade.EventExpire, trade.Expired},
	}
	ok := map[string]bool{}
	for _, c := range allowed {
		ok[fmt.Sprint(c.kind, c.from, c.event)] = true
		t.Run(fmt.Sprintf("%s/%s %s on %s is %s", c.ac, c.kind, c.from, c.event, c.to), func(t *testing.T) {
			got, err := trade.Next(c.kind, c.from, c.event)
			if err != nil || got != c.to {
				t.Errorf("Next = %q, %v; want %q", got, err, c.to)
			}
		})
	}
	states := []trade.State{trade.Open, trade.Pending, trade.Approved, trade.Cancelled, trade.Expired}
	events := []trade.Event{trade.EventPick, trade.EventApprove, trade.EventReject, trade.EventDrop, trade.EventCancel,
		trade.EventExpire}
	for _, kind := range []trade.Kind{trade.KindRelease, trade.KindVacancy} {
		for _, from := range states {
			for _, e := range events {
				if ok[fmt.Sprint(kind, from, e)] {
					continue
				}
				want := trade.ErrAlreadyDecided
				if kind == trade.KindVacancy && (e == trade.EventPick || e == trade.EventReject || e == trade.EventDrop) {
					want = trade.ErrWrongKind
				}
				t.Run(fmt.Sprintf("AC-52/%s %s on %s is refused", kind, from, e), func(t *testing.T) {
					if got, err := trade.Next(kind, from, e); !errors.Is(err, want) {
						t.Errorf("Next = %q, %v; want %v", got, err, want)
					}
				})
			}
		}
	}
	for _, s := range states {
		if s.Active() != (s == trade.Open || s == trade.Pending) {
			t.Errorf("%s.Active() = %v", s, s.Active())
		}
	}
}

// A kind the machine does not know is a programming error, such as the
// zero Listing of an ignored Get error: it is ErrUnknownKind, never the
// "someone acted first" of ErrAlreadyDecided (AC-52).
func TestAC52NextRefusesAnUnknownKind(t *testing.T) {
	for _, kind := range []trade.Kind{"", "swap", "Release"} {
		for _, e := range []trade.Event{trade.EventPick, trade.EventApprove, trade.EventCancel} {
			t.Run(fmt.Sprintf("AC-52/kind %q on %s is unknown, not already decided", kind, e), func(t *testing.T) {
				got, err := trade.Next(kind, trade.Open, e)
				if !errors.Is(err, trade.ErrUnknownKind) || errors.Is(err, trade.ErrAlreadyDecided) || got != "" {
					t.Errorf("Next = %q, %v; want ErrUnknownKind", got, err)
				}
			})
		}
	}
	t.Run("AC-52/the zero listing is unknown, not already decided", func(t *testing.T) {
		var l trade.Listing
		if _, err := trade.Next(l.Kind, l.State, trade.EventPick); !errors.Is(err, trade.ErrUnknownKind) {
			t.Errorf("Next(zero Listing) = %v; want ErrUnknownKind", err)
		}
	})
}
