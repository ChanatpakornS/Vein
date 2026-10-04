package db_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

const sampleID = "0f8fad5b-d9cb-469f-a165-70867728950e"

// malformedIDs are texts that are not a UUID in canonical form.
var malformedIDs = map[string]string{
	"empty":               "",
	"blank":               "   ",
	"not a UUID":          "not-a-uuid",
	"SQL text":            "x' OR '1'='1",
	"padded with spaces":  " " + sampleID + " ",
	"with a newline":      sampleID + "\n",
	"without hyphens":     strings.ReplaceAll(sampleID, "-", ""),
	"in braces":           "{" + sampleID + "}",
	"hyphen out of place": "0f8fad5bd-9cb-469f-a165-70867728950e",
	"underscore":          "0f8fad5b_d9cb-469f-a165-70867728950e",
	"non-hex digit":       "0f8fad5b-d9cb-469f-a165-70867728950g",
	"too long":            sampleID + "0",
	"too short":           sampleID[:35],
	"not UTF-8":           "\xff" + sampleID[1:],
	"very long":           strings.Repeat("x", 10_000),
}

// CheckID answers a malformed ID as not found, because it names no row, and
// does not quote it: it may be any caller's text, of any length.
func TestCheckIDAnswersAMalformedIDAsNotFound(t *testing.T) {
	for what, id := range malformedIDs {
		t.Run(what, func(t *testing.T) {
			err := db.CheckID(id)
			if !errors.Is(err, db.ErrNotFound) {
				t.Fatalf("CheckID(%.40q) = %v, want ErrNotFound", id, err)
			}
			if strings.TrimSpace(id) == "" {
				return // nothing to quote
			}
			quoted := strconv.Quote(id)
			if msg := err.Error(); strings.Contains(msg, strings.TrimSpace(id)) || strings.Contains(msg, quoted[1:len(quoted)-1]) {
				t.Errorf("CheckID(%.40q): error %.80q quotes the ID", id, msg)
			}
		})
	}
}

// Any UUID in canonical form may name a row, whatever the case of its digits;
// the nil UUID too, since nothing stops a row from having it.
func TestCheckIDAcceptsAUUIDInEitherCase(t *testing.T) {
	for _, id := range []string{sampleID, strings.ToUpper(sampleID), "00000000-0000-0000-0000-000000000000"} {
		if err := db.CheckID(id); err != nil {
			t.Errorf("CheckID(%q) = %v, want nil", id, err)
		}
	}
}

// ValidOrgID is the check InOrg makes: a UUID in canonical form, in either
// case, other than the nil UUID, which marks an ID that was never set.
func TestValidOrgIDIsTheCheckInOrgMakes(t *testing.T) {
	for what, id := range malformedIDs {
		if db.ValidOrgID(id) {
			t.Errorf("%s: ValidOrgID(%.40q) = true, want false", what, id)
		}
	}
	if db.ValidOrgID("00000000-0000-0000-0000-000000000000") {
		t.Error("ValidOrgID(the nil UUID) = true, want false")
	}
	for _, id := range []string{sampleID, strings.ToUpper(sampleID), "00000000-0000-0000-0000-000000000001"} {
		if !db.ValidOrgID(id) {
			t.Errorf("ValidOrgID(%q) = false, want true", id)
		}
	}
}
