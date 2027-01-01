// Package selfupdate replaces the running program with the latest release.
package selfupdate

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	name = "claude-otel-dashboard"

	repoURL = "https://github.com/ohnotnow/claude-otel-dashboard"

	// LatestRelease is GitHub's address for the newest release.
	LatestRelease = "https://api.github.com/repos/ohnotnow/claude-otel-dashboard/releases/latest"

	checkTimeout    = 5 * time.Second
	downloadTimeout = 5 * time.Minute
	tryTimeout      = 30 * time.Second
)

// Updater knows which version is running, and where to find newer ones.
type Updater struct {
	// Version is a release such as v0.1.0, a source build's v0.1.0-5-gabc1234, or "dev".
	Version string
	// Built is the date of a source build, and "" for a release.
	Built string
	// Exe is the program to replace.
	Exe        string
	ReleaseURL string

	Stdin          io.Reader
	Stdout, Stderr io.Writer
	// Interactive says whether there's someone to ask.
	Interactive bool
	// Try runs a new program once, to see whether this machine allows it.
	Try func(path string) error
}

// PrintVersion prints the version, and whether a newer one is out if that can be found out quickly.
func (u *Updater) PrintVersion() {
	line := name + " " + u.Version
	if u.Built != "" {
		line += " (built from source on " + u.Built + ")"
	}
	fmt.Fprintln(u.Stdout, line)

	if u.Version == "dev" {
		return
	}
	latest, err := fetchRelease(u.ReleaseURL)
	if err != nil {
		return
	}
	if isNewer(latest.TagName, u.Version) {
		fmt.Fprintf(u.Stdout, "%s is available. %s\n", latest.TagName, u.howToUpdate())
	} else {
		fmt.Fprintln(u.Stdout, "No newer release is out.")
	}
}

func (u *Updater) howToUpdate() string {
	if u.Built != "" {
		return "Update your clone with 'git pull', then run 'make install'."
	}

	return "Run '" + name + " self-update' to install it."
}

// Run carries out the self-update command and returns its exit code. With --check that's 0 when
// up to date, 1 when a newer release is out and 2 when it can't tell.
func (u *Updater) Run(args []string) int {
	flags := flag.NewFlagSet("self-update", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	check := flags.Bool("check", false, "")
	yes := flags.Bool("yes", false, "")
	flags.BoolVar(yes, "y", false, "")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		u.complain("usage: %s self-update [--check] [--yes]", name)
		return 64
	}

	failed := 1
	if *check {
		failed = 2
	}

	if u.Version == "dev" {
		u.complain("this is a development build, so it can't tell whether a release is newer. Update it with 'git pull', then 'make install'.")
		return failed
	}

	latest, err := fetchRelease(u.ReleaseURL)
	if err != nil {
		u.complain("checking for a new release: %v", err)
		return failed
	}
	if !isNewer(latest.TagName, u.Version) {
		fmt.Fprintf(u.Stdout, "Already up to date (%s).\n", u.Version)
		return 0
	}
	if *check {
		fmt.Fprintf(u.Stdout, "%s is installed, and %s is available.\n", u.Version, latest.TagName)
		return 1
	}
	if u.Built != "" {
		u.complain("%s is available, but this copy was built from source. %s", latest.TagName, u.howToUpdate())
		return 1
	}

	if err := u.update(latest, *yes); err != nil {
		u.complain("%v", err)
		return 1
	}

	return 0
}

func (u *Updater) complain(format string, args ...any) {
	fmt.Fprintf(u.Stderr, name+": "+format+"\n", args...)
}

func (u *Updater) update(latest *release, yes bool) error {
	asset := assetName(runtime.GOOS, runtime.GOARCH)
	programURL, sumsURL := latest.url(asset), latest.url("SHA256SUMS")
	if programURL == "" || sumsURL == "" {
		return fmt.Errorf("%s has no build for %s/%s that can be checked", latest.TagName, runtime.GOOS, runtime.GOARCH)
	}

	// Find out now, and not after the download, if it can't be replaced...
	if folder := filepath.Dir(u.Exe); !canWrite(folder) {
		return fmt.Errorf("can't write to %s. Download the new release from %s/releases/latest", folder, repoURL)
	}

	if !yes {
		if !u.Interactive {
			return errors.New("there's nobody to ask. Use 'self-update --yes' to update without asking")
		}
		if !u.confirm(latest) {
			fmt.Fprintln(u.Stdout, "Not updated.")
			return nil
		}
	}

	program, err := download(programURL, downloadTimeout)
	if err != nil {
		return err
	}
	sums, err := download(sumsURL, downloadTimeout)
	if err != nil {
		return err
	}
	if sum := sha256.Sum256(program); hex.EncodeToString(sum[:]) != checksumOf(string(sums), asset) {
		return fmt.Errorf("the download of %s doesn't match its checksum, so nothing was changed", asset)
	}

	if err := u.replace(program); err != nil {
		return err
	}
	fmt.Fprintf(u.Stdout, "Updated to %s. %s\n", latest.TagName, howToRestart(runtime.GOOS))

	return nil
}

