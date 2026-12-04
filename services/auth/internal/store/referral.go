package store

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// DefaultReferralCode is the documented default for RIPPLEOPS_REFERRAL_CODE.
const DefaultReferralCode = "LETMEIN"

const alwaysAllowedMaxUses = 2_000_000_000

// SetAlwaysAllowedInvite configures the env-backed open referral code
// (RIPPLEOPS_REFERRAL_CODE). Empty disables the always-allowed path.
func (s *Store) SetAlwaysAllowedInvite(code string) {
	s.alwaysAllowedInvite = strings.TrimSpace(code)
}

// AlwaysAllowedInvite returns the configured referral code (from env).
func (s *Store) AlwaysAllowedInvite() string {
	return s.alwaysAllowedInvite
}

// IsAlwaysAllowedInvite reports whether code matches RIPPLEOPS_REFERRAL_CODE.
func (s *Store) IsAlwaysAllowedInvite(code string) bool {
	want := s.AlwaysAllowedInvite()
	if want == "" {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(code), want)
}

// RevokeOpenReferrals closes every unlimited invite code in the database except keep (which may be empty), and returns
// how many it closed. Production calls it at start-up: an open code written by an earlier run, such as the published
// default created while developing, would otherwise still work after the service stops offering it, because
// registration looks the code up in the database. Ordinary invites (a limited number of uses) are never touched.
func (s *Store) RevokeOpenReferrals(ctx context.Context, keep string) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE invite_codes SET max_uses=0, expires_at=now()
		WHERE max_uses >= $1 AND ($2 = '' OR upper(code) <> upper($2))`, alwaysAllowedMaxUses, keep)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// EnsureAlwaysAllowedReferral guarantees the env referral code exists and is unlimited.
func (s *Store) EnsureAlwaysAllowedReferral(ctx context.Context, orgName string) error {
	code := s.AlwaysAllowedInvite()
	if code == "" {
		return nil
	}
	var orgID string
	err := s.pool.QueryRow(ctx, `SELECT org_id FROM invite_codes WHERE code=$1`, code).Scan(&orgID)
	if err == nil {
		_, err = s.pool.Exec(ctx, `
			UPDATE invite_codes
			SET max_uses=$2, uses=LEAST(uses,$2-1), expires_at=NULL, role='admin'
			WHERE code=$1`, code, alwaysAllowedMaxUses)
		return err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	// Prefer an existing org (bootstrap demo) so the referral joins the same tenant.
	err = s.pool.QueryRow(ctx, `SELECT id FROM orgs ORDER BY created_at ASC LIMIT 1`).Scan(&orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		orgID = "org-" + shortID(6)
		slug := slugify(orgName)
		if slug == "" {
			slug = "rippleops-demo"
		}
		_, err = s.pool.Exec(ctx, `
			INSERT INTO orgs (id, name, slug, seat_limit, store_key, status)
			VALUES ($1,$2,$3,25,$1,'active')`, orgID, orgName, slug)
		if err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	_, err = s.pool.Exec(ctx, `
		INSERT INTO invite_codes (code, org_id, role, max_uses, uses, expires_at)
		VALUES ($1,$2,'admin',$3,0,NULL)
		ON CONFLICT (code) DO UPDATE SET max_uses=EXCLUDED.max_uses, expires_at=NULL, role='admin'`,
		code, orgID, alwaysAllowedMaxUses)
	return err
}
