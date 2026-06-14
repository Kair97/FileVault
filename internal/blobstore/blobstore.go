// Package blobstore implements content-addressed storage: a blob is written
// once per unique SHA-256 digest, giving cross-file deduplication for free.
package blobstore

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

// Store persists blobs under a root directory, keyed by content hash.
type Store struct{ root string }

// New returns a Store rooted at dir, creating the directory if needed.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create storage dir: %w", err)
	}
	return &Store{root: dir}, nil
}

// Hash returns the hex SHA-256 of content.
func Hash(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// pathFor shards blobs into sub-directories by the first two hex chars to
// avoid one giant flat directory.
func (s *Store) pathFor(hash string) string {
	if len(hash) < 2 {
		return filepath.Join(s.root, hash)
	}
	return filepath.Join(s.root, hash[:2], hash)
}

// Put writes content under its hash. It returns the stored path and whether
// the blob already existed (a deduplication hit, in which case nothing is
// rewritten).
func (s *Store) Put(content []byte) (path string, deduplicated bool, err error) {
	hash := Hash(content)
	p := s.pathFor(hash)
	if _, statErr := os.Stat(p); statErr == nil {
		return p, true, nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", false, fmt.Errorf("mkdir blob shard: %w", err)
	}
	if err := os.WriteFile(p, content, 0o644); err != nil {
		return "", false, fmt.Errorf("write blob: %w", err)
	}
	return p, false, nil
}

// Get reads a blob back from its stored path.
func (s *Store) Get(path string) ([]byte, error) {
	return os.ReadFile(path)
}
