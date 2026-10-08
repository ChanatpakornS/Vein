package db

import "fmt"

// nilUUID is the zero value of a UUID. It marks an ID that was never set, so
// it names no row and no organisation.
const nilUUID = "00000000-0000-0000-0000-000000000000"

// CheckID returns nil if id can name a row: a UUID in canonical text form,
// 8-4-4-4-12 hex digits in either case, other than the nil UUID. Otherwise it
// returns an error wrapping ErrNotFound, because such an ID names no row.
// Stores check every ID they are given this way before they send it to
// PostgreSQL, whose failure to cast it would abort the caller's transaction,
// and before they take a lock or run a query for an ID that can name nothing.
// The error does not quote the ID, which may be any caller's text, of any
// length.
//
// CheckID makes the check ValidOrgID makes.
func CheckID(id string) error {
	if !validID(id) {
		return fmt.Errorf("malformed or nil ID: %w", ErrNotFound)
	}
	return nil
}

// ValidOrgID reports whether id can name the organisation InOrg scopes a
// transaction to: a UUID in canonical text form, in either case, other than
// the nil UUID. It is the check CheckID makes.
func ValidOrgID(id string) bool {
	return validID(id)
}

// validID reports whether id is a UUID in canonical text form other than the
// nil UUID.
func validID(id string) bool {
	return isUUID(id) && id != nilUUID
}

// isUUID reports whether s is a UUID in canonical text form: 8-4-4-4-12 hex
// digits in either case.
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case '0' <= c && c <= '9', 'a' <= c && c <= 'f', 'A' <= c && c <= 'F':
		default:
			return false
		}
	}
	return true
}
