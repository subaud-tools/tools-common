package channelmcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"regexp"
	"sort"
	"strings"
	"time"

	tools "github.com/subaud-tools/tools-common"
	"github.com/subaud-tools/tools-common/harness"
)

// ReportEvent is what a harness reports back about an event the tool handed
// over: pi's channels.tools sends it as notifications/channels/report, and a
// Claude Code mod as `<tool> report ...` (see Report).
type ReportEvent string

const (
	// ReportHeld: the event is buffered because the agent is mid-turn.
	ReportHeld ReportEvent = "held"
	// ReportLanded: the event is in the context of the agent's turn.
	ReportLanded ReportEvent = "landed"
	// ReportTurnEnded: the agent's turn ended. It names no event: the tool
	// resolves it against what landed in that session and has not ended.
	ReportTurnEnded ReportEvent = "turn_ended"
	// ReportActivity: the session started or stopped working (a turn or a
	// background agent is running, or none is). It names no event: a harness
	// sends {event: "activity", working: true|false} whenever that changes and
	// each time it connects, and the tool receives the token ActivityWorking
	// or ActivityIdle.
	ReportActivity ReportEvent = "activity"
	// ReportWakeups: the session's pending wake-ups (pi-wakeup's timers),
	// which a tool that can't read the harness's own state learns this way.
	// It names no event: a harness sends {event: "wakeups", wakeups:
	// [{fire_at: <RFC 3339>, reason?: ...}, ...]} whenever the set changes
	// and each time it connects, an empty list when none is pending, and the
	// tool receives the fire times as one token (see ParseWakeups). Only pi
	// sends it; there is no `<tool> report wakeups`.
	ReportWakeups ReportEvent = "wakeups"
	// ReportWaiting: what the session waits on, from what its harness sees.
	// It names no event: a harness sends {event: "waiting", waiting: {kind:
	// "tool", name, since}} while a tool call runs (the earliest still
	// running), {kind: "provider-error", message, at} when a turn stopped on
	// the provider's error, or {} when neither holds, whenever that changes
	// and each time it connects. The tool receives one token (see
	// ParseWaiting), "" for nothing. Only a tool's name is carried, never its
	// arguments, and a message has its token-like runs redacted
	// (RedactSecrets).
	ReportWaiting ReportEvent = "waiting"
)

// The kinds of thing a session waits on (Waiting.Kind).
const (
	WaitingTool          = "tool"
	WaitingProviderError = "provider-error"
)

// MaxWaitingText is the most characters a waiting report's tool name or
// message keeps; the rest is cut.
const MaxWaitingText = 300

// Waiting is what a waiting report says the session waits on. The zero value
// is nothing.
type Waiting struct {
	// Kind is WaitingTool, WaitingProviderError, or "" for nothing.
	Kind string
	// Name is the tool's name (WaitingTool).
	Name string
	// Message is the provider's error (WaitingProviderError).
	Message string
	// Since is when the tool call started, or when the error came.
	Since time.Time
}

// waitingWire is a waiting report's object, and its token's JSON.
type waitingWire struct {
	Kind    string `json:"kind,omitempty"`
	Name    string `json:"name,omitempty"`
	Since   string `json:"since,omitempty"`
	Message string `json:"message,omitempty"`
	At      string `json:"at,omitempty"`
}

// secretRun is what RedactSecrets replaces: a Bearer credential; a key
// starting sk-, pk-, ghp_, gho_ or xox?- (a masked one such as sk-...abcd
// included); or any run of 20 or more of [A-Za-z0-9_-+/=]. channels.tools'
// waiting.ts holds the same pattern.
var secretRun = regexp.MustCompile(`(?i:\bbearer)\s+\S+|\b(?:sk|pk)-[A-Za-z0-9_\-*+/=]*(?:\.+[A-Za-z0-9_\-*+/=]+)*|\bgh[po]_[A-Za-z0-9_]*|\bxox[A-Za-z]-[A-Za-z0-9\-]*|[A-Za-z0-9_\-+/=]{20,}`)

// RedactSecrets replaces each token-like run in s with "[redacted]": a
// provider's error can echo a key, and a waiting report's message is kept
// and synced by the tool that receives it.
func RedactSecrets(s string) string {
	return secretRun.ReplaceAllString(s, "[redacted]")
}

// cut keeps the first MaxWaitingText characters of s.
func cut(s string) string {
	if r := []rune(s); len(r) > MaxWaitingText {
		return string(r[:MaxWaitingText])
	}
	return s
}

