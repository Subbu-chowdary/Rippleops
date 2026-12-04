package store

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/rippleops/rippleops/packages/go/redact"
)

// AuditEvent is one entry of an organisation's audit trail: who did what to which thing, and when.
type AuditEvent struct {
	ID        int64           `json:"id"`
	OrgID     string          `json:"org_id"`
	UserID    string          `json:"user_id,omitempty"`
	Action    string          `json:"action"`
	Detail    json.RawMessage `json:"detail"`
	CreatedAt time.Time       `json:"created_at"`
}

// AuditInput is what a caller records. Detail is small and non-sensitive by rule: see CleanAuditDetail.
type AuditInput struct {
	OrgID  string
	UserID string
	Action string
	Detail map[string]string
}

var (
	ErrBadAudit = errors.New("invalid audit event")

	// An action is a dotted lower-case name such as agent.create or graph.member.set.
	auditActionRe = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*){0,3}$`)
	auditKeyRe    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

	// Detail names that could carry a secret or a person's own words are never stored, whatever a caller passes.
	auditDenied = map[string]bool{
		"password": true, "token": true, "secret": true, "key": true, "api_key": true, "authorization": true,
		"text": true, "question": true, "answer": true, "memory": true, "instructions": true, "email": true,
		"code": true, "invite_code": true,
	}
)

const (
	maxAuditDetailKeys   = 12
	maxAuditDetailValue  = 200
	maxAuditListLimit    = 500
	maxAuditExportEvents = 10000
)

// CleanAuditDetail returns what may be stored: at most 12 short, lower-case-named entries, none of them on the
// deny list, with every value redacted for personal data and keys and clipped. The audit trail is read by admins and
// exported, so it records that something happened, never the content.
func CleanAuditDetail(in map[string]string) map[string]string {
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys) // a stable choice when there are too many
	out := map[string]string{}
	for _, k := range keys {
		if len(out) >= maxAuditDetailKeys {
			break
		}
		if !auditKeyRe.MatchString(k) || auditDenied[k] {
			continue
		}
		v, _ := redact.Text(strings.TrimSpace(in[k]))
		if r := []rune(v); len(r) > maxAuditDetailValue {
			v = string(r[:maxAuditDetailValue])
		}
		out[k] = v
	}
	return out
}

// ValidateAuditInput refuses an event that has no organisation or a malformed action name.
func ValidateAuditInput(in AuditInput) error {
	if strings.TrimSpace(in.OrgID) == "" {
		return ErrBadAudit
	}
	if len(in.Action) > 64 || !auditActionRe.MatchString(in.Action) {
		return ErrBadAudit
	}
	return nil
}

// RecordAudit writes one event. Callers treat a failure as non-fatal: an audit write must never block the action.
func (s *Store) RecordAudit(ctx context.Context, in AuditInput) error {
	if err := ValidateAuditInput(in); err != nil {
		return err
	}
	detail, err := json.Marshal(CleanAuditDetail(in.Detail))
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO audit_events (org_id, user_id, action, detail) VALUES ($1, NULLIF($2,''), $3, $4::jsonb)`,
		in.OrgID, in.UserID, in.Action, string(detail))
	return err
}

const auditCols = `id, COALESCE(org_id,''), COALESCE(user_id,''), action, detail, created_at`

// ListAudit returns an organisation's newest events first. beforeID (when above zero) pages backwards; action (when set)
// matches exactly. The organisation always comes from the caller's token, never from the request.
func (s *Store) ListAudit(ctx context.Context, orgID string, limit int, beforeID int64, action string) ([]AuditEvent, error) {
	if limit <= 0 || limit > maxAuditListLimit {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `SELECT `+auditCols+` FROM audit_events
		WHERE org_id=$1 AND ($2::bigint = 0 OR id < $2) AND ($3 = '' OR action = $3)
		ORDER BY id DESC LIMIT $4`, orgID, beforeID, action, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAudit(rows)
}

// ExportAudit returns an organisation's events in a time range, oldest first, up to 10,000.
func (s *Store) ExportAudit(ctx context.Context, orgID string, from, to time.Time, limit int) ([]AuditEvent, error) {
	if limit <= 0 || limit > maxAuditExportEvents {
		limit = maxAuditExportEvents
	}
	rows, err := s.pool.Query(ctx, `SELECT `+auditCols+` FROM audit_events
		WHERE org_id=$1 AND created_at >= $2 AND created_at < $3 ORDER BY created_at, id LIMIT $4`, orgID, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAudit(rows)
}

type auditRows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

func scanAudit(rows auditRows) ([]AuditEvent, error) {
	out := []AuditEvent{}
	for rows.Next() {
		var e AuditEvent
		var detail []byte
		if err := rows.Scan(&e.ID, &e.OrgID, &e.UserID, &e.Action, &detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		if len(detail) == 0 {
			detail = []byte("{}")
		}
		e.Detail = json.RawMessage(detail)
		out = append(out, e)
	}
	return out, rows.Err()
}
