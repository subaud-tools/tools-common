package toolkeys

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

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
