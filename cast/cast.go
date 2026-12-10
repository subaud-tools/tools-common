// Package cast is the shared client of cast, the family's session manager:
// the JSON types its commands print, the rules for a session's name, socket
// and model, and one function per command over a Command seam.
//
// The callers start cast differently (in a session of its own, as another
// user with an empty environment, or plainly) and word its failures
// differently, so the Command builds the command and the caller words the
// error: a failed run is an *Error carrying the arguments, the exit code,
// stdout and stderr, and an answer that isn't the JSON the command prints is
// an *AnswerError. Every function also returns cast's stdout as it was
// printed, for a caller that passes it on.
package cast

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Command builds the command that runs cast with args (the words after
// "cast"): the binary, the user it runs as, its environment, its process
// group and how ctx stops it are the caller's. The functions here set its
// Stdout and Stderr and run it.
type Command func(ctx context.Context, args ...string) *exec.Cmd

// cast's exit codes: ExitUsage for a command line it does not take (an
// older cast that lacks a flag or a command: cast needs updating), and
// ExitRunning, from cast new, for a session of that name already running.
const (
	ExitUsage   = 2
	ExitRunning = 3
)

// ErrRunning is cast new's answer for a session of that name already
// running (ExitRunning), and billet-agent's 409 relaying it: the session
// runs already.
var ErrRunning = errors.New("their session already runs")

// Error is cast failing: it exited non-zero, or did not run or finish.
type Error struct {
	// Args are the words after "cast".
	Args []string
	// Code is cast's exit code, -1 when it did not start or was killed.
	Code int
	// Stdout and Stderr are what cast printed. Stderr is empty when it
	// went to a writer of the caller's (Watch).
	Stdout, Stderr []byte
	// Err is the run's own error: an *exec.ExitError, the context's error,
	// exec.ErrWaitDelay, or why cast didn't start.
	Err error
}

func (e *Error) Error() string {
	what := "cast " + strings.Join(e.Args, " ")
	var exit *exec.ExitError
	if e.Code < 0 || !errors.As(e.Err, &exit) {
		return what + ": " + e.Err.Error()
	}
	if line := LastLine(string(e.Stderr)); line != "" {
		return fmt.Sprintf("%s exited %d: %s", what, e.Code, line)
	}
	return fmt.Sprintf("%s exited %d", what, e.Code)
}

func (e *Error) Unwrap() error { return e.Err }

// AnswerError is cast exiting 0 with stdout that is not the JSON its
// command prints.
type AnswerError struct {
	Args   []string
	Stdout []byte
	Err    error
}

func (e *AnswerError) Error() string {
	return fmt.Sprintf("cast %s: no answer in %q", strings.Join(e.Args, " "), strings.TrimSpace(string(e.Stdout)))
}

func (e *AnswerError) Unwrap() error { return e.Err }

// running is cast new's *Error for ExitRunning: it is ErrRunning.
type running struct{ e *Error }

func (r running) Error() string { return r.e.Error() }

func (running) Is(target error) bool { return target == ErrRunning }

func (r running) Unwrap() error { return r.e }

// LastLine is the last line of text that is not blank.
func LastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// run runs cast with args, writing its stdout and stderr to the writers
// given, and returns the run's error as an *Error (nil when cast exited
// 0). With lenient, a command that exited 0 but left something holding its
// output past its WaitDelay counts as exited 0, as a model switch takes it;
// otherwise that is an *Error with code 0 and exec.ErrWaitDelay.
func run(ctx context.Context, c Command, lenient bool, stdout, stderr io.Writer, args ...string) error {
	cmd := c(ctx, args...)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	if err == nil {
		return nil
	}
	if lenient && errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil && cmd.ProcessState.Success() {
		return nil
	}
	code := -1
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		code = exit.ExitCode()
	case cmd.ProcessState != nil:
		code = cmd.ProcessState.ExitCode()
	}
	return &Error{Args: args, Code: code, Err: err}
}

