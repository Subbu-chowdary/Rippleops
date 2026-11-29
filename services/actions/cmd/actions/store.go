package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// ProposalStore is durable (or memory) storage for propose→confirm.
type ProposalStore interface {
	Put(p proposal) error
	Get(id string) (proposal, bool)
	SetConfirmed(id string, confirmed bool) error
	Patch(id string, fn func(*proposal)) error
	Count() int
	List(orgID string) []proposal
}

type memoryStore struct {
	mu   sync.Mutex
	data map[string]proposal
}

func newMemoryStore() *memoryStore {
	return &memoryStore{data: map[string]proposal{}}
}

func (s *memoryStore) Put(p proposal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[p.ID] = p
	return nil
}

func (s *memoryStore) Get(id string) (proposal, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.data[id]
	return p, ok
}

func (s *memoryStore) SetConfirmed(id string, confirmed bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.data[id]
	if !ok {
		return errNotFound
	}
	p.Confirmed = confirmed
	s.data[id] = p
	return nil
}

func (s *memoryStore) Patch(id string, fn func(*proposal)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.data[id]
	if !ok {
		return errNotFound
	}
	fn(&p)
	s.data[id] = p
	return nil
}

func (s *memoryStore) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.data)
}

type errString string

func (e errString) Error() string { return string(e) }

const errNotFound = errString("proposal not found")

// dirStore persists one JSON file per proposal under root/{org}/{id}.json.
type dirStore struct {
	root string
	mu   sync.Mutex
}

func newDirStore(root string) (*dirStore, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	return &dirStore{root: root}, nil
}

func (s *dirStore) findPath(id string) string {
	matches, _ := filepath.Glob(filepath.Join(s.root, "*", id+".json"))
	if len(matches) == 0 {
		return ""
	}
	return matches[0]
}

func (s *dirStore) write(p proposal) error {
	org := p.OrgID
	if org == "" {
		org = "_unknown"
	}
	dir := filepath.Join(s.root, org)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, p.ID+".json")
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *dirStore) Put(p proposal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.write(p)
}

func (s *dirStore) Get(id string) (proposal, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.findPath(id)
	if path == "" {
		return proposal{}, false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return proposal{}, false
	}
	var p proposal
	if err := json.Unmarshal(raw, &p); err != nil {
		return proposal{}, false
	}
	return p, true
}

func (s *dirStore) SetConfirmed(id string, confirmed bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.findPath(id)
	if path == "" {
		return errNotFound
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var p proposal
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	p.Confirmed = confirmed
	return s.write(p)
}

func (s *dirStore) Patch(id string, fn func(*proposal)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.findPath(id)
	if path == "" {
		return errNotFound
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var p proposal
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	fn(&p)
	return s.write(p)
}

func (s *dirStore) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	_ = filepath.Walk(s.root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		if filepath.Ext(path) == ".json" {
			n++
		}
		return nil
	})
	return n
}

func (s *memoryStore) List(orgID string) []proposal {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []proposal
	for _, p := range s.data {
		if p.OrgID == orgID {
			out = append(out, p)
		}
	}
	return out
}

func (s *dirStore) List(orgID string) []proposal {
	s.mu.Lock()
	defer s.mu.Unlock()
	matches, _ := filepath.Glob(filepath.Join(s.root, filepath.Base(orgID), "*.json"))
	var out []proposal
	for _, path := range matches {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var p proposal
		if json.Unmarshal(raw, &p) == nil && p.OrgID == orgID {
			out = append(out, p)
		}
	}
	return out
}
