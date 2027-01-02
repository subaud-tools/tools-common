// Command demo serves the kit's parts to look at after a change: /demo/ with
// sample data (?view= picks the page; the list is in index.html) and the Guide
// at /_kit/guide/. Start it from the repo with `just demo`; it prints the
// address and runs until Ctrl-C. Its settings folder is a new, empty one, so it
// shows the kit's own look whatever this device's pages are set to.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"

	"github.com/subaud-tools/tools-common/guide"
	"github.com/subaud-tools/tools-common/localweb/page"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	tmp, err := os.MkdirTemp("", "kit-demo-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	for k, v := range map[string]string{"XDG_CONFIG_HOME": tmp, "SUBAUD_HOME": tmp, "PAGE_PUBLIC_DOMAIN": ""} {
		if err := os.Setenv(k, v); err != nil {
			return err
		}
	}
	data, err := guide.Data("diazo", func(string) bool { return true })
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/kit/guide", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(data)
	})
	files := http.FileServerFS(page.With(os.DirFS("localweb/page")))
	mux.Handle("GET /demo/", files)
	mux.Handle("GET /_kit/", files)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	fmt.Printf("http://%s/demo/\nhttp://%s/_kit/guide/\n", l.Addr(), l.Addr())
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	failed := make(chan error, 1)
	go func() { failed <- http.Serve(l, mux) }() //nolint:gosec // G114: a local page to look at
	select {
	case err := <-failed:
		return err
	case <-stop:
		return nil
	}
}