// output runs cast with args and returns its stdout, with an *Error
// carrying both outputs when it fails.
func output(ctx context.Context, c Command, args ...string) ([]byte, error) {
	var out, errb bytes.Buffer
	err := run(ctx, c, false, &out, &errb, args...)
	var e *Error
	if errors.As(err, &e) {
		e.Stdout, e.Stderr = out.Bytes(), errb.Bytes()
	}
	return out.Bytes(), err
}

// answer runs cast with args and reads its stdout into v. v is read
// whenever stdout is JSON, even when cast failed (cast new's ExitRunning,
// cast model's still); the error is the run's *Error, else an
// *AnswerError for stdout that isn't JSON.
func answer(ctx context.Context, c Command, v any, args ...string) ([]byte, error) {
	out, err := output(ctx, c, args...)
	jerr := json.Unmarshal(out, v)
	if err == nil && jerr != nil {
		return out, &AnswerError{Args: args, Stdout: out, Err: jerr}
	}
	return out, err
}

// HeldSwitch is a model switch cast holds until the session's turn ends:
// the model the session was on and the one it switches to.
type HeldSwitch struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Switched is how one `cast model <session> <model>` ended: Outcome is
// switched, still (the session's record never named the new model) or
// cancelled (a held switch dropped), and held for one billet-agent keeps
// running. As a Session's Last it carries only the outcome, from and to.
type Switched struct {
	Outcome   string `json:"outcome"`
	From      string `json:"from,omitempty"`
	To        string `json:"to,omitempty"`
	Model     string `json:"model,omitempty"`
	ModelKind string `json:"model_kind,omitempty"`
}

// BusyPane is a pane of a session, besides its main one, running something
// other than a shell (a long job).
type BusyPane struct {
	Pane    string `json:"pane"`
	Command string `json:"command"`
}

// Session is one session of `cast list --json`, with every field a caller
// reads: where it runs, its agent's state and unread counts, its model and
// held switch, and its busy panes. Last is billet-agent's: the latest
// switch it ran for the session, nil from cast itself.
type Session struct {
	Name           string      `json:"name"`
	Workspace      string      `json:"workspace"`
	Socket         string      `json:"socket"`
	Agent          string      `json:"agent"`
	State          string      `json:"state,omitempty"`
	Dir            string      `json:"dir"`
	Unread         int         `json:"unread,omitempty"`
	ActionRequired int         `json:"action_required,omitempty"`
	Model          string      `json:"model"`
	ModelKind      string      `json:"model_kind"`
	ModelChoice    string      `json:"model_choice"`
	ModelChoiceBy  string      `json:"model_choice_by"`
	TurnEnded      bool        `json:"turn_ended"`
	HeldSwitch     *HeldSwitch `json:"held_switch"`
	BusyPanes      []BusyPane  `json:"busy_panes,omitempty"`
	Last           *Switched   `json:"last,omitempty"`
}

// List is `cast list --json`: the workspaces by name and every session.
type List struct {
	Workspaces []string  `json:"workspaces"`
	Sessions   []Session `json:"sessions"`
}

// ListSessions runs `cast list --json`.
func ListSessions(ctx context.Context, c Command) (List, []byte, error) {
	var l List
	out, err := answer(ctx, c, &l, "list", "--json")
	return l, out, err
}

// FindSession is the session of list named name on socket (SameSocket), or
// nil: a name alone never matches, since two tmux servers can each hold a
// session of one name.
func FindSession(list []Session, socket, name string) *Session {
	if socket == "" || name == "" {
		return nil
	}
	for i := range list {
		if list[i].Name == name && SameSocket(list[i].Socket, socket) {
			return &list[i]
		}
	}
	return nil
}

// SameSocket reports whether listed, a session's socket as cast list wrote
// it, is the socket at path. cast writes a socket by its name (tmux -L),
// which is the last part of its path; one it wrote as a path is compared
// whole, both sides cleaned.
func SameSocket(listed, path string) bool {
	if listed == "" || path == "" {
		return false
	}
	if !strings.ContainsRune(listed, '/') {
		return listed == filepath.Base(path)
	}
	return filepath.Clean(listed) == filepath.Clean(path)
}

