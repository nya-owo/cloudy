//go:build !windows

package app

// trimWorkingSet hands back the pages the app has stopped touching: on
// Windows only, where it is what the app is charged for.
func trimWorkingSet() {}

// workingSet is how much memory the app is charged for: on Windows only.
func workingSet() uint64 { return 0 }
