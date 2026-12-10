package cast_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/cast"
)

// awkward is an opening a shell would mangle if it reached one unquoted.
const awkward = "it's \"big\": $HOME and `whoami`\nsecond line\\n 'done'"

// fake is a Command whose cast prints stdout and stderr and exits code,
// recording the arguments of each call.
func fake(stdout, stderr string, code int) (cast.Command, *[][]string) {
	var calls [][]string
	return func(ctx context.Context, args ...string) *exec.Cmd {
		calls = append(calls, args)
		return exec.CommandContext(ctx, "/bin/sh", "-c", `printf '%s' "$1"; printf '%s' "$2" >&2; exit "$3"`,
			"sh", stdout, stderr, strconv.Itoa(code))
	}, &calls
}

// broken is a Command whose cast does not start.
func broken(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "/nonexistent/cast", args...)
}

func wantCalls(t *testing.T, calls *[][]string, want ...[]string) {
	t.Helper()
	if !reflect.DeepEqual(*calls, want) {
		t.Fatalf("calls = %q, want %q", *calls, want)
	}
}

const newJSON = `{"name":"tools-workspace/large-designs","workspace":"tools-workspace","work":"large-designs","socket":"/tmp/s","dir":"/x","pane":"%1","created":true}`

// cast new hears the agent, the model, the opening, the conversation and a
// command only as each is set, the free text in the = form.
func TestNewGetsOnlyWhatItIsGiven(t *testing.T) {
	own, opus := "", "opus"
	base := []string{"new", "tools-workspace/large-designs", "--json"}
	for name, c := range map[string]struct {
		o    cast.NewOptions
		want []string
	}{
		"a prompt alone":       {cast.NewOptions{Prompt: "plan it"}, []string{"--prompt=plan it"}},
		"an agent":             {cast.NewOptions{Prompt: "plan it", Agent: "claude"}, []string{"--agent", "claude", "--prompt=plan it"}},
		"a model":              {cast.NewOptions{Prompt: "plan it", Model: &opus}, []string{"--model=opus", "--prompt=plan it"}},
		"the agent's own":      {cast.NewOptions{Prompt: "plan it", Model: &own}, []string{"--model=", "--prompt=plan it"}},
		"a conversation":       {cast.NewOptions{Agent: "pi", Conversation: "/home/u/.pi/c.jsonl"}, []string{"--agent", "pi", "--conversation=/home/u/.pi/c.jsonl"}},
		"an opening of dashes": {cast.NewOptions{Prompt: "--help me"}, []string{"--prompt=--help me"}},
		"a command":            {cast.NewOptions{Agent: "pi", NoSidebar: true, Command: []string{"sleep", "30"}}, []string{"--agent", "pi", "--no-sidebar", "--command", "sleep", "30"}},
		"nothing":              {cast.NewOptions{}, nil},
		"an opening in quotes": {cast.NewOptions{Prompt: awkward}, []string{"--prompt=" + awkward}},
	} {
		t.Run(name, func(t *testing.T) {
			cmd, calls := fake(newJSON, "", 0)
			got, raw, err := cast.New(context.Background(), cmd, "tools-workspace/large-designs", c.o)
			if err != nil {
				t.Fatal(err)
			}
			wantCalls(t, calls, append(append([]string{}, base...), c.want...))
			if got.Name != "tools-workspace/large-designs" || got.Socket != "/tmp/s" || got.Pane != "%1" || !got.Created || string(raw) != newJSON {
				t.Fatalf("started %+v from %q", got, raw)
			}
		})
	}
}

// The session's environment goes to cast as --env=KEY=VALUE, sorted by
// key, after the other flags and before --command, which takes the rest.
func TestNewSendsEnvSorted(t *testing.T) {
	cmd, calls := fake(newJSON, "", 0)
	if _, _, err := cast.New(context.Background(), cmd, "tools-workspace/large-designs", cast.NewOptions{Prompt: "plan it", Env: map[string]string{"B": "2", "A": "1"}}); err != nil {
		t.Fatal(err)
	}
	wantCalls(t, calls, []string{"new", "tools-workspace/large-designs", "--json", "--prompt=plan it", "--env=A=1", "--env=B=2"})

	cmd, calls = fake(newJSON, "", 0)
	if _, _, err := cast.New(context.Background(), cmd, "w/x", cast.NewOptions{Command: []string{"sleep", "30"}, Env: map[string]string{"A": "1"}}); err != nil {
		t.Fatal(err)
	}
	wantCalls(t, calls, []string{"new", "w/x", "--json", "--env=A=1", "--command", "sleep", "30"})
}

