package main

import "testing"

func TestHookCountsNewPressesWithoutCountingRepeatsOrInjectedInput(t *testing.T) {
	h := keyboardHook{diagnostics: true}
	keys := hookKeys{}
	var epoch uint32
	leftCtrl := hookKeyData{vk: 0xa2, scan: 0x1d}
	rightCtrl := hookKeyData{vk: 0xa3, scan: 0x1d, flags: 1}
	r := hookKeyData{vk: 0x52, scan: 0x13}
	injected := hookKeyData{vk: r.vk, scan: r.scan, flags: 0x10}

	h.keyboardEvent(&keys, &epoch, 0x0100, &leftCtrl)
	h.keyboardEvent(&keys, &epoch, 0x0104, &r)
	h.keyboardEvent(&keys, &epoch, 0x0104, &r)
	h.keyboardEvent(&keys, &epoch, 0x0105, &injected) // Must not release the real key.
	h.keyboardEvent(&keys, &epoch, 0x0100, &r)
	h.keyboardEvent(&keys, &epoch, 0x0100, &rightCtrl)
	h.keyboardEvent(&keys, &epoch, 0x0100, &injected)
	h.keyboardEvent(&keys, &epoch, 0x0101, &r)
	h.keyboardEvent(&keys, &epoch, 0x0100, &r)
	s, ok := h.sample()
	if !ok || h.presses.Load() != 7 || s.total != 4 || s.downs != 6 || s.held != 3 {
		t.Fatalf("hook presses=%d, sample=%+v, valid=%t", h.presses.Load(), s, ok)
	}

	// A session or device change clears held keys and leaves totals intact.
	h.reset.Add(1)
	h.keyboardEvent(&keys, &epoch, 0x0100, &r)
	s, ok = h.sample()
	if !ok || s.total != 5 || s.held != 1 {
		t.Fatalf("after reset: sample=%+v, valid=%t", s, ok)
	}
}
