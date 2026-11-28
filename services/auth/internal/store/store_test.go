package store

import (
	"errors"
	"strings"
	"testing"
)

func TestSlugify(t *testing.T) {
	s := slugify("Workspace")
	if s == "" || !strings.HasPrefix(s, "workspace-") {
		t.Fatalf("slug=%q", s)
	}
}

func TestShortIDLen(t *testing.T) {
	if len(shortID(8)) != 8 {
		t.Fatal(shortID(8))
	}
}

func TestCheckSeatLimit(t *testing.T) {
	if err := CheckSeatLimit(0, 25); err != nil {
		t.Fatal(err)
	}
	if err := CheckSeatLimit(24, 25); err != nil {
		t.Fatal(err)
	}
	err := CheckSeatLimit(25, 25)
	if !errors.Is(err, ErrSeatLimit) {
		t.Fatalf("want ErrSeatLimit got %v", err)
	}
	if err := CheckSeatLimit(100, 0); err != nil {
		t.Fatal("limit 0 is unlimited")
	}
}