// waitingToken checks a waiting report's object and makes its token: "" for
// nothing, else the object as JSON with its time in UTC and its text cut.
// known is false for a kind this package doesn't know.
func waitingToken(w waitingWire) (token string, known bool, err error) {
	var out waitingWire
	switch w.Kind {
	case "":
		return "", true, nil
	case WaitingTool:
		if w.Name == "" {
			return "", true, errors.New("a tool with no name")
		}
		t, err := time.Parse(time.RFC3339Nano, w.Since)
		if err != nil {
			return "", true, fmt.Errorf("since %q is not RFC 3339", w.Since)
		}
		out = waitingWire{Kind: w.Kind, Name: cut(w.Name), Since: t.UTC().Format(time.RFC3339Nano)}
	case WaitingProviderError:
		t, err := time.Parse(time.RFC3339Nano, w.At)
		if err != nil {
			return "", true, fmt.Errorf("at %q is not RFC 3339", w.At)
		}
		out = waitingWire{Kind: w.Kind, Message: cut(RedactSecrets(w.Message)), At: t.UTC().Format(time.RFC3339Nano)}
	default:
		return "", false, nil
	}
	b, err := json.Marshal(out)
	return string(b), true, err
}

// ParseWaiting reads the token a waiting report reaches OnReport with back
// into what the session waits on: "" is the zero Waiting (nothing). diazo
// and any other tool that takes the report use it, so the token's format
// lives in this package alone.
func ParseWaiting(token string) (Waiting, error) {
	if token == "" {
		return Waiting{}, nil
	}
	var w waitingWire
	if err := json.Unmarshal([]byte(token), &w); err != nil {
		return Waiting{}, fmt.Errorf("waiting token %q: %w", token, err)
	}
	when := w.Since
	if w.Kind == WaitingProviderError {
		when = w.At
	}
	t, err := time.Parse(time.RFC3339Nano, when)
	if err != nil {
		return Waiting{}, fmt.Errorf("waiting token %q: %w", token, err)
	}
	return Waiting{Kind: w.Kind, Name: w.Name, Message: w.Message, Since: t}, nil
}

// The token an activity report reaches OnReport and ReportFunc with.
const (
	ActivityWorking = "working"
	ActivityIdle    = "idle"
)

// MetaReport is the meta key that carries an event's report token: the tool
// sets it on Notify, a harness hands the token back unchanged in its reports,
// and Lines also prints it as the line's top-level "report" field.
const MetaReport = "report"

// reportMethod is the client notification a harness sends to report.
const reportMethod = "notifications/channels/report"

// wakeupsToken is a wakeups report's token: the fire times sorted, in UTC,
// as RFC 3339 with nanoseconds, joined by commas; "" for none.
func wakeupsToken(times []time.Time) string {
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	parts := make([]string, len(times))
	for i, t := range times {
		parts[i] = t.UTC().Format(time.RFC3339Nano)
	}
	return strings.Join(parts, ",")
}

// ParseWakeups reads the token a wakeups report reaches OnReport with back
// into its fire times, in order: "" is nil (no wake-up pending). diazo and
// any other tool that takes the report use it, so the token's format lives
// in this package alone.
func ParseWakeups(token string) ([]time.Time, error) {
	if token == "" {
		return nil, nil
	}
	parts := strings.Split(token, ",")
	times := make([]time.Time, len(parts))
	for i, p := range parts {
		t, err := time.Parse(time.RFC3339Nano, p)
		if err != nil {
			return nil, fmt.Errorf("wakeups token %q: %w", token, err)
		}
		times[i] = t
	}
	return times, nil
}

