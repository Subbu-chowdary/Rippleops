package graph

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"
)

var orgIDPattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{2,64}$`)

// TenantStores keeps one embedded Relate/memory store per org (distributive multi-tenant).
// MaxOpen > 0 enables an LRU cap; MaxOpen <= 0 keeps all opened tenants (no eviction).
type TenantStores struct {
	Root    string
	MaxOpen int // 0 = unlimited
	Log     *slog.Logger

	mu   sync.Mutex
	open map[string]*tenantEntry
}

type tenantEntry struct {
	store    Store
	orgID    string
	lastUsed time.Time
}

// NewTenantStores manages per-org embedded graph directories under root/{org_id}.
// Pass maxOpen <= 0 for no concurrent-open limit.
// P8 research: production should set RIPPLEOPS_TENANT_MAX_OPEN (default 16 when env unset and maxOpen==0 means "use env").
func NewTenantStores(root string, maxOpen int, log *slog.Logger) *TenantStores {
	if log == nil {
		log = slog.Default()
	}
	if maxOpen < 0 {
		maxOpen = 0
	}
	if maxOpen == 0 {
		if v := os.Getenv("RIPPLEOPS_TENANT_MAX_OPEN"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				maxOpen = n
			}
		} else if os.Getenv("RIPPLEOPS_ENV") == "production" || os.Getenv("RIPPLEOPS_ENV") == "prod" {
			maxOpen = 16 // research default for 16–32 GiB graph nodes
		}
	}
	return &TenantStores{
		Root:    root,
		MaxOpen: maxOpen,
		Log:     log,
		open:    map[string]*tenantEntry{},
	}
}

// ForOrg returns the embedded store for orgID (opens on demand).
func (t *TenantStores) ForOrg(ctx context.Context, orgID string) (Store, error) {
	orgID = sanitizeOrgID(orgID)
	if orgID == "" {
		return nil, fmt.Errorf("org_id required")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if e, ok := t.open[orgID]; ok {
		e.lastUsed = time.Now()
		return e.store, nil
	}
	t.evictLocked()
	path := filepath.Join(t.Root, orgID)
	store, err := OpenStore(ctx, path, t.Log)
	if err != nil {
		return nil, err
	}
	t.open[orgID] = &tenantEntry{store: store, orgID: orgID, lastUsed: time.Now()}
	t.Log.Info("tenant graph open", "org_id", orgID, "path", path, "backend", store.Backend(), "open", len(t.open))
	return store, nil
}

// Close releases all open tenant stores.
func (t *TenantStores) Close(ctx context.Context) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	var first error
	for id, e := range t.open {
		if err := e.store.Close(ctx); err != nil && first == nil {
			first = err
		}
		delete(t.open, id)
	}
	return first
}

// Stats returns open tenant count (for healthz).
func (t *TenantStores) Stats() map[string]any {
	t.mu.Lock()
	defer t.mu.Unlock()
	ids := make([]string, 0, len(t.open))
	for id := range t.open {
		ids = append(ids, id)
	}
	return map[string]any{
		"open_tenants": len(t.open),
		"max_open":     t.MaxOpen,
		"root":         t.Root,
		"org_ids":      ids,
	}
}

func (t *TenantStores) evictLocked() {
	if t.MaxOpen <= 0 {
		return
	}
	for len(t.open) >= t.MaxOpen {
		var oldest string
		var oldestAt time.Time
		first := true
		for id, e := range t.open {
			if first || e.lastUsed.Before(oldestAt) {
				oldest = id
				oldestAt = e.lastUsed
				first = false
			}
		}
		if oldest == "" {
			return
		}
		e := t.open[oldest]
		_ = e.store.Close(context.Background())
		delete(t.open, oldest)
		t.Log.Info("tenant graph evicted", "org_id", oldest, "open", len(t.open))
	}
}

func sanitizeOrgID(id string) string {
	if !orgIDPattern.MatchString(id) {
		return ""
	}
	return id
}
