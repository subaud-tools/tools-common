//go:build darwin

package pageserve

import (
	"encoding/binary"
	"fmt"
	"syscall"
	"unsafe"
)

// processStart is when pid started, to the microsecond, as the kernel
// recorded it then (sysctl kern.proc.pid, readable for any user's process);
// "" when it can't be read.
func processStart(pid int) string {
	const ctlKern, kernProc, kernProcPID = 1, 14, 1
	mib := [4]int32{ctlKern, kernProc, kernProcPID, int32(pid)} //nolint:gosec // G115: a pid fits
	// struct kinfo_proc (sys/sysctl.h): 648 bytes, p_starttime (a timeval)
	// first and p_pid at 40.
	var kp [648]byte
	n := unsafe.Sizeof(kp)
	_, _, errno := syscall.Syscall6(syscall.SYS___SYSCTL, uintptr(unsafe.Pointer(&mib)), uintptr(len(mib)), //nolint:gosec // G103: sysctl reads mib
		uintptr(unsafe.Pointer(&kp)), uintptr(unsafe.Pointer(&n)), 0, 0) //nolint:gosec // G103: sysctl fills kp
	if errno != 0 || n != unsafe.Sizeof(kp) || binary.LittleEndian.Uint32(kp[40:]) != uint32(pid) { //nolint:gosec // G115: a pid fits
		return ""
	}
	return fmt.Sprintf("%d.%06d", binary.LittleEndian.Uint64(kp[0:]), binary.LittleEndian.Uint32(kp[8:]))
}
