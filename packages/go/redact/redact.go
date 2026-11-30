// Package redact finds sensitive values in text and replaces them. It is a pattern matcher: it catches well-formed
// emails, card numbers (checked with the Luhn sum), Aadhaar and PAN numbers, US SSNs, phone numbers and API keys or
// tokens. It does not understand context, so it will miss free-text secrets ("my password is hunter2") and names,
// and it can rarely over-match a long number. Treat it as one layer of protection, not a guarantee.
package redact

import (
	"regexp"
	"sort"
	"strings"
)

// Kind names a type of sensitive value.
type Kind string

const (
	Email   Kind = "email"
	Card    Kind = "card"
	Aadhaar Kind = "aadhaar"
	PAN     Kind = "pan"
	SSN     Kind = "ssn"
	Phone   Kind = "phone"
	Secret  Kind = "secret"
)

// Finding is one match. It never carries the matched text, so findings are safe to log and store.
type Finding struct {
	Kind       Kind `json:"kind"`
	Start, End int  `json:"-"`
}

type rule struct {
	kind  Kind
	re    *regexp.Regexp
	check func(string) bool
}

var rules = []rule{
	{Secret, regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`), nil},
	{Secret, regexp.MustCompile(`\b(?:AIza[0-9A-Za-z_-]{30,}|AQ\.[0-9A-Za-z_-]{30,}|sk-[0-9A-Za-z_-]{24,}|gh[pousr]_[0-9A-Za-z]{30,}|xox[abprs]-[0-9A-Za-z-]{20,}|AKIA[0-9A-Z]{16})`), nil},
	{Secret, regexp.MustCompile(`(?i)\bbearer\s+eyJ[0-9A-Za-z_-]{10,}\.[0-9A-Za-z_-]{10,}\.[0-9A-Za-z_-]{5,}`), nil},
	{Email, regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}\b`), nil},
	{Card, regexp.MustCompile(`\b(?:\d[ -]?){12,18}\d\b`), luhn},
	{Aadhaar, regexp.MustCompile(`\b[2-9]\d{3}[ -]\d{4}[ -]\d{4}\b`), nil},
	{PAN, regexp.MustCompile(`\b[A-Z]{5}\d{4}[A-Z]\b`), nil},
	{SSN, regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`), nil},
	{Phone, regexp.MustCompile(`(?:\+\d{1,3}[ -]?)\d{6,12}\b|\b[6-9]\d{9}\b`), nil},
}

// insideLongerNumber reports whether a digit group sits inside a longer run of digit groups (like a card number).
func insideLongerNumber(text string, start, end int) bool {
	isDigit := func(b byte) bool { return b >= '0' && b <= '9' }
	if start >= 2 && (text[start-1] == ' ' || text[start-1] == '-') && isDigit(text[start-2]) {
		return true
	}
	if end+1 < len(text) && (text[end] == ' ' || text[end] == '-') && isDigit(text[end+1]) {
		return true
	}
	return false
}

func luhn(s string) bool {
	sum, double, n := 0, false, 0
	for i := len(s) - 1; i >= 0; i-- {
		c := s[i]
		if c == ' ' || c == '-' {
			continue
		}
		d := int(c - '0')
		if double {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
		n++
	}
	return n >= 13 && n <= 19 && sum%10 == 0
}

// Find returns the sensitive spans in text, without overlaps, in order.
func Find(text string) []Finding {
	var all []Finding
	for _, r := range rules {
		for _, m := range r.re.FindAllStringIndex(text, -1) {
			if r.check != nil && !r.check(text[m[0]:m[1]]) {
				continue
			}
			if r.kind == Aadhaar && insideLongerNumber(text, m[0], m[1]) {
				continue
			}
			all = append(all, Finding{Kind: r.kind, Start: m[0], End: m[1]})
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Start < all[j].Start })
	var out []Finding
	end := -1
	for _, f := range all {
		if f.Start < end {
			continue
		}
		out = append(out, f)
		end = f.End
	}
	return out
}

// Text replaces every sensitive span with a marker like [redacted:email] and reports what kinds it found.
func Text(text string) (string, []Kind) {
	fs := Find(text)
	if len(fs) == 0 {
		return text, nil
	}
	var b strings.Builder
	last := 0
	seen := map[Kind]bool{}
	var kinds []Kind
	for _, f := range fs {
		b.WriteString(text[last:f.Start])
		b.WriteString("[redacted:" + string(f.Kind) + "]")
		last = f.End
		if !seen[f.Kind] {
			seen[f.Kind] = true
			kinds = append(kinds, f.Kind)
		}
	}
	b.WriteString(text[last:])
	return b.String(), kinds
}
