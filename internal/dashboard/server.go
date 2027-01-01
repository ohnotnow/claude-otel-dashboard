package dashboard

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ohnotnow/claude-otel-dashboard/internal/selfupdate"
)

const (
	maxExport     = 64 << 20
	feedLength    = 150
	catchUpEvents = 500
)

// Server receives telemetry and serves the pages.
type Server struct {
	store *Store
	pages fs.FS
	// notice says whether there's a newer release. It's nil if nobody wants to know.
	notice func(context.Context) (*selfupdate.Notice, error)
	live   liveFeed
}

// NewServer returns the whole site. pages is the built front end, and notice can be nil.
func NewServer(store *Store, pages fs.FS, notice func(context.Context) (*selfupdate.Notice, error)) http.Handler {
	s := &Server{store: store, pages: pages, notice: notice}
	mux := http.NewServeMux()

	mux.HandleFunc("POST /v1/logs", s.receiveLogs)
	mux.HandleFunc("POST /v1/traces", s.receiveTraces)

	mux.HandleFunc("GET /api/projects", s.bridge)
	mux.HandleFunc("GET /api/projects/{id}", s.bridge)
	mux.HandleFunc("DELETE /api/projects", s.clearProject)
	mux.HandleFunc("DELETE /api/projects/{id}", s.clearProject)
	mux.HandleFunc("GET /api/sessions/{id}", s.session)
	mux.HandleFunc("DELETE /api/sessions/{id}", s.clearSession)
	mux.HandleFunc("GET /api/sessions/{id}/turns/{trace}", s.turn)
	mux.HandleFunc("GET /api/failures", s.failures)
	mux.HandleFunc("GET /api/events/{id}", s.event)
	mux.HandleFunc("GET /api/spans/{id}", s.span)
	mux.HandleFunc("GET /api/live", s.stream)
	mux.HandleFunc("GET /api/update", s.update)

	// The browser decides which page to show from the address...
	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET /projects/{id}", s.page)
	mux.HandleFunc("GET /sessions/{id}", s.page)
	mux.Handle("GET /assets/", http.FileServerFS(pages))
	mux.Handle("GET /favicon.ico", http.FileServerFS(pages))

	return refuseUnknownHosts(http.NewCrossOriginProtection().Handler(mux))
}

func (s *Server) receiveLogs(w http.ResponseWriter, r *http.Request) {
	var export logsExport
	if !readExport(w, r, &export) {
		return
	}

	events, err := s.store.RecordLogs(r.Context(), export)
	if err != nil {
		fail(w, r, err)
		return
	}

	s.live.publish(events)
	respond(w, struct{}{})
}

func (s *Server) receiveTraces(w http.ResponseWriter, r *http.Request) {
	var export tracesExport
	if !readExport(w, r, &export) {
		return
	}

	if err := s.store.RecordTraces(r.Context(), export); err != nil {
		fail(w, r, err)
		return
	}

	respond(w, struct{}{})
}

// bridge is every project together, or one of them.
func (s *Server) bridge(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var page struct {
		Project  *Project  `json:"project"`
		Projects []Project `json:"projects"`
		Hours    int       `json:"hours"`
		Usage    Usage     `json:"usage"`
		Sessions []Session `json:"sessions"`
		Events   []Event   `json:"events"`
	}

	page.Hours = 3
	if value := r.URL.Query().Get("hours"); value != "" {
		hours, err := strconv.Atoi(value)
		if err != nil || hours < 1 || hours > 168 {
			refuse(w, http.StatusBadRequest, "hours should be from 1 to 168")
			return
		}
		page.Hours = hours
	}

	var id int64
	var err error
	if r.PathValue("id") != "" {
		var project Project
		if project, err = s.store.Project(ctx, pathID(r)); err != nil {
			fail(w, r, err)
			return
		}
		page.Project, id = &project, project.ID
	}

	if page.Projects, err = s.store.Projects(ctx); err != nil {
		fail(w, r, err)
		return
	}
	if page.Usage, err = s.store.Usage(ctx, page.Hours, id, time.Now()); err != nil {
		fail(w, r, err)
		return
	}
	if page.Sessions, err = s.store.RecentSessions(ctx, id, 12); err != nil {
		fail(w, r, err)
		return
	}
	if page.Events, err = s.store.RecentEvents(ctx, id, feedLength); err != nil {
		fail(w, r, err)
		return
	}

	respond(w, page)
}

