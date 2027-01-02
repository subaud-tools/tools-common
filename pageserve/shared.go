package pageserve

// The shared channel: one process per tool per person that listens on a unix
// socket and runs one session per connection, instead of one `<tool> channel`
// process per session. `<tool> channel --shared` finds it, or starts it, and
// prints the socket's path; channels.tools then connects, sends the session's
// hello as its first line and speaks MCP on the connection as it would on a
// stdio channel's pipes.
//
// The process is started by whichever session first asked, so nothing in it
// may take a session's identity from the process: its environment loses the
// variables harness.FromEnv and WhereFrom read, it runs in the state dir, and
// each session's Identity comes from its hello alone.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	tools "github.com/subaud-tools/tools-common"
)

// Hello is the first line a session sends the shared channel: who it is, so
// the session it runs is that session's. Session and CWD are required.
type Hello struct {
	Session  string `json:"session"`
	CWD      string `json:"cwd"`
	Harness  string `json:"harness"`
	PID      int    `json:"pid"`
	Tmux     string `json:"tmux"`      // the session's $TMUX
	TmuxPane string `json:"tmux_pane"` // the session's $TMUX_PANE
}

// Identity is the session h names, built as FromEnv builds one from a
// process: Label is the harness and the folder's name, Where is read from
// the session's tmux variables. A hello without a session or an absolute
// folder names none.
func (h Hello) Identity() (Identity, error) {
	if h.Session == "" || h.CWD == "" {
		return Identity{}, errors.New("hello without session or cwd")
	}
	if !filepath.IsAbs(h.CWD) {
		return Identity{}, fmt.Errorf("hello's cwd %q is not absolute", h.CWD)
	}
	cwd := filepath.Clean(h.CWD)
	harness := h.Harness
	if harness == "" {
		harness = "pi"
	}
	env := map[string]string{"TMUX": h.Tmux, "TMUX_PANE": h.TmuxPane}
	id := Identity{Session: h.Session, Harness: harness, Label: harness + " · " + filepath.Base(cwd), CWD: cwd, PID: h.PID,
		Where: WhereFrom(func(k string) string { return env[k] })}
	if h.PID > 0 {
		id.Started, _ = ProcessStarted(h.PID)
	}
	return id, nil
}

