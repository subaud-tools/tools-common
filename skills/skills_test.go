package skills_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tools "github.com/subaud-tools/tools-common"
	"github.com/subaud-tools/tools-common/skills"
)

const body = "---\nname: tool\ndescription: the tool's skill\n---\nnew body\n"

// home points HOME at a fresh temp dir, clears each harness's home
// variable, and returns it.
func home(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	for _, k := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "PI_CODING_AGENT_DIR"} {
		t.Setenv(k, "")
	}
	return h
}

func mkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, p, s string) {
	t.Helper()
	mkdir(t, filepath.Dir(p))
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func install(agents ...string) (string, string, error) {
	var out, errw bytes.Buffer
	err := skills.Install("tool", []byte(body), agents, &out, &errw)
	return out.String(), errw.String(), err
}

func exitCode(err error) int {
	var ee *tools.ExitError
	if errors.As(err, &ee) {
		return ee.Code
	}
	return -1
}

// harnesses makes the three harness homes, pi's skills directory a symlink
// (as a dotfiles install makes it), and returns each one's skills directory
// as it is written through.
func harnesses(t *testing.T, h string) []string {
	t.Helper()
	mkdir(t, filepath.Join(h, ".claude"))
	mkdir(t, filepath.Join(h, ".codex"))
	mkdir(t, filepath.Join(h, ".pi/agent"))
	dots := t.TempDir()
	if err := os.Symlink(dots, filepath.Join(h, ".pi/agent/skills")); err != nil {
		t.Fatal(err)
	}
	return []string{filepath.Join(h, ".claude/skills"), filepath.Join(h, ".codex/skills"), dots}
}

// An existing SKILL.md of another name, or of none, is never replaced, and
// gets no file of the tool's beside it. A skill next to the tool's, and a file
// of the person's own in the tool's, stay when the tool's is written.
func TestInstallRefusesAForeignSkill(t *testing.T) {
	h := home(t)
	foreign := filepath.Join(h, ".claude/skills/tool/SKILL.md")
	for _, theirs := range []string{"---\nname: other\n---\n", "my notes, with no front matter\n"} {
		write(t, foreign, theirs)
		_, errw, err := installFiles(files(), "claude-code")
		if exitCode(err) != 1 || !strings.Contains(errw, "not tool's") {
			t.Fatalf("%v %s", err, errw)
		}
		if got := read(t, foreign); got != theirs {
			t.Error("a foreign skill was overwritten")
		}
		if ents, _ := os.ReadDir(filepath.Dir(foreign)); len(ents) != 1 {
			t.Errorf("wrote beside a foreign skill: %v", ents)
		}
	}
	next, mine := filepath.Join(h, ".claude/skills/mine/SKILL.md"), filepath.Join(h, ".claude/skills/tool/notes.md")
	write(t, next, "---\nname: mine\n---\n")
	write(t, mine, "my notes\n")
	write(t, foreign, "---\nname: tool\n---\nolder\n")
	if _, errw, err := installFiles(files(), "claude-code"); err != nil {
		t.Fatalf("%v %s", err, errw)
	}
	if read(t, next) != "---\nname: mine\n---\n" || read(t, mine) != "my notes\n" || read(t, foreign) != body {
		t.Error("installing the tool's skill changed what is beside it")
	}
}

// Nothing beneath the skills directory may be a symlink: neither the
// skill's directory nor its SKILL.md.
func TestInstallRefusesASymlinkBeneath(t *testing.T) {
	for _, which := range []string{"dir", "file"} {
		t.Run(which, func(t *testing.T) {
			h := home(t)
			skillsDir := filepath.Join(h, ".claude/skills")
			target := t.TempDir()
			keep := filepath.Join(target, "SKILL.md")
			write(t, keep, "---\nname: tool\n---\nkeep me\n")
			switch which {
			case "dir":
				mkdir(t, skillsDir)
				if err := os.Symlink(target, filepath.Join(skillsDir, "tool")); err != nil {
					t.Fatal(err)
				}
			case "file":
				mkdir(t, filepath.Join(skillsDir, "tool"))
				if err := os.Symlink(keep, filepath.Join(skillsDir, "tool/SKILL.md")); err != nil {
					t.Fatal(err)
				}
			}
			_, errw, err := install("claude-code")
			if exitCode(err) != 1 || !strings.Contains(errw, "not tool's") {
				t.Fatalf("%v %s", err, errw)
			}
			if !strings.Contains(read(t, keep), "keep me") {
				t.Error("written through a symlink")
			}
		})
	}
}

// The new SKILL.md is a fresh file renamed into place, with the old one's
// mode: a SKILL.md hard-linked to a file elsewhere leaves that file's bytes.
func TestInstallWritesAFreshFile(t *testing.T) {
	h := home(t)
	outside := filepath.Join(t.TempDir(), "outside")
	write(t, outside, "---\nname: tool\n---\nkeep me\n")
	if err := os.Chmod(outside, 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(h, ".claude/skills/tool/SKILL.md")
	mkdir(t, filepath.Dir(dest))
	if err := os.Link(outside, dest); err != nil {
		t.Fatal(err)
	}
	if out, errw, err := install("claude-code"); err != nil {
		t.Fatalf("%v: %s %s", err, out, errw)
	}
	if got := read(t, outside); !strings.Contains(got, "keep me") {
		t.Errorf("the linked file was written: %q", got)
	}
	if got := read(t, dest); got != body {
		t.Errorf("dest: %q", got)
	}
	if st, err := os.Stat(dest); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("mode not kept: %v %v", st.Mode(), err)
	}
	ents, _ := os.ReadDir(filepath.Dir(dest))
	if len(ents) != 1 {
		t.Errorf("left something beside SKILL.md: %v", ents)
	}
}

// A copy that matches is left alone (its mtime unchanged), a missing one is
// not created, and a SKILL.md of another name is not touched.
func TestRefreshLeavesWhatIsNotStale(t *testing.T) {
	h := home(t)
	harnesses(t, h)
	mkdir(t, filepath.Join(h, ".codex/skills"))
	match := filepath.Join(h, ".claude/skills/tool/SKILL.md")
	write(t, match, body)
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(match, old, old); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(filepath.Dir(match), "feature.md"), feature)
	foreign := filepath.Join(h, ".pi/agent/skills/tool/SKILL.md")
	write(t, foreign, "---\nname: other\n---\n")

	got, err := skills.RefreshFiles("tool", files())
	if err != nil || len(got) != 0 {
		t.Fatalf("rewrote %v, %v", got, err)
	}
	if st, err := os.Stat(match); err != nil || !st.ModTime().Equal(old) {
		t.Errorf("matching copy touched: %v %v", st.ModTime(), err)
	}
	if ents, _ := os.ReadDir(filepath.Join(h, ".codex/skills")); len(ents) != 0 {
		t.Errorf("refresh created a skill that was not installed: %v", ents)
	}
	if s := read(t, foreign); s != "---\nname: other\n---\n" {
		t.Error("a foreign skill was rewritten")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(foreign), "feature.md")); err == nil {
		t.Error("wrote an extra file into another skill")
	}
}

