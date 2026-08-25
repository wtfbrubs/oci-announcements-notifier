package state

// Store tracks which announcement IDs have already been notified, so re-runs of
// the cron don't spam the same alert.
//
// Backed by one JSON file per tenancy on disk. Future: swap for OCI Object Storage.
// Skeleton only — filled in the next iteration.

type Store struct {
	dir string
}

func New(dir string) (*Store, error) {
	return &Store{dir: dir}, nil
}

func (s *Store) Seen(tenancy, announcementID string) (bool, error) {
	// TODO: read <dir>/<tenancy>.json and check set membership
	return false, nil
}

func (s *Store) Mark(tenancy, announcementID string) error {
	// TODO: append and persist atomically (write to .tmp + rename)
	return nil
}
