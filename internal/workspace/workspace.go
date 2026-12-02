// Package workspace is Mock Studio's saved state: the mock servers a user has set up, with
// their sources, connections and options, and the documents they serve.
//
// A workspace lives in a directory: workspace.json and documents/, one file per document
// (an OpenAPI document or a Postman collection, as imported or edited).
package workspace

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Kind is what a server mocks.
type Kind string

const (
	// KindOpenAPI mocks an OpenAPI 2.0/3.x document, as `prism mock`.
	KindOpenAPI Kind = "openapi"
	// KindPostman mocks a Postman collection (Mode picks how).
	KindPostman Kind = "postman"
	// KindPreset mocks one of mock.go's presets (Preset names it).
	KindPreset Kind = "preset"
)

// Mode is how a Postman collection is mocked.
type Mode string

const (
	// ModePostman answers with the saved examples, as a Postman mock server.
	ModePostman Mode = "postman"
	// ModePrism answers as `prism mock <collection>`.
	ModePrism Mode = "prism"
)

// Var is a variable of a Postman environment.
type Var struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// PrismOptions are `prism mock`'s options (OpenAPI documents, Prism mode, presets on the
// OpenAPI engine).
type PrismOptions struct {
	Dynamic          bool   `json:"dynamic,omitempty"`
	Errors           bool   `json:"errors,omitempty"`
	IgnoreExamples   bool   `json:"ignoreExamples,omitempty"`
	NoFillProperties bool   `json:"noFillProperties,omitempty"`
	Seed             string `json:"seed,omitempty"`
}

// PostmanOptions are the Postman mock server's options.
type PostmanOptions struct {
	Environment  []Var    `json:"environment,omitempty"`
	MatchBody    bool     `json:"matchBody,omitempty"`
	MatchHeaders []string `json:"matchHeaders,omitempty"`
	DelayMS      int      `json:"delayMs,omitempty"`
	Seed         string   `json:"seed,omitempty"`
}

// Server is a mock server's settings.
type Server struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind Kind   `json:"kind"`
	// Preset names the preset of KindPreset (see Presets).
	Preset string `json:"preset,omitempty"`
	// Document is the file name of the served document in documents/ (KindOpenAPI,
	// KindPostman).
	Document string `json:"document,omitempty"`
	// SourceURL is where the document was imported from, for reloading it.
	SourceURL string `json:"sourceUrl,omitempty"`
	Mode      Mode   `json:"mode,omitempty"`

	// The connection: Host and Port the server listens on (Port 0: a free port).
	Host string `json:"host"`
	Port int    `json:"port"`
	CORS bool   `json:"cors"`
	// HTTPS serves TLS: with CertFile and KeyFile (PEM) when set, else with a certificate
	// from the local CA (mkcert's, see mock/tlscert).
	HTTPS    bool   `json:"https,omitempty"`
	CertFile string `json:"certFile,omitempty"`
	KeyFile  string `json:"keyFile,omitempty"`

	Prism   PrismOptions   `json:"prism"`
	Postman PostmanOptions `json:"postman"`

	// AutoStart starts the server when Mock Studio opens.
	AutoStart bool `json:"autoStart,omitempty"`
}

// Validate reports what is wrong with the settings.
func (s *Server) Validate() error {
	switch {
	case strings.TrimSpace(s.Name) == "":
		return errors.New("the name is empty")
	case s.Port < 0 || s.Port > 65535:
		return fmt.Errorf("port %d is out of range 0-65535", s.Port)
	case s.HTTPS && (s.CertFile == "") != (s.KeyFile == ""):
		return errors.New("a certificate file needs its key file, and the other way round")
	}
	switch s.Kind {
	case KindOpenAPI:
		if s.Document == "" {
			return errors.New("no document")
		}
	case KindPostman:
		if s.Document == "" {
			return errors.New("no collection")
		}
		if s.Mode != ModePostman && s.Mode != ModePrism {
			return fmt.Errorf("unknown mode %q", s.Mode)
		}
	case KindPreset:
		if !IsPreset(s.Preset) {
			return fmt.Errorf("unknown preset %q", s.Preset)
		}
	default:
		return fmt.Errorf("unknown kind %q", s.Kind)
	}
	return nil
}

// Clone returns a deep copy.
func (s *Server) Clone() *Server {
	c := *s
	c.Postman.Environment = append([]Var(nil), s.Postman.Environment...)
	c.Postman.MatchHeaders = append([]string(nil), s.Postman.MatchHeaders...)
	return &c
}

// file is workspace.json.
type file struct {
	Version int       `json:"version"`
	Servers []*Server `json:"servers"`
}

// Workspace is a directory of servers and documents. Its methods are safe for concurrent
// use.
type Workspace struct {
	dir string

	mu      sync.Mutex
	servers []*Server
}

const fileName = "workspace.json"