// A skill's name is one directory under the skills directory: a name with a
// path in it is refused, so no directory in between can be a symlink. So is a
// file's, before anything is written: the skill beside the tool's stays, and the
// tool's own isn't left half of one version and half of another.
func TestNameIsOneComponent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	if err := os.MkdirAll(filepath.Join(home, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"group/tool", "..", ".", ""} {
		if err := skills.Install(name, []byte("---\nname: "+name+"\n---\n"), nil, bytes.NewBuffer(nil), bytes.NewBuffer(nil)); err == nil {
			t.Errorf("Install(%q): want an error", name)
		}
		if _, err := skills.Refresh(name, []byte("x")); err == nil {
			t.Errorf("Refresh(%q): want an error", name)
		}
	}

	const older = "---\nname: tool\n---\nolder\n"
	in := filepath.Join(home, ".claude", "skills")
	mine, own, extra := filepath.Join(in, "mine/SKILL.md"), filepath.Join(in, "tool/SKILL.md"), filepath.Join(in, "tool/feature.md")
	for _, name := range []string{"../mine/SKILL.md", "sub/notes.md"} {
		for what, run := range map[string]func(map[string][]byte) error{
			"install": func(fs map[string][]byte) error { _, _, err := installFiles(fs, "claude-code"); return err },
			"refresh": func(fs map[string][]byte) error { _, err := skills.RefreshFiles("tool", fs); return err },
		} {
			write(t, mine, "---\nname: mine\n---\n")
			write(t, own, older)
			write(t, extra, "older\n")
			fs := files()
			fs[name] = []byte("the tool's\n")
			if err := run(fs); err == nil {
				t.Errorf("%s took a file named %s", what, name)
			}
			if got := read(t, mine); got != "---\nname: mine\n---\n" {
				t.Errorf("%s of a file named %s wrote over the skill beside it: %q", what, name, got)
			}
			if read(t, own) != older || read(t, extra) != "older\n" {
				t.Errorf("%s of a file named %s left the tool's skill half updated", what, name)
			}
		}
	}
}

