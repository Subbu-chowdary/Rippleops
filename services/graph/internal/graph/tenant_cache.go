package graph

import (
	"crypto/sha1"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

// TenantCaches is a per-org semantic evidence cache for sub-ms warm hits.
type TenantCaches struct {
	TTL     time.Duration
	MaxPer  int
	mu      sync.Mutex
	byOrg   map[string]*orgCache
}

type orgCache struct {
	entries map[string]*cacheEntry
}

type cacheEntry struct {
	bundle   EvidenceBundle
	expires  time.Time
	lastUsed time.Time
}

func NewTenantCaches(ttl time.Duration, maxPerOrg int) *TenantCaches {
	if ttl <= 0 {
		ttl = 60 * time.Second
	}
	if maxPerOrg <= 0 {
		maxPerOrg = 128
	}
	return &TenantCaches{
		TTL:    ttl,
		MaxPer: maxPerOrg,
		byOrg:  map[string]*orgCache{},
	}
}

func cacheKey(query string) string {
	q := strings.ToLower(strings.TrimSpace(query))
	q = strings.Join(strings.Fields(q), " ")
	sum := sha1.Sum([]byte(q))
	return hex.EncodeToString(sum[:])
}

func (c *TenantCaches) Get(orgID, query string) (EvidenceBundle, bool) {
	if c == nil {
		return EvidenceBundle{}, false
	}
	key := cacheKey(query)
	c.mu.Lock()
	defer c.mu.Unlock()
	oc := c.byOrg[orgID]
	if oc == nil {
		return EvidenceBundle{}, false
	}
	e, ok := oc.entries[key]
	if !ok || time.Now().After(e.expires) {
		if ok {
			delete(oc.entries, key)
		}
		return EvidenceBundle{}, false
	}
	e.lastUsed = time.Now()
	b := e.bundle
	b.CacheHit = true
	return b, true
}

func (c *TenantCaches) Put(orgID, query string, bundle EvidenceBundle) {
	if c == nil {
		return
	}
	key := cacheKey(query)
	now := time.Now()
	bundle.CacheHit = false
	c.mu.Lock()
	defer c.mu.Unlock()
	oc := c.byOrg[orgID]
	if oc == nil {
		oc = &orgCache{entries: map[string]*cacheEntry{}}
		c.byOrg[orgID] = oc
	}
	for len(oc.entries) >= c.MaxPer {
		c.evictOldestLocked(oc)
	}
	oc.entries[key] = &cacheEntry{bundle: bundle, expires: now.Add(c.TTL), lastUsed: now}
}

func (c *TenantCaches) Prefetch(orgID, query string, bundle EvidenceBundle) {
	c.Put(orgID, query, bundle)
}

func (c *TenantCaches) evictOldestLocked(oc *orgCache) {
	var oldest string
	var oldestAt time.Time
	first := true
	for k, e := range oc.entries {
		if first || e.lastUsed.Before(oldestAt) {
			oldest = k
			oldestAt = e.lastUsed
			first = false
		}
	}
	if oldest != "" {
		delete(oc.entries, oldest)
	}
}

func (c *TenantCaches) Stats() map[string]any {
	if c == nil {
		return map[string]any{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, oc := range c.byOrg {
		n += len(oc.entries)
	}
	return map[string]any{"orgs": len(c.byOrg), "entries": n, "ttl_sec": int(c.TTL.Seconds())}
}
