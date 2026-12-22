package core

import (
	"errors"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// DriverState is the driver setup of platforms whose control channel needs
// a driver (Windows): Settings → SyncPods driver.
type DriverState struct {
	platform.DriverStatus
	// Busy is the step running now.
	Busy string `json:"busy,omitempty"`
	// Done is the last step that finished; Error is its error code when it
	// failed ("cancelled", or a platform.DriverError code), Detail says more.
	Done   string `json:"done,omitempty"`
	Error  string `json:"error,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// refreshDriver reads the driver status again.
func (e *Engine) refreshDriver() {
	ds, ok := e.backend.(platform.DriverSetup)
	if !ok {
		return
	}
	st := ds.DriverStatus()
	e.mu.Lock()
	changed := e.driver == nil || e.driver.DriverStatus != st
	if e.driver == nil {
		e.driver = &DriverState{}
	}
	e.driver.DriverStatus = st
	e.mu.Unlock()
	if changed {
		e.changed()
	}
}

// driverStep runs a step of the driver setup in the background; the state
// shows how it goes.
func (e *Engine) driverStep(step string) error {
	ds, ok := e.backend.(platform.DriverSetup)
	if !ok {
		return platform.ErrNotSupported
	}
	switch step {
	case platform.DriverFirmware, platform.DriverTestMode, platform.DriverInstall, platform.DriverRemove, platform.DriverRestart:
	default:
		return cmdErr("invalid", "unknown driver setup step %q", step)
	}
	// Installing or removing the driver replaces it under the open control
	// channel, which Windows would put off until a restart: close it first.
	hold := step == platform.DriverInstall || step == platform.DriverRemove
	e.mu.Lock()
	if e.driver == nil {
		e.driver = &DriverState{}
	}
	if e.driver.Busy != "" {
		e.mu.Unlock()
		return cmdErr("busy", "the driver setup is busy")
	}
	e.driver.Busy, e.driver.Done, e.driver.Error, e.driver.Detail = step, "", "", ""
	if hold {
		e.driverHold = true
		if e.session != nil {
			e.stopAAPLocked()
			if e.dev != nil {
				e.dev.AAP, e.dev.AAPError = AAPUnavailable, ""
			}
		}
	}
	ctx := e.ctx
	e.mu.Unlock()
	e.changed()

	go func() {
		err := ds.DriverAction(ctx, step)
		var code, detail string
		var de *platform.DriverError
		switch {
		case err == nil:
			e.log.Info("driver setup step done", "step", step)
		case errors.Is(err, platform.ErrCancelled):
			code = "cancelled"
		case errors.As(err, &de):
			code, detail = de.Code, de.Detail
		default:
			code, detail = "failed", err.Error()
		}
		if code != "" && code != "cancelled" {
			e.log.Warn("driver setup step failed", "step", step, "err", err)
		}
		e.mu.Lock()
		e.driver.Busy, e.driver.Done, e.driver.Error, e.driver.Detail = "", step, code, detail
		if hold {
			e.driverHold = false
			// Open the channel again if the driver serves the AirPods.
			if d := e.dev; d != nil && d.Connected && d.AAP == AAPUnavailable {
				if c, ok := e.classic[d.Address]; ok {
					e.startAAPIfPossibleLocked(c)
				}
			}
		}
		e.mu.Unlock()
		e.refreshDriver()
		e.changed()
	}()
	return nil
}
