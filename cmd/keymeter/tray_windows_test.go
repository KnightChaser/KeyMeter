package main

import (
	"testing"
	"time"
	"unsafe"
)

func TestPauseDoesNotReplayInput(t *testing.T) {
	a := app{store: &store{}, rawCounter: counter{down: make(map[key]struct{})}}
	input := rawKeyboard{device: 1, scan: 0x13}
	a.handleKeyboard(input)
	a.pauseRequested = true
	a.refreshInput(time.Now())
	if !a.paused || a.total != 1 || a.trayTip() != "KeyMeter: 1\nPaused" {
		t.Fatalf("pause did not retain the preceding press: %s", a.trayTip())
	}
	input.scan++
	a.handleKeyboard(input)
	a.pauseRequested = false
	a.refreshInput(time.Now())
	a.handleKeyboard(input)
	a.refreshInput(time.Now())
	if a.paused || a.total != 1 {
		t.Fatalf("resuming replayed a press or counted a held key: %s", a.trayTip())
	}
	input.flags = 1
	a.handleKeyboard(input)
	input.flags = 0
	a.handleKeyboard(input)
	a.overlayHidden = true
	a.refreshInput(time.Now())
	if a.total != 2 || a.trayTip() != "KeyMeter: 2\nCounting (Raw Input fallback) | Overlay hidden" {
		t.Fatalf("hiding the overlay interfered with counting: %s", a.trayTip())
	}
}

func TestNotifyIconDataWindows64Layout(t *testing.T) {
	if size := unsafe.Sizeof(notifyIconData{}); size != 976 {
		t.Fatalf("NOTIFYICONDATAW size = %d, want 976", size)
	}
}
