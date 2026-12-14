package pageserve

// The channel: the MCP server each agent session starts (Claude Code through
// the tool's plugin, pi through channels.tools). It gives the agent the
// tool's tools, and a tool call starts serve when it isn't running. Under pi
// it registers the session's presence, holds serve's event stream open,
// claims the human's Sends with POST /api/agent/claim when it connects and on
// each deliver event, and injects each one as a notifications/claude/channel
// event; that loop never starts serve. Under Claude Code
// `<tool> watch` runs that loop instead and prints each Send as a JSON line
// for the plugin's mod. Moved from cull's internal/cull/channel/channel.go.
//
// stdout carries MCP frames only; every log line goes to the Log writer
// (stderr in the command).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/subaud-tools/tools-common/channelmcp"
	"github.com/subaud-tools/tools-common/harness"
	"github.com/subaud-tools/tools-common/localweb"
)

// Spec is what a tool's channel is made of: its tools, and how it reads its
// serve's answers. Everything else is the same in every tool.
type Spec struct {
	Tool         string // the tool's name, as its MCP server and in logs
	Version      string
	Instructions string            // the standing rules the agent gets with the channel
	Tools        []channelmcp.Tool // each connection's first list
	// Call runs one of Tools for the agent. ch.Server.SetTools replaces the
	// list for ch's connection alone (a shared channel's other sessions keep
	// theirs) and tells the agent, which lists again.
	Call func(ctx context.Context, ch *Channel, name string, args json.RawMessage) (string, error)
	// Root resolves the session's project from its folder: the loop runs only
	// when it does, and presence and the claim name the session's folder as
	// the root its Sends come from. nil: the tool has no project, and they
	// name no root.
	Root func(cwd string) (string, error)
	// Scope is the root presence and the claim name, from the session's folder,
	// for a tool whose loop runs in any folder; it takes Root's place there
	// and gates nothing.
	Scope func(cwd string) string
	// Wake reads one claimed Send, the 200 body of POST /api/agent/claim
	// (serve wires Delivery), into the event pushed to the agent; ok is false
	// when it is not one to push, which is logged.
	Wake func(body json.RawMessage) (text string, meta map[string]string, ok bool)
	// Answers names what the human sends, in the channel's log lines:
	// "the user's answers".
	Answers string
	// NoPresence: serve has no POST /api/agent/presence, so the loop only
	// listens and claims.
	NoPresence bool
	// PresenceBody is the body of POST /api/agent/presence for id (nil:
	// {session, harness, label, root, tmux_socket, tmux_pane}, root left out when
	// the tool has no project and the tmux fields outside tmux). A tool whose
	// serve takes the session's process sends id.PID and id.Started here.
	PresenceBody func(id Identity) any
	// OnServe runs in the loop when the serve it reaches is a new
	// process (its entry's StartedAt changed since the loop last looked),
	// not for the first serve the loop finds; the loop then registers
	// presence with the new serve. A tool that tells the agent what a restart
	// interrupted asks serve here, through ch.Client.Passive(), and pushes
	// with ch.Push. nil: the loop doesn't watch for a new serve.
	OnServe func(ctx context.Context, ch *Channel, e Entry)
}

// Identity is the session a channel serves.
type Identity struct {
	Session string
	Harness string // "claude" or "pi"
	Label   string
	CWD     string
	// PID is the harness's process (the channel's parent: Claude Code and
	// pi's channels.tools start the channel directly). Sessions in one pi
	// process share it, which tells a pi-subagents worker from a fork.
	PID int
	// Started is when PID started, read once from a shared channel's hello
	// (zero when it named no pid or the process couldn't be read). The
	// default presence sends neither; a tool's PresenceBody may, so its serve
	// can tell a session it can't hear from one whose process is gone.
	Started time.Time
	// Where is where the session runs in tmux, zero outside it: the default
	// presence carries it, and a tool's own call adds it with Where.Into.
	Where Where
}

