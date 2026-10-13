// Package datefmt writes dates and months as people read them in Thai or
// English (AC-11): Thai with the Buddhist-era (พ.ศ.) year, English with the
// Gregorian one. Notifications and the roster export share it, so a Thai
// date reads the same everywhere.
package datefmt

import (
	"fmt"
	"time"
)

// thaiShort and thaiFull are the months' short and full Thai names.
var (
	thaiShort = [12]string{"ม.ค.", "ก.พ.", "มี.ค.", "เม.ย.", "พ.ค.", "มิ.ย.", "ก.ค.", "ส.ค.", "ก.ย.", "ต.ค.", "พ.ย.", "ธ.ค."}
	thaiFull  = [12]string{"มกราคม", "กุมภาพันธ์", "มีนาคม", "เมษายน", "พฤษภาคม", "มิถุนายน", "กรกฎาคม", "สิงหาคม",
		"กันยายน", "ตุลาคม", "พฤศจิกายน", "ธันวาคม"}
)

// buddhistEra is how many years the Buddhist era runs ahead of the
// Gregorian calendar.
const buddhistEra = 543

// Date writes date, YYYY-MM-DD, as people read it in lang: th with the
// Buddhist-era year, such as 12 พ.ย. 2569, and any other language in
// English, such as 12 Nov 2026. A date it cannot read is written as it is.
func Date(date, lang string) string {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	if lang == "th" {
		return fmt.Sprintf("%d %s %d", d.Day(), thaiShort[d.Month()-1], d.Year()+buddhistEra)
	}
	return d.Format("2 Jan 2006")
}

// Month writes month, YYYY-MM, as people read it in lang: th such as
// พฤศจิกายน 2569, and any other language such as November 2026. A month it
// cannot read is written as it is.
func Month(month, lang string) string {
	d, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	if lang == "th" {
		return fmt.Sprintf("%s %d", thaiFull[d.Month()-1], d.Year()+buddhistEra)
	}
	return d.Format("January 2006")
}
