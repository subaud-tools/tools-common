package testenv

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// importPath is this package's, as a test file imports it.
const importPath = "github.com/subaud-tools/tools-common/testenv"

// Skip leaves a package out of CheckEveryPackage, for a reason.
type Skip struct {
	Package string // its import path
	Reason  string // why it can't call Main
}

// CheckEveryPackage fails, once, naming each package of the module at root
// that has tests but no TestMain calling testenv.Main. A package in skip is
// left out; each skip needs its reason.
func CheckEveryPackage(t testing.TB, root string, skip ...Skip) {
	t.Helper()
	skipped := map[string]bool{}
	for _, s := range skip {
		if strings.TrimSpace(s.Reason) == "" {
			t.Fatalf("testenv: skip of %s has no reason", s.Package)
		}
		skipped[s.Package] = true
	}
	cmd := exec.Command("go", "list", "-test", "-f",
		`{{.ImportPath}}{{"\t"}}{{.Dir}}{{"\t"}}{{join .TestGoFiles " "}}{{"\t"}}{{join .XTestGoFiles " "}}`, "./...")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		msg := ""
		if ee, ok := err.(*exec.ExitError); ok { //nolint:errorlint // only for its stderr
			msg = string(ee.Stderr)
		}
		t.Fatalf("go list in %s: %v\n%s", root, err, msg)
	}
	var missing []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			continue
		}
		path, dir := f[0], f[1]
		// -test lists each package's test variants too; the package itself
		// carries its test files.
		if strings.Contains(path, " ") || strings.HasSuffix(path, ".test") || skipped[path] {
			continue
		}
		files := strings.Fields(f[2] + " " + f[3])
		if len(files) == 0 {
			continue
		}
		ok, err := callsMain(dir, files)
		if err != nil {
			t.Fatalf("testenv: %s: %v", path, err)
		}
		if !ok {
			missing = append(missing, path)
		}
	}
	if len(missing) > 0 {
		t.Errorf("these packages have tests but no TestMain calling testenv.Main "+
			"(add func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }):\n\t%s",
			strings.Join(missing, "\n\t"))
	}
}

// callsMain says whether one of files, in dir, has a TestMain whose body
// calls testenv.Main.
func callsMain(dir string, files []string) (bool, error) {
	fset := token.NewFileSet()
	for _, name := range files {
		file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return false, err
		}
		local := ""
		for _, imp := range file.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); p == importPath {
				local = "testenv"
				if imp.Name != nil {
					local = imp.Name.Name
				}
			}
		}
		if local == "" {
			continue
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name.Name != "TestMain" || fn.Body == nil {
				continue
			}
			found := false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return !found
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Main" {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == local {
						found = true
					}
				}
				return !found
			})
			if found {
				return true, nil
			}
		}
	}
	return false, nil
}
