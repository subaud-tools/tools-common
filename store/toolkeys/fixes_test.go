package toolkeys

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// A billet that never stops writing is cut off at the bound, not buffered:
// the error says too long and holds none of the output.
func TestBilletOutputBounded(t *testing.T) {
	isolate(t)
	join(t)
	bin := t.TempDir()
	script := "#!/bin/sh\nwhile :; do echo " + secret + "; done\n"
	if err := os.WriteFile(filepath.Join(bin, "billet"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: a test's executable stand-in
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/bin:/usr/bin")
	old := billetSecretTimeout
	billetSecretTimeout = 20 * time.Second
	t.Cleanup(func() { billetSecretTimeout = old })
	start := time.Now()
	_, ok, err := Read(context.Background(), "K")
	if err == nil || ok {
		t.Fatalf("Read = %v, %v; want an error", ok, err)
	}
	if strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), "too long") {
		t.Fatalf("error %q; want too long, without the output", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("took %s; want billet killed at the bound", d)
	}
}

// Concurrent writers of different keys lose none of them, and neither does one
// beside a removal.
func TestWriteConcurrent(t *testing.T) {
	isolate(t)
	path := keysEnv()
	const n = 40
	var wg sync.WaitGroup
	errs := make(chan error, 2*n)
	var old strings.Builder
	for i := range n {
		fmt.Fprintf(&old, "OLD%d=x\n", i)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(old.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	for i := range n {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, err := removeFile(path, fmt.Sprintf("OLD%d", i))
			errs <- err
		}()
		go func() {
			defer wg.Done()
			errs <- writeFile(path, fmt.Sprintf("K%d", i), secret)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	for i := range n {
		if v, ok, err := readFile(path, fmt.Sprintf("K%d", i)); err != nil || !ok || v != secret {
			t.Fatalf("K%d = %v, %v; want kept", i, ok, err)
		}
	}
	for i := range n {
		if _, ok, err := readFile(path, fmt.Sprintf("OLD%d", i)); err != nil || ok {
			t.Fatalf("OLD%d = %v, %v; want removed", i, ok, err)
		}
	}
	noTemp(t, filepath.Dir(path))
	fi, err := os.Stat(path + ".lock")
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("lock file = %v, %v; want 0600", fi, err)
	}
}

// A save that fails at its last step leaves the keys as they were, and no
// temp file holding them.
func TestFailedRenameRemovesTemp(t *testing.T) {
	isolate(t)
	if err := writeFile(keysEnv(), "A", secret); err != nil {
		t.Fatal(err)
	}
	old := rename
	rename = func(string, string) error { return errors.New("rename failed") }
	t.Cleanup(func() { rename = old })
	if err := writeFile(keysEnv(), "K", secret); err == nil {
		t.Fatal("want an error")
	}
	asItWas := func(after string) {
		t.Helper()
		if b, err := os.ReadFile(keysEnv()); err != nil || string(b) != "A="+secret+"\n" {
			t.Fatalf("keys.env after %s = %q, %v; want it as it was", after, b, err)
		}
	}
	asItWas("a failed save")
	if _, err := removeFile(keysEnv(), "A"); err == nil {
		t.Fatal("removing: want an error")
	}
	asItWas("a failed removal")
	noTemp(t, filepath.Dir(keysEnv()))
}

func noTemp(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temp file %s left behind", e.Name())
		}
	}
}

// CRLF lines read without their \r; quotes inside are stripped; = stays.
func TestReadCRLF(t *testing.T) {
	isolate(t)
	if err := os.MkdirAll(filepath.Dir(keysEnv()), 0o700); err != nil {
		t.Fatal(err)
	}
	body := "A=plain\r\nB=\"quoted\"\r\nC=x=y\r\n"
	if err := os.WriteFile(keysEnv(), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"A": "plain", "B": "quoted", "C": "x=y"} {
		if v, ok, err := readFile(keysEnv(), name); err != nil || !ok || v != want {
			t.Errorf("%s = %q, %v, %v; want %q", name, v, ok, err, want)
		}
	}
}