// FromEnv resolves the session by the family rule (tools-common harness).
// Session is "" outside a harness.
func FromEnv() Identity {
	c := harness.FromEnv()
	id := Identity{Session: c.SessionID, CWD: c.CWD, Harness: "pi", PID: os.Getppid(), Where: WhereFrom(os.Getenv)}
	if c.IsClaude() {
		id.Harness = "claude"
	}
	if id.CWD == "" {
		id.CWD, _ = os.Getwd()
	}
	id.Label = id.Harness + " · " + filepath.Base(id.CWD)
	return id
}

// Channel is a running channel.
type Channel struct {
	Spec   Spec
	ID     Identity
	Client *Client
	Server *channelmcp.Server
	Log    io.Writer
	// Open opens a URL in the human's browser (tests replace it).
	Open func(url string) error
	// Retry is how long to wait before trying serve again; Presence how often
	// to refresh presence. Tests shorten them.
	Retry    time.Duration
	Presence time.Duration
	// Poll is unused: it was the long poll's timeout, gone in 0.81.0. It is
	// kept so a caller that still sets it builds.
	Poll time.Duration

	// Push is where the loop sends each Send: Server for `<tool>
	// channel`, a JSON line on stdout for `<tool> watch`. One loop, two
	// outputs.
	Push channelmcp.Pusher
	// ServeOnly is `<tool> channel` under Claude Code: the plugin's mod runs
	// `<tool> watch`, which takes the sends, so this process serves the tools
	// and never waits. Two takers would split a session's sends.
	ServeOnly bool

	// take, when set, gets each claimed Send instead of Push (WaitOne's);
	// true ends the claim with errTaken.
	take    func(json.RawMessage) bool
	findFor time.Duration // how long after a tear rest looks fast for a new serve
	root    string        // the session's project root; "" when it can't be resolved
	rootErr error
	runCtx  context.Context
	reports chan report // pi's reports, posted to serve in order by one goroutine
	// resend is the loop's nudge to postReports: a new serve was found, or
	// serve answered, so serve may lack the session's last activity,
	// wakeups or waiting.
	resend chan struct{}
}

// queueReport hands a report to the goroutine that posts them. A full queue
// drops it, logged without its token: the token is the harness's delivery
// claim, not something a log should carry.
func (ch *Channel) queueReport(event channelmcp.ReportEvent, token string) {
	select {
	case ch.reports <- report{event, token}:
	default:
		ch.logf("dropped report %s: too many waiting", event)
	}
}

// report is one report from the harness, waiting to be posted to serve.
type report struct {
	event channelmcp.ReportEvent
	token string
}

// New builds a channel for id. The project root is spec.Root of the
// session's working directory.
func New(spec Spec, id Identity, c *Client) *Channel {
	ch := &Channel{Spec: spec, ID: id, Client: c, Log: io.Discard, Open: localweb.OpenBrowser,
		findFor: 2 * time.Second, Retry: 5 * time.Second, Presence: 30 * time.Second, Poll: 55 * time.Second, reports: make(chan report, 64), resend: make(chan struct{}, 1)}
	if spec.Root != nil {
		ch.root, ch.rootErr = spec.Root(id.CWD)
	}
	ch.Server = channelmcp.New(channelmcp.Handler{
		Name: spec.Tool, Version: spec.Version, Instructions: spec.Instructions, Tools: spec.Tools,
		Call: func(name string, args json.RawMessage) (string, error) {
			ctx := ch.runCtx
			if ctx == nil {
				ctx = context.Background()
			}
			// A tool call is where a stale serve gets replaced (the loop
			// never does it), so no tool has to ask.
			if err := c.Fresh(ctx); err != nil {
				return "", err
			}
			return spec.Call(ctx, ch, name, args)
		},
		// Run's read loop hands each report over and goes on: posting it
		// to serve waits on the network, and tool calls must not.
		OnReport: ch.queueReport,
	})
	ch.Push = ch.Server
	return ch
}

// ForSession is the channel `<tool> channel` runs: this session, and
// serve-only when the session is Claude Code's (see ServeOnly).
func ForSession(spec Spec, c *Client) *Channel {
	ch, _ := sessionIn(spec, c, "") // no folder to resolve, no error
	return ch
}

