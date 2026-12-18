package core

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

var epoch = time.Unix(1_000_000, 0)

// feed sends samples at 25 Hz (like the AirPods stream) for dur and returns
// the first gesture recognised.
func feed(det *GestureDetector, dur time.Duration, f func(x float64) (h, v float64)) (Gesture, time.Duration) {
	return feedAt(det, epoch, dur, f)
}

func feedAt(det *GestureDetector, start time.Time, dur time.Duration, f func(x float64) (h, v float64)) (Gesture, time.Duration) {
	for ts := time.Duration(0); ts <= dur; ts += 40 * time.Millisecond {
		h, v := f(ts.Seconds())
		if g := det.Add(h, v, start.Add(ts)); g != GestureNone {
			return g, ts
		}
	}
	return GestureNone, dur
}

func wave(amp, hz, x float64) float64 { return amp * math.Sin(2*math.Pi*hz*x) }

func TestGestureDetector(t *testing.T) {
	noise := rand.New(rand.NewPCG(1, 2))
	cases := []struct {
		name string
		dur  time.Duration
		f    func(x float64) (h, v float64)
		want Gesture
	}{
		{"nod", 2 * time.Second, func(x float64) (float64, float64) { return wave(120, 0.7, x), wave(900, 2, x) }, GestureNod},
		{"slow nod", 3 * time.Second, func(x float64) (float64, float64) { return 0, wave(700, 1.2, x) }, GestureNod},
		{"shake", 2 * time.Second, func(x float64) (float64, float64) { return wave(1100, 1.8, x), wave(150, 0.9, x) }, GestureShake},
		{"sloppy shake", 2 * time.Second, func(x float64) (float64, float64) { return wave(1000, 2.2, x), wave(500, 2.2, x+0.1) }, GestureShake},
		{"slow turn", 4 * time.Second, func(x float64) (float64, float64) { return 3000 * min(x/2, 1), 0 }, GestureNone},
		{"looking around", 8 * time.Second, func(x float64) (float64, float64) { return wave(1500, 0.3, x), wave(300, 0.2, x) }, GestureNone},
		{"diagonal", 3 * time.Second, func(x float64) (float64, float64) { return wave(900, 2, x), wave(900, 2, x) }, GestureNone},
		{"small", 3 * time.Second, func(x float64) (float64, float64) { return wave(150, 2, x), wave(300, 2, x) }, GestureNone},
		{"noise", 10 * time.Second, func(float64) (float64, float64) { return noise.Float64()*500 - 250, noise.Float64()*500 - 250 }, GestureNone},
		{"calibration noise first", 2 * time.Second, func(x float64) (float64, float64) {
			if x < 0.2 {
				return 20000, -15000
			}
			return 0, wave(900, 2, x-0.2)
		}, GestureNod},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, at := feed(NewGestureDetector(), c.dur, c.f)
			if got != c.want {
				t.Fatalf("got %v at %v, want %v", got, at, c.want)
			}
			if got != GestureNone && at > 1500*time.Millisecond+c.dur/4 {
				t.Errorf("recognised late: %v", at)
			}
		})
	}
}

func TestGestureDetectorResets(t *testing.T) {
	det := NewGestureDetector()
	if g, _ := feed(det, 2*time.Second, func(x float64) (float64, float64) { return 0, wave(900, 2, x) }); g != GestureNod {
		t.Fatalf("first: %v", g)
	}
	// After a gesture the detector starts over: one swing is not a gesture.
	later := epoch.Add(time.Minute)
	if g, _ := feedAt(det, later, 400*time.Millisecond, func(x float64) (float64, float64) { return wave(1000, 2, x), 0 }); g != GestureNone {
		t.Fatalf("right after reset: %v", g)
	}
	if g, _ := feedAt(det, later.Add(time.Second), 2*time.Second, func(x float64) (float64, float64) { return wave(1000, 2, x), 0 }); g != GestureShake {
		t.Fatalf("second: %v", g)
	}
}