// Exit 3 is a session already running: ErrRunning, with cast's answer read.
func TestNewOfARunningSessionIsErrRunning(t *testing.T) {
	cmd, _ := fake(strings.Replace(newJSON, `"created":true`, `"created":false`, 1), `{"code":3,"error":"already exists"}`, 3)
	got, raw, err := cast.New(context.Background(), cmd, "tools-workspace/large-designs", cast.NewOptions{})
	var e *cast.Error
	if !errors.Is(err, cast.ErrRunning) || !errors.As(err, &e) || e.Code != cast.ExitRunning {
		t.Fatalf("err = %v, want ErrRunning with code 3", err)
	}
	if got.Name != "tools-workspace/large-designs" || got.Created || len(raw) == 0 {
		t.Fatalf("started %+v from %q", got, raw)
	}
	// Exit 2, cast's usage code, is not ErrRunning.
	cmd, _ = fake("", "flag provided but not defined: -prompt\n", 2)
	_, _, err = cast.New(context.Background(), cmd, "ws/x", cast.NewOptions{Prompt: "p"})
	if errors.Is(err, cast.ErrRunning) || !errors.As(err, &e) || e.Code != cast.ExitUsage {
		t.Fatalf("exit 2: err = %v", err)
	}
}

// A failure carries cast's stdout and stderr apart, for the caller to word.
func TestAFailureCarriesItsOutput(t *testing.T) {
	cmd, _ := fake("some out", "line one\ncast: no tmux\n", 1)
	_, raw, err := cast.New(context.Background(), cmd, "ws/x", cast.NewOptions{})
	var e *cast.Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want *Error", err)
	}
	if e.Code != 1 || string(e.Stdout) != "some out" || string(e.Stderr) != "line one\ncast: no tmux\n" || string(raw) != "some out" {
		t.Fatalf("error %+v, raw %q", e, raw)
	}
	if want := "cast new ws/x --json exited 1: cast: no tmux"; e.Error() != want {
		t.Fatalf("error %q, want %q", e.Error(), want)
	}
	if !reflect.DeepEqual(e.Args, []string{"new", "ws/x", "--json"}) {
		t.Fatalf("args %q", e.Args)
	}
	_, _, err = cast.ListSessions(context.Background(), broken)
	if !errors.As(err, &e) || e.Code != -1 || !strings.Contains(err.Error(), "/nonexistent/cast") {
		t.Fatalf("no cast: err = %v", err)
	}
}

// stray is a Command whose cast prints stdout and exits 0 while a child it
// started still holds its output past the command's WaitDelay.
func stray(stdout string) cast.Command {
	return func(ctx context.Context, args ...string) *exec.Cmd {
		c := exec.CommandContext(ctx, "/bin/sh", "-c", `sleep 5 & printf '%s' "$1"`, "sh", stdout)
		c.WaitDelay = 100 * time.Millisecond
		return c
	}
}

// Only a model switch takes an exit 0 past the WaitDelay as answered, as
// diazo's hear and billet-agent's switch do; every other command reports
// it, as billet-agent's launch, defaults, split, stop and cancel do.
func TestAnExitZeroPastTheWaitDelayStandsOnlyForASwitch(t *testing.T) {
	_, _, err := cast.FindWorkspace(context.Background(), stray(`{"name":"ws","dir":"/u/ws"}`), "/u/ws")
	var e *cast.Error
	if !errors.As(err, &e) || !errors.Is(err, exec.ErrWaitDelay) || e.Code != 0 {
		t.Fatalf("workspace: err = %v, want *Error with ErrWaitDelay and code 0", err)
	}
	got, _, err := cast.SwitchModel(context.Background(), stray(`{"outcome":"switched"}`), "tools/x", "a/sonnet", cast.Watch{})
	if err != nil || got.Outcome != "switched" {
		t.Fatalf("switch: %+v (%v)", got, err)
	}
}

