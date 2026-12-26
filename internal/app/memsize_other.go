//go:build !windows && !linux && !darwin

package app

import "time"

// trimGap is how long other systems wait between idle memory checks.
const trimGap = 15 * time.Second

func workingSet() uint64 { return 0 }

func trimWorkingSetTo(uint64) bool { return false }
