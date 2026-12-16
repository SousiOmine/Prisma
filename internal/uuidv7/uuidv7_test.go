package uuidv7

import (
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	id := New()
	if !Valid(id) {
		t.Fatalf("New() = %q is not a canonical UUID", id)
	}
	if id[14] != '7' {
		t.Fatalf("version nibble = %c, want 7", id[14])
	}
}

func TestNewAtOrdersByTime(t *testing.T) {
	base := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	a := NewAt(base)
	b := NewAt(base.Add(time.Millisecond))
	if !(a < b) {
		t.Fatalf("UUIDv7 is not time ordered: %q >= %q", a, b)
	}
	if NewAt(base) == NewAt(base) {
		t.Fatal("two UUIDs generated in the same millisecond collided")
	}
}

func TestValid(t *testing.T) {
	for _, s := range []string{"", "019a-bad", "019A0000-0000-7000-8000-000000000000", "019a0000000070008000000000000000"} {
		if Valid(s) {
			t.Errorf("Valid(%q) = true", s)
		}
	}
}
