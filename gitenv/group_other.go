//go:build !unix

package gitenv

import "os/exec"

// ownGroup leaves cmd as it is: with no process groups, its context ending
// kills git alone.
func ownGroup(*exec.Cmd) {}
