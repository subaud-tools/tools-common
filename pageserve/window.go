package pageserve

// The session's Chrome window: a session running in tmux has a terminal and,
// through cast, a Chrome window holding its split page (splitpage: the terminal
// on the left, its tabs on the right), and a page it opens goes there as a tab.
// Moved from diazo's internal/serve/terminal.go and internal/channel/tools.go,
// with the plan's owner as a Where. Anything in cast is used as it is.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	tools "github.com/subaud-tools/tools-common"
	"github.com/subaud-tools/tools-common/localweb"
)

// Where is where a session runs in tmux. It is zero outside tmux. A tool's
// route that takes it from its channel embeds it in the body it decodes.
// Session is the tmux session's name, which a tool's serve may resolve and keep
// beside the pane; the channel never sets it.
type Where struct {
	Socket  string `json:"tmux_socket,omitempty"`
	Pane    string `json:"tmux_pane,omitempty"`
	Session string `json:"tmux_session,omitempty"`
}

// WhereFrom reads a session's Where from its environment: the socket's path is
// TMUX up to its first comma, the pane TMUX_PANE. It is zero unless both are
// there.
func WhereFrom(getenv func(string) string) Where {
	socket, _, _ := strings.Cut(getenv("TMUX"), ",")
	pane := getenv("TMUX_PANE")
	if socket == "" || pane == "" {
		return Where{}
	}
	return Where{Socket: socket, Pane: pane}
}

// Into adds w to the body of a call to serve, and nothing outside tmux, so a
// serve that predates the fields still takes the call.
func (w Where) Into(body map[string]any) {
	if w != (Where{}) {
		body["tmux_socket"], body["tmux_pane"] = w.Socket, w.Pane
	}
}

// TerminalState is where a session's tmux session stands, as cast terminal
// reads it: a terminal attached, running with none, or gone.
type TerminalState string

const (
	TerminalAttached TerminalState = "attached"
	TerminalDetached TerminalState = "detached"
	TerminalEnded    TerminalState = "ended"
)

// Values lists the states, for the wire's union.
func (TerminalState) Values() []string {
	return []string{string(TerminalAttached), string(TerminalDetached), string(TerminalEnded)}
}

// Terminal is cast terminal's answer for a session. Window says the session has
// a Chrome window, whichever terminal shows it; Chrome says that window's page
// is the view that shows it.
type Terminal struct {
	State   TerminalState `json:"state"`
	Session string        `json:"session,omitempty"`
	Chrome  bool          `json:"chrome,omitempty"`
	Window  bool          `json:"window,omitempty"`
	// Agent is true when the session's main pane is alive and runs its agent
	// (pi or Claude Code), as cast terminal --json reports it from cast's next
	// release.
	Agent bool `json:"agent,omitempty"`
}

// How long cast may take to read a state, and to show or open a terminal
// (opening waits for the new window to attach).
const (
	terminalRead = 5 * time.Second
	terminalGo   = 30 * time.Second
)

// Proj runs cast with args and returns its stdout, with stderr added when it
// fails, and its exit code; err when it could not run at all. A test replaces it
// (a tool's too, for its own routes on these calls).
var Proj = func(ctx context.Context, args ...string) ([]byte, int, error) {
	out, err := exec.CommandContext(ctx, tools.CastName, args...).Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return append(out, ee.Stderr...), ee.ExitCode(), nil
	}
	if err != nil {
		return out, -1, err
	}
	return out, 0, nil
}

// TerminalOf runs cast terminal for the session at w. It is nil, with no error,
// outside tmux, which a w missing its socket or its pane is too; an error says
// why cast gave no state.
func TerminalOf(w Where) (*Terminal, error) { return terminal(w, false) }

// TerminalGo is TerminalOf with --go: cast shows the session in a terminal, or
// opens one, and this is the state after it.
func TerminalGo(w Where) (*Terminal, error) { return terminal(w, true) }

func terminal(w Where, goTo bool) (*Terminal, error) {
	if !w.Known() {
		return nil, nil
	}
	limit := terminalRead
	args := []string{"terminal", "--socket", w.Socket, "--pane", w.Pane}
	if w.Session != "" {
		args = append(args, "--session", w.Session)
	}
	if goTo {
		limit = terminalGo
		args = append(args, "--go")
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	out, code, err := Proj(ctx, append(args, "--json")...)
	switch {
	case err != nil:
		return nil, err
	case code != 0:
		return nil, fmt.Errorf("cast terminal exited %d: %s", code, strings.TrimSpace(string(out)))
	}
	var t Terminal
	if err := json.Unmarshal(out, &t); err != nil {
		return nil, fmt.Errorf("cast terminal: %w", err)
	}
	if !slices.Contains(t.State.Values(), string(t.State)) {
		return nil, fmt.Errorf("cast terminal: unknown state %q", t.State)
	}
	return &t, nil
}

// ErrNotInTmux is Window's answer for a session whose socket or pane isn't
// known: it isn't in tmux, so it has no window.
var ErrNotInTmux = errors.New("the session isn't in tmux")

// Known says both the socket and the pane are set: a session outside tmux, or
// one whose location was only half recorded, has no window.
func (w Where) Known() bool { return w.Socket != "" && w.Pane != "" }

// Window runs cast window for the session at w, which opens the session's Chrome
// window or brings it forward, and opens url as a tab of the session's split
// page, beside the terminal; with keepView a terminal showing the session
// elsewhere keeps it. cast refuses a url that isn't one of our pages on
// 127.0.0.1. An error carries what cast said.
func Window(w Where, url string, keepView bool) error {
	if !w.Known() {
		return ErrNotInTmux
	}
	ctx, cancel := context.WithTimeout(context.Background(), terminalGo)
	defer cancel()
	args := []string{"window", "--socket", w.Socket, "--pane", w.Pane, "--right", url}
	if keepView {
		args = append(args, "--keep-view")
	}
	out, code, err := Proj(ctx, append(args, "--json")...)
	switch {
	case err != nil:
		return err
	case code != 0:
		return fmt.Errorf("cast window exited %d: %s", code, strings.TrimSpace(string(out)))
	}
	return nil
}

// Show's answers: the session's split page took the page as a tab, a page tab
// did, or none is open and the caller opens the browser.
const (
	ShowWindow = "window"
	ShowReused = "reused"
	ShowOpened = "opened"
)

// showLog is where Show says why cast gave no window: the stderr this process
// started with, which is serve's log, whatever os.Stderr is set to later.
var showLog io.Writer = os.Stderr

// Show puts page, at url, as a tab of the split page of the session at w when
// it has a window, and otherwise in a browser tab: one that shows it, a front-page tab asked through
// events to move to it, or tabs on other pages, which list it in their bar. It
// opens nothing itself: on ShowOpened the caller's channel opens the browser. A
// cast that fails costs the window only, and is logged.
func Show(w Where, url string, events *Events, page string) string {
	if showInWindow(w, url) {
		return ShowWindow
	}
	c := events.Tabs.Pick(page)
	switch c.Kind {
	case localweb.TabNone:
		return ShowOpened
	case localweb.TabMove:
		events.Tabs.Moved(c.Tab, page)
		events.Emit("show", map[string]string{"tab": c.Tab, "page": page})
	}
	return ShowReused
}

func showInWindow(w Where, url string) bool {
	t, err := TerminalOf(w)
	if err == nil && t != nil && t.Window {
		err = Window(w, url, true)
		if err == nil {
			return true
		}
	}
	if err != nil {
		_, _ = fmt.Fprintf(showLog, "the session's window: %v\n", err)
	}
	return false
}
