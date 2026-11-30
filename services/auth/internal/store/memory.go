package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// MaxMemories and MaxMemoryChars bound what one person can store.
const (
	MaxMemories    = 50
	MaxMemoryChars = 300
)

var ErrMemoryFull = errors.New("personal memory is full")

type Memory struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

type MemorySettings struct {
	Enabled     bool       `json:"enabled"`
	ConsentedAt *time.Time `json:"consented_at,omitempty"`
}

func (s *Store) migrateMemory(ctx context.Context, dir string) error {
	sql := memorySQL
	if b, err := os.ReadFile(dir + "/007_personal_memory.sql"); err == nil {
		sql = string(b)
	}
	if _, err := s.pool.Exec(ctx, sql); err != nil {
		return fmt.Errorf("migrate 007_personal_memory: %w", err)
	}
	return nil
}

func (s *Store) GetMemorySettings(ctx context.Context, userID string) (MemorySettings, error) {
	var m MemorySettings
	err := s.pool.QueryRow(ctx, `SELECT enabled, consented_at FROM user_memory_settings WHERE user_id=$1`, userID).Scan(&m.Enabled, &m.ConsentedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return MemorySettings{}, nil
	}
	return m, err
}

// SetMemoryEnabled turns personal memory on (recording when consent was given) or off. Turning it off keeps what
// is stored but stops it being used; DeleteAllMemories removes it.
func (s *Store) SetMemoryEnabled(ctx context.Context, userID string, enabled bool) (MemorySettings, error) {
	_, err := s.pool.Exec(ctx, `INSERT INTO user_memory_settings (user_id, enabled, consented_at, updated_at)
		VALUES ($1, $2::boolean, CASE WHEN $2::boolean THEN now() END, now())
		ON CONFLICT (user_id) DO UPDATE SET
		  consented_at = CASE WHEN $2::boolean AND NOT user_memory_settings.enabled THEN now() ELSE user_memory_settings.consented_at END,
		  enabled = $2::boolean, updated_at = now()`, userID, enabled)
	if err != nil {
		return MemorySettings{}, err
	}
	return s.GetMemorySettings(ctx, userID)
}

func (s *Store) ListMemories(ctx context.Context, userID string) ([]Memory, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, kind, text, created_at FROM user_memories WHERE user_id=$1 ORDER BY created_at, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Memory{}
	for rows.Next() {
		var m Memory
		if err := rows.Scan(&m.ID, &m.Kind, &m.Text, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// AddMemory stores one item for the user, unless an identical one exists or the user is at the limit.
func (s *Store) AddMemory(ctx context.Context, userID, kind, text string) (Memory, error) {
	var existing Memory
	err := s.pool.QueryRow(ctx, `SELECT id, kind, text, created_at FROM user_memories WHERE user_id=$1 AND lower(text)=lower($2)`, userID, text).Scan(&existing.ID, &existing.Kind, &existing.Text, &existing.CreatedAt)
	if err == nil {
		return existing, nil
	}
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM user_memories WHERE user_id=$1`, userID).Scan(&n); err != nil {
		return Memory{}, err
	}
	if n >= MaxMemories {
		return Memory{}, ErrMemoryFull
	}
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return Memory{}, err
	}
	m := Memory{ID: "m" + hex.EncodeToString(b), Kind: kind, Text: text}
	err = s.pool.QueryRow(ctx, `INSERT INTO user_memories (id, user_id, kind, text) VALUES ($1,$2,$3,$4) RETURNING created_at`, m.ID, userID, kind, text).Scan(&m.CreatedAt)
	return m, err
}

// DeleteMemory removes one item, only if it belongs to the user.
func (s *Store) DeleteMemory(ctx context.Context, userID, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM user_memories WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteAllMemories removes everything stored for the user and returns how many items went.
func (s *Store) DeleteAllMemories(ctx context.Context, userID string) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM user_memories WHERE user_id=$1`, userID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// CleanMemoryText collapses whitespace and trims. It is the single place text is normalised.
func CleanMemoryText(s string) string { return strings.Join(strings.Fields(s), " ") }