// sessionIn is ForSession with dir as the session's folder ("": the harness's).
func sessionIn(spec Spec, c *Client, dir string) (*Channel, error) {
	id := FromEnv()
	if dir != "" {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		id.CWD = abs
		id.Label = id.Harness + " · " + filepath.Base(abs)
	}
	ch := New(spec, id, c)
	ch.ServeOnly = harness.FromEnv().IsClaude()
	return ch, nil
}

// Root is the session's project root, or why it has none (spec.Root's
// answer; "" and nil without one).
func (ch *Channel) Root() (string, error) { return ch.root, ch.rootErr }

func (ch *Channel) logf(format string, args ...any) {
	_, _ = fmt.Fprintf(ch.Log, "%s channel: %s\n", ch.Spec.Tool, fmt.Sprintf(format, args...))
}

// scope is the session's folder: the session covers the repository that
// contains it and every repository inside it (a workspace root), so a Send
// for any of them reaches this session. "" when the tool has no project.
func (ch *Channel) scope() string {
	if ch.Spec.Scope != nil {
		return ch.Spec.Scope(ch.ID.CWD)
	}
	if ch.Spec.Root == nil {
		return ""
	}
	if abs, err := filepath.Abs(ch.ID.CWD); err == nil {
		return abs
	}
	return ch.root
}

// Run serves MCP on r/w and, unless the channel is serve-only, the presence
// and wake loop when the session (and its project) are known.
func (ch *Channel) Run(ctx context.Context, r io.Reader, w io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ch.runCtx = ctx // set before Server.Run starts reading
	if ch.ServeOnly {
		ch.logf("Claude Code session: serving tools only; the %s plugin's `%s watch` delivers %s", ch.Spec.Tool, ch.Spec.Tool, ch.Spec.Answers)
	} else if err := ch.ready(); err != nil {
		ch.logf("%v", err)
	} else {
		go ch.loop(ctx)
		go ch.postReports(ctx)
	}
	return ch.Server.Run(r, w)
}

// postReports posts each report the harness sent to serve, in the order
// sent, until ctx ends. It never starts serve, and while no serve runs it
// logs nothing, as the loop does. A failed post is logged, not retried,
// except activity, wakeups and waiting: the harness sends each again only when it
// reconnects to the channel, so the last of each is posted again, when the
// loop nudges, to a serve it hasn't reached (a restarted serve, or the same
// one after a failed post).
func (ch *Channel) postReports(ctx context.Context) {
	c := ch.Client.Passive()
	// The last activity, wakeups and waiting reports, and the serve each
	// reached ("": none). A wakeups or waiting token of "" (none pending,
	// nothing waited on) is a real one, so whether one came at all is kept
	// apart.
	var activity, activityAt, wakeups, wakeupsAt, waiting, waitingAt string
	var haveWakeups, haveWaiting bool
	post := func(r report) {
		at := serveKey(c)
		err := c.Report(ctx, ch.ID.Session, r.event, r.token)
		if err != nil {
			at = ""
		}
		switch r.event {
		case channelmcp.ReportActivity:
			activity, activityAt = r.token, at
		case channelmcp.ReportWakeups:
			wakeups, wakeupsAt, haveWakeups = r.token, at, true
		case channelmcp.ReportWaiting:
			waiting, waitingAt, haveWaiting = r.token, at, true
		}
		if err != nil && ctx.Err() == nil && !errors.Is(err, ErrNoServe) {
			ch.logf("report %s: %v", r.event, err)
		}
	}
	for {
		select {
		case <-ctx.Done():
			return
		case r := <-ch.reports:
			post(r)
		case <-ch.resend:
			at := serveKey(c)
			if at == "" {
				break
			}
			if activity != "" && at != activityAt {
				post(report{channelmcp.ReportActivity, activity})
			}
			if haveWakeups && at != wakeupsAt {
				post(report{channelmcp.ReportWakeups, wakeups})
			}
			if haveWaiting && at != waitingAt {
				post(report{channelmcp.ReportWaiting, waiting})
			}
		}
	}
}

// nudge tells postReports serve may lack the session's last activity,
// wakeups or waiting.
func (ch *Channel) nudge() {
	select {
	case ch.resend <- struct{}{}:
	default:
	}
}

