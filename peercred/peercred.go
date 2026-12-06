// Package peercred names the process on the other end of a unix socket from
// the kernel, never from anything the peer says: UID reads its uid
// (SO_PEERCRED on Linux, LOCAL_PEERCRED on macOS) and Login its login.
//
// Reading a peer on macOS doesn't make a tool's shared mode work there: a
// tool that serves a whole workspace only on Linux keeps its own flag for it.
package peercred

import (
	"net"
	"os/user"
	"strconv"
)

// Login is the login of conn's peer, and whether it is root. uid 0 is "root"
// without a lookup.
func Login(conn net.Conn) (login string, root bool, err error) {
	uid, err := UID(conn)
	if err != nil {
		return "", false, err
	}
	return loginOf(uid)
}

// loginOf is uid's login, and whether it is root.
func loginOf(uid uint32) (string, bool, error) {
	if uid == 0 {
		return "root", true, nil
	}
	u, err := user.LookupId(strconv.FormatUint(uint64(uid), 10))
	if err != nil {
		return "", false, err
	}
	return u.Username, false, nil
}