func TestSplitOpensTheRightTabInTheSessionsSplitPage(t *testing.T) {
	cmd, calls := fake(`{"split":"https://cast.ws.example.com/s/tools%2Fthink-big"}`+"\n", "", 0)
	got, _, err := cast.Split(context.Background(), cmd, "/tmp/s", "tools/think-big", "https://diazo.ws.example.com/?t=x")
	if err != nil || got.Split != "https://cast.ws.example.com/s/tools%2Fthink-big" {
		t.Fatalf("split %+v, err %v", got, err)
	}
	wantCalls(t, calls, []string{"split", "--socket", "/tmp/s", "--session", "tools/think-big", "--right", "https://diazo.ws.example.com/?t=x", "--json"})
	// Not JSON is an *AnswerError carrying what cast printed.
	cmd, _ = fake("not json", "", 0)
	_, raw, err := cast.Split(context.Background(), cmd, "/tmp/s", "tools/x", "https://diazo.ws.example.com/")
	var ae *cast.AnswerError
	if !errors.As(err, &ae) || string(ae.Stdout) != "not json" || string(raw) != "not json" {
		t.Fatalf("not JSON: err = %v", err)
	}
}

// cast stop ends the session and keeps cast's record of it.
func TestStopRunsCastStop(t *testing.T) {
	cmd, calls := fake("stopped ws/x\n", "", 0)
	out, err := cast.Stop(context.Background(), cmd, "/tmp/tmux-1000/cast-ws", "ws/x")
	if err != nil || string(out) != "stopped ws/x\n" {
		t.Fatalf("out %q, err %v", out, err)
	}
	wantCalls(t, calls, []string{"stop", "ws/x", "--socket", "/tmp/tmux-1000/cast-ws"})
	cmd, _ = fake("", `no session "ws/x"`+"\n", 1)
	_, err = cast.Stop(context.Background(), cmd, "/tmp/s", "ws/x")
	var e *cast.Error
	if !errors.As(err, &e) || e.Code != 1 || !strings.Contains(string(e.Stderr), `no session "ws/x"`) {
		t.Fatalf("err = %v", err)
	}
}

// castDefaults is cast defaults --json as cast 0.55.1 prints it.
const castDefaults = `{"agents":["pi","claude","cursor","none"],` +
	`"models":{"claude":[{"id":"fable","detail":"Latest Fable","short":true},{"id":"haiku","detail":"Latest Haiku","short":false}],"pi":[{"id":"claude-opus-5-5","detail":"","short":true}]},` +
	`"default_agent":"claude","default_models":{"claude":"fable","pi":""},` +
	`"permission":"auto","sidebar":true,"open_in":"terminal","local":[["default_agent"]]}`

var wantDefaults = cast.Defaults{
	Agents: []string{"pi", "claude", "cursor", "none"},
	Models: map[string][]cast.ModelChoice{
		"claude": {{ID: "fable", Detail: "Latest Fable", Short: true}, {ID: "haiku", Detail: "Latest Haiku"}},
		"pi":     {{ID: "claude-opus-5-5", Short: true}},
	},
	DefaultAgent:  "claude",
	DefaultModels: map[string]string{"claude": "fable", "pi": ""},
}