// sessionShape is a cast session's name, <workspace>/<work>, each a word
// that starts with a letter or a digit.
var sessionShape = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)

// SessionName reports whether s names a cast session for a model call:
// <workspace>/<work> in plain words, at most 200 characters. Anything else
// cast or tmux could read as a flag or another target (a pane id %3, a
// window a:1.2, a pattern b*).
func SessionName(s string) bool { return len(s) <= 200 && sessionShape.MatchString(s) }

// ModelName reports whether s can be passed to cast as a model: 1 to 128
// characters, none a control character, no leading dash.
func ModelName(s string) bool {
	if s == "" || strings.HasPrefix(s, "-") || !utf8.ValidString(s) || utf8.RuneCountInString(s) > 128 {
		return false
	}
	return !strings.ContainsFunc(s, unicode.IsControl)
}

// NewOptions is what `cast new` hears beyond the session's name, each only
// when set: cast's defaults apply to the rest.
type NewOptions struct {
	// Agent is the agent to run, "" for cast's default.
	Agent string
	// NoSidebar keeps cast from opening the workspace's sidebar.
	NoSidebar bool
	// Model nil is cast's default model, a pointer to "" the agent's own
	// default on purpose, anything else that model.
	Model *string
	// Prompt is the session's opening.
	Prompt string
	// Conversation is a conversation file to pick back up.
	Conversation string
	// Command is typed in place of the agent's command line.
	Command []string
	// Env is set in the session's environment, each sent as
	// --env=KEY=VALUE in key order.
	Env map[string]string
}

// Started is `cast new --json`'s answer, on exit 0 and on ExitRunning
// (Created false).
type Started struct {
	Name      string `json:"name"`
	Workspace string `json:"workspace"`
	Work      string `json:"work"`
	Socket    string `json:"socket"`
	Dir       string `json:"dir"`
	Pane      string `json:"pane"`
	Created   bool   `json:"created"`
}

// New runs `cast new <session> --json` with o's flags, the free text in
// the = form so cast can't read a value that starts with a dash as a flag.
// A session already running is an *Error that is ErrRunning, with cast's
// answer read.
func New(ctx context.Context, c Command, session string, o NewOptions) (Started, []byte, error) {
	args := []string{"new", session, "--json"}
	if o.Agent != "" {
		args = append(args, "--agent", o.Agent)
	}
	if o.NoSidebar {
		args = append(args, "--no-sidebar")
	}
	if o.Model != nil {
		args = append(args, "--model="+*o.Model)
	}
	if o.Prompt != "" {
		args = append(args, "--prompt="+o.Prompt)
	}
	if o.Conversation != "" {
		args = append(args, "--conversation="+o.Conversation)
	}
	for _, k := range slices.Sorted(maps.Keys(o.Env)) {
		args = append(args, "--env="+k+"="+o.Env[k])
	}
	// --command takes the rest of the line, so it goes last.
	if len(o.Command) > 0 {
		args = append(append(args, "--command"), o.Command...)
	}
	var s Started
	out, err := answer(ctx, c, &s, args...)
	var e *Error
	if errors.As(err, &e) && e.Code == ExitRunning {
		err = running{e}
	}
	return s, out, err
}

// SplitPage is `cast split --json`'s answer: the split page's address.
type SplitPage struct {
	Split string `json:"split"`
}

// Split runs `cast split --socket <socket> --session <session> --right
// <right> --json`, which opens right as the right-hand tab of the
// session's split page.
func Split(ctx context.Context, c Command, socket, session, right string) (SplitPage, []byte, error) {
	var s SplitPage
	out, err := answer(ctx, c, &s, "split", "--socket", socket, "--session", session, "--right", right, "--json")
	return s, out, err
}

// Stop runs `cast stop <session> --socket <socket>`, which ends the
// session and keeps cast's record of it, and returns what cast printed.
// cast answers 0 for one it stopped or that had stopped already. The
// caller checks session first: Stop passes it as given.
func Stop(ctx context.Context, c Command, socket, session string) ([]byte, error) {
	return output(ctx, c, "stop", session, "--socket", socket)
}

