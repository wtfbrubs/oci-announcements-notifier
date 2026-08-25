package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store tracks which announcement IDs have already been notified, so re-runs
// of the cron don't spam the same alert. One JSON file per tenancy on disk.
//
// Layout: <dir>/<tenancy-name>.json → {"seen":["ocid1.announcement...","..."]}
type Store struct {
	dir string
	mu  sync.Mutex
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir state dir %q: %w", dir, err)
	}
	return &Store{dir: dir}, nil
}

type tenancyState struct {
	Seen []string `json:"seen"`
}

func (s *Store) path(tenancy string) string {
	return filepath.Join(s.dir, tenancy+".json")
}

func (s *Store) load(tenancy string) (map[string]struct{}, error) {
	data, err := os.ReadFile(s.path(tenancy))
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]struct{}{}, nil
		}
		return nil, fmt.Errorf("read state %q: %w", tenancy, err)
	}
	var ts tenancyState
	if err := json.Unmarshal(data, &ts); err != nil {
		return nil, fmt.Errorf("parse state %q: %w", tenancy, err)
	}
	set := make(map[string]struct{}, len(ts.Seen))
	for _, id := range ts.Seen {
		set[id] = struct{}{}
	}
	return set, nil
}

func (s *Store) save(tenancy string, set map[string]struct{}) error {
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	data, err := json.MarshalIndent(tenancyState{Seen: ids}, "", "  ")
	if err != nil {
		return err
	}
	full := s.path(tenancy)
	tmp := full + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write tmp state: %w", err)
	}
	if err := os.Rename(tmp, full); err != nil {
		return fmt.Errorf("rename state: %w", err)
	}
	return nil
}

func (s *Store) Seen(tenancy, id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	set, err := s.load(tenancy)
	if err != nil {
		return false, err
	}
	_, ok := set[id]
	return ok, nil
}

func (s *Store) Mark(tenancy, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	set, err := s.load(tenancy)
	if err != nil {
		return err
	}
	if _, ok := set[id]; ok {
		return nil
	}
	set[id] = struct{}{}
	return s.save(tenancy, set)
}