func (u *Updater) confirm(latest *release) bool {
	fmt.Fprintf(u.Stdout, "%s -> %s\n", u.Version, latest.TagName)
	if notes := strings.TrimSpace(latest.Body); notes != "" {
		fmt.Fprintf(u.Stdout, "\n%s\n\n", notes)
	}
	fmt.Fprint(u.Stdout, "Update? [y/N] ")

	answer, _ := bufio.NewReader(u.Stdin).ReadString('\n')
	answer = strings.ToLower(strings.TrimSpace(answer))

	return answer == "y" || answer == "yes"
}

// restartCommand matches the service files in examples/.
func restartCommand(goos string) string {
	if goos == "darwin" {
		return "launchctl kickstart -k gui/$(id -u)/com.ohnotnow." + name
	}

	return "systemctl --user restart " + name
}

func howToRestart(goos string) string {
	return "A copy that's already running stays on the old version until it's restarted.\n" +
		"If you set it up to run in the background:\n\n    " + restartCommand(goos)
}

// replace swaps the program for a new one, runs that once, and puts the old one back if it
// fails. Some managed Macs refuse downloaded programs, and it's better to find out now.
//
// The new one is renamed over the old because macOS kills a program whose file is overwritten.
func (u *Updater) replace(program []byte) error {
	folder, base := filepath.Split(u.Exe)

	temporary, err := os.CreateTemp(folder, "."+base+".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name()) // does nothing once it's been renamed

	_, err = temporary.Write(program)
	if err := errors.Join(err, temporary.Chmod(0o755), temporary.Close()); err != nil {
		return err
	}

	backup := filepath.Join(folder, "."+base+".old")
	os.Remove(backup) // from an interrupted update
	if err := os.Link(u.Exe, backup); err != nil {
		return fmt.Errorf("keeping a copy of the old version: %w", err)
	}
	if err := os.Rename(temporary.Name(), u.Exe); err != nil {
		os.Remove(backup)
		return err
	}

	if problem := u.Try(u.Exe); problem != nil {
		if err := os.Rename(backup, u.Exe); err != nil {
			return fmt.Errorf("the new version won't run (%w), and the old one couldn't be put back (%v): it's at %s", problem, err, backup)
		}
		return fmt.Errorf("the new version won't run on this machine, so the old one is back: %w\n"+
			"If this machine blocks downloaded programs, build it from source instead: %s#building-from-source", problem, repoURL)
	}

	return os.Remove(backup)
}

// TryProgram runs a program's help command to see whether it works.
func TryProgram(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), tryTimeout)
	defer cancel()

	output, err := exec.CommandContext(ctx, path, "help").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w %s", err, strings.TrimSpace(string(output)))
	}

	return nil
}

type release struct {
	TagName     string    `json:"tag_name"`
	PublishedAt time.Time `json:"published_at"`
	Body        string    `json:"body"`
	Assets      []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// url is where to download one of the release's files, or "" if it isn't there.
func (r *release) url(file string) string {
	for _, asset := range r.Assets {
		if asset.Name == file {
			return asset.URL
		}
	}

	return ""
}

func fetchRelease(address string) (*release, error) {
	body, err := download(address, checkTimeout)
	if err != nil {
		return nil, err
	}

	var latest release
	err = json.Unmarshal(body, &latest)

	return &latest, err
}

func download(address string, timeout time.Duration) ([]byte, error) {
	client := &http.Client{Timeout: timeout}
	response, err := client.Get(address)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", address, response.Status)
	}

	return io.ReadAll(response.Body)
}

// assetName matches the files built in .github/workflows/release.yml.
func assetName(goos, goarch string) string {
	return name + "-" + goos + "-" + goarch
}

// checksumOf finds a file in the output of sha256sum, and returns "" if it isn't listed.
func checksumOf(sums, file string) string {
	for line := range strings.Lines(sums) {
		if fields := strings.Fields(line); len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == file {
			return strings.ToLower(fields[0])
		}
	}

	return ""
}

func canWrite(folder string) bool {
	file, err := os.CreateTemp(folder, "."+name+"-*")
	if err != nil {
		return false
	}
	file.Close()
	os.Remove(file.Name())

	return true
}

// versionStart finds the release a version is based on, as in v0.2.0-5-gabc1234.
var versionStart = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)`)

// isNewer is false when either version can't be read.
func isNewer(latest, current string) bool {
	a, b := versionStart.FindStringSubmatch(latest), versionStart.FindStringSubmatch(current)
	if a == nil || b == nil {
		return false
	}

	for i := 1; i < len(a); i++ {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x > y
		}
	}

	return false
}
