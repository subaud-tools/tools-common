//go:build !linux && !darwin

package peercred

import (
	"errors"
	"net"
)

// UID can't read a socket's peer here.
func UID(net.Conn) (uint32, error) {
	return 0, errors.New("peer: reading a socket peer needs Linux (SO_PEERCRED) or macOS (LOCAL_PEERCRED)")
}