// clearProject deletes every project, or one of them.
func (s *Server) clearProject(w http.ResponseWriter, r *http.Request) {
	// Once it's been asked for, finish even if the page is closed...
	ctx := context.WithoutCancel(r.Context())

	var id int64
	if r.PathValue("id") != "" {
		project, err := s.store.Project(ctx, pathID(r))
		if err != nil {
			fail(w, r, err)
			return
		}
		id = project.ID
	}

	if err := s.store.ClearProject(ctx, id); err != nil {
		fail(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) clearSession(w http.ResponseWriter, r *http.Request) {
	ctx := context.WithoutCancel(r.Context())

	session, err := s.store.Session(ctx, pathID(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	if err := s.store.ClearSession(ctx, session.ID); err != nil {
		fail(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var page struct {
		Session    Session   `json:"session"`
		Project    Project   `json:"project"`
		Projects   []Project `json:"projects"`
		Turns      []Turn    `json:"turns"`
		Background Turn      `json:"background"`
		Events     []Event   `json:"events"`
	}

	var err error
	if page.Session, err = s.store.Session(ctx, pathID(r)); err != nil {
		fail(w, r, err)
		return
	}
	if page.Project, err = s.store.Project(ctx, page.Session.ProjectID); err != nil {
		fail(w, r, err)
		return
	}
	if page.Projects, err = s.store.Projects(ctx); err != nil {
		fail(w, r, err)
		return
	}
	if page.Turns, page.Background, err = s.store.Turns(ctx, page.Session.ID); err != nil {
		fail(w, r, err)
		return
	}
	// Only the newest, so the page knows where its live feed starts...
	if page.Events, err = s.store.SessionEvents(ctx, page.Session.ID, 1); err != nil {
		fail(w, r, err)
		return
	}

	respond(w, page)
}

func (s *Server) turn(w http.ResponseWriter, r *http.Request) {
	var details struct {
		Messages []Event   `json:"messages"`
		Failures []Failure `json:"failures"`
		Spans    []Span    `json:"spans"`
	}

	var err error
	if details.Messages, err = s.store.TurnMessages(r.Context(), pathID(r), r.PathValue("trace")); err != nil {
		fail(w, r, err)
		return
	}
	if details.Failures, err = s.store.TurnFailures(r.Context(), pathID(r), r.PathValue("trace")); err != nil {
		fail(w, r, err)
		return
	}
	if details.Spans, err = s.store.TurnSpans(r.Context(), pathID(r), r.PathValue("trace")); err != nil {
		fail(w, r, err)
		return
	}

	respond(w, details)
}

// failures lists what went wrong since a time, for every project or one, and for every tool or one.
func (s *Server) failures(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()

	since, err := time.Parse(time.RFC3339, params.Get("since"))
	if err != nil {
		refuse(w, http.StatusBadRequest, "since should be a time, such as 2027-01-01T18:00:00Z")
		return
	}
	project, _ := strconv.ParseInt(params.Get("project"), 10, 64)

	failures, err := s.store.Failures(r.Context(), since, project, params.Get("tool"))
	if err != nil {
		fail(w, r, err)
		return
	}

	respond(w, failures)
}

func (s *Server) event(w http.ResponseWriter, r *http.Request) {
	details, err := s.store.EventDetails(r.Context(), pathID(r))
	if err != nil {
		fail(w, r, err)
		return
	}

	respond(w, details)
}

func (s *Server) span(w http.ResponseWriter, r *http.Request) {
	details, err := s.store.SpanDetails(r.Context(), pathID(r))
	if err != nil {
		fail(w, r, err)
		return
	}

	respond(w, details)
}

// stream sends events as they arrive, starting with any stored since the page last heard from us.
func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)

	// Watch before reading the backlog, so nothing falls between the two. The page ignores repeats...
	live, stop := s.live.watch()
	defer stop()

	missed, err := s.store.EventsAfter(r.Context(), after, catchUpEvents)
	if err != nil {
		fail(w, r, err)
		return
	}
	slices.Reverse(missed)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	// Firefox doesn't count the stream as open until something arrives, so start with a comment...
	if _, err := io.WriteString(w, ": connected\n\n"); err != nil {
		return
	}
	for _, event := range missed {
		if sendEvent(w, event) != nil {
			return
		}
	}

	flusher := http.NewResponseController(w)
	if flusher.Flush() != nil {
		return
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case event, open := <-live:
			if !open || sendEvent(w, event) != nil || flusher.Flush() != nil {
				return
			}
		}
	}
}

// update sends null unless there's a newer release. It only reads what the last check found.
func (s *Server) update(w http.ResponseWriter, r *http.Request) {
	if s.notice == nil {
		respond(w, nil)
		return
	}

	notice, err := s.notice(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}

	respond(w, notice)
}

func sendEvent(w http.ResponseWriter, event Event) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "data: %s\n\n", data)

	return err
}

func (s *Server) page(w http.ResponseWriter, _ *http.Request) {
	index, err := fs.ReadFile(s.pages, "index.html")
	if err != nil {
		http.Error(w, "The pages weren't built into this program. Run make build, then start it again.",
			http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Nothing on the page may load from, or send to, anywhere else. Nor can another site frame it.
	w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(index)
}

// refuseUnknownHosts stops another website pointing its own domain at this machine to read
// captured sessions (DNS rebinding).
func refuseUnknownHosts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isOurs(r.Host) {
			refuse(w, http.StatusForbidden, "unknown host")
			return
		}

		next.ServeHTTP(w, r)
	})
}

func isOurs(host string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.ToLower(strings.Trim(host, "[]"))

	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasSuffix(host, ".ts.net")
}

func readExport(w http.ResponseWriter, r *http.Request, export any) bool {
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxExport)).Decode(export)
	if err == nil {
		return true
	}

	log.Printf("refused an export to %s: %v", r.URL.Path, err)
	refuse(w, http.StatusBadRequest, "this only reads OTLP as JSON: set OTEL_EXPORTER_OTLP_PROTOCOL to http/json")

	return false
}

// pathID is the {id} in the address, or 0, which no row has.
func pathID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)

	return id
}

func respond(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(body)
}

func refuse(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		refuse(w, http.StatusNotFound, "not found")
		return
	}
	if r.Context().Err() != nil {
		return // the browser went away
	}

	log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	refuse(w, http.StatusInternalServerError, "something went wrong: the program's output says what")
}
