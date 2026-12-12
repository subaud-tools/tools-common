// Command check validates a folder of settings lists, as a repo that ships
// lists (the starter) runs it in CI: each must load (decode, validate, Tool
// its file's name) and be Encode's exact bytes, so a list written by hand reads
// as one written by a tool.
//
//	go run github.com/subaud-tools/tools-common/settingslist/cmd/check <dir>
package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/subaud-tools/tools-common/settingslist"
)

func main() { os.Exit(run(os.Args[1:], os.Stderr)) }

// run checks the one folder args names, printing each problem to out: 0 when
// every list is good, 1 when one isn't, 2 on a usage error.
func run(args []string, out io.Writer) int {
	if len(args) != 1 {
		_, _ = fmt.Fprintln(out, "usage: check <dir>")
		return 2
	}
	dir := args[0]
	lists, err := settingslist.Load(dir)
	if err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	code := 0
	for _, l := range lists {
		p := filepath.Join(dir, settingslist.FileName(l.Tool))
		want, err := settingslist.Encode(l)
		if err != nil {
			_, _ = fmt.Fprintf(out, "%s: %v\n", p, err)
			code = 1
			continue
		}
		got, err := os.ReadFile(p)
		if err != nil {
			_, _ = fmt.Fprintf(out, "%s: %v\n", p, err)
			code = 1
			continue
		}
		if !bytes.Equal(got, want) {
			_, _ = fmt.Fprintf(out, "%s: not as Encode writes it: %s\n", p, firstDiff(got, want))
			code = 1
		}
	}
	return code
}

// firstDiff names the first line where got differs from want.
func firstDiff(got, want []byte) string {
	g, w := bytes.Split(got, []byte("\n")), bytes.Split(want, []byte("\n"))
	for i := range max(len(g), len(w)) {
		var gl, wl []byte
		if i < len(g) {
			gl = g[i]
		}
		if i < len(w) {
			wl = w[i]
		}
		if !bytes.Equal(gl, wl) {
			return fmt.Sprintf("line %d is %q, want %q", i+1, gl, wl)
		}
	}
	return "same lines, different bytes"
}