// Defaults reads cast's agents, models and defaults for a workspace, for
// no workspace its global ones, and saves a default model when asked.
func TestReadDefaultsReadsCastsJSON(t *testing.T) {
	cmd, calls := fake(castDefaults, "", 0)
	got, raw, err := cast.ReadDefaults(context.Background(), cmd, cast.DefaultsOptions{Workspace: "tools-workspace"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, wantDefaults) || string(raw) != castDefaults {
		t.Fatalf("defaults = %+v, want %+v", got, wantDefaults)
	}
	if _, _, err := cast.ReadDefaults(context.Background(), cmd, cast.DefaultsOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := cast.ReadDefaults(context.Background(), cmd, cast.DefaultsOptions{SaveAgent: "pi", SaveModel: "anthropic/claude-opus-5-5"}); err != nil {
		t.Fatal(err)
	}
	wantCalls(t, calls,
		[]string{"defaults", "tools-workspace", "--json"},
		[]string{"defaults", "--json"},
		[]string{"defaults", "--save-model", "pi=anthropic/claude-opus-5-5", "--json"})
}

// An older cast's usage code reaches the caller; a workspace named like a
// flag never reaches cast.
func TestReadDefaultsFailures(t *testing.T) {
	cmd, _ := fake("", "cast: unknown command defaults\n", 2)
	_, _, err := cast.ReadDefaults(context.Background(), cmd, cast.DefaultsOptions{Workspace: "x"})
	var e *cast.Error
	if !errors.As(err, &e) || e.Code != cast.ExitUsage {
		t.Fatalf("exit 2: err = %v", err)
	}
	cmd, _ = fake("not json", "", 0)
	var ae *cast.AnswerError
	if _, _, err := cast.ReadDefaults(context.Background(), cmd, cast.DefaultsOptions{Workspace: "x"}); !errors.As(err, &ae) {
		t.Fatalf("not JSON: err = %v", err)
	}
	cmd, calls := fake(castDefaults, "", 0)
	if _, _, err := cast.ReadDefaults(context.Background(), cmd, cast.DefaultsOptions{Workspace: "--help"}); err == nil || len(*calls) != 0 {
		t.Fatalf("a workspace named like a flag: err = %v, ran %q", err, *calls)
	}
}

const castList = `{"workspaces":["tools","app"],"sessions":[` +
	`{"name":"tools/x","workspace":"tools","socket":"/tmp/tmux-501/ws","agent":"pi","state":"working","dir":"/u/tools","unread":2,"action_required":1,"model":"anthropic/claude-opus-5-5","model_kind":"id","model_choice":"anthropic/claude-opus-5-5","model_choice_by":"exact","turn_ended":false,"held_switch":{"from":"anthropic/claude-opus-5-5","to":"anthropic/claude-sonnet-5-5"},"busy_panes":[{"pane":"%4","command":"go"}]}]}`

// cast list --json carries every field a caller reads: the model fields,
// the agent's state and unread counts, and the busy panes.
func TestListSessionsReadsCastsList(t *testing.T) {
	cmd, calls := fake(castList, "", 0)
	got, raw, err := cast.ListSessions(context.Background(), cmd)
	if err != nil {
		t.Fatal(err)
	}
	wantCalls(t, calls, []string{"list", "--json"})
	want := cast.List{Workspaces: []string{"tools", "app"}, Sessions: []cast.Session{{
		Name: "tools/x", Workspace: "tools", Socket: "/tmp/tmux-501/ws", Agent: "pi", State: "working", Dir: "/u/tools",
		Unread: 2, ActionRequired: 1,
		Model: "anthropic/claude-opus-5-5", ModelKind: "id", ModelChoice: "anthropic/claude-opus-5-5", ModelChoiceBy: "exact",
		HeldSwitch: &cast.HeldSwitch{From: "anthropic/claude-opus-5-5", To: "anthropic/claude-sonnet-5-5"},
		BusyPanes:  []cast.BusyPane{{Pane: "%4", Command: "go"}},
	}}}
	if !reflect.DeepEqual(got, want) || string(raw) != castList {
		t.Fatalf("list %+v, want %+v", got, want)
	}
}

// The workspace holding a folder is cast workspace's answer; its exit 1
// is no workspace.
func TestFindWorkspaceAsksCastWorkspace(t *testing.T) {
	cmd, calls := fake(`{"name":"tools","dir":"/u/tools"}`, "", 0)
	got, _, err := cast.FindWorkspace(context.Background(), cmd, "/u/tools/diazo")
	if err != nil || got != (cast.Workspace{Name: "tools", Dir: "/u/tools"}) {
		t.Fatalf("workspace %+v, err %v", got, err)
	}
	wantCalls(t, calls, []string{"workspace", "/u/tools/diazo", "--json"})
	cmd, _ = fake(`{"code":1,"error":"no workspace holds /x"}`, "", 1)
	_, _, err = cast.FindWorkspace(context.Background(), cmd, "/x")
	var e *cast.Error
	if !errors.As(err, &e) || e.Code != 1 {
		t.Fatalf("exit 1: err = %v", err)
	}
}

// A switch runs cast model <session> <model> --json and answers its
// outcome; still exits 1 and its outcome is read all the same.
func TestASwitchRunsCastModel(t *testing.T) {
	out := `{"session":"tools/x","agent":"pi","outcome":"switched","from":"a/opus","to":"a/sonnet","model":"a/sonnet","model_kind":"id"}`
	cmd, calls := fake(out, "", 0)
	got, raw, err := cast.SwitchModel(context.Background(), cmd, "tools/x", "a/sonnet", cast.Watch{})
	if err != nil || string(raw) != out {
		t.Fatal(err)
	}
	if want := (cast.Switched{Outcome: "switched", From: "a/opus", To: "a/sonnet", Model: "a/sonnet", ModelKind: "id"}); got != want {
		t.Fatalf("switched %+v, want %+v", got, want)
	}
	wantCalls(t, calls, []string{"model", "tools/x", "a/sonnet", "--json"})
	cmd, _ = fake(`{"outcome":"still","from":"a/opus","to":"a/sonnet","model":"a/opus","model_kind":"id"}`, "cast: tools/x is still on a/opus\n", 1)
	got, _, err = cast.SwitchModel(context.Background(), cmd, "tools/x", "a/sonnet", cast.Watch{})
	var e *cast.Error
	if got.Outcome != "still" || got.Model != "a/opus" || !errors.As(err, &e) || e.Code != 1 {
		t.Fatalf("still: %+v (%v)", got, err)
	}
}

// A refusal has no outcome: Refused with cast's last stderr line, watched
// or not, else the exit code; a cast that exits 0 with no outcome is an
// *AnswerError.
func TestASwitchRefusal(t *testing.T) {
	stderr := "noise\ncast: \"nope\" is not one of pi's models\n\n"
	for name, w := range map[string]cast.Watch{"kept": {}, "watched": {Stderr: &bytes.Buffer{}}} {
		cmd, _ := fake("", stderr, 1)
		got, _, err := cast.SwitchModel(context.Background(), cmd, "tools/x", "nope", w)
		var refused cast.Refused
		var e *cast.Error
		if got != (cast.Switched{}) || !errors.As(err, &refused) || refused.Reason != `cast: "nope" is not one of pi's models` ||
			err.Error() != refused.Reason || !errors.As(err, &e) || e.Code != 1 {
			t.Fatalf("%s: refusal: %+v (%v)", name, got, err)
		}
	}
	cmd, _ := fake("", "", 1)
	_, _, err := cast.SwitchModel(context.Background(), cmd, "tools/x", "nope", cast.Watch{})
	var refused cast.Refused
	if !errors.As(err, &refused) || refused.Reason != "cast model tools/x exited 1" {
		t.Fatalf("a silent refusal: %v", err)
	}
	// cast not starting is no refusal.
	if _, _, err := cast.SwitchModel(context.Background(), broken, "tools/x", "a/sonnet", cast.Watch{}); errors.As(err, &refused) {
		t.Fatalf("no cast: %v", err)
	}
	cmd, _ = fake(`{"session":"tools/x"}`, "", 0)
	var ae *cast.AnswerError
	if _, _, err := cast.SwitchModel(context.Background(), cmd, "tools/x", "a/sonnet", cast.Watch{}); !errors.As(err, &ae) {
		t.Fatalf("no outcome: %v", err)
	}
}

// lines sends each write to it on a channel.
type lines chan string

func (l lines) Write(b []byte) (int, error) { l <- string(b); return len(b), nil }

// A watched switch hears cast's stderr as it arrives, before cast exits,
// and answers its stdout and exit when it does.
func TestASwitchHearsStderrWhileCastRuns(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "go")
	cmd := func(ctx context.Context, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "/bin/sh", "-c",
			`echo 'held: x' >&2; while [ ! -f "$0" ]; do sleep 0.01; done; echo '{"outcome":"still"}'; exit 1`, gate)
	}
	heard := make(lines, 4)
	type ended struct {
		sw  cast.Switched
		err error
	}
	done := make(chan ended, 1)
	go func() {
		sw, _, err := cast.SwitchModel(context.Background(), cmd, "tools/x", "a/sonnet", cast.Watch{Stderr: heard})
		done <- ended{sw, err}
	}()
	if l := <-heard; l != "held: x\n" {
		t.Fatalf("heard %q", l)
	}
	select {
	case e := <-done:
		t.Fatalf("cast exited before its gate: %+v", e)
	default:
	}
	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var e *cast.Error
	if got := <-done; got.sw.Outcome != "still" || !errors.As(got.err, &e) || e.Code != 1 {
		t.Fatalf("ended %+v", got)
	}
}

