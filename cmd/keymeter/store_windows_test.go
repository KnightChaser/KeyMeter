package main

import (
	"math"
	"os"
	"testing"
)

func TestStoreRestartAndRecover(t *testing.T) {
	dir := t.TempDir()
	s, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := openStore(dir); err == nil {
		go other.run()
		other.close()
		t.Error("second writer acquired the same directory")
	}
	go s.run()
	s.desired.Store(math.MaxUint64 - 1)
	if err := s.close(); err != nil {
		t.Fatal(err)
	}

	s, err = openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	go s.run()
	if got := s.desired.Load(); got != math.MaxUint64-1 {
		t.Errorf("restored %d", got)
	}
	s.desired.Store(math.MaxUint64)
	if err := s.close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}

	s, err = openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	go s.run()
	if !s.repair || s.desired.Load() != math.MaxUint64-1 {
		t.Error("did not restore the last known good backup")
	}
	if err := s.close(); err != nil {
		t.Fatal(err)
	}
}
