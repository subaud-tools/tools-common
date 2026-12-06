//go:build darwin

package peercred

import (
	"errors"
	"net"
	"syscall"
	"unsafe"
)

// xucred is the kernel's struct xucred (sys/ucred.h).
type xucred struct {
	Version uint32
	UID     uint32
	Ngroups int16
	Groups  [16]uint32
}

// UID is the uid of the process on the other end of conn, from the kernel
// (LOCAL_PEERCRED).
func UID(conn net.Conn) (uint32, error) {
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return 0, errors.New("peer: not a unix socket connection")
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return 0, err
	}
	const solLocal, localPeerCred = 0, 1
	var cred xucred
	var errno syscall.Errno
	if err := raw.Control(func(fd uintptr) {
		n := uint32(unsafe.Sizeof(cred))
		_, _, errno = syscall.Syscall6(syscall.SYS_GETSOCKOPT, fd, solLocal, localPeerCred,
			uintptr(unsafe.Pointer(&cred)), uintptr(unsafe.Pointer(&n)), 0) //nolint:gosec // G103: getsockopt fills cred
	}); err != nil {
		return 0, err
	}
	if errno != 0 {
		return 0, errno
	}
	return cred.UID, nil
}
