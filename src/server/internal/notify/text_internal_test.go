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
