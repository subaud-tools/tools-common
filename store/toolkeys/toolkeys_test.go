package toolkeys

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// secret is the value every test stores; no error may hold it.
const secret = "s3cr3t-VALUE-never-shown"

// isolate points billet's and creel's folders, the secrets socket and the
// billet command at nothing, so each test sets up only the place it needs.
func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("BILLET_HOME", t.TempDir())
	t.Setenv("CREEL_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	old := secretsSocket
	secretsSocket = filepath.Join(t.TempDir(), "none.sock")
	t.Cleanup(func() { secretsSocket = old })
}

// join writes a billet join.json, as a laptop joined to a workspace has.
func join(t *testing.T) {
	t.Helper()
	dir := filepath.Join(os.Getenv("BILLET_HOME"), "config")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"joins":[{"address":"https://billet.example","workspace":"tools","folder":"/tmp"}]}`
	if err := os.WriteFile(filepath.Join(dir, "join.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// standInBillet puts a `billet` on PATH that keeps secrets as files in a
// folder, records its argv, and exits with code when code isn't 0.
func standInBillet(t *testing.T, code int) (store, argv string) {
	t.Helper()
	bin := t.TempDir()
	store = t.TempDir()
	argv = filepath.Join(t.TempDir(), "argv")
	script := `#!/bin/sh
echo "$@" >> "` + argv + `"
[ "` + strconv.Itoa(code) + `" = 0 ] || { echo "` + secret + `" >&2; exit ` + strconv.Itoa(code) + `; }
if [ "$1" = secret ] && [ "$2" = set ]; then cat > "` + store + `/$3"; exit 0; fi
if [ "$1" = secret ] && [ "$2" = remove ]; then [ -f "` + store + `/$3" ] || exit 2; rm "` + store + `/$3"; exit 0; fi
if [ "$1" = secret ]; then [ -f "` + store + `/$2" ] || exit 2; cat "` + store + `/$2"; echo; exit 0; fi
exit 9
`
	if err := os.WriteFile(filepath.Join(bin, "billet"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: a test's executable stand-in
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/bin:/usr/bin")
	return store, argv
}

// vault serves a stand-in secrets socket answering from values, keyed by
// name or name+"@"+person, with status when status isn't 0.
func vault(t *testing.T, values map[string]string, status int) {
	t.Helper()
	dir, err := os.MkdirTemp("", "tk") // short: a socket path is at most 104 bytes
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { //nolint:gosec // G112: a test server
		if status != 0 {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(secret))
			return
		}
		key := r.URL.Query().Get("name")
		if p := r.URL.Query().Get("person"); p != "" {
			key += "@" + p
		}
		v, ok := values[key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not found"}`))
			return
		}
		_, _ = w.Write([]byte(v))
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	old := secretsSocket
	secretsSocket = path
	t.Cleanup(func() { secretsSocket = old })
}

func keysEnv() string { return filepath.Join(os.Getenv("CREEL_HOME"), "config", "keys.env") }

func TestHere(t *testing.T) {
	t.Run("socket", func(t *testing.T) {
		isolate(t)
		vault(t, nil, 0)
		if p, err := Here(); err != nil || p != BilletVault {
			t.Fatalf("Here() = %q, %v; want billetVault", p, err)
		}
	})
	t.Run("join", func(t *testing.T) {
		isolate(t)
		join(t)
		if p, err := Here(); err != nil || p != BilletVault {
			t.Fatalf("Here() = %q, %v; want billetVault", p, err)
		}
	})
	t.Run("neither", func(t *testing.T) {
		isolate(t)
		if p, err := Here(); err != nil || p != ThisComputer {
			t.Fatalf("Here() = %q, %v; want thisComputer", p, err)
		}
	})
}

