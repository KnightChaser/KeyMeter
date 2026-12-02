package main

import (
	"math"
	"testing"
)

func TestCounter(t *testing.T) {
	c := counter{down: make(map[key]struct{})}
	a, b := key{device: 1, scan: 30}, key{device: 2, scan: 30}
	extended := key{device: 1, scan: 30, prefix: 2}
	for _, event := range []struct {
		k           key
		up, changed bool
	}{
		{a, false, true}, {a, false, false}, {b, false, true},
		{extended, false, true}, {a, true, false}, {a, false, true},
	} {
		if c.input(event.k, event.up) != event.changed {
			t.Fatalf("unexpected count result at total %d", c.total)
		}
	}
	c.removeDevice(1)
	if c.input(b, false) || !c.input(a, false) || c.total != 5 {
		t.Fatalf("device removal: total %d", c.total)
	}
	c.total = math.MaxUint64
	if c.input(extended, false) || c.total != math.MaxUint64 {
		t.Fatal("counter overflow")
	}
}

func TestCounterChord(t *testing.T) {
	for _, prefix := range []uint16{0, 2} { // Left and right Ctrl use the same scan code.
		c := counter{down: make(map[key]struct{})}
		ctrl := key{device: 1, scan: 0x1d, prefix: prefix}
		r := key{device: 1, scan: 0x13}

		c.input(ctrl, false)
		c.input(r, false)
		c.input(r, false)
		if c.total != 2 {
			t.Errorf("Ctrl prefix %d: Ctrl+R with an R repeat counted %d, want 2", prefix, c.total)
		}
		c.input(r, true)
		c.input(r, false)
		if c.total != 3 {
			t.Errorf("Ctrl prefix %d: second R while Ctrl is held counted %d total, want 3", prefix, c.total)
		}
		c.input(r, true)
		c.input(ctrl, true)
		c.input(ctrl, false)
		c.input(r, false)
		if c.total != 5 {
			t.Errorf("Ctrl prefix %d: second complete chord counted %d total, want 5", prefix, c.total)
		}
	}
}
