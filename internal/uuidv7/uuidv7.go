// Package uuidv7 generates RFC 9562 version 7 UUIDs.
// Prisma separates a memo's title from its file name and uses a UUIDv7 for the
// file name, so IDs sort by creation time and can be generated offline.
package uuidv7

import (
	"crypto/rand"
	"fmt"
	"time"
)

// New returns a new UUIDv7 string for the current time.
func New() string {
	return NewAt(time.Now())
}

// NewAt returns a UUIDv7 string for the given time. The 74 random bits come
// from crypto/rand.
func NewAt(t time.Time) string {
	var b [16]byte
	ms := uint64(t.UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	if _, err := rand.Read(b[6:]); err != nil {
		// crypto/rand only fails when the OS entropy source is broken.
		panic("uuidv7: crypto/rand: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x70 // version 7
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 9562 variant 10xx
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Valid reports whether s is a canonical lowercase UUID string.
func Valid(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return false
			}
		}
	}
	return true
}
