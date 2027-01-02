package tools_test

import (
	"bytes"
	"flag"
	"io"
	"slices"
	"strings"
	"testing"

	tools "github.com/subaud-tools/tools-common"
	"github.com/subaud-tools/tools-common/pageserve"
	"github.com/subaud-tools/tools-common/setupbundle"
)

// Asking for a command's help prints it and never runs the command: every
// command the module makes, a tool's own in a built-in's place that declares
// no help text, and one that reads its own flags.
func TestHelpNeverActs(t *testing.T) {
	skillRead := false
	pages := pageserve.Commands{
		Spec:  pageserve.Spec{Tool: "demo"},
		Skill: func() ([]byte, error) { skillRead = true; return nil, io.EOF },
	}
	a := tools.New(tools.Config{Name: "demo", Domain: "demo.example"})
	for _, c := range []tools.Command{
		pages.ServeCommand(pageserve.Help{}),
		pages.ChannelCommand(strings.NewReader(""), pageserve.Help{}),
		pages.WatchCommand(pageserve.Help{}),
		pages.ReportCommand(),
		pages.SkillsCommand(),
		setupbundle.BundleCommand("demo", "1.0.0", setupbundle.Source{}),
		{Name: "update", Run: func([]string, io.Writer, io.Writer) error { return nil }},
		{Name: "send", Aliases: []string{"post"}, Summary: "send it", Synopsis: "TEXT", Run: func([]string, io.Writer, io.Writer) error { return nil }},
		{Name: "routed"}, // self-routed: the tool answers its -h, not Dispatch
	} {
		a.Register(c)
	}

	// A sub-verb's -h goes to the command, whose own parsing must answer it.
	var out, errw bytes.Buffer
	if code := a.Dispatch([]string{"skills", "install", "-h"}, &out, &errw); code != 0 || skillRead || !strings.Contains(out.String(), "Usage: demo skills install") {
		t.Errorf("skills install -h: exit %d, read the skill %v, printed %q %q", code, skillRead, out.String(), errw.String())
	}

	// A command with no help declared answers -h as it reads its flags.
	wiped := false
	own := tools.New(tools.Config{Name: "demo", Domain: "demo.example"})
	own.Register(tools.Command{Name: "wipe", Run: func(args []string, out, _ io.Writer) error {
		fs := flag.NewFlagSet("wipe", flag.ContinueOnError)
		fs.Bool("all", false, "every one")
		if err := tools.ParseFlags(fs, args, out); err != nil {
			return err
		}
		wiped = true
		return nil
	}})
	out.Reset()
	if code := own.Dispatch([]string{"wipe", "-all", "-h"}, &out, &errw); code != 0 || wiped || !strings.Contains(out.String(), "every one") {
		t.Errorf("wipe -all -h: exit %d, ran %v, printed %q %q", code, wiped, out.String(), errw.String())
	}

	var ran []string
	names := a.StubRuns(func(name string) { ran = append(ran, name) })
	for _, want := range []string{"version", "help", "update", "login", "logout", "man", "commands"} {
		if !slices.Contains(names, want) || !a.HasBuiltin(want) {
			t.Errorf("%s: registered %v, HasBuiltin %v, want both", want, slices.Contains(names, want), a.HasBuiltin(want))
		}
	}
	for word, want := range map[string]bool{"-h": true, "--help": true, "-v": true, "--version": true, "serve": false, "nope": false} {
		if a.HasBuiltin(word) != want {
			t.Errorf("HasBuiltin(%q) = %v, want %v", word, !want, want)
		}
	}
	check := func(name string, args ...string) {
		t.Helper()
		ran = nil
		var out, errw bytes.Buffer
		code := a.Dispatch(args, &out, &errw)
		if code != 0 || ran != nil || !strings.HasPrefix(out.String(), "Usage: demo "+name) {
			t.Errorf("demo %s: exit %d, ran %v, printed %q %q", strings.Join(args, " "), code, ran, out.String(), errw.String())
		}
	}
	for _, name := range names {
		check(name, "help", name)
		if name == "routed" {
			if code := a.Dispatch([]string{name, "-h"}, io.Discard, io.Discard); code != 2 {
				t.Errorf("routed -h: exit %d, want 2 (refused, as before)", code)
			}
			continue
		}
		for _, arg := range []string{"-h", "--help", "-help", "--h"} {
			check(name, name, arg)
		}
	}
	check("serve", "serve", "--stop", "-h")
	check("logout", "logout", "now", "--help")
	check("logout", "help", "logout", "-h")
	check("send", "post", "hello", "-h")
}
