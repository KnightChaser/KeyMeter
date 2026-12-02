package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

type diskState struct {
	Version int     `json:"schema_version"`
	Total   *uint64 `json:"lifetime_count"`
}

type store struct {
	path           string
	lock           syscall.Handle
	last           uint64
	valid, repair  bool
	desired        atomic.Uint64
	stop, stopped  chan struct{}
	result         chan error
	final          error
	restores       chan restoreRequest
	pending        *backup
	restorePending atomic.Bool
}

type restoreRequest struct {
	current, next backup
	result        chan restoreResult
}

type restoreResult struct {
	accepted bool
	err      error
}

func readCount(path string) (uint64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var state diskState
	if err := json.Unmarshal(data, &state); err != nil {
		return 0, err
	}
	if state.Version != 1 || state.Total == nil {
		return 0, errors.New("invalid state schema or missing count")
	}
	return *state.Total, nil
}

func openStore(dir string) (*store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	lock, err := syscall.CreateFile(wide(filepath.Join(dir, "state.lock")),
		syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS,
		syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, fmt.Errorf("open exclusive state lock (another KeyMeter may be running): %w", err)
	}
	s := &store{
		path: filepath.Join(dir, "state.json"), lock: lock,
		stop: make(chan struct{}), stopped: make(chan struct{}), result: make(chan error, 1),
		restores: make(chan restoreRequest),
	}
	if pending, err := readBackup(filepath.Join(dir, "restore.pending.json")); err == nil {
		if err := s.finishRestore(pending); err != nil {
			syscall.CloseHandle(lock)
			return nil, fmt.Errorf("complete pending backup restore: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		syscall.CloseHandle(lock)
		return nil, fmt.Errorf("read pending backup restore: %w", err)
	}
	s.last, err = readCount(s.path)
	if err == nil {
		s.valid = true
	} else {
		var backupErr error
		s.last, backupErr = readCount(s.path + ".bak")
		switch {
		case backupErr == nil:
			s.repair = true
		case errors.Is(err, os.ErrNotExist) && errors.Is(backupErr, os.ErrNotExist):
		default:
			syscall.CloseHandle(lock)
			return nil, fmt.Errorf("unable to load state (primary: %v, backup: %v)", err, backupErr)
		}
	}
	s.desired.Store(s.last)
	return s, nil
}

func writeCount(path string, total uint64) error {
	return writeJSON(path, diskState{Version: 1, Total: &total})
}

func writeJSON(path string, value any) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(value)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	_, err = checked(kernel.NewProc("MoveFileExW"), uintptr(unsafe.Pointer(wide(f.Name()))), uintptr(unsafe.Pointer(wide(path))), 1|8)
	return err
}

func (s *store) flush() error {
	if s.pending != nil {
		if err := s.finishRestore(*s.pending); err != nil {
			return err
		}
		s.last, s.valid, s.repair = *s.pending.Count, true, false
		s.pending = nil
		s.restorePending.Store(false)
	}
	total := s.desired.Load()
	if total == s.last && !s.repair {
		return nil
	}
	if s.valid {
		if err := writeCount(s.path+".bak", s.last); err != nil {
			return fmt.Errorf("write backup: %w", err)
		}
	}
	if err := writeCount(s.path, total); err != nil {
		return fmt.Errorf("write state: %w", err)
	}
	s.last, s.valid, s.repair = total, true, false
	return nil
}

func (s *store) finishRestore(next backup) error {
	dir := filepath.Dir(s.path)
	if err := writeCount(s.path, *next.Count); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "config.json"), next.Settings); err != nil {
		return err
	}
	return os.Remove(filepath.Join(dir, "restore.pending.json"))
}

func (s *store) beginRestore(current, next backup) restoreResult {
	dir := filepath.Dir(s.path)
	if s.pending != nil {
		return restoreResult{err: errors.New("a previous restore is still pending")}
	}
	if err := writeJSON(filepath.Join(dir, "pre-import.json"), current); err != nil {
		return restoreResult{err: fmt.Errorf("save pre-import backup: %w", err)}
	}
	if err := writeJSON(filepath.Join(dir, "restore.pending.json"), next); err != nil {
		return restoreResult{err: fmt.Errorf("record pending restore: %w", err)}
	}
	s.pending = &next
	s.restorePending.Store(true)
	s.desired.Store(*next.Count)
	return restoreResult{accepted: true, err: s.flush()}
}

func (s *store) restore(current, next backup) (bool, error) {
	r := restoreRequest{current: current, next: next, result: make(chan restoreResult, 1)}
	s.restores <- r
	result := <-r.result
	return result.accepted, result.err
}

func (s *store) run() {
	defer close(s.stopped)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case r := <-s.restores:
			r.result <- s.beginRestore(r.current, r.next)
		case <-ticker.C:
			err := s.flush()
			select {
			case s.result <- err:
			default:
			}
		case <-s.stop:
			s.final = s.flush()
			return
		}
	}
}

func (s *store) close() error {
	close(s.stop)
	<-s.stopped
	return errors.Join(s.final, syscall.CloseHandle(s.lock))
}