// ProcessStarted is when process pid started, to the second, as ps reads it
// on macOS and Linux (`ps -o lstart=`, run with LC_ALL=C and TZ=UTC so no
// locale or time zone, DST included, changes its words or clock); ok is
// false when no such process runs or ps can't say. A pid and its start
// time name one process: a reused pid has another.
func ProcessStarted(pid int) (time.Time, bool) {
	cmd := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid))
	cmd.Env = append(os.Environ(), "LC_ALL=C", "TZ=UTC")
	out, err := cmd.Output()
	if err != nil {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("Mon Jan 2 15:04:05 2006", strings.Join(strings.Fields(string(out)), " "), time.UTC)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// SessionRunner runs one session on its connection until r ends: r and w
// carry the lines after the hello. A pageserve tool's is a Channel's Run; a
// tool with its own MCP server (imprint, muster) runs that.
type SessionRunner func(ctx context.Context, id Identity, r io.Reader, w io.Writer) error

// SharedChannel is one tool's shared channel: where it lives, how its binary
// runs it, and what it runs for each session.
type SharedChannel struct {
	Tool string // names it in errors and logs
	// State names the state dir that holds channel.sock, channel.lock and
	// channel.log: tools.StateDir(State). "": Tool. muster's is
	// muster-channel, since its own state dir may be shared and not the
	// person's to write.
	State string
	// Args run the shared channel in the foreground from the tool's binary
	// (channel --shared --foreground): what Ensure starts, detached.
	Args []string
	// Run runs each session.
	Run SessionRunner
	// Log gets the shared channel's own lines (stderr in the foreground,
	// which Ensure points at channel.log).
	Log io.Writer
	// Exe is the binary to watch: once an install replaces it, the shared
	// channel stops accepting, lets each session's call in flight finish,
	// and exits. "": not watched.
	Exe string
	// HoldFor is how long, at most, a session that Hold holds keeps its
	// connection once Exe is replaced: until each of its holds is released
	// or HoldFor has passed, whichever comes first. 0: a hold keeps nothing.
	HoldFor time.Duration
}

// holds are one connection's holds on a drain.
type holds struct {
	mu       sync.Mutex
	n        int
	draining bool
	free     chan struct{} // closed once draining with no hold left
}

type holdsKey struct{}

// Hold keeps the connection ctx's session runs on open, both ways, through a
// shared channel's drain after its binary is replaced, until release is
// called (or the channel's HoldFor passes): what a session takes for work
// that outlives a call, such as a job whose progress it sends. ok is false
// once the drain began: start no such work. Outside a SharedChannel with a
// HoldFor, release does nothing and ok is true.
func Hold(ctx context.Context) (release func(), ok bool) {
	h, _ := ctx.Value(holdsKey{}).(*holds)
	if h == nil {
		return func() {}, true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.draining {
		return func() {}, false
	}
	h.n++
	var once sync.Once
	return func() {
		once.Do(func() {
			h.mu.Lock()
			h.n--
			h.freed()
			h.mu.Unlock()
		})
	}, true
}

// drain refuses new holds and returns a channel closed once none is left.
// Calling it again changes nothing.
func (h *holds) drain() <-chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.draining = true
	h.freed()
	return h.free
}

func (h *holds) freed() {
	if h.draining && h.n == 0 {
		select {
		case <-h.free:
		default:
			close(h.free)
		}
	}
}

// sharedEnv is what a session's environment says about it: the shared
// channel's own process starts without it.
var sharedEnv = []string{"AGENT_SESSION_ID", "AGENT_SESSION_CHILD", "CLAUDE_CODE_SESSION_ID", "TMUX", "TMUX_PANE"}

// helloWait bounds how long a connection may take to send its hello.
const helloWait = 10 * time.Second

func (s SharedChannel) dir() string {
	if s.State != "" {
		return tools.StateDir(s.State)
	}
	return tools.StateDir(s.Tool)
}

// Socket is the path the shared channel listens on.
func (s SharedChannel) Socket() string { return filepath.Join(s.dir(), "channel.sock") }

// SharedSocket is tool's shared channel's socket when its state dir is the
// tool's own.
func SharedSocket(tool string) string { return SharedChannel{Tool: tool}.Socket() }

func (s SharedChannel) logf(format string, args ...any) {
	if s.Log != nil {
		_, _ = fmt.Fprintf(s.Log, "%s channel --shared: %s\n", s.Tool, fmt.Sprintf(format, args...))
	}
}

// answers says whether a shared channel accepts connections on sock.
func answers(sock string) bool {
	conn, err := net.DialTimeout("unix", sock, time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// Ensure returns the socket of the shared channel, starting it from exe when
// none answers there. Two sessions starting at once start one: the start is
// made under channel.lock, looking again once it is held.
func (s SharedChannel) Ensure(exe string) (string, error) {
	sock := s.Socket()
	if answers(sock) {
		return sock, nil
	}
	dir := s.dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	unlock, err := lockFile(filepath.Join(dir, "channel.lock"))
	if err != nil {
		return "", err
	}
	defer unlock()
	if answers(sock) {
		return sock, nil
	}
	return sock, s.start(exe, sock)
}

// start runs exe with s.Args in a session of its own, as Process.Start runs
// serve: in the state dir, without the starting session's identity in its
// environment, its stdio on channel.log (never the caller's, whose stdout a
// client reads to its end), and waits until it answers on sock.
func (s SharedChannel) start(exe, sock string) error {
	if exe == "" {
		return fmt.Errorf("can't find the %s binary to start the shared channel", s.Tool)
	}
	dir := s.dir()
	logPath := filepath.Join(dir, "channel.log")
	logf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = logf.Close() }()
	cmd := exec.Command(exe, s.Args...)
	cmd.Dir = dir
	cmd.Env = withoutSession(os.Environ())
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	pid := cmd.Process.Pid
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	for i := 0; i < 100; i++ {
		if answers(sock) {
			return nil
		}
		select {
		case <-exited:
			if answers(sock) {
				return nil
			}
			return fmt.Errorf("%s shared channel (pid %d) exited before it answered; see %s", s.Tool, pid, logPath)
		case <-time.After(100 * time.Millisecond):
		}
	}
	return fmt.Errorf("%s shared channel (pid %d) didn't answer on %s; see %s", s.Tool, pid, sock, logPath)
}

// withoutSession is env without the variables that name a session.
func withoutSession(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if !contains(sharedEnv, k) {
			out = append(out, kv)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// Listen listens on the socket, mode 0600. A socket file nothing answers on
// is a dead channel's and is removed; one that answers is a live channel's,
// and Listen refuses.
func (s SharedChannel) Listen() (net.Listener, error) {
	sock := s.Socket()
	if err := os.MkdirAll(filepath.Dir(sock), 0o700); err != nil {
		return nil, err
	}
	if answers(sock) {
		return nil, fmt.Errorf("a %s shared channel already answers on %s", s.Tool, sock)
	}
	if err := os.Remove(sock); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	old := syscall.Umask(0o177)
	ln, err := net.Listen("unix", sock)
	syscall.Umask(old)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(sock, 0o600); err != nil {
		_ = ln.Close()
		return nil, err
	}
	return ln, nil
}

// Foreground is the shared channel's process: it listens and serves until ctx
// ends or its binary is replaced.
func (s SharedChannel) Foreground(ctx context.Context) error {
	ln, err := s.Listen()
	if err != nil {
		return err
	}
	defer func() { _ = ln.Close() }()
	s.logf("listening on %s (pid %d)", s.Socket(), os.Getpid())
	return s.Serve(ctx, ln)
}

// Serve runs a session for each connection on ln until ctx ends or s.Exe is
// replaced. Either way it stops accepting (closing ln, which removes the
// socket), ends each connection's input so the session finishes the call in
// flight and returns, and waits for them. Once s.Exe is replaced, a
// connection whose session holds it (Hold) keeps its input until its holds
// are released or s.HoldFor has passed.
func (s SharedChannel) Serve(ctx context.Context, ln net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := make(chan struct{})
	var drained atomic.Bool // the binary was replaced, and holds keep sessions
	var wg sync.WaitGroup
	var mu sync.Mutex
	conns := map[net.Conn]*holds{}
	go func() {
		select {
		case <-ctx.Done():
		case <-s.replaced(ctx):
			if s.HoldFor > 0 {
				drained.Store(true)
				mu.Lock()
				for _, h := range conns { // no new hold from here on
					h.drain()
				}
				mu.Unlock()
				s.logf("a new %s binary is installed; finishing the sessions' calls and held work, and exiting", s.Tool)
			} else {
				s.logf("a new %s binary is installed; finishing the sessions' calls and exiting", s.Tool)
			}
		}
		close(stop)
		_ = ln.Close()
	}()
	var acceptErr error
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-stop:
			default:
				acceptErr = err
			}
			break
		}
		h := &holds{free: make(chan struct{})}
		mu.Lock()
		conns[conn] = h
		mu.Unlock()
		wg.Add(1)
		go func() {
			defer wg.Done()
			sctx := ctx
			if s.HoldFor > 0 {
				sctx = context.WithValue(ctx, holdsKey{}, h)
			}
			s.session(sctx, conn)
			mu.Lock()
			delete(conns, conn)
			mu.Unlock()
		}()
	}
	held := make(chan struct{}) // closed once HoldFor has passed
	defer time.AfterFunc(s.HoldFor, func() { close(held) }).Stop()
	mu.Lock()
	for conn, h := range conns {
		if !drained.Load() {
			endInput(conn)
			continue
		}
		free := h.drain()
		go func() {
			select {
			case <-free:
			case <-held:
			case <-ctx.Done():
			}
			endInput(conn)
		}()
	}
	mu.Unlock()
	wg.Wait()
	return acceptErr
}

// endInput ends conn's input, so its session finishes the call in flight and
// returns.
func endInput(conn net.Conn) {
	if cr, ok := conn.(interface{ CloseRead() error }); ok {
		_ = cr.CloseRead()
	} else {
		_ = conn.Close()
	}
}

// replaced closes once s.Exe is replaced by an install, by the check serve's
// stale mark makes; never when s.Exe is "".
func (s SharedChannel) replaced(ctx context.Context) <-chan struct{} {
	done := make(chan struct{})
	if s.Exe == "" {
		return done
	}
	was, err := os.Stat(s.Exe)
	if err != nil {
		s.logf("not watching %s: %v", s.Exe, err)
		return done
	}
	go func() {
		t := time.NewTicker(staleEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if now, err := os.Stat(s.Exe); err == nil && replacedBy(was, now) {
					close(done)
					return
				}
			}
		}
	}()
	return done
}

