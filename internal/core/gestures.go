package core

import (
	"math"
	"time"
)

// Head gestures: nod ("yes") and shake ("no"), as with AirPods and an
// iPhone (Settings > AirPods > Head Gestures).
//
// The detector reads the two motion values at the end of every head
// tracking packet (bytes 51 and 53, called horizontal and vertical
// acceleration by the community). They rest near zero and swing to both
// sides while the head moves. A gesture is a quick series of alternating
// swings on one axis while the other axis stays comparatively calm; a slow
// turn of the head or looking around is not.

// Gesture is a recognised head gesture.
type Gesture int

// Gestures.
const (
	GestureNone Gesture = iota
	GestureNod
	GestureShake
)

func (g Gesture) String() string {
	switch g {
	case GestureNod:
		return "nod"
	case GestureShake:
		return "shake"
	}
	return "none"
}

const (
	// gestureMaxValid: larger values are calibration noise right after the
	// stream starts.
	gestureMaxValid = 6000
	// gesturePeak is the smallest swing that counts.
	gesturePeak = 400
	// gestureTurn is how far the signal must come back from an extreme
	// before the extreme counts as a swing (filters jitter).
	gestureTurn = 150
	// gestureSwings alternating swings make a gesture ...
	gestureSwings = 3
	// ... if they happen within gestureWindow, at most gestureMaxGap apart.
	gestureWindow = 2 * time.Second
	gestureMaxGap = 900 * time.Millisecond
	// gestureDominance: the swings must be this much larger than any
	// movement on the other axis meanwhile (a diagonal movement is neither).
	gestureDominance = 1.5
)

type swing struct {
	v  float64
	at time.Time
}

type sample struct {
	v  float64
	at time.Time
}

// gestureAxis finds alternating extremes (zig-zag) in one motion value.
type gestureAxis struct {
	avg    []float64 // last raw values for smoothing
	dir    int       // +1 rising, -1 falling, 0 not moving yet
	start  float64   // value when dir == 0
	ext    float64   // extreme of the current swing
	extAt  time.Time //
	swings []swing   // recent significant, alternating extremes
	recent []sample  // smoothed values of the last gestureWindow
}

// add feeds one value and reports whether a new swing was recorded.
func (a *gestureAxis) add(raw float64, at time.Time) bool {
	a.avg = append(a.avg, raw)
	if len(a.avg) > 3 {
		a.avg = a.avg[1:]
	}
	x := 0.0
	for _, v := range a.avg {
		x += v
	}
	x /= float64(len(a.avg))

	a.recent = append(a.recent, sample{x, at})
	for len(a.recent) > 0 && at.Sub(a.recent[0].at) > gestureWindow {
		a.recent = a.recent[1:]
	}

	switch {
	case len(a.avg) == 1:
		a.start = x
	case a.dir == 0:
		if x-a.start > gestureTurn {
			a.dir, a.ext, a.extAt = 1, x, at
		} else if a.start-x > gestureTurn {
			a.dir, a.ext, a.extAt = -1, x, at
		}
	case a.dir > 0 && x >= a.ext, a.dir < 0 && x <= a.ext:
		a.ext, a.extAt = x, at
	case math.Abs(x-a.ext) > gestureTurn:
		// The signal turned back: the extreme is a swing.
		recorded := a.record(swing{a.ext, a.extAt})
		a.dir, a.ext, a.extAt = -a.dir, x, at
		return recorded
	}
	return false
}

// record keeps significant extremes as an alternating series.
func (a *gestureAxis) record(s swing) bool {
	if math.Abs(s.v) < gesturePeak {
		return false
	}
	if n := len(a.swings); n > 0 {
		last := a.swings[n-1]
		switch {
		case s.at.Sub(last.at) > gestureMaxGap:
			a.swings = a.swings[:0] // too slow: start a new series
		case (s.v > 0) == (last.v > 0):
			// Same side again (a smaller wobble in between): keep the larger.
			if math.Abs(s.v) > math.Abs(last.v) {
				last.v = s.v
			}
			last.at = s.at
			a.swings[n-1] = last
			return true
		}
	}
	a.swings = append(a.swings, s)
	if len(a.swings) > gestureSwings {
		a.swings = a.swings[len(a.swings)-gestureSwings:]
	}
	return true
}

// strength returns the mean size of the last swings when they form a
// gesture, else 0.
func (a *gestureAxis) strength() (float64, time.Time) {
	if len(a.swings) < gestureSwings {
		return 0, time.Time{}
	}
	s := a.swings[len(a.swings)-gestureSwings:]
	if s[len(s)-1].at.Sub(s[0].at) > gestureWindow {
		return 0, time.Time{}
	}
	sum := 0.0
	for _, x := range s {
		sum += math.Abs(x.v)
	}
	return sum / float64(len(s)), s[0].at
}

// peakSince returns the largest movement since t.
func (a *gestureAxis) peakSince(t time.Time) float64 {
	m := 0.0
	for _, s := range a.recent {
		if !s.at.Before(t) {
			m = max(m, math.Abs(s.v))
		}
	}
	return m
}

// GestureDetector recognises nods and head shakes.
type GestureDetector struct {
	h, v gestureAxis
}

// NewGestureDetector returns a detector.
func NewGestureDetector() *GestureDetector { return &GestureDetector{} }

// Reset forgets all movement.
func (g *GestureDetector) Reset() { *g = GestureDetector{} }

// Add feeds one head tracking sample: the horizontal and vertical motion
// values. It returns the gesture completed by this sample, if any.
func (g *GestureDetector) Add(horizontal, vertical float64, at time.Time) Gesture {
	if math.Abs(horizontal) > gestureMaxValid || math.Abs(vertical) > gestureMaxValid {
		return GestureNone
	}
	hs := g.h.add(horizontal, at)
	vs := g.v.add(vertical, at)
	if !hs && !vs {
		return GestureNone
	}
	best, bestScore := GestureNone, 0.0
	try := func(own, other *gestureAxis, gesture Gesture) {
		s, from := own.strength()
		if s == 0 {
			return
		}
		score := s / max(other.peakSince(from), 1)
		if score >= gestureDominance && score > bestScore {
			best, bestScore = gesture, score
		}
	}
	try(&g.v, &g.h, GestureNod)
	try(&g.h, &g.v, GestureShake)
	if best != GestureNone {
		g.Reset()
	}
	return best
}
