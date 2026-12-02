package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupRestoreAndPendingRecovery(t *testing.T) {
	dir := t.TempDir()
	s, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	go s.run()
	previous := makeBackup(math.MaxUint64, defaultPreferences())
	p := defaultPreferences()
	p.Size = 42
	next := makeBackup(9, p)
	accepted, err := s.restore(previous, next)
	if !accepted || err != nil || s.desired.Load() != 9 {
		t.Fatalf("restore accepted=%v, error=%v, count=%d", accepted, err, s.desired.Load())
	}
	if err := s.close(); err != nil {
		t.Fatal(err)
	}
	if b, err := readBackup(filepath.Join(dir, "pre-import.json")); err != nil || *b.Count != math.MaxUint64 {
		t.Fatalf("could not recover exact prior count: %+v, %v", b, err)
	}
	if loaded, err := loadPreferences(filepath.Join(dir, "config.json")); err != nil || loaded != p {
		t.Fatalf("loaded %+v, error=%v", loaded, err)
	}

	pending := filepath.Join(dir, "restore.pending.json")
	if err := writeJSON(pending, previous); err != nil {
		t.Fatal(err)
	}
	s, err = openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	go s.run()
	defer func() {
		if err := s.close(); err != nil {
			t.Error(err)
		}
	}()
	if s.desired.Load() != math.MaxUint64 {
		t.Fatalf("restart did not complete pending restore: %d", s.desired.Load())
	}
	if _, err := os.Stat(pending); !os.IsNotExist(err) {
		t.Fatalf("pending restore was not cleared: %v", err)
	}
}

func TestBackupRejectsIncompleteData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup.json")
	for _, body := range []string{
		`{"schema_version":1,"overlay_settings":{"Version":1}}`,
		`{"schema_version":2,"lifetime_count":1}`,
		`{"schema_version":1,"lifetime_count":-1,"overlay_settings":{"Version":1}}`,
	} {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readBackup(path); err == nil {
			t.Fatalf("accepted invalid backup %s", body)
		}
	}
}