// report hands one report notification to OnReport. With no OnReport it is
// ignored, as every other notification is. An event this package doesn't
// know is ignored silently, so a harness can add events without every older
// tool complaining; so is a waiting of a kind it doesn't know. A known event
// that is not {event: held|landed|turn_ended, report: <token>} (held and
// landed need the token), {event: activity, working: true|false}, {event:
// wakeups, wakeups: [{fire_at: <RFC 3339>}, ...]} (the list may be empty but
// not missing, and every fire_at must parse) or {event: waiting, waiting:
// {...}} (see ReportWaiting; a tool needs its name and since, an error its
// at), or params that aren't an object, is ignored and logged: there is no
// one to answer.
func (s *Server) report(params json.RawMessage) {
	if s.h.OnReport == nil {
		return
	}
	var p struct {
		Event ReportEvent `json:"event"`
		Token string      `json:"report"`
		// Working is activity's flag; a pointer, so a missing one is refused.
		Working *bool `json:"working"`
		// Wakeups is wakeups' list; a pointer, so a missing one is refused.
		Wakeups *[]struct {
			FireAt string `json:"fire_at"`
		} `json:"wakeups"`
		// Waiting is waiting's object; a pointer, so a missing one is refused.
		Waiting *waitingWire `json:"waiting"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		log.Printf("channelmcp: ignored report %s: %v", params, err)
		return
	}
	switch {
	case p.Event == ReportActivity && p.Working != nil:
		p.Token = ActivityIdle
		if *p.Working {
			p.Token = ActivityWorking
		}
	case p.Event == ReportWakeups && p.Wakeups != nil:
		times := make([]time.Time, len(*p.Wakeups))
		for i, w := range *p.Wakeups {
			t, err := time.Parse(time.RFC3339Nano, w.FireAt)
			if err != nil {
				log.Printf("channelmcp: ignored report %s: fire_at %q is not RFC 3339", params, w.FireAt)
				return
			}
			times[i] = t
		}
		p.Token = wakeupsToken(times)
	case p.Event == ReportWaiting && p.Waiting != nil:
		token, known, err := waitingToken(*p.Waiting)
		if !known {
			return // a kind from a newer harness
		}
		if err != nil {
			log.Printf("channelmcp: ignored report %s: %v", params, err)
			return
		}
		p.Token = token
	case p.Event == ReportTurnEnded:
	case (p.Event == ReportHeld || p.Event == ReportLanded) && p.Token != "":
	case p.Event != ReportHeld && p.Event != ReportLanded && p.Event != ReportActivity && p.Event != ReportWakeups && p.Event != ReportWaiting:
		return // an event from a newer harness
	default:
		log.Printf("channelmcp: ignored report %s: want event held|landed with a token, turn_ended, activity with working true|false, wakeups with a list of fire_at, or waiting with an object", params)
		return
	}
	s.h.OnReport(p.Event, p.Token)
}

// ReportFunc delivers one report to the tool's own server, the same way the
// tool's channel hands its server what OnReport receives. session is the
// harness session the report is about.
type ReportFunc func(session string, event ReportEvent, token string) error

// ReportCommand is `<tool> report held <token>`, `<tool> report landed
// <token>`, `<tool> report turn-ended`, `<tool> report activity
// working|idle` and `<tool> report waiting tool <name> <since>|none`, which
// the tool's Claude Code mod runs when an event's prompt is still waiting a
// second after it was submitted (the agent is mid-turn), when it starts a
// turn, when a turn completes, when the session starts or stops working (and
// once at session start), and when a tool call has run a while or none does
// (and once at session start). It reads the session the way watch
// does (harness.FromEnv) and hands the report to deliver; it prints nothing.
// In a bridge child it delivers nothing, since the hosting pi session's
// channel reports for it. A tool mounts it in one line:
//
//	app.Register(channelmcp.ReportCommand(deliver))
func ReportCommand(deliver ReportFunc) tools.Command {
	return tools.Command{
		Name:     "report",
		Summary:  "tell the server an event is held, landed in the agent's turn, the turn ended, the session is working or idle, or what it waits on (run by the Claude Code plugin)",
		Synopsis: "report held <token> | report landed <token> | report turn-ended | report activity working|idle | report waiting tool <name> <since> | report waiting none",
		Run: func(args []string, _, _ io.Writer) error {
			event, token, err := parseReport(args)
			if err != nil {
				return err
			}
			c := harness.FromEnv()
			if c.Child {
				return nil
			}
			if c.SessionID == "" {
				return errors.New("no session id (not under Claude Code or pi): there is no session to report for")
			}
			return deliver(c.SessionID, event, token)
		},
	}
}

func parseReport(args []string) (ReportEvent, string, error) {
	switch {
	case len(args) == 2 && args[0] == "held" && args[1] != "":
		return ReportHeld, args[1], nil
	case len(args) == 2 && args[0] == "landed" && args[1] != "":
		return ReportLanded, args[1], nil
	case len(args) == 1 && args[0] == "turn-ended":
		return ReportTurnEnded, "", nil
	case len(args) == 2 && args[0] == "activity" && (args[1] == ActivityWorking || args[1] == ActivityIdle):
		return ReportActivity, args[1], nil
	case len(args) == 2 && args[0] == "waiting" && args[1] == "none":
		return ReportWaiting, "", nil
	case len(args) == 4 && args[0] == "waiting" && args[1] == WaitingTool:
		if token, _, err := waitingToken(waitingWire{Kind: WaitingTool, Name: args[2], Since: args[3]}); err == nil {
			return ReportWaiting, token, nil
		}
	}
	return "", "", tools.UsageError{Msg: "usage: report held <token> | report landed <token> | report turn-ended | report activity working|idle | report waiting tool <name> <since> | report waiting none"}
}