// A watched switch hears stderr as cast writes it, and keeps only the
// first MaxStdout bytes of stdout.
func TestASwitchIsWatched(t *testing.T) {
	cmd, _ := fake(`{"outcome":"cancelled"}`+strings.Repeat(" ", 100), cast.HeldMark+" tools/x is mid-turn\n", 0)
	var heard bytes.Buffer
	got, raw, err := cast.SwitchModel(context.Background(), cmd, "tools/x", "a/sonnet", cast.Watch{Stderr: &heard, MaxStdout: 23})
	if err != nil || got.Outcome != "cancelled" {
		t.Fatalf("switched %+v (%v)", got, err)
	}
	if heard.String() != "held: tools/x is mid-turn\n" || len(raw) != 23 {
		t.Fatalf("heard %q, stdout %q", heard.String(), raw)
	}
}

// Cancel says whether anything was held: {"cancelled": false} is not a
// cancel, and an answer that says nothing reads as one.
func TestACancelSaysWhetherAnythingWasHeld(t *testing.T) {
	for out, want := range map[string]bool{
		`{"session":"tools/x","cancelled":false}`: false,
		`{"session":"tools/x","cancelled":true}`:  true,
		`{"session":"tools/x"}`:                   true,
		"":                                        true,
	} {
		cmd, calls := fake(out, "", 0)
		got, _, err := cast.CancelModel(context.Background(), cmd, "tools/x")
		if err != nil || got != want {
			t.Errorf("%q: %v (%v), want %v", out, got, err, want)
		}
		wantCalls(t, calls, []string{"model", "tools/x", "--cancel", "--json"})
	}
	cmd, _ := fake("", "cast: no live session: tools/x\n", 1)
	if _, _, err := cast.CancelModel(context.Background(), cmd, "tools/x"); err == nil || !strings.Contains(err.Error(), "no live session") {
		t.Fatalf("cancel failing: %v", err)
	}
}

