package peercred

import (
	"io"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"testing"
)

func skipUnsupported(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("reading a socket peer needs Linux or macOS")
	}
}

// dial connects to a unix socket in a temp folder and returns the client's
// end, the server's end and the listener's cleanup done.
func dial(t *testing.T) (client, server net.Conn) {
	t.Helper()
	// A short folder: a socket path is limited to about 100 bytes.
	dir, err := os.MkdirTemp("", "pc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	ln, err := net.Listen("unix", filepath.Join(dir, "s"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	got := make(chan net.Conn, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			close(got)
			return
		}
		got <- c
	}()
	client, err = net.Dial("unix", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	server, ok := <-got
	if !ok {
		t.Fatal("accept failed")
	}
	t.Cleanup(func() { _ = server.Close() })
	return client, server
}

// Both ends of a socket this process made name this process's uid.
func TestUIDIsTheConnectingUser(t *testing.T) {
	skipUnsupported(t)
	client, server := dial(t)
	go func() { _, _ = io.Copy(io.Discard, server) }()
	for name, c := range map[string]net.Conn{"client": client, "server": server} {
		uid, err := UID(c)
		if err != nil || int(uid) != os.Getuid() {
			t.Fatalf("%s: peer %d, %v; want %d", name, uid, err, os.Getuid())
		}
	}
}

func TestLoginIsTheConnectingUser(t *testing.T) {
	skipUnsupported(t)
	_, server := dial(t)
	got, root, err := Login(server)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	if got != me.Username || root != (me.Uid == "0") {
		t.Fatalf("Login = %q, %v; want %q, %v", got, root, me.Username, me.Uid == "0")
	}
}

// uid 0 is root without a lookup.
func TestUIDZeroIsRoot(t *testing.T) {
	got, root, err := loginOf(0)
	if err != nil || got != "root" || !root {
		t.Fatalf("loginOf(0) = %q, %v, %v; want root, true", got, root, err)
	}
}

func TestAConnectionThatIsNoSocketHasNoPeer(t *testing.T) {
	if _, err := UID(nil); err == nil {
		t.Error("UID(nil): no error")
	}
	if _, _, err := Login(nil); err == nil {
		t.Error("Login(nil): no error")
	}
	a, b := net.Pipe()
	defer func() { _ = a.Close(); _ = b.Close() }()
	if _, err := UID(a); err == nil {
		t.Error("UID(pipe): no error")
	}
}