// session reads conn's hello and runs its session on the rest of conn,
// closing conn when it returns. A connection that closes before sending
// anything (a look to see whether the channel answers) is not logged.
func (s SharedChannel) session(ctx context.Context, conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetReadDeadline(time.Now().Add(helloWait))
	br := bufio.NewReaderSize(conn, 64<<10)
	line, err := br.ReadSlice('\n')
	if err != nil {
		if len(line) > 0 || !errors.Is(err, io.EOF) {
			s.logf("closed a connection with no hello: %v", err)
		}
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	var h Hello
	if err := json.Unmarshal(line, &h); err != nil {
		s.logf("closed a connection: hello is not JSON: %v", err)
		return
	}
	id, err := h.Identity()
	if err != nil {
		s.logf("closed a connection: %v", err)
		return
	}
	if err := s.Run(ctx, id, br, conn); err != nil && !errors.Is(err, net.ErrClosed) {
		s.logf("session %s: %v", id.Session, err)
	}
}

// sessionLog prefixes each line a session's channel logs with its session,
// so the shared log tells sessions apart.
type sessionLog struct {
	w       io.Writer
	session string
}

func (l sessionLog) Write(p []byte) (int, error) {
	if _, err := fmt.Fprintf(l.w, "[%s] %s", l.session, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// runSession is the SessionRunner `<tool> channel --shared` serves: a Channel
// for the session's Identity, on client, logging to log, inside c.Around
// when set. It is never serve-only: only pi connects to a shared channel,
// and it takes its own Sends.
func (c Commands) runSession(client *Client, log io.Writer) SessionRunner {
	return func(ctx context.Context, id Identity, r io.Reader, w io.Writer) error {
		ch := New(c.Spec, id, client)
		defer ch.Server.Close() // its emitter would hold the Channel for the process's life
		ch.Log = sessionLog{log, id.Session}
		run := func() error { return ch.Run(ctx, r, w) }
		if c.Around != nil {
			return c.Around(ctx, ch, run)
		}
		return run()
	}
}

// shared is the tool's shared channel, run by `<tool> channel --shared`.
func (c Commands) shared(errw io.Writer) SharedChannel {
	return SharedChannel{Tool: c.tool(), Args: []string{"channel", "--shared", "--foreground"},
		Run: c.runSession(c.client(), errw), Log: errw}
}
