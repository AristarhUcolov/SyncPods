package demo

import (
	"context"
	"fmt"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// driverSim is the Windows driver setup, simulated: nothing on the computer
// changes. The demo starts with the driver installed, so the controls work.
type driverSim struct {
	secureBoot string // "on" or "off"
	testSign   bool   // test mode is set, from the next start
	testMode   bool   // Windows started in test mode
	installed  bool
}

func newDriverSim() driverSim {
	return driverSim{secureBoot: "off", testSign: true, testMode: true, installed: true}
}

// boot is a restart: test mode follows the setting, unless Secure Boot is on.
func (d *driverSim) boot() { d.testMode = d.testSign && d.secureBoot != "on" }

// works: Windows runs the driver.
func (d *driverSim) works() bool { return d.installed && d.testMode }

// DriverStatus implements platform.DriverSetup.
func (b *Backend) DriverStatus() platform.DriverStatus {
	b.mu.Lock()
	defer b.mu.Unlock()
	d := b.drv
	st := platform.DriverStatus{Bundled: true, SecureBoot: d.secureBoot, TestMode: d.testMode,
		Installed: d.installed, Paired: true}
	if d.installed && !d.testMode {
		st.Problem = 52
	}
	switch next := d.testSign && d.secureBoot != "on"; {
	case next && !d.testMode:
		st.Restart = "testmode-on"
	case !next && d.testMode:
		st.Restart = "testmode-off"
	}
	return st
}

// DriverAction implements platform.DriverSetup.
func (b *Backend) DriverAction(ctx context.Context, step string) error {
	select {
	case <-time.After(b.DriverDelay): // the permission prompt and the work
	case <-ctx.Done():
		return ctx.Err()
	}
	b.mu.Lock()
	d := &b.drv
	var err error
	switch step {
	case platform.DriverFirmware:
		// The user switches Secure Boot in the UEFI settings, then Windows
		// starts again.
		if d.secureBoot == "on" {
			d.secureBoot = "off"
		} else {
			d.secureBoot = "on"
		}
		d.boot()
	case platform.DriverRestart:
		d.boot()
	case platform.DriverTestMode:
		if d.secureBoot == "on" {
			err = &platform.DriverError{Code: "secure-boot", Detail: "Secure Boot is on"}
		} else {
			d.testSign = true
		}
	case platform.DriverInstall:
		if d.testMode {
			d.installed = true
		} else {
			err = &platform.DriverError{Code: "test-mode", Detail: "Windows did not start in test mode"}
		}
	case platform.DriverRemove:
		d.installed = false
		if d.secureBoot != "on" {
			d.testSign = false
		}
	default:
		err = fmt.Errorf("unknown driver setup step %q", step)
	}
	b.mu.Unlock()
	b.emit(platform.CapsChanged{})
	return err
}
