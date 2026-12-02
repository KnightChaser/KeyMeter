package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPreferencesRoundTripAndRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	p, err := loadPreferences(path)
	if err != nil || p != defaultPreferences() {
		t.Fatalf("missing settings yielded %+v, %v", p, err)
	}
	p.Font, p.Size, p.TextColor, p.Monitor, p.Anchor = "Consolas", 38, 0x102030, "DISPLAY2", 3
	p.Topmost, p.ClickThrough, p.Background = false, false, true
	if err := writeJSON(path, p); err != nil {
		t.Fatal(err)
	}
	if got, err := loadPreferences(path); err != nil || got != p {
		t.Fatalf("loaded %+v, %v, want %+v", got, err, p)
	}
	corrupt := []byte("{\"Size\":200}")
	if err := os.WriteFile(path, corrupt, 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := loadPreferences(path); err == nil || got != defaultPreferences() {
		t.Fatalf("invalid settings yielded %+v, %v", got, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != string(corrupt) {
		t.Fatalf("invalid settings file changed: %q, %v", data, err)
	}
}

func TestOverlayGeometryAndAlpha(t *testing.T) {
	p := defaultPreferences()
	p.Label = "Total key press count · 누적"
	area := rect{-1920, 0, 0, 1040}
	size := point{100, 40}
	if got := overlayPosition(area, size, p, 144); got != (point{-124, 976}) {
		t.Fatalf("bottom right at 150%% = %v", got)
	}
	p.Anchor = 3
	if got := overlayPosition(area, size, p, 144); got != (point{-1896, 24}) {
		t.Fatalf("top left at 150%% = %v", got)
	}
	list := []monitor{{device: "secondary"}, {device: "primary", primary: true}}
	if pickMonitor(list, "disconnected").device != "primary" || pickMonitor(list, "secondary").device != "secondary" {
		t.Fatal("monitor selection did not use the preferred display or the primary fallback")
	}
	for _, tt := range []struct{ text, bg, ta, ba, want uint32 }{
		{0xff0000, 0x00ff00, 128, 0, 0x80800000},
		{0xff0000, 0x00ff00, 0, 128, 0x80008000},
		{0xff0000, 0x00ff00, 128, 128, 0xc0804000},
		{0xff0000, 0x00ff00, 255, 255, 0xffff0000},
	} {
		if got := overlayPixel(tt.text, tt.bg, tt.ta, tt.ba); got != tt.want {
			t.Errorf("overlayPixel(%+v) = %#x", tt, got)
		}
	}
}