// cast live --json lists the running sessions, and cast restore --from
// reopens them.
func TestLiveAndRestore(t *testing.T) {
	live := `[{"socket":"cast-tools","name":"tools/x","workspace":"tools","dir":"/u/tools","agent":"pi","conversation":"c1"}]`
	cmd, calls := fake(live, "", 0)
	got, raw, err := cast.Live(context.Background(), cmd)
	want := []cast.LiveSession{{Socket: "cast-tools", Name: "tools/x", Workspace: "tools", Dir: "/u/tools", Agent: "pi", Conversation: "c1"}}
	if err != nil || !reflect.DeepEqual(got, want) || string(raw) != live {
		t.Fatalf("live %+v (%v)", got, err)
	}
	wantCalls(t, calls, []string{"live", "--json"})
	cmd, calls = fake(`{"restored":["tools/x"],"skipped":["tools/y"],"failed":[{"name":"tools/z","error":"no folder"}]}`, "", 0)
	r, _, err := cast.Restore(context.Background(), cmd, "/u/.local/state/billet/live-sessions.json")
	wantR := cast.Restored{Restored: []string{"tools/x"}, Skipped: []string{"tools/y"}, Failed: []cast.Failed{{Name: "tools/z", Error: "no folder"}}}
	if err != nil || !reflect.DeepEqual(r, wantR) {
		t.Fatalf("restored %+v (%v)", r, err)
	}
	wantCalls(t, calls, []string{"restore", "--from", "/u/.local/state/billet/live-sessions.json", "--json"})
}

