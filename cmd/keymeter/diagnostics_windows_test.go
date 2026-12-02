package main

import (
	"testing"
	"time"
)

func TestDiagnosticsCountsRawPressesBeforeFiltering(t *testing.T) {
	s := &store{}
	a := app{store: s, diagnostics: true, total: 42, initialTotal: 42, rawCounter: counter{down: make(map[key]struct{})}}
	if got := a.overlayText(); got != "WM_INPUT 0  |  Read errors 0  |  Format 0\nRaw 0  |  Hook 0  |  Counted 0\nSource: Raw Input" {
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
	a.refreshInput(time.Now())

	if got := a.overlayText(); got != "WM_INPUT 0  |  Read errors 0  |  Format 0\nRaw 4  |  Hook 0  |  Counted 2\nSource: Raw Input" {
		t.Errorf("diagnostic display = %q", got)
	}
	if got := s.desired.Load(); got != 44 {
		t.Errorf("snapshot count = %d, want 44", got)
	}
}

func TestDiagnosticsDistinguishesReadErrorsAndFormatMismatches(t *testing.T) {
	a := app{diagnostics: true}
	a.handleRawResult(uintptr(^uint32(0)), rawKeyboard{})
	a.handleRawResult(1, rawKeyboard{kind: 1})
	a.handleRawResult(40, rawKeyboard{kind: 0})
	if a.readErrors != 1 || a.invalidRaw != 2 || a.rawPresses != 0 || a.total != 0 {
		t.Errorf("read errors=%d, format mismatches=%d, raw presses=%d, counted presses=%d",
			a.readErrors, a.invalidRaw, a.rawPresses, a.total)
	}
}

func TestDiagnosticsCountsWMInputBeforeRead(t *testing.T) {
	a := app{diagnostics: true}
	a.raw(0) // There is no Raw Input handle associated with this message.
	if a.rawMessages != 1 || a.readErrors != 1 || a.rawPresses != 0 || !a.dirty {
		t.Errorf("messages=%d, read errors=%d, raw presses=%d, redraw=%t",
			a.rawMessages, a.readErrors, a.rawPresses, a.dirty)
	}
}

func TestHookPressesUpdateLifetimeWhileRawInputStandsBy(t *testing.T) {
	h := &keyboardHook{diagnostics: true}
	h.installed.Store(true)
	a := app{
		store: &store{}, diagnostics: true, hook: h, router: inputRouter{useHook: true},
		total: 42, initialTotal: 42, rawCounter: counter{down: make(map[key]struct{})},
	}
	keys := hookKeys{}
	var epoch uint32
	win := hookKeyData{vk: 0x5b, scan: 0x5b, flags: 1}
	r := hookKeyData{vk: 0x52, scan: 0x13}
	h.keyboardEvent(&keys, &epoch, 0x0100, &win)
	h.keyboardEvent(&keys, &epoch, 0x0104, &r)
	a.handleKeyboard(rawKeyboard{device: 1, scan: 0x5b, virtualKey: 0x5b, flags: 2})
	a.refreshInput(time.Now())

	if a.rawPresses != 1 || a.hookPresses != 2 || a.total != 44 || a.store.desired.Load() != 44 {
		t.Fatalf("raw=%d, hook=%d, lifetime=%d, saved snapshot=%d",
			a.rawPresses, a.hookPresses, a.total, a.store.desired.Load())
	}
}