const familyBody = "---\nname: using-the-tools\ndescription: the family's map\nowner: family\n---\nnew map\n"

// A family-owned skill (owner: family) is written by any tool, fresh or over
// a family-owned copy, but never over a copy of the same name that is not
// family-owned; Refresh keeps to the same rule. A tool that marks its skill with
// a field of its own doesn't count one of the same name without it as its own.
func TestFamilySkillReplacesOnlyAFamilyCopy(t *testing.T) {
	h := home(t)
	p := filepath.Join(h, ".claude/skills/using-the-tools/SKILL.md")
	var out, errw bytes.Buffer
	if err := skills.Install("using-the-tools", []byte(familyBody), []string{"claude-code"}, &out, &errw); err != nil {
		t.Fatalf("fresh: %v %s", err, errw.String())
	}
	write(t, p, "---\nname: using-the-tools\nowner: family\n---\nan older tool's map\n")
	if err := skills.Install("using-the-tools", []byte(familyBody), []string{"claude-code"}, &out, &errw); err != nil || read(t, p) != familyBody {
		t.Fatalf("over a family copy: %v %s", err, errw.String())
	}
	// It tells of the family's mark in its text, which doesn't make it theirs.
	mine := "---\nname: using-the-tools\n---\nthe user's own, not\nowner: family\n"
	write(t, p, mine)
	errw.Reset()
	err := skills.Install("using-the-tools", []byte(familyBody), []string{"claude-code"}, &out, &errw)
	if exitCode(err) != 1 || !strings.Contains(errw.String(), "not family-owned") || read(t, p) != mine {
		t.Fatalf("over the user's own: %v %s %q", err, errw.String(), read(t, p))
	}
	if got, err := skills.Refresh("using-the-tools", []byte(familyBody)); err != nil || len(got) != 0 || read(t, p) != mine {
		t.Fatalf("refresh over the user's own: %v %v", got, err)
	}
	if !skills.FamilyOwned([]byte(familyBody)) || skills.FamilyOwned([]byte(mine)) {
		t.Error("FamilyOwned")
	}
	marker := map[string]string{"muda-owned": "muda"}
	for body, want := range map[string]bool{
		"---\nname: muda\nmuda-owned: muda\n---\n":         true,
		"---\nname: muda\n---\nthe user's own\n":           false,
		"---\nname: muda\nmuda-owned: true\n---\n":         false,
		"---\nname: muda\n---\nmuda-owned: muda\n":         false,
		"---\nname: muda-mine\nmuda-owned: muda\n---\nx\n": false,
	} {
		if got := skills.OwnsWithMarkers("muda", []byte(body), marker); got != want {
			t.Errorf("counts as the tool's own: %v, want %v, for\n%s", got, want, body)
		}
	}
}

const feature = "# feature\nnew feature\n"

func files() map[string][]byte {
	return map[string][]byte{"SKILL.md": []byte(body), "feature.md": []byte(feature)}
}

func installFiles(fs map[string][]byte, agents ...string) (string, string, error) {
	var out, errw bytes.Buffer
	err := skills.InstallFiles("tool", fs, agents, &out, &errw)
	return out.String(), errw.String(), err
}

// An extra file that is a symlink is not written through, and is reported.
func TestInstallFilesRefusesSymlinkedExtraFile(t *testing.T) {
	h := home(t)
	keep := filepath.Join(t.TempDir(), "feature.md")
	write(t, keep, "keep me\n")
	dir := filepath.Join(h, ".claude/skills/tool")
	mkdir(t, dir)
	if err := os.Symlink(keep, filepath.Join(dir, "feature.md")); err != nil {
		t.Fatal(err)
	}
	_, errw, err := installFiles(files(), "claude-code")
	if exitCode(err) != 1 || !strings.Contains(errw, "feature.md") || !strings.Contains(errw, "not tool's") {
		t.Fatalf("%v %s", err, errw)
	}
	if got := read(t, keep); got != "keep me\n" {
		t.Errorf("written through a symlink: %q", got)
	}
}
