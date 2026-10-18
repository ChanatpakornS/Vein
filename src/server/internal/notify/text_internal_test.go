package notify

import (
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
)

// Every kind LINE carries has its words in Thai and English, and each
// message about a shift leads to its vein detail (AC-47).
func TestAC47EveryKindLINECarriesHasWords(t *testing.T) {
	kinds := []notice.Kind{notice.KindRosterPublished, notice.KindTradeRequested, notice.KindTradePicked,
		notice.KindTradeApproved, notice.KindTradeRejected, notice.KindTradeDeclined, notice.KindTradeCancelled,
		notice.KindTradeExpired, notice.KindTradeFYI, notice.KindShiftReassigned, notice.KindTradeReminder,
		notice.KindDigest}
	a := about{ShiftID: "s1", Shift: "ช 12 พ.ย. 2569 Ward 5A", UnitID: "u1", UnitName: "Ward 5A", Month: "2026-11",
		Digest: []digestShift{{ID: "s1", Label: "ช 12 พ.ย. 2569 Ward 5A"}}, Total: 1}
	for _, k := range kinds {
		for _, lang := range []string{"th", "en"} {
			t.Run("AC-47/"+string(k)+"/"+lang, func(t *testing.T) {
				if !k.ByLINE() {
					t.Fatal("LINE does not carry it")
				}
				text, ok := messageText(k, lang, a, "https://h.vein.test")
				if !ok || text == "" || strings.Contains(text, "%!") {
					t.Fatalf("text = %q, %v", text, ok)
				}
				if k != notice.KindRosterPublished && !strings.Contains(text, "https://h.vein.test/shifts/detail?id=s1") {
					t.Errorf("text %q does not lead to the vein detail", text)
				}
			})
		}
	}
	t.Run("AC-48/a withdrawal has no words", func(t *testing.T) {
		if _, ok := messageText(notice.KindTradeWithdrawn, "th", a, ""); ok {
			t.Error("a withdrawal has a LINE message")
		}
	})
	t.Run("AC-17/a removed shift is still told, without a link", func(t *testing.T) {
		text, ok := messageText(notice.KindTradeCancelled, "en", about{}, "https://h.vein.test")
		if !ok || text != "The listing of a removed shift was cancelled." {
			t.Errorf("text = %q, %v", text, ok)
		}
	})
}

// AC-64: a listing a roster change cancelled names the shift as it was,
// its date and shift type, and says the roster changed; a removed shift's
// message has no link, a changed one's leads to it.
func TestAC64ARosterChangeSaysSo(t *testing.T) {
	was := &notice.Shift{Date: "2026-11-12", Code: "ช", Label: "Morning", Unit: "Ward 5A"}
	for _, c := range []struct {
		name, lang, shiftID, want string
	}{
		{"a removed shift, in Thai", "th", "", "ตารางเวรมีการเปลี่ยนแปลง จึงยกเลิกการประกาศเวร ช 12 พ.ย. 2569 Ward 5A (Morning)"},
		{"a removed shift, in English", "en", "", "The roster changed, so the listing of ช 12 Nov 2026 Ward 5A (Morning) was cancelled."},
		{"a changed shift leads to it", "en", "s1",
			"The roster changed, so the listing of ช 12 Nov 2026 Ward 5A (Morning) was cancelled.\nhttps://h.vein.test/shifts/detail?id=s1"},
	} {
		t.Run("AC-64/"+c.name, func(t *testing.T) {
			text, ok := messageText(notice.KindTradeCancelled, c.lang, about{ShiftID: c.shiftID, RosterChange: was},
				"https://h.vein.test")
			if !ok || text != c.want {
				t.Errorf("text = %q, %v; want %q", text, ok, c.want)
			}
		})
	}
}
