package notify

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
)

// about is what a notice's message names: its shift, or its roster's unit
// and month, the reason a taker's trade was rejected, or a digest's shifts.
type about struct {
	ShiftID string
	// Shift names the shift: its code, date and unit, as Label gives it.
	Shift string
	// UnitID, UnitName and Month, YYYY-MM, are a roster notice's.
	UnitID, UnitName, Month string
	// Reason is why the reader's request was rejected; empty for anyone
	// else.
	Reason string
	// Digest are a digest's shifts, each with its label, and Total how many
	// listings it counted.
	Digest []digestShift
	Total  int
}

type digestShift struct{ ID, Label string }

// shiftParts are what names a shift in a message.
type shiftParts struct {
	Code string
	Date string // YYYY-MM-DD
	Unit string
}

// thaiMonths and englishMonths are the months' short names.
var (
	thaiMonths = [12]string{"ม.ค.", "ก.พ.", "มี.ค.", "เม.ย.", "พ.ค.", "มิ.ย.", "ก.ค.", "ส.ค.", "ก.ย.", "ต.ค.", "พ.ย.", "ธ.ค."}
	thaiFull   = [12]string{"มกราคม", "กุมภาพันธ์", "มีนาคม", "เมษายน", "พฤษภาคม", "มิถุนายน", "กรกฎาคม", "สิงหาคม",
		"กันยายน", "ตุลาคม", "พฤศจิกายน", "ธันวาคม"}
)

// formatDate writes date, YYYY-MM-DD, as people read it in lang: Thai with
// the Buddhist-era year (AC-11), such as 12 พ.ย. 2569, or English, such as
// 12 Nov 2026. A date it cannot read is written as it is.
func formatDate(date, lang string) string {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	if lang == "th" {
		return fmt.Sprintf("%d %s %d", d.Day(), thaiMonths[d.Month()-1], d.Year()+543)
	}
	return d.Format("2 Jan 2006")
}

// formatMonth writes month, YYYY-MM, as people read it in lang, such as
// พฤศจิกายน 2569 or November 2026.
func formatMonth(month, lang string) string {
	d, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	if lang == "th" {
		return fmt.Sprintf("%s %d", thaiFull[d.Month()-1], d.Year()+543)
	}
	return d.Format("January 2006")
}

// label names a shift in lang: its code, date and unit, such as
// ช 12 พ.ย. 2569 Ward 5A.
func label(p shiftParts, lang string) string {
	return strings.Join([]string{p.Code, formatDate(p.Date, lang), p.Unit}, " ")
}

// words are each kind's message, in Thai and English; %[1]s is the shift,
// and for a published roster, %[1]s is the unit and %[2]s the month.
var words = map[string]map[notice.Kind]string{
	"th": {
		notice.KindRosterPublished: "ตารางเวรของ %[1]s เดือน %[2]s เผยแพร่แล้ว",
		notice.KindTradeRequested:  "มีคนขอรับเวร %[1]s ของคุณ",
		notice.KindTradePicked:     "เลือกผู้รับเวร %[1]s แล้ว รอการอนุมัติ",
		notice.KindTradeApproved:   "อนุมัติการเปลี่ยนเวร %[1]s แล้ว",
		notice.KindTradeRejected:   "ไม่อนุมัติการเปลี่ยนเวร %[1]s",
		notice.KindTradeDeclined:   "คำขอรับเวร %[1]s ของคุณไม่ได้รับเลือก",
		notice.KindTradeCancelled:  "ยกเลิกการประกาศเวร %[1]s แล้ว",
		notice.KindTradeExpired:    "การประกาศเวร %[1]s หมดเวลาแล้ว",
		notice.KindTradeFYI:        "แจ้งเพื่อทราบ: บุคลากรในหน่วยของคุณรับเวร %[1]s",
		notice.KindShiftReassigned: "มีการมอบหมายเวร %[1]s ใหม่",
		notice.KindTradeReminder:   "อีก 12 ชั่วโมงจะถึงเวลาปิดรับเปลี่ยนเวร %[1]s ซึ่งรอคุณดำเนินการ",
	},
	"en": {
		notice.KindRosterPublished: "The %[1]s roster for %[2]s is published.",
		notice.KindTradeRequested:  "Someone requested your shift %[1]s.",
		notice.KindTradePicked:     "A taker was picked for %[1]s; it waits for approval.",
		notice.KindTradeApproved:   "The trade of %[1]s is approved.",
		notice.KindTradeRejected:   "The trade of %[1]s was rejected.",
		notice.KindTradeDeclined:   "Your request for %[1]s was declined.",
		notice.KindTradeCancelled:  "The listing of %[1]s was cancelled.",
		notice.KindTradeExpired:    "The listing of %[1]s reached its cutoff.",
		notice.KindTradeFYI:        "For your information: someone of your unit took %[1]s.",
		notice.KindShiftReassigned: "%[1]s was reassigned.",
		notice.KindTradeReminder:   "%[1]s reaches its trade cutoff in 12 hours and waits on you.",
	},
}

// The words around a message's parts.
var (
	reasonWords = map[string]string{"th": "เหตุผล: ", "en": "Reason: "}
	digestWords = map[string]string{"th": "เวรว่างใหม่ที่คุณรับได้ %d เวร", "en": "%d new open shifts you can book"}
	moreWords   = map[string]string{"th": "และอีก %d เวร", "en": "and %d more"}
	shiftGone   = map[string]string{"th": "เวรที่ถูกลบแล้ว", "en": "a removed shift"}
)

// messageText returns the message of a notice of kind k about a, in lang, th or
// en, with the address of the app at appURL, such as
// https://wattana.vein.example. Each message leads to the vein detail of
// its shift (AC-47), a published roster to the roster, and a digest to
// each shift it names and to Open for me. A kind it has no words for
// returns false.
func messageText(k notice.Kind, lang string, a about, appURL string) (string, bool) {
	if lang != "th" {
		lang = "en"
	}
	switch k {
	case notice.KindDigest:
		return digestText(lang, a, appURL), true
	case notice.KindRosterPublished:
		q := url.Values{"unit": {a.UnitID}, "month": {a.Month}}
		return fmt.Sprintf(words[lang][k], a.UnitName, formatMonth(a.Month, lang)) + "\n" + appURL + "/roster?" + q.Encode(), true
	}
	w, ok := words[lang][k]
	if !ok {
		return "", false
	}
	if a.ShiftID == "" {
		// The shift was removed (AC-17); the message still says what happened.
		return fmt.Sprintf(w, shiftGone[lang]), true
	}
	text := fmt.Sprintf(w, a.Shift)
	if a.Reason != "" {
		text += "\n" + reasonWords[lang] + a.Reason
	}
	return text + "\n" + veinLink(appURL, a.ShiftID), true
}

// digestText lists a digest's shifts, each with its link, then how many
// more there are, and Open for me.
func digestText(lang string, a about, appURL string) string {
	var b strings.Builder
	fmt.Fprintf(&b, digestWords[lang], a.Total)
	for _, s := range a.Digest {
		b.WriteString("\n• " + s.Label + " " + veinLink(appURL, s.ID))
	}
	if more := a.Total - len(a.Digest); more > 0 {
		b.WriteString("\n" + fmt.Sprintf(moreWords[lang], more))
	}
	b.WriteString("\n" + appURL + "/shifts?tab=open")
	return b.String()
}

// veinLink is the address of shift shiftID's vein detail in the app.
func veinLink(appURL, shiftID string) string {
	return appURL + "/shifts/detail?" + url.Values{"id": {shiftID}}.Encode()
}
