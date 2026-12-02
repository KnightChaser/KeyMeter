package main

import "testing"

func TestDiagnosticsCountsRawPressesBeforeFiltering(t *testing.T) {
	s := &store{}
	a := app{store: s, diagnostics: true, count: counter{total: 42, down: make(map[key]struct{})}}
	if got := a.overlayText(); got != "WM_INPUT 0  |  Read errors 0  |  Format 0\nRaw 0  |  Hook 0  |  Counted 0" {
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

	if got := a.overlayText(); got != "WM_INPUT 0  |  Read errors 0  |  Format 0\nRaw 4  |  Hook 0  |  Counted 2" {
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
	if a.readErrors != 1 || a.invalidRaw != 2 || a.rawPresses != 0 || a.countedPresses != 0 {
		t.Errorf("read errors=%d, format mismatches=%d, raw presses=%d, counted presses=%d",
			a.readErrors, a.invalidRaw, a.rawPresses, a.countedPresses)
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
