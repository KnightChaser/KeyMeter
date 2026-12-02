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
