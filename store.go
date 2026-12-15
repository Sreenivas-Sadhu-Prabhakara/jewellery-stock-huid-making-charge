package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/jewellery-stock-huid-making-charge/internal/jewel"
)

// Store keeps the shop's book in memory and on disk in one plain JSON file.
//
// There is no database and no server. The file sits wherever the owner points
// -data at, so it can live in a folder that is already backed up or on a drive
// that goes home in a pocket at night. Writes go to a temporary file in the
// same directory and are then renamed over the old one, so a crash, a full disk
// or a closed laptop leaves the previous good file intact rather than half of a
// new one.
//
// The file holds customers' names and the shop's whole stock. It is written
// with owner-only permissions and it never leaves the machine.
type Store struct {
	mu       sync.RWMutex
	path     string
	register *jewel.Register
	notes    []string
}

// OpenStore loads the data file, or starts an empty book if there is not one
// yet. It does not create the file until something is saved, so running the
// tool to look at it leaves nothing behind.
//
// A data file that will not parse STOPS the tool. It is not repaired, not
// partially loaded and not started again from empty: a shop's invoice register
// is not something to guess at, and starting from empty on top of a file that
// is merely unreadable would look like a working tool with no history.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, register: jewel.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return s, nil
	}
	loaded := jewel.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s will not parse, so this tool is stopping rather than carrying on without your register: %w",
			absolute, err)
	}
	s.notes = loaded.Normalise()
	s.register = loaded
	return s, nil
}

// Path is where the data file lives, printed at startup and shown in the
// interface so the owner always knows which file they are looking at.
func (s *Store) Path() string { return s.path }

// Notes are anything Normalise had to drop when the file was loaded. They are
// shown in the interface, not swallowed.
func (s *Store) Notes() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]string{}, s.notes...)
}

// Read runs fn against the register under a read lock.
func (s *Store) Read(fn func(r *jewel.Register)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.register)
}

// Write runs fn under a write lock and saves the file if fn succeeds. Nothing
// is saved if fn fails, and the domain validates every edit before it touches a
// row, so a rejected edit leaves memory untouched too.
func (s *Store) Write(fn func(r *jewel.Register) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.register); err != nil {
		return err
	}
	return s.save()
}

// save writes the data file atomically: a temporary file in the same directory,
// flushed to disk, then renamed over the target.
func (s *Store) save() error {
	raw, err := json.MarshalIndent(s.register, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the register: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened

	// The file holds a shop's stock and its customers' names. Owner only.
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