func TestReadNoFallback(t *testing.T) {
	isolate(t)
	join(t)
	standInBillet(t, 0)
	if err := os.MkdirAll(filepath.Dir(keysEnv()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keysEnv(), []byte("TYPESAFE_API_KEY="+secret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	v, ok, err := Read(context.Background(), "TYPESAFE_API_KEY")
	if err != nil || ok || v != "" {
		t.Fatalf("Read = %q, %v, %v; want not set from the vault, not keys.env", v, ok, err)
	}
}

func TestWriteReadBack(t *testing.T) {
	ctx := context.Background()
	t.Run("thisComputer", func(t *testing.T) {
		isolate(t)
		// A file from before, open to others, with lines of the person's own:
		// each stays as it is, and the file is theirs alone from here on.
		const before = "# mine\nDIAZO=short\nFIRST=1\r\n\n"
		if err := os.MkdirAll(filepath.Dir(keysEnv()), 0o755); err != nil { //nolint:gosec // G301: loose on purpose
			t.Fatal(err)
		}
		if err := os.WriteFile(keysEnv(), []byte(before+"DIAZO_ANALYSIS_WANDB_KEY=old\n"), 0o644); err != nil { //nolint:gosec // G306: loose on purpose
			t.Fatal(err)
		}
		if err := Write(ctx, "DIAZO_ANALYSIS_WANDB_KEY", secret); err != nil {
			t.Fatal(err)
		}
		if err := Write(ctx, "OTHER", `"quoted"`); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(keysEnv()); err != nil || string(b) != before+"DIAZO_ANALYSIS_WANDB_KEY="+secret+"\nOTHER=\"quoted\"\n" {
			t.Fatalf("keys.env = %q, %v; want every other line kept", b, err)
		}
		if v, ok, err := Read(ctx, "DIAZO_ANALYSIS_WANDB_KEY"); err != nil || !ok || v != secret {
			t.Fatalf("Read = %v, %v; want the written value", ok, err)
		}
		if v, _, _ := Read(ctx, "OTHER"); v != "quoted" {
			t.Fatalf("Read OTHER = %q; want one layer of quotes stripped", v)
		}
		fi, err := os.Stat(keysEnv())
		if err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("keys.env mode = %v, %v; want 0600", fi, err)
		}
		di, err := os.Stat(filepath.Dir(keysEnv()))
		if err != nil || di.Mode().Perm() != 0o700 {
			t.Fatalf("creel's folder mode = %v, %v; want 0700", di, err)
		}
		if _, ok, err := Read(ctx, "UNSET_KEY"); ok || err != nil {
			t.Fatalf("Read unset = %v, %v; want not set", ok, err)
		}
		// A file edited by hand may end without a line break.
		if err := os.WriteFile(keysEnv(), []byte("A=1\nLAST=mine"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := Write(ctx, "NEW", secret); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(keysEnv()); err != nil || string(b) != "A=1\nLAST=mine\nNEW="+secret+"\n" {
			t.Fatalf("keys.env = %q, %v; want its last line kept", b, err)
		}
	})
	t.Run("billet", func(t *testing.T) {
		isolate(t)
		join(t)
		_, argv := standInBillet(t, 0)
		if err := Write(ctx, "DIAZO_ANALYSIS_WANDB_KEY", secret); err != nil {
			t.Fatal(err)
		}
		if v, ok, err := Read(ctx, "DIAZO_ANALYSIS_WANDB_KEY"); err != nil || !ok || v != secret {
			t.Fatalf("Read = %v, %v; want the written value", ok, err)
		}
		b, _ := os.ReadFile(argv)
		if strings.Contains(string(b), secret) {
			t.Fatal("the value was in billet's argv")
		}
		if _, err := os.Stat(keysEnv()); err == nil {
			t.Fatal("a joined laptop wrote keys.env")
		}
		// With the join damaged nobody can tell where the secret belongs.
		if err := os.WriteFile(filepath.Join(os.Getenv("BILLET_HOME"), "config", "join.json"), []byte(`{"joins":[{"addr`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := Write(ctx, "K", secret); err == nil {
			t.Error("saved a secret with the join damaged")
		}
		if _, err := os.Stat(keysEnv()); err == nil {
			t.Error("a secret for the vault was left in a file here")
		}
	})
	t.Run("workspace", func(t *testing.T) {
		isolate(t)
		vault(t, map[string]string{"K": secret, "K@alice": "alices"}, 0)
		if v, ok, err := Read(ctx, "K"); err != nil || !ok || v != secret {
			t.Fatalf("Read = %v, %v; want the vault's value", ok, err)
		}
		if _, ok, err := Read(ctx, "MISSING"); ok || err != nil {
			t.Fatalf("Read missing = %v, %v; want not set", ok, err)
		}
		if v, ok, err := ReadFor(ctx, "K", "alice"); err != nil || !ok || v != "alices" {
			t.Fatalf("ReadFor = %q, %v, %v; want alice's copy", v, ok, err)
		}
		if err := Write(ctx, "K", secret); !errors.Is(err, ErrNoWriteHere) {
			t.Fatalf("Write on a workspace = %v; want ErrNoWriteHere", err)
		}
	})
}

func TestRemove(t *testing.T) {
	ctx := context.Background()
	t.Run("thisComputer", func(t *testing.T) {
		isolate(t)
		for _, n := range []string{"A", "K", "K2"} {
			if err := Write(ctx, n, secret+n); err != nil {
				t.Fatal(err)
			}
		}
		if removed, err := Remove(ctx, "K"); err != nil || !removed {
			t.Fatalf("Remove = %v, %v; want removed", removed, err)
		}
		if _, ok, err := Read(ctx, "K"); ok || err != nil {
			t.Fatalf("Read after Remove = %v, %v; want not set", ok, err)
		}
		b, err := os.ReadFile(keysEnv())
		if err != nil || string(b) != "A="+secret+"A\nK2="+secret+"K2\n" {
			t.Fatalf("keys.env = %q, %v; want the other lines kept", b, err)
		}
		if fi, err := os.Stat(keysEnv()); err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("keys.env mode = %v, %v; want 0600", fi, err)
		}
		if removed, err := Remove(ctx, "K"); err != nil || removed {
			t.Fatalf("Remove absent = %v, %v; want false", removed, err)
		}
		if err := os.WriteFile(keysEnv(), []byte("K=1\nLAST=mine"), 0o600); err != nil {
			t.Fatal(err)
		}
		if removed, err := Remove(ctx, "K"); err != nil || !removed {
			t.Fatalf("Remove = %v, %v; want removed", removed, err)
		}
		if b, err := os.ReadFile(keysEnv()); err != nil || string(b) != "LAST=mine\n" {
			t.Fatalf("keys.env = %q, %v; want its last line, with no line break after it, kept", b, err)
		}
	})
	t.Run("thisComputer no file", func(t *testing.T) {
		isolate(t)
		if removed, err := Remove(ctx, "K"); err != nil || removed {
			t.Fatalf("Remove with no keys.env = %v, %v; want false", removed, err)
		}
		if _, err := os.Stat(keysEnv()); err == nil {
			t.Fatal("Remove created keys.env")
		}
	})
	t.Run("billet", func(t *testing.T) {
		isolate(t)
		join(t)
		_, argv := standInBillet(t, 0)
		if err := Write(ctx, "K", secret); err != nil {
			t.Fatal(err)
		}
		if removed, err := Remove(ctx, "K"); err != nil || !removed {
			t.Fatalf("Remove = %v, %v; want removed", removed, err)
		}
		if _, ok, err := Read(ctx, "K"); ok || err != nil {
			t.Fatalf("Read after Remove = %v, %v; want not set", ok, err)
		}
		if removed, err := Remove(ctx, "K"); err != nil || removed {
			t.Fatalf("Remove absent = %v, %v; want false", removed, err)
		}
		b, _ := os.ReadFile(argv)
		if !strings.Contains(string(b), "secret remove K") {
			t.Fatalf("billet argv = %q; want secret remove K", b)
		}
	})
	t.Run("workspace", func(t *testing.T) {
		isolate(t)
		vault(t, map[string]string{"K": secret}, 0)
		if _, err := Remove(ctx, "K"); !errors.Is(err, ErrNoWriteHere) {
			t.Fatalf("Remove on a workspace = %v; want ErrNoWriteHere", err)
		}
	})
}

func TestNoValueInErrors(t *testing.T) {
	ctx := context.Background()
	check := func(t *testing.T, err error, want string) {
		t.Helper()
		if err == nil {
			t.Fatal("want an error")
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error holds the value: %v", err)
		}
		if want != "" && !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q; want it to say %q", err, want)
		}
	}
	t.Run("socket", func(t *testing.T) {
		isolate(t)
		vault(t, nil, http.StatusInternalServerError)
		_, _, err := Read(ctx, "K")
		check(t, err, "K")
		_, _, err = ReadFor(ctx, "K", "alice")
		check(t, err, "K")
	})
	t.Run("signed out", func(t *testing.T) {
		isolate(t)
		join(t)
		standInBillet(t, 3)
		_, ok, err := Read(ctx, "K")
		check(t, err, "sign in to billet")
		if ok {
			t.Fatal("signed out read as set")
		}
		check(t, Write(ctx, "K", secret), "sign in to billet")
		_, err = Remove(ctx, "K")
		check(t, err, "sign in to billet")
	})
	t.Run("billet fails", func(t *testing.T) {
		isolate(t)
		join(t)
		standInBillet(t, 5)
		_, _, err := Read(ctx, "K")
		check(t, err, "5")
		check(t, Write(ctx, "K", secret), "5")
		_, err = Remove(ctx, "K")
		check(t, err, "5")
	})
	t.Run("no billet", func(t *testing.T) {
		isolate(t)
		join(t)
		_, _, err := Read(ctx, "K")
		check(t, err, "billet")
	})
	t.Run("unreadable file", func(t *testing.T) {
		isolate(t)
		if err := Write(ctx, "K", secret); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(keysEnv(), 0o000); err != nil {
			t.Fatal(err)
		}
		_, _, err := Read(ctx, "K")
		check(t, err, "")
		check(t, Write(ctx, "J", secret), "")
		_, err = Remove(ctx, "K")
		check(t, err, "")
	})
	t.Run("bad value", func(t *testing.T) {
		isolate(t)
		check(t, Write(ctx, "K", secret+"\n"+secret), "")
		check(t, Write(ctx, "1K", secret), "")
	})
}

func TestNameAndLine(t *testing.T) {
	for s, want := range map[string]bool{"A_1": true, "_a": true, "1A": false, "": false, "A-B": false} {
		if Name(s) != want {
			t.Errorf("Name(%q) = %v", s, !want)
		}
	}
	if got := Line(BilletVault, "K"); got != "in your billet vault as K" {
		t.Errorf("Line = %q", got)
	}
	if got := Line(ThisComputer, "K"); got != "in creel on this device as K" {
		t.Errorf("Line = %q", got)
	}
	if v := Place("").Values(); len(v) != 2 {
		t.Errorf("Values = %v", v)
	}
}
