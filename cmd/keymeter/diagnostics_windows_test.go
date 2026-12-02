package main

import "testing"

func TestDiagnosticsCountsRawPressesBeforeFiltering(t *testing.T) {
	s := &store{}
	a := app{store: s, diagnostics: true, count: counter{total: 42, down: make(map[key]struct{})}}
	if got := a.overlayText(); got != "Raw 0  |  Counted 0" {
		t.Fatalf("initial display = %q", got)
	}

	press := rawKeyboard{device: 1, scan: 0x13, virtualKey: 0x52}
	a.handleKeyboard(press)
	a.dirty = false
	a.handleKeyboard(press) // Typematic repeat.
	if !a.dirty {
		t.Fatal("raw-only increase did not request a redraw")
	}
	release := press
	release.flags = 1
	a.handleKeyboard(release)
	a.handleKeyboard(rawKeyboard{device: 1, scan: 0xff, virtualKey: 0xff})
	a.handleKeyboard(press)

	if got := a.overlayText(); got != "Raw 4  |  Counted 2" {
		t.Errorf("diagnostic display = %q", got)
	}
	if got := s.desired.Load(); got != 44 {
		t.Errorf("snapshot count = %d, want 44", got)
	}
}