// cast lists a session's socket by its name (tmux -L), not its path:
// FindSession takes the name as the last part of the path a plan holds.
func TestFindSessionTakesASocketListedByName(t *testing.T) {
	list := []cast.Session{
		{Name: "tools/x", Socket: "cast-other", Model: "wrong-socket"},
		{Name: "tools/x", Socket: "cast-tools", Model: "right"},
		{Name: "tools/y", Socket: "/tmp/tmux-501/cast-tools", Model: "by-path"},
	}
	if got := cast.FindSession(list, "/private/tmp/tmux-501/cast-tools", "tools/x"); got == nil || got.Model != "right" {
		t.Fatalf("a socket listed by name: got %+v, want the session on cast-tools", got)
	}
	if got := cast.FindSession(list, "/tmp/tmux-501/./cast-tools", "tools/y"); got == nil || got.Model != "by-path" {
		t.Fatalf("a socket listed by path: got %+v, want it found by its clean path", got)
	}
	if got := cast.FindSession(list, "/tmp/tmux-502/cast-tools", "tools/y"); got != nil {
		t.Fatalf("a socket listed by another path: got %+v, want none", got)
	}
	if got := cast.FindSession(list, "", "tools/x"); got != nil {
		t.Fatalf("no socket: got %+v, want none", got)
	}
}

// A session started before the rename runs on a proj-<workspace> socket and is
// still cast's: a plan that recorded it finds it, and never on the cast-
// socket of the same workspace.
func TestFindSessionTakesALegacyProjSocket(t *testing.T) {
	list := []cast.Session{
		{Name: "tools/x", Socket: "cast-tools", Model: "new"},
		{Name: "tools/x", Socket: "proj-tools", Model: "legacy"},
	}
	if got := cast.FindSession(list, "/private/tmp/tmux-501/proj-tools", "tools/x"); got == nil || got.Model != "legacy" {
		t.Fatalf("a proj- socket: got %+v, want the session on proj-tools", got)
	}
	if got := cast.FindSession(list, "/private/tmp/tmux-501/cast-tools", "tools/x"); got == nil || got.Model != "new" {
		t.Fatalf("a cast- socket: got %+v, want the session on cast-tools", got)
	}
}

// SameSocket cleans both sides of a socket cast listed by its path.
func TestSameSocketCleansBothSides(t *testing.T) {
	for _, c := range []struct {
		listed, path string
		want         bool
	}{
		{"/tmp/tmux-501/./ws", "/tmp/tmux-501/ws", true},
		{"/tmp/tmux-501/ws", "/tmp/tmux-501/./ws", true},
		{"/tmp/tmux-501//ws/", "/tmp/tmux-501/x/../ws", true},
		{"ws", "/tmp/tmux-501/ws", true},
		{"/tmp/tmux-502/ws", "/tmp/tmux-501/ws", false},
		{"", "/tmp/s", false},
		{"ws", "", false},
	} {
		if got := cast.SameSocket(c.listed, c.path); got != c.want {
			t.Errorf("SameSocket(%q, %q) = %v, want %v", c.listed, c.path, got, c.want)
		}
	}
}

// A session's name is <workspace>/<work> in plain words, at most 200
// characters: nothing cast or tmux could read as a flag or another target.
func TestSessionName(t *testing.T) {
	for _, name := range []string{"", "tools", "%3", "tools/x:1.2", "tools/b*", "-x/y", "tools/x y", "a/b/c", strings.Repeat("a", 199) + "/b"} {
		if cast.SessionName(name) {
			t.Errorf("%q is a session's name", name)
		}
	}
	for _, name := range []string{"tools/x", "tools-workspace/large.designs_2", strings.Repeat("a", 198) + "/b"} {
		if !cast.SessionName(name) {
			t.Errorf("%q is not a session's name", name)
		}
	}
}

// A model is at most 128 characters, no control character, no leading dash.
func TestModelName(t *testing.T) {
	for _, m := range []string{"", "-x", strings.Repeat("m", 129), "a/son\nnet", "a/son\x7fnet", "a/\xff"} {
		if cast.ModelName(m) {
			t.Errorf("%q is a model's name", m)
		}
	}
	for _, m := range []string{"a/sonnet", strings.Repeat("é", 128)} {
		if !cast.ModelName(m) {
			t.Errorf("%q is not a model's name", m)
		}
	}
}