// Watch is `<tool> watch`: the presence and wake loop alone, until ctx ends.
func (ch *Channel) Watch(ctx context.Context) error {
	if err := ch.ready(); err != nil {
		return err
	}
	ch.loop(ctx)
	return nil
}

// ready says why the loop cannot run: no session, or no project when Spec.Root
// is what names it.
func (ch *Channel) ready() error {
	if ch.ID.Session == "" {
		return fmt.Errorf("no session id (not under Claude Code or pi); %s will not reach this session", ch.Spec.Answers)
	}
	if ch.Spec.Scope != nil {
		return nil
	}
	return ch.rootErr
}

// Announce registers the session's presence with serve through c: the
// loop's passive client, or a tool call's, which starts serve (a tool that
// re-registers when serve answers that it doesn't know the session).
func (ch *Channel) Announce(ctx context.Context, c *Client) error {
	var body any
	if ch.Spec.PresenceBody != nil {
		body = ch.Spec.PresenceBody(ch.ID)
	} else {
		b := map[string]any{"session": ch.ID.Session, "harness": ch.ID.Harness, "label": ch.ID.Label}
		if root := ch.scope(); root != "" {
			b["root"] = root
		}
		ch.ID.Where.Into(b)
		body = b
	}
	_, err := c.Do(ctx, http.MethodPost, "/api/agent/presence", body, nil)
	return err
}

// loop keeps presence fresh, listens on serve's event stream and claims the
// session's Sends (see listen), emitting each as one channel event. serve
// claims a Send for exactly one caller, so an event is never duplicated. A
// delivery the tool's Wake refuses is logged by its size and field names, so
// a lost one leaves a trace. A dropped stream or a new serve goes round the
// loop again, and the claim on connect brings anything sent meanwhile. It
// never starts serve (only a tool call does), and while no serve runs it logs
// nothing.
func (ch *Channel) loop(ctx context.Context) {
	c := ch.Client.Passive()
	var lastPresence time.Time
	var lastErr string
	var seen time.Time // StartedAt of the serve the loop last reached (with OnServe)
	logOnce := func(err error) {
		if errors.Is(err, ErrNoServe) {
			return
		}
		if msg := err.Error(); msg != lastErr {
			ch.logf("%s", msg)
			lastErr = msg
		}
	}
	var tornOf string       // the serve the loop last failed on
	var fastUntil time.Time // when the fast looks after that tear end
	rest := func(at string) bool {
		if at != "" && at != tornOf {
			tornOf, fastUntil = at, time.Now().Add(ch.findFor)
		}
		return ch.rest(ctx, c, at, fastUntil)
	}
	var lastAt string // the serve the loop last found
	for ctx.Err() == nil {
		at := serveKey(c)
		if at != "" && at != lastAt {
			ch.nudge()
		}
		lastAt = at
		if ch.Spec.OnServe != nil {
			if e, err := c.Find(); err == nil && !e.StartedAt.Equal(seen) {
				if !seen.IsZero() {
					ch.Spec.OnServe(ctx, ch, e)
				}
				seen, lastPresence = e.StartedAt, time.Time{}
			}
		}
		if !ch.Spec.NoPresence && time.Since(lastPresence) > ch.Presence {
			if err := ch.Announce(ctx, c); err != nil {
				if ctx.Err() != nil {
					return
				}
				logOnce(err)
				if rest(at) {
					lastPresence = time.Time{}
				}
				continue
			}
			lastPresence, lastErr = time.Now(), ""
			ch.nudge()
		}
		err := ch.listen(ctx, c, &lastPresence, func() { lastErr = "" })
		if ctx.Err() != nil {
			return
		}
		var se *StatusError
		if errors.As(err, &se) {
			lastPresence = time.Time{}
		}
		logOnce(err)
		if rest(at) {
			lastPresence = time.Time{}
		}
	}
}

