package core

import (
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/aap"
)

// Head tracking. Current firmware streams samples on aap.StartHeadTracking;
// older firmware only on the legacy request, which SyncPods sends when no
// sample has come within headFallbackAfter of asking.
const headFallbackAfter = 2 * time.Second

// headStopGrace: samples this soon after a stop were on their way already,
// and don't mean the AirPods kept streaming.
const headStopGrace = 2 * time.Second

// startHeadLocked asks the AirPods for head tracking samples.
func (e *Engine) startHeadLocked(c *aap.Client) {
	asked := time.Now()
	e.headAsked = asked
	e.enqueue(func() { _ = c.Send(aap.StartHeadTracking()) })
	time.AfterFunc(headFallbackAfter, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if !e.headAsked.Equal(asked) || e.dev == nil || !e.dev.HeadTracking || !e.lastHead.Before(asked) ||
			e.session == nil || e.session.client != c {
			return
		}
		e.headLegacy = true
		e.log.Info("no head tracking samples, trying the older request")
		e.enqueue(func() { _ = c.Send(aap.StartHeadTrackingLegacy()) })
	})
}

// stopHeadLocked stops the samples, whichever request started them.
func (e *Engine) stopHeadLocked(c *aap.Client) {
	legacy := e.headLegacy
	e.headAsked, e.headLegacy, e.headStopped = time.Time{}, false, time.Now()
	e.enqueue(func() {
		_ = c.Send(aap.StopHeadTracking())
		if legacy {
			_ = c.Send(aap.StopHeadTrackingLegacy())
		}
	})
}
