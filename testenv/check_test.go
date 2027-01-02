package testenv_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/subaud-tools/tools-common/testenv"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// withMain is a test file of package pkg whose TestMain calls Main, through
// an import name of its own.
func withMain(pkg string) string {
	return "package " + pkg + `

import (
	"os"
	"testing"

	te "github.com/subaud-tools/tools-common/testenv"
)

func TestMain(m *testing.M) { os.Exit(te.Main(m)) }
`
}

// module writes a go.mod at root that resolves this repository's testenv
// from the checkout, so go list loads the fixture's imports.
func module(t *testing.T, root string) {
	t.Helper()
	repo, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "go.mod"), "module example.com/m\n\ngo 1.26\n\n"+
		"require github.com/subaud-tools/tools-common v0.0.0\n\n"+
		"replace github.com/subaud-tools/tools-common => "+repo+"\n")
}

// A package with tests is named when it has no TestMain, and when its TestMain
// runs them without Main. One whose tests are all in its _test package counts.
func TestCheckEveryPackageNamesThePackageWithoutTheCall(t *testing.T) {
	root := t.TempDir()
	module(t, root)
	write(t, filepath.Join(root, "a", "a.go"), "package a\n")
	write(t, filepath.Join(root, "a", "main_test.go"), withMain("a"))
	write(t, filepath.Join(root, "b", "b.go"), "package b\n")
	write(t, filepath.Join(root, "b", "b_test.go"), "package b\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {}\n")
	write(t, filepath.Join(root, "c", "c.go"), "package c\n")

	f := run(t, func(tb testing.TB) { testenv.CheckEveryPackage(tb, root) })
	if !f.Failed() || !strings.Contains(f.log.String(), "example.com/m/b") || strings.Contains(f.log.String(), "example.com/m/a") || strings.Contains(f.log.String(), "example.com/m/c") {
		t.Fatalf("want a failure naming only example.com/m/b, got failed=%v:\n%s", f.Failed(), f.log.String())
	}

	write(t, filepath.Join(root, "b", "main_test.go"), strings.Replace(withMain("b"), "te.Main(m)", "m.Run()", 1)+"\nvar _ = te.Env\n")
	if f := run(t, func(tb testing.TB) { testenv.CheckEveryPackage(tb, root) }); !strings.Contains(f.log.String(), "example.com/m/b") {
		t.Fatalf("a TestMain that doesn't call Main passed:\n%s", f.log.String())
	}

	if f := run(t, func(tb testing.TB) {
		testenv.CheckEveryPackage(tb, root, testenv.Skip{Package: "example.com/m/b", Reason: "it needs the real HOME"})
	}); f.Failed() {
		t.Fatalf("skipped package still failed:\n%s", f.log.String())
	}

	write(t, filepath.Join(root, "b", "main_test.go"), withMain("b"))
	if f := run(t, func(tb testing.TB) { testenv.CheckEveryPackage(tb, root) }); f.Failed() {
		t.Fatalf("failed once every package calls Main:\n%s", f.log.String())
	}

	write(t, filepath.Join(root, "d", "d.go"), "package d\n")
	write(t, filepath.Join(root, "d", "d_test.go"), "package d_test\n\nimport \"testing\"\n\nfunc TestD(t *testing.T) {}\n")
	if f := run(t, func(tb testing.TB) { testenv.CheckEveryPackage(tb, root) }); !strings.Contains(f.log.String(), "example.com/m/d") {
		t.Fatalf("a package whose tests are all in d_test passed without the call:\n%s", f.log.String())
	}
	write(t, filepath.Join(root, "d", "main_test.go"), withMain("d_test"))
	if f := run(t, func(tb testing.TB) { testenv.CheckEveryPackage(tb, root) }); f.Failed() {
		t.Fatalf("failed once d_test calls Main:\n%s", f.log.String())
	}
}

func TestCheckEveryPackageWantsAReasonToSkip(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "go.mod"), "module example.com/m\n\ngo 1.26\n")
	write(t, filepath.Join(root, "b", "b_test.go"), "package b\n")
	if f := run(t, func(tb testing.TB) {
		testenv.CheckEveryPackage(tb, root, testenv.Skip{Package: "example.com/m/b"})
	}); !f.Failed() {
		t.Fatal("a skip with no reason passed")
	}
}