// ModelChoice is one model of an agent's list, as cast names it: the id the
// agent takes, a short line for a dropdown, and whether it is on the agent's
// short list (every model is when the agent has none on).
type ModelChoice struct {
	ID     string `json:"id"`
	Detail string `json:"detail,omitempty"`
	Short  bool   `json:"short"`
}

// Defaults is what is read of cast's launch defaults: the agents, each
// agent's models, the agent a new session gets and the model each agent
// gets ("" is the agent's own default). The rest of cast's object is not
// read.
type Defaults struct {
	Agents        []string                 `json:"agents"`
	Models        map[string][]ModelChoice `json:"models"`
	DefaultAgent  string                   `json:"default_agent"`
	DefaultModels map[string]string        `json:"default_models"`
}

// DefaultsOptions is what `cast defaults` hears: Workspace for a
// workspace's defaults ("" for the global ones), and with SaveAgent and
// SaveModel a default model to save for that agent first.
type DefaultsOptions struct {
	Workspace string
	SaveAgent string
	SaveModel string
}

// ReadDefaults runs `cast defaults [<workspace>] [--save-model
// <agent>=<model>] --json`. A workspace named like a flag is refused
// before cast runs.
func ReadDefaults(ctx context.Context, c Command, o DefaultsOptions) (Defaults, []byte, error) {
	if strings.HasPrefix(o.Workspace, "-") {
		return Defaults{}, nil, fmt.Errorf("cast defaults: %q is not a workspace's name", o.Workspace)
	}
	args := []string{"defaults"}
	if o.Workspace != "" {
		args = append(args, o.Workspace)
	}
	if o.SaveAgent != "" || o.SaveModel != "" {
		args = append(args, "--save-model", o.SaveAgent+"="+o.SaveModel)
	}
	var d Defaults
	out, err := answer(ctx, c, &d, append(args, "--json")...)
	return d, out, err
}

// Workspace is `cast workspace --json`'s answer: the workspace's name and
// folder.
type Workspace struct {
	Name string `json:"name"`
	Dir  string `json:"dir"`
}

// FindWorkspace runs `cast workspace <folder> --json`: the workspace that
// holds folder. cast exits 1 for a folder no workspace holds.
func FindWorkspace(ctx context.Context, c Command, folder string) (Workspace, []byte, error) {
	var w Workspace
	out, err := answer(ctx, c, &w, "workspace", folder, "--json")
	return w, out, err
}

// HeldMark starts the stderr line cast model prints once it holds a switch.
const HeldMark = "held:"

// Watch is how SwitchModel hears a switch that may wait as long as the
// agent's turn takes.
type Watch struct {
	// Stderr, when set, is written cast's stderr as it arrives (to see
	// HeldMark); the *Error then carries none of it.
	Stderr io.Writer
	// MaxStdout, above 0, keeps only the first MaxStdout bytes of stdout,
	// so a command that runs for hours can't fill memory.
	MaxStdout int
}

// SwitchModel runs `cast model <session> <model> --json`, which switches
// the session's model, holding the switch while the agent is mid-turn. The
// outcome is read whenever stdout has one, even when cast failed: still
// exits 1 with its outcome printed. cast exiting non-zero by itself with no
// outcome is Refused, with its last stderr line (watched or not), else
// "cast model <session> exited <code>". An exit 0 that something cast
// started holds past the command's WaitDelay counts as exited 0. The
// caller checks the session and the model first (SessionName, ModelName).
func SwitchModel(ctx context.Context, c Command, session, model string, w Watch) (Switched, []byte, error) {
	args := []string{"model", session, model, "--json"}
	var out bytes.Buffer
	var stdout io.Writer = &out
	if w.MaxStdout > 0 {
		stdout = &head{max: w.MaxStdout, buf: &out}
	}
	var errb bytes.Buffer
	tail := &lastLine{}
	stderr := io.Writer(&errb)
	if w.Stderr != nil {
		stderr = w.Stderr
	}
	err := run(ctx, c, true, stdout, io.MultiWriter(tail, stderr), args...)
	var e *Error
	if errors.As(err, &e) {
		e.Stdout, e.Stderr = out.Bytes(), errb.Bytes()
	}
	var sw Switched
	if json.Unmarshal(out.Bytes(), &sw) == nil && sw.Outcome != "" {
		return sw, out.Bytes(), err
	}
	var exit *exec.ExitError
	switch {
	case err == nil:
		err = &AnswerError{Args: args, Stdout: out.Bytes(), Err: errors.New("no outcome")}
	case errors.As(e.Err, &exit):
		reason := tail.line()
		if reason == "" {
			reason = fmt.Sprintf("cast model %s exited %d", session, e.Code)
		}
		err = Refused{Reason: reason, Err: e}
	}
	return Switched{}, out.Bytes(), err
}

