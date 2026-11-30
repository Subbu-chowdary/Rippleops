package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"
)

// ValidatePassword is the rule for new passwords: long enough, not a well-known one, not the email, and not a
// single repeated character. Length matters more than symbols, so there are no composition rules beyond needing
// more than one kind of character.
func ValidatePassword(password, email string) error {
	if len([]rune(password)) < 10 {
		return errors.New("password must be at least 10 characters")
	}
	if len(password) > 128 {
		return errors.New("password must be at most 128 characters")
	}
	lower := strings.ToLower(password)
	if commonPasswords[lower] {
		return errors.New("that password is too common; choose another")
	}
	if local := strings.ToLower(strings.SplitN(strings.TrimSpace(email), "@", 2)[0]); len(local) >= 6 && strings.Contains(lower, local) {
		return errors.New("password must not contain your email name")
	}
	kinds := map[string]bool{}
	for _, r := range password {
		switch {
		case unicode.IsLower(r):
			kinds["l"] = true
		case unicode.IsUpper(r):
			kinds["u"] = true
		case unicode.IsDigit(r):
			kinds["d"] = true
		default:
			kinds["o"] = true
		}
	}
	if len(kinds) < 2 {
		return errors.New("password must mix at least two kinds of characters (letters, digits, symbols)")
	}
	return nil
}

var commonPasswords = func() map[string]bool {
	m := map[string]bool{}
	for _, p := range strings.Fields(`password1234 password12345 passw0rd123 1234567890 12345678910 123456789012
		qwertyuiop qwerty12345 qwertyuiop123 letmein1234 welcome1234 administrator admin12345 admin123456
		iloveyou123 changeme123 changemenow rippleops123 abcdefghij abc1234567 0123456789 1q2w3e4r5t 1qaz2wsx3edc`) {
		m[p] = true
	}
	return m
}()

// lockout counts failed sign-ins per account. After maxFails within the window the account is refused for the
// lock duration, with the same "invalid credentials" the caller already sees, plus a Retry-After. It is in memory
// and per instance: enough to stop online guessing; the gateway's per-address limit covers spraying.
type lockout struct {
	mu       sync.Mutex
	entries  map[string]*lockEntry
	maxFails int
	window   time.Duration
	lock     time.Duration
	maxKeys  int
}

type lockEntry struct {
	fails       int
	first       time.Time
	lockedUntil time.Time
}

func newLockout(maxFails int, window, lock time.Duration) *lockout {
	return &lockout{entries: map[string]*lockEntry{}, maxFails: maxFails, window: window, lock: lock, maxKeys: 50000}
}

func key(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// Locked reports whether sign-in is refused now, and for how long.
func (l *lockout) Locked(email string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := l.entries[key(email)]; e != nil && now.Before(e.lockedUntil) {
		return true, e.lockedUntil.Sub(now)
	}
	return false, 0
}

// Fail records a wrong password and returns true when this attempt locked the account.
func (l *lockout) Fail(email string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	k := key(email)
	e := l.entries[k]
	if e == nil {
		if len(l.entries) >= l.maxKeys {
			l.sweep(now)
			if len(l.entries) >= l.maxKeys {
				return false
			}
		}
		e = &lockEntry{first: now}
		l.entries[k] = e
	}
	if now.Sub(e.first) > l.window {
		e.fails, e.first = 0, now
	}
	e.fails++
	if e.fails >= l.maxFails {
		e.lockedUntil = now.Add(l.lock)
		e.fails, e.first = 0, now
		return true
	}
	return false
}

// Success clears the account's history.
func (l *lockout) Success(email string) {
	l.mu.Lock()
	delete(l.entries, key(email))
	l.mu.Unlock()
}

func (l *lockout) sweep(now time.Time) {
	for k, e := range l.entries {
		if now.After(e.lockedUntil) && now.Sub(e.first) > l.window {
			delete(l.entries, k)
		}
	}
}

func retryAfterText(d time.Duration) string {
	return fmt.Sprintf("%d", int(d.Seconds())+1)
}
