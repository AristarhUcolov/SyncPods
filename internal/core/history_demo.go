package core

import (
	"math"
	"time"
)

// demoHistory makes up a week of plausible use for demo mode: three
// listening sessions a day, recharging in the closed case between them.
// Like real history it has no samples while the case is closed.
func demoHistory(now time.Time, productID uint16) *deviceHistory {
	d := &deviceHistory{ProductID: productID}
	type session struct{ start, length time.Duration }
	sessions := []session{
		{7*time.Hour + 40*time.Minute, 70 * time.Minute},
		{12*time.Hour + 30*time.Minute, 85 * time.Minute},
		{18*time.Hour + 50*time.Minute, 150 * time.Minute},
	}
	const step = 5 * time.Minute
	l, r, c := 100.0, 100.0, 85.0
	var lastEnd time.Time
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	add := func(t time.Time, l, r, c float64, flags int) {
		lvl := func(v float64) int { return int(math.Round(math.Max(0, math.Min(100, v)))) }
		cl := -1
		if c >= 0 {
			cl = lvl(c)
		}
		d.Samples = append(d.Samples, histSample{T: t.Unix(), L: lvl(l), R: lvl(r), C: cl, S: -1, F: flags})
	}
	for day := -7; day <= 0; day++ {
		base := midnight.AddDate(0, 0, day)
		for i, s := range sessions {
			start := base.Add(s.start)
			if !start.Before(now) {
				return d
			}
			if !lastEnd.IsZero() {
				// Recharged in the case since the last session; the case
				// itself is charged on the cable overnight.
				hours := start.Sub(lastEnd).Hours()
				before := l + r
				l, r = math.Min(100, l+hours*60), math.Min(100, r+hours*60)
				c -= (l + r - before) * 0.3
				if i == 0 {
					c = 100
				}
			}
			// Each day drains a little differently.
			drainL := 13.5 + float64((day+9)%3)
			drainR := drainL + 1.5
			worn := hfEarKnown | hfLeftInEar | hfRightInEar
			t := start
			for end := start.Add(s.length); !t.After(end) && t.Before(now); t = t.Add(step) {
				add(t, l, r, -1, worn)
				l -= drainL * step.Hours()
				r -= drainR * step.Hours()
			}
			if !t.Before(now) {
				return d // still listening
			}
			// Back in the case, lid open for a moment: charging starts.
			add(t, l, r, c, hfEarKnown|hfLeftCharging|hfRightCharging)
			lastEnd = t
		}
	}
	return d
}
