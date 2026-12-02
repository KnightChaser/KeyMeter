package main

import (
	"testing"
	"time"
)

func TestInputRouterUsesOneSourceAndRecoversAfterQuiet(t *testing.T) {
	now := time.Unix(100, 0)
	router := inputRouter{useHook: true}
	s := inputSample{hook: hookSample{installed: true, generation: 1}}
	check := func(at time.Time, wantDelta uint64, wantHook, wantRetry bool) {
		t.Helper()
		delta, retry := router.update(at, s)
		if delta != wantDelta || retry != wantRetry || router.useHook != wantHook {
			t.Fatalf("delta=%d, hook=%t, retry=%t; want %d, %t, %t", delta, router.useHook, retry, wantDelta, wantHook, wantRetry)
		}
	}
	check(now, 0, true, false)

	// A two-key shortcut with only one Raw Input event counts both hook presses.
	s.hook.total, s.hook.downs, s.hook.activity = 2, 2, 4
	s.rawTotal, s.rawActivity = 1, 2
	check(now, 2, true, false)

	// Two later raw presses without hook activity trigger fallback after the grace period.
	s.rawTotal, s.rawActivity = 3, 6
	now = now.Add(time.Second)
	check(now, 0, true, false)
	check(now.Add(hookSilence-time.Millisecond), 0, true, false)
	now = now.Add(hookSilence)
	check(now, 0, false, true)

	// Never replay the two presses observed before the source switch.
	s.rawTotal, s.rawActivity = 4, 8
	check(now, 1, false, false)
	s.hook.generation, s.hook.downsAtInstall = 2, 2
	check(now, 0, false, false)
	check(now.Add(hookSilence), 0, false, false)

	// Both paths see this press. During recovery only Raw Input counts it.
	now = now.Add(time.Second)
	s.hook.total, s.hook.downs, s.hook.activity, s.hook.held = 3, 3, 5, 1
	s.rawTotal, s.rawActivity, s.rawHeld = 5, 9, 1
	check(now, 1, false, false)
	check(now.Add(hookSilence), 0, false, false)
	now = now.Add(time.Second)
	s.hook.activity, s.hook.held = 6, 0
	s.rawActivity, s.rawHeld = 10, 0
	check(now, 0, false, false)
	check(now.Add(hookSilence), 0, true, false)

	s.hook.total, s.hook.downs, s.hook.activity = 4, 4, 8
	s.rawTotal, s.rawActivity = 6, 12
	check(now.Add(time.Second), 1, true, false)
}

func TestInputRouterIgnoresOneUnmatchedPressAndRetriesAtInterval(t *testing.T) {
	now := time.Unix(100, 0)
	router := inputRouter{useHook: true}
	s := inputSample{hook: hookSample{installed: true, generation: 1}}
	router.update(now, s)
	s.rawTotal, s.rawActivity = 1, 2
	router.update(now, s)
	if _, retry := router.update(now.Add(time.Second), s); retry || !router.useHook {
		t.Fatal("one unmatched press must not trigger fallback")
	}

	s.hook.installed = false
	if delta, retry := router.update(now, s); delta != 0 || !retry || router.useHook {
		t.Fatalf("explicit loss: delta=%d, retry=%t, useHook=%t", delta, retry, router.useHook)
	}
	if _, retry := router.update(now.Add(hookRetryInterval-time.Millisecond), s); retry {
		t.Fatal("retried before the backoff expired")
	}
	if _, retry := router.update(now.Add(hookRetryInterval), s); !retry {
		t.Fatal("did not retry after backoff")
	}
}
