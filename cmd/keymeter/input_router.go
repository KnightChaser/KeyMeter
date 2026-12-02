package main

import "time"

const (
	hookSilence       = 400 * time.Millisecond
	hookRetryInterval = 5 * time.Second
)

type hookSample struct {
	total, downs, downsAtInstall, generation uint64
	activity                                 uint64
	held                                     int32
	installed                                bool
}

type inputSample struct {
	hook                  hookSample
	rawTotal, rawActivity uint64
	rawHeld               int
}

// The Windows message loop owns the router and samples both cumulative counts.
type inputRouter struct {
	useHook           bool
	previous          inputSample
	lastTraffic       time.Time
	firstUnmatchedRaw time.Time
	unmatchedRaw      uint64
	verifyAfter       uint64
	nextRetry         time.Time
}

func (r *inputRouter) delta(s inputSample) uint64 {
	if r.useHook {
		return s.hook.total - r.previous.hook.total
	}
	return s.rawTotal - r.previous.rawTotal
}

func (r *inputRouter) clearEvidence() {
	r.firstUnmatchedRaw = time.Time{}
	r.unmatchedRaw = 0
}

// Charge the old source through this sample. Advancing both baselines at every
// sample prevents replay of input already observed by a standby source.
func (r *inputRouter) update(now time.Time, s inputSample) (delta uint64, retry bool) {
	delta = r.delta(s)
	rawDowns := s.rawTotal - r.previous.rawTotal
	hookDown := s.hook.downs != r.previous.hook.downs
	if s.hook.activity != r.previous.hook.activity || s.rawActivity != r.previous.rawActivity {
		r.lastTraffic = now
	}
	if hookDown || s.hook.generation != r.previous.hook.generation {
		r.clearEvidence()
	} else if rawDowns > 0 {
		if r.unmatchedRaw == 0 {
			r.firstUnmatchedRaw = now
		}
		r.unmatchedRaw += rawDowns
	}
	r.previous = s

	stalled := r.unmatchedRaw >= 2 && now.Sub(r.firstUnmatchedRaw) >= hookSilence
	if r.useHook && (!s.hook.installed || stalled) {
		r.useHook = false
		r.verifyAfter = s.hook.generation
	}
	if r.useHook {
		return delta, false
	}
	if s.hook.installed && s.hook.generation > r.verifyAfter && s.hook.downs != s.hook.downsAtInstall &&
		!stalled && s.rawHeld == 0 && s.hook.held == 0 && now.Sub(r.lastTraffic) >= hookSilence {
		r.useHook = true
		r.clearEvidence()
		return delta, false
	}
	if (!s.hook.installed || stalled) && !now.Before(r.nextRetry) {
		r.nextRetry = now.Add(hookRetryInterval)
		r.verifyAfter = s.hook.generation
		return delta, true
	}
	return delta, false
}
