package selfupdate

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIsNewer(t *testing.T) {
	for _, test := range []struct {
		latest, current string
		want            bool
	}{
		{"v0.2.0", "v0.1.0", true},
		{"v0.10.0", "v0.9.0", true},
		{"v1.0.0", "v0.99.99", true},
		{"v0.1.0", "v0.1.0", false},
		{"v0.1.0", "v0.2.0", false},
		{"v0.2.0", "v0.1.0-5-gabc1234", true},
		{"v0.1.0", "v0.1.0-dirty", false},
		{"v0.2.0", "abc1234", false},
		{"latest", "v0.1.0", false},
	} {
		if got := isNewer(test.latest, test.current); got != test.want {
			t.Errorf("isNewer(%q, %q) = %v", test.latest, test.current, got)
		}
	}
}

// fixture is an installed program, and a server with v0.2.0 on it. Change the files to break it.
type fixture struct {
	*Updater
	t              *testing.T
	files          map[string]string
	stdout, stderr bytes.Buffer
	tried, lookups int
}

func newFixture(t *testing.T, version string) *fixture {
	t.Helper()

	asset := assetName(runtime.GOOS, runtime.GOARCH)
	sum := sha256.Sum256([]byte("new program"))
	f := &fixture{t: t, files: map[string]string{
		asset:        "new program",
		"SHA256SUMS": "0000  something-else\n" + hex.EncodeToString(sum[:]) + "  " + asset + "\n",
	}}

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			f.lookups++
			assets := []map[string]string{}
			for file := range f.files {
				assets = append(assets, map[string]string{"name": file, "browser_download_url": server.URL + "/" + file})
			}
			json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v0.2.0", "published_at": "2027-01-03T10:00:00Z", "body": "What's new", "assets": assets,
			})
			return
		}
		w.Write([]byte(f.files[r.URL.Path[1:]]))
	}))
	t.Cleanup(server.Close)

	f.Updater = &Updater{
		Version: version, ReleaseURL: server.URL + "/latest", Exe: filepath.Join(t.TempDir(), name),
		Stdin: strings.NewReader(""), Stdout: &f.stdout, Stderr: &f.stderr, Interactive: true,
		Try: func(string) error { f.tried++; return nil },
	}
	if err := os.WriteFile(f.Exe, []byte("old program"), 0o755); err != nil {
		t.Fatal(err)
	}

	return f
}

// check runs self-update, then checks its exit code, what it said and which program is left.
func (f *fixture) check(args []string, code int, said, program string) {
	f.t.Helper()

	if got := f.Run(args); got != code {
		f.t.Errorf("exit code %d, want %d", got, code)
	}
	if output := f.stdout.String() + f.stderr.String(); !strings.Contains(output, said) {
		f.t.Errorf("said %q, want something about %q", output, said)
	}

	contents, err := os.ReadFile(f.Exe)
	if err != nil {
		f.t.Fatal(err)
	}
	if string(contents) != program {
		f.t.Errorf("the installed program is %q, want %q", contents, program)
	}
	if entries, _ := os.ReadDir(filepath.Dir(f.Exe)); len(entries) != 1 {
		f.t.Errorf("left files behind: %v", entries)
	}
}

func TestUpdating(t *testing.T) {
	yes := []string{"--yes"}

	t.Run("replaces the program once it's been checked and tried", func(t *testing.T) {
		f := newFixture(t, "v0.1.0")
		f.check(yes, 0, "Updated to v0.2.0", "new program")

		if info, err := os.Stat(f.Exe); err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf("got mode %v, %v", info.Mode(), err)
		}
		if f.tried != 1 {
			t.Errorf("tried it %d times", f.tried)
		}
	})
	t.Run("asks first", func(t *testing.T) {
		f := newFixture(t, "v0.1.0")
		f.Stdin = strings.NewReader("y\n")
		f.check(nil, 0, "What's new", "new program")
	})
	t.Run("takes silence as no", func(t *testing.T) {
		newFixture(t, "v0.1.0").check(nil, 0, "Not updated", "old program")
	})
	t.Run("needs --yes when there's nobody to ask", func(t *testing.T) {
		f := newFixture(t, "v0.1.0")
		f.Interactive = false
		f.check(nil, 1, "--yes", "old program")
	})
	t.Run("puts the old one back if the new one won't run", func(t *testing.T) {
		f := newFixture(t, "v0.1.0")
		f.Try = func(string) error { return errors.New("signal: killed") }
		f.check(yes, 1, "signal: killed", "old program")
	})
	t.Run("refuses a download that doesn't match its checksum", func(t *testing.T) {
		f := newFixture(t, "v0.1.0")
		f.files[assetName(runtime.GOOS, runtime.GOARCH)] = "tampered"
		f.check(yes, 1, "checksum", "old program")
		if f.tried != 0 {
			t.Error("ran it anyway")
		}
	})
	t.Run("refuses a download that isn't in the checksums", func(t *testing.T) {
		f := newFixture(t, "v0.1.0")
		f.files["SHA256SUMS"] = "0000  something-else\n"
		f.check(yes, 1, "checksum", "old program")
	})
	t.Run("refuses a release without checksums", func(t *testing.T) {
		f := newFixture(t, "v0.1.0")
		delete(f.files, "SHA256SUMS")
		f.check(yes, 1, "can be checked", "old program")
	})
	t.Run("leaves a source build alone", func(t *testing.T) {
		f := newFixture(t, "v0.1.0")
		f.Built = "2027-01-01"
		f.check(yes, 1, "make install", "old program")
	})
	t.Run("leaves a development build alone", func(t *testing.T) {
		newFixture(t, "dev").check(yes, 1, "development build", "old program")
	})
	t.Run("has nothing to do when up to date", func(t *testing.T) {
		newFixture(t, "v0.2.0").check(yes, 0, "Already up to date", "old program")
	})
	t.Run("explains itself when used wrongly", func(t *testing.T) {
		newFixture(t, "v0.1.0").check([]string{"now"}, 64, "usage", "old program")
	})
}

func TestChecking(t *testing.T) {
	check := []string{"--check"}

	newFixture(t, "v0.2.0").check(check, 0, "up to date", "old program")
	newFixture(t, "v0.1.0").check(check, 1, "v0.2.0 is available", "old program")
	newFixture(t, "dev").check(check, 2, "development build", "old program")

	f := newFixture(t, "v0.1.0")
	f.ReleaseURL = strings.Replace(f.ReleaseURL, "/latest", "/missing", 1)
	f.check(check, 2, "checking for a new release", "old program")
}

func TestPrintVersion(t *testing.T) {
	for _, test := range []struct{ version, built, want string }{
		{"v0.1.0", "", name + " v0.1.0\nv0.2.0 is available. Run '" + name + " self-update' to install it.\n"},
		{"v0.2.0", "", name + " v0.2.0\nNo newer release is out.\n"},
		{"v0.1.0-3-gabc1234", "2027-01-01", name + " v0.1.0-3-gabc1234 (built from source on 2027-01-01)\n" +
			"v0.2.0 is available. Update your clone with 'git pull', then run 'make install'.\n"},
		{"dev", "", name + " dev\n"},
	} {
		f := newFixture(t, test.version)
		f.Built = test.built
		f.PrintVersion()
		if f.stdout.String() != test.want {
			t.Errorf("got %q, want %q", f.stdout.String(), test.want)
		}
	}
}
