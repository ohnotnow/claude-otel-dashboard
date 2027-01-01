// Command claude-otel-dashboard collects Claude Code's telemetry and shows it live in the browser.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/mattn/go-isatty"

	"github.com/ohnotnow/claude-otel-dashboard/internal/dashboard"
	"github.com/ohnotnow/claude-otel-dashboard/internal/selfupdate"
	"github.com/ohnotnow/claude-otel-dashboard/web"
)

// These are set when building, with -ldflags "-X main.version=v1.2.3".
var (
	version = "dev"
	// built is the date, and only set by "make". Self-update leaves those builds alone.
	built = ""
)

const (
	defaultPort     = 1701
	defaultKeepDays = 7
	defaultMaxMB    = 500
	defaultCheck    = 7
	portEnv         = "CLAUDE_DASHBOARD_PORT"
)

const usage = `claude-otel-dashboard: a live view of what Claude Code is doing

Usage:
  claude-otel-dashboard [--port <number>] [--db <path>] [--keep-days <days>] [--max-mb <size>]

  --port      the port to listen on (default 1701, or CLAUDE_DASHBOARD_PORT if it's set)
  --db        where to keep the database (default: your user config folder)
  --keep-days how many days of history to keep (default 7)
  --max-mb    how big the database can get before the oldest history goes (default 500)
  --update-check-days
              how often to ask GitHub whether there's a newer release (default 7, or 0 for never)

  claude-otel-dashboard version                            which version this is, and whether a newer one is out
  claude-otel-dashboard self-update [--check] [--yes]      install the latest release
`

type options struct {
	port      int
	database  string
	keepDays  int
	maxMB     int
	checkDays int
}

func main() {
	args := os.Args[1:]

	if len(args) > 0 {
		switch args[0] {
		case "help":
			fmt.Print(usage)
			return
		case "version", "--version", "-v":
			updater().PrintVersion()
			return
		case "self-update":
			os.Exit(updater().Run(args[1:]))
		}
	}

	err := run(args, os.Stdout)

	if errors.Is(err, flag.ErrHelp) {
		fmt.Print(usage)
		return
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "claude-otel-dashboard: %v\n", err)
		os.Exit(1)
	}
}

func updater() *selfupdate.Updater {
	// Without a path, self-update says it can't write there...
	exe, _ := os.Executable()
	if target, err := filepath.EvalSymlinks(exe); err == nil {
		exe = target
	}

	return &selfupdate.Updater{
		Version: version, Built: built, Exe: exe, ReleaseURL: selfupdate.LatestRelease,
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
		Interactive: isatty.IsTerminal(os.Stdin.Fd()) && isatty.IsTerminal(os.Stdout.Fd()),
		Try:         selfupdate.TryProgram,
	}
}

func parseOptions(args []string, getenv func(string) string) (options, error) {
	opts := options{port: defaultPort}

	if value := getenv(portEnv); value != "" {
		port, err := strconv.Atoi(value)
		if err != nil {
			return opts, fmt.Errorf("%s should be a port number, not %q", portEnv, value)
		}
		opts.port = port
	}

	flags := flag.NewFlagSet("claude-otel-dashboard", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.IntVar(&opts.port, "port", opts.port, "")
	flags.StringVar(&opts.database, "db", "", "")
	flags.IntVar(&opts.keepDays, "keep-days", defaultKeepDays, "")
	flags.IntVar(&opts.maxMB, "max-mb", defaultMaxMB, "")
	flags.IntVar(&opts.checkDays, "update-check-days", defaultCheck, "")

	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	if flags.NArg() > 0 {
		return opts, fmt.Errorf("unexpected argument %q (try --help)", flags.Arg(0))
	}
	if opts.port < 1 || opts.port > 65535 {
		return opts, fmt.Errorf("%d isn't a port number: use 1 to 65535", opts.port)
	}
	// The upper limits stop a huge number, meant as "forever", from overflowing into deleting everything...
	if opts.keepDays < 1 || opts.keepDays > 36500 {
		return opts, fmt.Errorf("--keep-days should be from 1 to 36500, not %d", opts.keepDays)
	}
	if opts.maxMB < 1 || opts.maxMB > 1_000_000 {
		return opts, fmt.Errorf("--max-mb should be from 1 to 1000000, not %d", opts.maxMB)
	}
	if opts.checkDays < 0 || opts.checkDays > 365 {
		return opts, fmt.Errorf("--update-check-days should be from 1 to 365, or 0 for never, not %d", opts.checkDays)
	}

	return opts, nil
}

func run(args []string, out io.Writer) error {
	opts, err := parseOptions(args, os.Getenv)
	if err != nil {
		return err
	}

	// Listen before touching the database, so a second copy stops here...
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(opts.port))
	listener, err := net.Listen("tcp", address)
	if errors.Is(err, syscall.EADDRINUSE) {
		return fmt.Errorf("port %d is already in use. Pick another with --port or %s", opts.port, portEnv)
	}
	if err != nil {
		return err
	}
	defer listener.Close()

	if opts.database == "" {
		if opts.database, err = defaultDatabase(); err != nil {
			return err
		}
	}

	store, err := dashboard.Open(opts.database)
	if err != nil {
		return err
	}
	defer store.Close()

	fmt.Fprintf(out, "Dashboard  http://%s\nDatabase   %s\nKeeping    %d days, up to %d MB\n",
		address, opts.database, opts.keepDays, opts.maxMB)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go store.KeepTrimmed(ctx, dashboard.Limits{Days: opts.keepDays, Bytes: int64(opts.maxMB) << 20})

	var notice func(context.Context) (*selfupdate.Notice, error)
	if opts.checkDays > 0 {
		updates := updater()
		notice = func(ctx context.Context) (*selfupdate.Notice, error) { return updates.Notice(ctx, store) }

		go updates.Watch(ctx, store, time.Duration(opts.checkDays)*24*time.Hour)
	}

	return serve(ctx, listener, dashboard.NewServer(store, web.Files(), notice))
}

// serve runs until ctx ends. Live streams never finish by themselves, so their
// context is cancelled first and everything else gets a few seconds to complete.
func serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	deadline, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	return server.Shutdown(deadline)
}

func defaultDatabase() (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(config, "claude-otel-dashboard", "telemetry.db"), nil
}
