package page

import (
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var (
	jsFunc   = regexp.MustCompile(`(?m)^export (?:async )?function\*? ?(\w+)`)
	jsDecl   = regexp.MustCompile(`(?m)^export (?:const|let|class) (\w+)`)
	jsList   = regexp.MustCompile(`(?m)^export \{([^}]+)\}`)
	dtsValue = regexp.MustCompile(`(?m)^export (?:declare )?(?:function|const|class) (\w+)`)
	reexport = regexp.MustCompile(`(?m)^export \* from '([^']+)';`)
	specRE   = regexp.MustCompile(`(?m)(?:^import|^export)[^'"\n]*?from\s*['"]([^'"]+)['"]|import\(\s*['"]([^'"]+)['"]`)
)

// modules are the ES modules kit.js re-exports; boot.js and mockup.js are
// classic scripts.
func modules(t *testing.T) []string {
	t.Helper()
	var out []string
	es, _ := fs.ReadDir(FS(), ".")
	for _, e := range es {
		if n := e.Name(); strings.HasSuffix(n, ".js") && n != "kit.js" && n != "boot.js" && n != "mockup.js" {
			out = append(out, n)
		}
	}
	return out
}

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(FS(), name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func names(res []*regexp.Regexp, src string) map[string]bool {
	out := map[string]bool{}
	for _, re := range res {
		for _, m := range re.FindAllStringSubmatch(src, -1) {
			for _, n := range strings.Split(m[1], ",") {
				n = strings.TrimSpace(n)
				if i := strings.Index(n, " as "); i >= 0 {
					n = strings.TrimSpace(n[i+4:])
				}
				if n != "" {
					out[n] = true
				}
			}
		}
	}
	return out
}

func keys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestDTSMatchesExports(t *testing.T) {
	js := map[string]bool{}
	for _, m := range modules(t) {
		for n := range names([]*regexp.Regexp{jsFunc, jsDecl, jsList}, read(t, m)) {
			js[n] = true
		}
	}
	dts := names([]*regexp.Regexp{dtsValue}, read(t, "kit.d.ts"))
	if strings.Join(keys(js), " ") != strings.Join(keys(dts), " ") {
		t.Errorf("value exports differ:\n  js:   %v\n  d.ts: %v", keys(js), keys(dts))
	}
}

func TestKitReexportsAll(t *testing.T) {
	got := map[string]bool{}
	for _, m := range reexport.FindAllStringSubmatch(read(t, "kit.js"), -1) {
		got[path.Base(m[1])] = true
	}
	for _, m := range modules(t) {
		if !got[m] {
			t.Errorf("kit.js does not re-export %s", m)
		}
	}
}

func TestImportsStayInKit(t *testing.T) {
	ok := regexp.MustCompile(`^\./(?:[a-z]+|vendor/[a-z]+\.esm)\.js$`)
	es, _ := fs.ReadDir(FS(), ".")
	for _, e := range es {
		if !strings.HasSuffix(e.Name(), ".js") {
			continue
		}
		for _, m := range specRE.FindAllStringSubmatch(read(t, e.Name()), -1) {
			spec := m[1] + m[2]
			if !ok.MatchString(spec) {
				t.Errorf("%s imports %q; kit assets import only ./<module>.js or ./vendor/<name>.esm.js", e.Name(), spec)
			}
		}
	}
}

// Every wizard class kit.css styles is one wizard.js draws: no rule for a part
// the wizard doesn't have.
func TestWizardCSSIsDrawn(t *testing.T) {
	js := read(t, "wizard.js")
	for _, c := range keys(names([]*regexp.Regexp{regexp.MustCompile(`\.(kit-wiz[\w-]*)`)}, read(t, "kit.css"))) {
		if !strings.Contains(js, c) {
			t.Errorf("kit.css styles .%s, which wizard.js never draws", c)
		}
	}
}
