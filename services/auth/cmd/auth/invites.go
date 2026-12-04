package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/rippleops/rippleops/services/auth/internal/store"
)

// Two invite codes exist for demos: the referral code (LETMEIN) is an unlimited admin invite into the first
// organisation, and the bootstrap invite (RIPPLE-DEMO) is an admin invite into the workspace created at start-up.
// Both are published in the documentation, so on a real server either one left at its default lets anyone become an
// admin of that organisation. Production refuses that: the referral code is ignored unless it is set to something
// else that is long enough, and the service will not start with a default or short bootstrap invite.

const (
	minProductionReferral  = 16
	minProductionBootstrap = 12
)

var publishedBootstrapInvites = map[string]bool{"ripple-demo": true, "letmein": true}

// referralFor works out which open referral code the service will accept. raw is RIPPLEOPS_REFERRAL_CODE as set (or
// empty). The notice, when not empty, says why it differs from what was asked and is logged (never the code).
func referralFor(raw string, production bool) (code, notice string, err error) {
	raw = strings.TrimSpace(raw)
	switch strings.ToLower(raw) {
	case "off", "none", "disabled", "false", "0":
		return "", "open referral code is switched off", nil
	}
	if raw == "" {
		raw = store.DefaultReferralCode // the documented development default
	}
	if !production {
		return raw, "", nil
	}
	if strings.EqualFold(raw, store.DefaultReferralCode) {
		return "", "the default referral code is ignored in production; set RIPPLEOPS_REFERRAL_CODE to a long random value, or to off", nil
	}
	if len(raw) < minProductionReferral {
		return "", "", fmt.Errorf("RIPPLEOPS_REFERRAL_CODE is too short for production (%d characters or more), or set it to off", minProductionReferral)
	}
	return raw, "", nil
}

// checkBootstrapInvite refuses, in production, a bootstrap invite that is a published default or too short to resist guessing.
func checkBootstrapInvite(code string, production bool) error {
	if !production {
		return nil
	}
	code = strings.TrimSpace(code)
	switch {
	case code == "":
		return errors.New("RIPPLEOPS_BOOTSTRAP_INVITE is empty")
	case publishedBootstrapInvites[strings.ToLower(code)]:
		return errors.New("RIPPLEOPS_BOOTSTRAP_INVITE is a published default (anyone could register as an admin); set a random value")
	case len(code) < minProductionBootstrap:
		return fmt.Errorf("RIPPLEOPS_BOOTSTRAP_INVITE is too short for production (%d characters or more)", minProductionBootstrap)
	}
	return nil
}
