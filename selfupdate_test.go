package tools

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"

	"testing"

	"github.com/subaud-tools/tools-common/auth"
	"github.com/subaud-tools/tools-common/receipt"
)

// makeTarGz builds a gzip+tar containing a single file named bin with content.
func makeTarGz(t *testing.T, bin string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	hdr := &tar.Header{Name: bin, Mode: 0o755, Size: int64(len(content))}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func assetName(name string) string {
	return fmt.Sprintf("%s_%s_%s.tar.gz", name, runtime.GOOS, runtime.GOARCH)
}

// dlServer returns an httptest.Server serving the /dl contract. With early,
// the site names that version at early beside latest, with the same tarball.
func dlServer(t *testing.T, name, latest string, tarball []byte, sidecar string, early ...string) *httptest.Server {
	t.Helper()
	asset := assetName(name)
	mux := http.NewServeMux()
	serve := func(path string, body []byte) {
		mux.HandleFunc("/dl/"+name+"/"+path, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(body)
		})
	}
	release := func(pointer, version string) {
		rcpt := receiptFor(name, version, asset, tarball)
		serve(pointer, []byte(version+"\n"))
		serve(version+"/"+asset, tarball)
		serve(version+"/"+asset+".sha256", []byte(sidecar))
		serve(version+"/"+asset+".receipt", rcpt)
		serve(version+"/"+asset+".receipt.sig", signReceipt(testReleaseKey, rcpt))
	}
	release("latest", latest)
	for _, version := range early {
		release("early", version)
	}
	return httptest.NewServer(mux)
}

// The tests' own key pairs, standing for the release key and the backup
// key: the family's private keys are in no test.
var (
	_, testReleaseKey, _ = ed25519.GenerateKey(nil)
	_, testBackupKey, _  = ed25519.GenerateKey(nil)
	testKeys             = receipt.Keys{testReleaseKey.Public().(ed25519.PublicKey), testBackupKey.Public().(ed25519.PublicKey)}
)

// trustTestKeys makes a's update check receipts against the tests' keys
// (the real check otherwise) and accept a staged file that is no signed
// binary.
func trustTestKeys(a *App) {
	a.checkReceipt = testKeys.Check
	a.checkSigner = func(string) error { return nil }
}

// receiptFor is a receipt as a release writes it.
func receiptFor(tool, version, file string, data []byte) []byte {
	sum := sha256.Sum256(data)
	return fmt.Appendf(nil, `{"tool":"%s","version":"%s","file":"%s","sha256":"%s"}`+"\n", tool, version, file, hex.EncodeToString(sum[:]))
}

// signReceipt is a .receipt.sig as a release writes it.
func signReceipt(key ed25519.PrivateKey, rcpt []byte) []byte {
	return []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, rcpt)) + "\n")
}

func newUpdateApp(t *testing.T, srv *httptest.Server, current, exe string) *App {
	a := New(Config{Name: "kempt", Domain: "kempt.subaud.tools", Version: Version{Number: current}})
	a.setDLHost(srv.URL)
	a.exePath = func() (string, error) { return exe, nil }
	trustTestKeys(a)
	return a
}

func sidecarFor(name string, tarball []byte) string {
	sum := sha256.Sum256(tarball)
	return fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName(name))
}