// head keeps the first max bytes written to it and drops the rest.
type head struct {
	max int
	buf *bytes.Buffer
}

func (h *head) Write(b []byte) (int, error) {
	if room := h.max - h.buf.Len(); room > 0 {
		h.buf.Write(b[:min(room, len(b))])
	}
	return len(b), nil
}

// CancelModel runs `cast model <session> --cancel --json`, which drops the
// session's held switch, and reports whether one was held: an answer that
// says nothing reads as one. The command that held it then exits
// cancelled.
func CancelModel(ctx context.Context, c Command, session string) (bool, []byte, error) {
	out, err := output(ctx, c, "model", session, "--cancel", "--json")
	if err != nil {
		return false, out, err
	}
	var r struct {
		Cancelled *bool `json:"cancelled"`
	}
	said := json.Unmarshal(out, &r) == nil && r.Cancelled != nil
	return !said || *r.Cancelled, out, nil
}

// LiveSession is one running session as `cast live --json` prints it and
// `cast restore --from` reads it.
type LiveSession struct {
	Socket       string `json:"socket"`
	Name         string `json:"name"`
	Workspace    string `json:"workspace,omitempty"`
	Dir          string `json:"dir"`
	Agent        string `json:"agent"`
	Conversation string `json:"conversation"`
}

// Live runs `cast live --json`: the running sessions.
func Live(ctx context.Context, c Command) ([]LiveSession, []byte, error) {
	var l []LiveSession
	out, err := answer(ctx, c, &l, "live", "--json")
	return l, out, err
}

// Failed is a session cast restore could not reopen, with why.
type Failed struct {
	Name  string `json:"name"`
	Error string `json:"error"`
}

// Restored is `cast restore --json`'s answer: the sessions it reopened,
// those already running, and those it could not reopen.
type Restored struct {
	Restored []string `json:"restored"`
	Skipped  []string `json:"skipped"`
	Failed   []Failed `json:"failed"`
}

// Restore runs `cast restore --from <file> --json`, which reopens each
// session in file (as Live's answer printed it) that is not running.
func Restore(ctx context.Context, c Command, file string) (Restored, []byte, error) {
	var r Restored
	out, err := answer(ctx, c, &r, "restore", "--from", file, "--json")
	return r, out, err
}

// Refused is cast refusing a switch, with its one-line reason; Err is the
// run, for a caller that words the refusal itself.
type Refused struct {
	Reason string
	Err    *Error
}

func (r Refused) Error() string { return r.Reason }

func (r Refused) Unwrap() error {
	if r.Err == nil {
		return nil
	}
	return r.Err
}

// maxLine is the most of one stderr line lastLine keeps.
const maxLine = 64 << 10

// lastLine keeps the last line written to it that is not blank, ended or
// not, each cut at maxLine.
type lastLine struct {
	cur  []byte
	last string
}

func (l *lastLine) Write(b []byte) (int, error) {
	for _, c := range b {
		if c != '\n' {
			if len(l.cur) < maxLine {
				l.cur = append(l.cur, c)
			}
			continue
		}
		if s := strings.TrimSpace(string(l.cur)); s != "" {
			l.last = s
		}
		l.cur = l.cur[:0]
	}
	return len(b), nil
}

func (l *lastLine) line() string {
	if s := strings.TrimSpace(string(l.cur)); s != "" {
		return s
	}
	return l.last
}