// Open opens the workspace in dir, creating the directory if needed.
func Open(dir string) (*Workspace, error) {
	if err := os.MkdirAll(filepath.Join(dir, "documents"), 0o755); err != nil {
		return nil, err
	}
	w := &Workspace{dir: dir}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if errors.Is(err, os.ErrNotExist) {
		return w, nil
	}
	if err != nil {
		return nil, err
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, fileName), err)
	}
	for _, s := range f.Servers {
		if s != nil && s.ID != "" {
			w.servers = append(w.servers, s)
		}
	}
	return w, nil
}

// Dir is the workspace's directory.
func (w *Workspace) Dir() string { return w.dir }

// Servers returns copies of the servers, in their order.
func (w *Workspace) Servers() []*Server {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]*Server, len(w.servers))
	for i, s := range w.servers {
		out[i] = s.Clone()
	}
	return out
}

// Server returns a copy of the server with the ID.
func (w *Workspace) Server(id string) (*Server, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, s := range w.servers {
		if s.ID == id {
			return s.Clone(), true
		}
	}
	return nil, false
}

// NewID returns a new server ID.
func NewID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Put adds the server, or replaces the one with its ID, and saves the workspace.
func (w *Workspace) Put(s *Server) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if s.ID == "" {
		s.ID = NewID()
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	c := s.Clone()
	replaced := false
	for i, old := range w.servers {
		if old.ID == s.ID {
			w.servers[i] = c
			replaced = true
		}
	}
	if !replaced {
		w.servers = append(w.servers, c)
	}
	return w.saveLocked()
}

// Remove deletes the server and its document.
func (w *Workspace) Remove(id string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	for i, s := range w.servers {
		if s.ID != id {
			continue
		}
		w.servers = append(w.servers[:i], w.servers[i+1:]...)
		if s.Document != "" && !w.documentUsedLocked(s.Document) {
			_ = os.Remove(w.documentPath(s.Document))
		}
		return w.saveLocked()
	}
	return fmt.Errorf("no server %s", id)
}

// Move moves the server to position index.
func (w *Workspace) Move(id string, index int) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	from := -1
	for i, s := range w.servers {
		if s.ID == id {
			from = i
		}
	}
	if from < 0 {
		return fmt.Errorf("no server %s", id)
	}
	if index < 0 {
		index = 0
	}
	if index >= len(w.servers) {
		index = len(w.servers) - 1
	}
	s := w.servers[from]
	w.servers = append(w.servers[:from], w.servers[from+1:]...)
	w.servers = append(w.servers[:index], append([]*Server{s}, w.servers[index:]...)...)
	return w.saveLocked()
}

func (w *Workspace) documentUsedLocked(name string) bool {
	for _, s := range w.servers {
		if s.Document == name {
			return true
		}
	}
	return false
}

func (w *Workspace) saveLocked() error {
	data, err := json.MarshalIndent(file{Version: 1, Servers: w.servers}, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(w.dir, fileName+".tmp")
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(w.dir, fileName))
}

func (w *Workspace) documentPath(name string) string {
	return filepath.Join(w.dir, "documents", filepath.Base(name))
}

// ReadDocument returns a document's contents.
func (w *Workspace) ReadDocument(name string) ([]byte, error) {
	if name == "" {
		return nil, errors.New("no document")
	}
	return os.ReadFile(w.documentPath(name))
}

// WriteDocument stores a document under name (a file name: its extension tells YAML from
// JSON) and returns the name.
func (w *Workspace) WriteDocument(name string, data []byte) (string, error) {
	name = filepath.Base(name)
	if name == "." || name == string(filepath.Separator) || name == "" {
		return "", errors.New("no document name")
	}
	return name, os.WriteFile(w.documentPath(name), data, 0o644)
}

// NewDocumentName returns a free document name for an imported file named like base.
func (w *Workspace) NewDocumentName(base string) string {
	base = filepath.Base(base)
	if base == "." || base == string(filepath.Separator) {
		base = ""
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" || stem == "." {
		stem = "document"
	}
	if ext == "" {
		ext = ".json"
	}
	for i := 1; ; i++ {
		name := stem + ext
		if i > 1 {
			name = fmt.Sprintf("%s-%d%s", stem, i, ext)
		}
		if _, err := os.Stat(w.documentPath(name)); errors.Is(err, os.ErrNotExist) {
			return name
		}
	}
}

// Presets lists the presets a server can mock: "stripe", "openai", "github", "oauth2",
// "google:signin" and "google:<api>" for each Google API.
func Presets() []string {
	out := []string{"stripe", "stripe:beta", "openai", "github", "oauth2", "google:signin"}
	apis := googleAPIs()
	sort.Strings(apis)
	for _, a := range apis {
		out = append(out, "google:"+a)
	}
	return out
}

// IsPreset tells whether name is one of Presets.
func IsPreset(name string) bool {
	for _, p := range Presets() {
		if p == name {
			return true
		}
	}
	return false
}