// linksServer stands for the access service's POST /links for product:
// status 200 answers a signed URL on files, else the service's error body.
// It counts the paths it was asked for.
func linksServer(t *testing.T, files *httptest.Server, product string, status int) (*httptest.Server, *[]string) {
	t.Helper()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Product, Path string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		if r.Header.Get("Authorization") != "Bearer sbt_T" || in.Product != product {
			t.Errorf("asked by %q for %q", r.Header.Get("Authorization"), in.Product)
		}
		asked = append(asked, in.Path)
		w.WriteHeader(status)
		switch status {
		case http.StatusOK:
			_ = json.NewEncoder(w).Encode(map[string]string{"url": files.URL + "/dl/" + in.Path + "?Signature=S"})
		case http.StatusUnauthorized:
			_, _ = io.WriteString(w, `{"error": "sign_in", "account": "https://subaud.tools/account/"}`)
		case http.StatusForbidden:
			_, _ = io.WriteString(w, `{"error": "not_owned", "account": "https://subaud.tools/account/"}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &asked
}

// gatedApp is a kempt App whose downloads go through links, with a token
// on the machine when signedIn. Its own /dl host is a server that fails
// the test when reached.
func gatedApp(t *testing.T, gated bool, links *httptest.Server, signedIn bool, exe string) *App {
	t.Helper()
	t.Setenv(auth.TokenEnv, "")
	a := New(Config{Name: "kempt", Domain: "kempt.subaud.tools", Version: Version{Number: "0.1.0"}, Gated: gated})
	tokenPath := filepath.Join(t.TempDir(), "token")
	if signedIn {
		if err := os.WriteFile(tokenPath, []byte("sbt_T\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a.auth = &auth.Client{API: links.URL, Path: tokenPath}
	a.exePath = func() (string, error) { return exe, nil }
	trustTestKeys(a)
	return a
}

// A program that follows early takes the version early names, an rc too, and
// never asks for latest; a finished version is newer than its own rc.
func TestSelfUpdateFromEarly(t *testing.T) {
	const early = "1.3.0-rc.2"
	file := "kempt/" + early + "/" + assetName("kempt")
	for _, c := range []struct {
		installed string
		updated   bool
		onDisk    string
		asked     []string
	}{
		{"1.2.0", true, "early binary", []string{"kempt/early", file, file + ".sha256", file + ".receipt", file + ".receipt.sig"}},
		{"1.3.0", false, "old", []string{"kempt/early"}},
	} {
		t.Run("on "+c.installed, func(t *testing.T) {
			tarball := makeTarGz(t, "kempt", []byte("early binary"))
			files := dlServer(t, "kempt", "1.2.0", tarball, sidecarFor("kempt", tarball), early)
			defer files.Close()
			links, asked := linksServer(t, files, "kempt", http.StatusOK)
			exe := filepath.Join(t.TempDir(), "kempt")
			_ = os.WriteFile(exe, []byte("old"), 0o755)
			a := gatedApp(t, true, links, true, exe)
			a.version.Number = c.installed

			updated, ver, err := a.SelfUpdateFrom("early", io.Discard, io.Discard)
			if err != nil || updated != c.updated || ver != early {
				t.Errorf("updated %v, ver %q, err %v; want %v, %q", updated, ver, err, c.updated, early)
			}
			if b, _ := os.ReadFile(exe); string(b) != c.onDisk {
				t.Errorf("on disk %q, want %q", b, c.onDisk)
			}
			if fmt.Sprint(*asked) != fmt.Sprint(c.asked) {
				t.Errorf("asked %v, want %v", *asked, c.asked)
			}
		})
	}
}

// A tool you must sign in for says where: with no sign-in, with one the account
// refuses, and with an account that doesn't own it.
func TestAGatedToolWithNoTokenPointsToTheSetupLine(t *testing.T) {
	const setup = "Get your setup line at https://subaud.tools/account/ (Connect and set up) and paste it in a terminal on this machine."
	files := dlServer(t, "kempt", "0.2.0", nil, "")
	defer files.Close()
	for _, c := range []struct {
		signedIn bool
		answer   int
		asked    int
		want     string
	}{
		{false, http.StatusOK, 0, "This machine isn't signed in to subaud.tools. " + setup},
		{true, http.StatusUnauthorized, 1, "subaud.tools refused this machine's sign-in. " + setup},
		{true, http.StatusForbidden, 1, "this machine's subaud.tools account doesn't own kempt: get it at https://subaud.tools/account/"},
	} {
		links, asked := linksServer(t, files, "kempt", c.answer)
		a := gatedApp(t, true, links, c.signedIn, filepath.Join(t.TempDir(), "kempt"))
		var out, errw bytes.Buffer
		if code := a.Dispatch([]string{"update"}, &out, &errw); code != 1 || errw.String() != "kempt update: "+c.want+"\n" || len(*asked) != c.asked {
			t.Fatalf("signed in %v, answered %d: exit %d, asked %v, said %q, want %q", c.signedIn, c.answer, code, *asked, errw.String(), c.want)
		}
	}
}
