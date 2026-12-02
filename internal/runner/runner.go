// Package runner starts and stops Mock Studio's mock servers and records the requests they
// answer.
package runner

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"mock/tlscert"

	"mock-studio/internal/workspace"
)

// State is a server's state.
type State int

const (
	Stopped State = iota
	Running
	Failed
)

// Status is a server's state, address and error.
type Status struct {
	State   State
	URL     string
	Err     error
	Started time.Time
	Routes  []string
}

// Instance is a running server.
type Instance struct {
	srv     *http.Server
	ln      net.Listener
	url     string
	started time.Time
	routes  []string
	Log     *Log
}

// Runner runs servers by ID. Its methods are safe for concurrent use.
type Runner struct {
	// LogSize is how many requests each server keeps (default 500).
	LogSize int
	// CARoot is the local CA's directory for HTTPS servers (default: mkcert's,
	// tlscert.DefaultRoot()).
	CARoot string

	mu        sync.Mutex
	ca        *tlscert.CA
	instances map[string]*Instance
	failed    map[string]error
	logs      map[string]*Log
	listeners []func(id string)
}

// New returns a Runner with nothing running.
func New() *Runner {
	return &Runner{instances: map[string]*Instance{}, failed: map[string]error{}, logs: map[string]*Log{}}
}

// OnChange registers fn, called (on another goroutine) with a server's ID when it starts,
// stops, fails or answers a request.
func (r *Runner) OnChange(fn func(id string)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.listeners = append(r.listeners, fn)
}

func (r *Runner) notify(id string) {
	r.mu.Lock()
	ls := append([]func(string){}, r.listeners...)
	r.mu.Unlock()
	for _, fn := range ls {
		fn(id)
	}
}

// LogOf returns the request log of a server (kept across restarts).
func (r *Runner) LogOf(id string) *Log {
	r.mu.Lock()
	defer r.mu.Unlock()
	l, ok := r.logs[id]
	if !ok {
		size := r.LogSize
		if size <= 0 {
			size = 500
		}
		l = NewLog(size)
		r.logs[id] = l
	}
	return l
}

// CA is the local CA HTTPS servers get their certificates from; it is created on first use.
func (r *Runner) CA() (*tlscert.CA, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ca != nil {
		return r.ca, nil
	}
	root := r.CARoot
	if root == "" {
		root = tlscert.DefaultRoot()
	}
	ca, err := tlscert.Load(root, tlscert.LoadOptions{})
	if err != nil {
		return nil, err
	}
	r.ca = ca
	return ca, nil
}

// tlsConfig is the TLS configuration of an HTTPS server.
func (r *Runner) tlsConfig(s *workspace.Server, host string) (*tls.Config, error) {
	if s.CertFile != "" || s.KeyFile != "" {
		pair, err := tls.LoadX509KeyPair(s.CertFile, s.KeyFile)
		if err != nil {
			return nil, err
		}
		return &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}, nil
	}
	ca, err := r.CA()
	if err != nil {
		return nil, err
	}
	return ca.ServerConfig(tlscert.ServerHosts(host)...)
}

// Start starts a server: it listens on its host and port, then builds its handler from its
// settings and document. A running server with the same ID is stopped first.
func (r *Runner) Start(s *workspace.Server, doc []byte) error {
	r.Stop(s.ID)
	err := r.start(s, doc)
	r.mu.Lock()
	if err != nil {
		r.failed[s.ID] = err
	} else {
		delete(r.failed, s.ID)
	}
	r.mu.Unlock()
	r.notify(s.ID)
	return err
}

func (r *Runner) start(s *workspace.Server, doc []byte) error {
	host := s.Host
	if host == "" {
		host = "127.0.0.1"
	}
	var cfg *tls.Config
	if s.HTTPS {
		var err error
		if cfg, err = r.tlsConfig(s, host); err != nil {
			return err
		}
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(s.Port)))
	if err != nil {
		return err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	urlHost := host
	if host == "0.0.0.0" || host == "::" {
		urlHost = "localhost"
	}
	scheme := "http"
	if cfg != nil {
		scheme = "https"
		ln = tls.NewListener(ln, cfg)
	}
	base := scheme + "://" + net.JoinHostPort(urlHost, strconv.Itoa(port))
	built, err := Build(s, doc, base)
	if err != nil {
		_ = ln.Close()
		return err
	}
	log := r.LogOf(s.ID)
	id := s.ID
	inst := &Instance{ln: ln, url: base, started: time.Now(), routes: built.Routes, Log: log}
	inst.srv = &http.Server{
		Handler:           record(built.Handler, log, func() { r.notify(id) }),
		ReadHeaderTimeout: 30 * time.Second,
	}
	r.mu.Lock()
	r.instances[s.ID] = inst
	r.mu.Unlock()
	go func() {
		err := inst.srv.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			r.mu.Lock()
			if r.instances[id] == inst {
				delete(r.instances, id)
				r.failed[id] = err
			}
			r.mu.Unlock()
			r.notify(id)
		}
	}()
	return nil
}

