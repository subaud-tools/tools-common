//go:build !linux && !darwin

package pageserve

// processStart can't read a process's start here.
func processStart(int) string { return "" }
