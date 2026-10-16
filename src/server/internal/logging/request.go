package logging

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"time"
)

// Field keys every request's lines carry once known: RequestIDKey from the
// start, OrgKey once the organisation is found, and UserKey and
// CorrelationIDKey once the caller's session is.
const (
	RequestIDKey     = "request_id"
	CorrelationIDKey = "correlation_id"
	UserKey          = "user"
	OrgKey           = "org"
)

// RequestIDHeader is the response header a request's ID is sent in.
const RequestIDHeader = "X-Request-ID"

// NewRequestID returns a new request ID: a UUIDv7, so IDs sort by the time
// they were made.
func NewRequestID() string {
	var b [16]byte
	var ms [8]byte
	binary.BigEndian.PutUint64(ms[:], uint64(time.Now().UnixMilli()))
	copy(b[:6], ms[2:])
	// crypto/rand.Read never returns an error.
	_, _ = rand.Read(b[6:])
	b[6] = b[6]&0x0f | 0x70 // version 7
	b[8] = b[8]&0x3f | 0x80 // RFC 9562 variant
	var s [36]byte
	hex.Encode(s[0:8], b[0:4])
	s[8] = '-'
	hex.Encode(s[9:13], b[4:6])
	s[13] = '-'
	hex.Encode(s[14:18], b[6:8])
	s[18] = '-'
	hex.Encode(s[19:23], b[8:10])
	s[23] = '-'
	hex.Encode(s[24:], b[10:])
	return string(s[:])
}