// Stop stops a server; it reports whether one was running.
func (r *Runner) Stop(id string) bool {
	r.mu.Lock()
	inst, ok := r.instances[id]
	delete(r.instances, id)
	delete(r.failed, id)
	r.mu.Unlock()
	if !ok {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := inst.srv.Shutdown(ctx); err != nil {
		_ = inst.srv.Close()
	}
	r.notify(id)
	return true
}

// StopAll stops every server.
func (r *Runner) StopAll() {
	r.mu.Lock()
	ids := make([]string, 0, len(r.instances))
	for id := range r.instances {
		ids = append(ids, id)
	}
	r.mu.Unlock()
	for _, id := range ids {
		r.Stop(id)
	}
}

// Forget stops a server and drops its log and error (when it is deleted).
func (r *Runner) Forget(id string) {
	r.Stop(id)
	r.mu.Lock()
	delete(r.logs, id)
	delete(r.failed, id)
	r.mu.Unlock()
}

// Status returns a server's status.
func (r *Runner) Status(id string) Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	if inst, ok := r.instances[id]; ok {
		return Status{State: Running, URL: inst.url, Started: inst.started, Routes: inst.routes}
	}
	if err, ok := r.failed[id]; ok {
		return Status{State: Failed, Err: err}
	}
	return Status{State: Stopped}
}

// Running counts the running servers.
func (r *Runner) Running() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.instances)
}

// Entry is a request a server answered.
type Entry struct {
	Seq            int
	Time           time.Time
	Method         string
	URI            string
	Status         int
	Duration       time.Duration
	RequestHeader  http.Header
	RequestBody    []byte
	ResponseHeader http.Header
	ResponseBody   []byte
}

// String is a one-line summary: "12:04:05 GET /pets/1 → 200 (3ms)".
func (e Entry) String() string {
	return fmt.Sprintf("%s %s %s → %d (%s)", e.Time.Format("15:04:05"), e.Method, e.URI, e.Status, FormatDuration(e.Duration))
}

// FormatDuration shows a duration with three significant digits: 182µs, 3.2ms, 1.25s.
func FormatDuration(d time.Duration) string {
	switch {
	case d < time.Millisecond:
		return d.Round(time.Microsecond).String()
	case d < time.Second:
		return d.Round(100 * time.Microsecond).String()
	}
	return d.Round(10 * time.Millisecond).String()
}

// Log keeps the latest requests of a server.
type Log struct {
	mu      sync.Mutex
	size    int
	entries []Entry
	seq     int
}

// NewLog returns a log that keeps size entries.
func NewLog(size int) *Log { return &Log{size: size} }

// Add appends an entry, dropping the oldest when full, and returns its sequence number.
func (l *Log) Add(e Entry) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	e.Seq = l.seq
	l.entries = append(l.entries, e)
	if len(l.entries) > l.size {
		l.entries = append([]Entry(nil), l.entries[len(l.entries)-l.size:]...)
	}
	return e.Seq
}

// Entries returns the entries, newest first.
func (l *Log) Entries() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Entry, len(l.entries))
	for i, e := range l.entries {
		out[len(out)-1-i] = e
	}
	return out
}

// Clear empties the log.
func (l *Log) Clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = nil
}

// maxBody is how much of a body the log keeps.
const maxBody = 64 << 10

type limited struct {
	bytes.Buffer
	dropped bool
}

func (b *limited) Write(p []byte) (int, error) {
	if room := maxBody - b.Len(); room < len(p) {
		if room > 0 {
			b.Buffer.Write(p[:room])
		}
		b.dropped = true
		return len(p), nil
	}
	return b.Buffer.Write(p)
}

type recorder struct {
	http.ResponseWriter
	status int
	body   limited
}

func (w *recorder) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *recorder) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	_, _ = w.body.Write(p)
	return w.ResponseWriter.Write(p)
}

func (w *recorder) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// record logs every request h answers.
func record(h http.Handler, log *Log, changed func()) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		var reqBody limited
		if r.Body != nil {
			data, _ := io.ReadAll(r.Body)
			_, _ = reqBody.Write(data)
			r.Body = io.NopCloser(bytes.NewReader(data))
		}
		rec := &recorder{ResponseWriter: w}
		h.ServeHTTP(rec, r)
		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		log.Add(Entry{
			Time: start, Method: r.Method, URI: r.URL.RequestURI(), Status: status, Duration: time.Since(start),
			RequestHeader: r.Header.Clone(), RequestBody: reqBody.Bytes(),
			ResponseHeader: w.Header().Clone(), ResponseBody: rec.body.Bytes(),
		})
		changed()
	})
}