// push hands one claimed Send to the agent through Push, or logs it refused.
func (ch *Channel) push(got json.RawMessage) {
	text, meta, ok := ch.Spec.Wake(got)
	if !ok {
		ch.logf("refused delivery: %s", refused(got))
		return
	}
	if err := ch.Push.Notify(text, meta); err != nil {
		ch.logf("notify: %v", err)
	}
}

// listen is one turn of the loop: it holds serve's event stream
// open, claims once it is open and on every deliver event, and keeps presence
// fresh meanwhile (lastPresence is the loop's), until ctx ends or the stream
// or a call fails, which it returns for the loop's retry. ok runs once the
// stream is open. A deliver event while a claim is running brings one more
// round, so nothing emitted meanwhile is missed.
func (ch *Channel) listen(ctx context.Context, c *Client, lastPresence *time.Time, ok func()) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	opened := make(chan struct{})
	deliver := make(chan struct{}, 1)
	ended := make(chan error, 1)
	go func() {
		ended <- c.Listen(ctx, func() { close(opened) }, func(typ string, _ json.RawMessage) {
			if typ == DeliverEvent {
				select {
				case deliver <- struct{}{}:
				default:
				}
			}
		})
	}()
	var presence <-chan time.Time // nil without presence: never fires
	var timer *time.Timer
	if !ch.Spec.NoPresence {
		timer = time.NewTimer(max(time.Until(lastPresence.Add(ch.Presence)), 0))
		defer timer.Stop()
		presence = timer.C
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-ended:
			return err
		case <-opened:
			opened = nil
			ok()
			ch.nudge()
			if err := ch.claim(ctx, c); err != nil {
				return err
			}
		case <-deliver:
			if err := ch.claim(ctx, c); err != nil {
				return err
			}
		case <-presence:
			if err := ch.Announce(ctx, c); err != nil {
				return err
			}
			*lastPresence = time.Now()
			ch.nudge()
			timer.Reset(ch.Presence)
		}
	}
}

// errTaken ends claim, and listen, once take has the Send it wanted.
var errTaken = errors.New("took a Send")

// claim takes the session's Sends from serve, one claim at a time, pushing
// each, until serve answers that nothing is left (or take says it is done).
func (ch *Channel) claim(ctx context.Context, c *Client) error {
	for {
		var got json.RawMessage
		code, err := c.Do(ctx, http.MethodPost, "/api/agent/claim", map[string]string{"session": ch.ID.Session, "root": ch.scope()}, &got)
		if err != nil {
			return err
		}
		if code != http.StatusOK || len(got) == 0 {
			return nil
		}
		if ch.take != nil {
			if ch.take(got) {
				return errTaken
			}
			continue
		}
		ch.push(got)
	}
}

// findEvery is how often rest looks for a new serve just after a tear.
const findEvery = 100 * time.Millisecond

// serveKey names the serve Find returns, "" when none runs. A restart can keep
// its port and its token, so its process and start time are in it.
func serveKey(c *Client) string {
	e, err := c.Find()
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%s %s %d %d", e.Base, e.Token, e.PID, e.StartedAt.UnixNano())
}

// rest waits after a failed call to the serve at: for Retry, or until Find
// returns one the loop hasn't reached yet, when it says true, so a restart
// costs no wait. It looks every findEvery until fastUntil, then only as Retry
// ends, so a serve that stays down costs a look per Retry. Each serve gets this
// one early try, so this never spins.
func (ch *Channel) rest(ctx context.Context, c *Client, at string, fastUntil time.Time) bool {
	end := time.Now().Add(ch.Retry)
	for ctx.Err() == nil {
		if k := serveKey(c); k != "" && k != at {
			return true
		}
		left := time.Until(end)
		if left <= 0 {
			return false
		}
		if time.Now().Before(fastUntil) {
			left = min(left, findEvery)
		}
		sleep(ctx, left)
	}
	return false
}

// refused describes a delivery the tool's Wake refused by its size and its
// top-level field names, never its values: they carry the user's words.
func refused(body json.RawMessage) string {
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil {
		return fmt.Sprintf("%d bytes, not a JSON object", len(body))
	}
	names := slices.Sorted(maps.Keys(fields))
	return fmt.Sprintf("%d bytes, fields %s", len(body), strings.Join(names, " "))
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
