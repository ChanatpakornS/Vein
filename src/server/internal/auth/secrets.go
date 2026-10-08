package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Password rules (NIST SP 800-63B): long enough, not absurdly long, and not
// the staff ID. No rule on which characters to use.
const (
	MinPasswordLength = 8
	MaxPasswordLength = 128
)

// Errors returned by CheckPassword.
var (
	ErrPasswordTooShort  = errors.New("password is too short")
	ErrPasswordTooLong   = errors.New("password is too long")
	ErrPasswordInvalid   = errors.New("password is not valid text")
	ErrPasswordIsStaffID = errors.New("password is the staff ID")
)

// CheckPassword returns nil if password may be a password for the person with
// staffID: valid UTF-8 without a NUL byte, MinPasswordLength to
// MaxPasswordLength characters, and not the staff ID in any case. Its errors
// never quote the password.
func CheckPassword(password, staffID string) error {
	n := utf8.RuneCountInString(password)
	switch {
	case !utf8.ValidString(password) || strings.IndexByte(password, 0) >= 0:
		return ErrPasswordInvalid
	case n < MinPasswordLength:
		return ErrPasswordTooShort
	case n > MaxPasswordLength:
		return ErrPasswordTooLong
	case strings.EqualFold(password, staffID):
		return ErrPasswordIsStaffID
	}
	return nil
}

// codeAlphabet is Crockford's base 32: digits and capitals without I, L, O
// and U, which are easy to misread.
const codeAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// CodeLength is the number of symbols in a one-time code: 50 random bits.
const CodeLength = 10

// NewCode returns a new one-time code, written as two groups of five symbols
// joined by a hyphen, such as 7KQ2M-X9RTA.
func NewCode() (string, error) {
	b := make([]byte, CodeLength)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("new code: %w", err)
	}
	var sb strings.Builder
	for i, v := range b {
		if i == CodeLength/2 {
			sb.WriteByte('-')
		}
		sb.WriteByte(codeAlphabet[v&31]) // 256 is a multiple of 32, so no bias
	}
	return sb.String(), nil
}

// NormalizeCode returns the code typed as input in the form NewCode's hash
// was made from: upper case, without spaces or hyphens, with I and L read as
// 1 and O as 0. It reports false if input holds anything but ASCII, or if
// what is left is not CodeLength symbols of the alphabet. ASCII is checked
// before case is folded, because Unicode folds some other letters onto the
// alphabet, such as dotless i onto I.
func NormalizeCode(input string) (string, bool) {
	for i := 0; i < len(input); i++ {
		if input[i] >= utf8.RuneSelf {
			return "", false
		}
	}
	var sb strings.Builder
	for _, r := range strings.ToUpper(input) {
		switch r {
		case ' ', '-':
			continue
		case 'I', 'L':
			r = '1'
		case 'O':
			r = '0'
		}
		if !strings.ContainsRune(codeAlphabet, r) {
			return "", false
		}
		sb.WriteRune(r)
	}
	if sb.Len() != CodeLength {
		return "", false
	}
	return sb.String(), true
}

// tokenBytes is the number of random bytes in a session token.
const tokenBytes = 32

var tokenEncoding = base64.RawURLEncoding

// NewToken returns a new random session token, for the cookie, and its hash,
// which is all the database stores.
func NewToken() (token string, hash []byte, err error) {
	b := make([]byte, tokenBytes)
	if _, err = rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("new token: %w", err)
	}
	token = tokenEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(token))
	return token, sum[:], nil
}

// TokenHash returns the hash NewToken gave token, and false if token is not
// one NewToken can make, so junk never reaches the database.
func TokenHash(token string) ([]byte, bool) {
	if len(token) != tokenEncoding.EncodedLen(tokenBytes) {
		return nil, false
	}
	if _, err := tokenEncoding.DecodeString(token); err != nil {
		return nil, false
	}
	sum := sha256.Sum256([]byte(token))
	return sum[:], true
}
