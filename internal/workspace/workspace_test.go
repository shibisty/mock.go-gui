package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspace(t *testing.T) {
	dir := t.TempDir()
	w, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if w.Dir() != dir || len(w.Servers()) != 0 {
		t.Fatal("new workspace")
	}
	name := w.NewDocumentName("pets.yaml")
	if name != "pets.yaml" {
		t.Fatal(name)
	}
	if _, err := w.WriteDocument(name, []byte(TemplateOpenAPI)); err != nil {
		t.Fatal(err)
	}
	if n := w.NewDocumentName("/some/where/pets.yaml"); n != "pets-2.yaml" {
		t.Fatal(n)
	}
	if n := w.NewDocumentName(""); n != "document.json" {
		t.Fatal(n)
	}
	a := &Server{Name: "Pets", Kind: KindOpenAPI, Document: name, Host: "127.0.0.1", Port: 4010, CORS: true,
		Postman: PostmanOptions{Environment: []Var{{"a", "1"}}, MatchHeaders: []string{"X"}}}
	if err := w.Put(a); err != nil {
		t.Fatal(err)
	}
	if a.ID == "" {
		t.Fatal("no ID")
	}
	b := &Server{ID: "b", Name: "Stripe", Kind: KindPreset, Preset: "stripe"}
	c := &Server{ID: "c", Name: "Coll", Kind: KindPostman, Document: "c.json", Mode: ModePostman}
	for _, s := range []*Server{b, c} {
		if err := w.Put(s); err != nil {
			t.Fatal(err)
		}
	}
	// Copies: changing them changes nothing.
	got := w.Servers()
	got[0].Postman.Environment[0].Value = "changed"
	if s, _ := w.Server(a.ID); s.Postman.Environment[0].Value != "1" {
		t.Fatal("not a copy")
	}
	b.Name = "Stripe 2"
	if err := w.Put(b); err != nil {
		t.Fatal(err)
	}
	if err := w.Move("c", 0); err != nil {
		t.Fatal(err)
	}
	if err := w.Move("c", 99); err != nil {
		t.Fatal(err)
	}
	if err := w.Move("c", -1); err != nil {
		t.Fatal(err)
	}
	if err := w.Move("zz", 0); err == nil {
		t.Fatal("moved a missing server")
	}
	// Reopened, it is the same.
	w2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, s := range w2.Servers() {
		ids = append(ids, s.ID)
	}
	if strings.Join(ids, ",") != "c,"+a.ID+",b" {
		t.Fatal(ids)
	}
	if s, ok := w2.Server("b"); !ok || s.Name != "Stripe 2" {
		t.Fatal(s)
	}
	if _, ok := w2.Server("zz"); ok {
		t.Fatal("found a missing server")
	}
	data, err := w2.ReadDocument(name)
	if err != nil || string(data) != TemplateOpenAPI {
		t.Fatal(err)
	}
	// Removing a server removes its document.
	if err := w2.Remove(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "documents", name)); !os.IsNotExist(err) {
		t.Fatal("document kept")
	}
	if err := w2.Remove(a.ID); err == nil {
		t.Fatal("removed twice")
	}
	if _, err := w2.ReadDocument(""); err == nil {
		t.Fatal("read no document")
	}
	if _, err := w2.WriteDocument("", nil); err == nil {
		t.Fatal("wrote no document")
	}
}

func TestOpenErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "workspace.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("opened a broken workspace")
	}
	if err := os.WriteFile(filepath.Join(dir, "workspace.json"), []byte(`{"servers":[null,{"id":""},{"id":"x","name":"X"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	w, err := Open(dir)
	if err != nil || len(w.Servers()) != 1 {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(filepath.Join(dir, "file")); err == nil {
		t.Fatal("opened a file")
	}
	if err := os.Mkdir(filepath.Join(dir, "unreadable"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "unreadable", "workspace.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(filepath.Join(dir, "unreadable")); err == nil {
		t.Fatal("read a directory")
	}
}

func TestValidate(t *testing.T) {
	bad := []*Server{
		{Name: " ", Kind: KindPreset, Preset: "stripe"},
		{Name: "x", Kind: KindPreset, Preset: "stripe", Port: 70000},
		{Name: "x", Kind: KindOpenAPI},
		{Name: "x", Kind: KindPostman, Mode: ModePostman},
		{Name: "x", Kind: KindPostman, Document: "d", Mode: "other"},
		{Name: "x", Kind: KindPreset, Preset: "nope"},
		{Name: "x", Kind: "nope"},
		{Name: "x", Kind: KindPreset, Preset: "stripe", HTTPS: true, CertFile: "c.pem"},
	}
	for _, s := range bad {
		if err := s.Validate(); err == nil {
			t.Errorf("%+v is valid", s)
		}
	}
	w, _ := Open(t.TempDir())
	if err := w.Put(bad[0]); err == nil {
		t.Fatal("put an invalid server")
	}
	ok := []*Server{
		{Name: "x", Kind: KindOpenAPI, Document: "d"},
		{Name: "x", Kind: KindPostman, Document: "d", Mode: ModePrism},
		{Name: "x", Kind: KindPreset, Preset: "google:gmail:v1"},
	}
	for _, s := range ok {
		if err := s.Validate(); err != nil {
			t.Errorf("%+v: %v", s, err)
		}
	}
	p := Presets()
	if p[0] != "stripe" || !IsPreset("google:signin") || IsPreset("google:") {
		t.Fatal(p)
	}
}
