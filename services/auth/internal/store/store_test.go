package store

import "testing"

func TestSlugify(t *testing.T) {
	s := slugify("RippleOps Demo")
	if s == "" || s[:9] != "rippleops" {
		t.Fatalf("slug=%q", s)
	}
}

func TestShortIDLen(t *testing.T) {
	if len(shortID(8)) != 8 {
		t.Fatal(shortID(8))
	}
}
