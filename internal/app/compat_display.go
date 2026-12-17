package app

import (
	"os"
	"runtime"
)

// compatDisplayEnv is what the framework reads, as it makes a window's
// swap chain, to present it the older way (mygo device.BitBltPresentation).
const compatDisplayEnv = "MYGO_D3D_COMPAT"

// applyCompatDisplay asks the framework for the older presentation if s
// has it on, before any window is made: on the environment, as the
// workaround for #306 was given before there was a setting, and leaving a
// value the listener set there themselves as it is.
func applyCompatDisplay(s settings) {
	if runtime.GOOS != "windows" || !s.CompatDisplay {
		return
	}
	if _, set := os.LookupEnv(compatDisplayEnv); !set {
		os.Setenv(compatDisplayEnv, "1")
	}
}
