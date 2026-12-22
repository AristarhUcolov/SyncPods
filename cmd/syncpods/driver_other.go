//go:build !windows

package main

import (
	"fmt"
	"os"
)

// runDriverStep: only Windows needs a driver.
func runDriverStep(step, log string) int {
	fmt.Fprintln(os.Stderr, "the driver setup is for Windows")
	return 2
}
