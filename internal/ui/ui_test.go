package ui

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"mock-studio/internal/runner"
	"mock-studio/internal/workspace"
)

func newTestStudio(t *testing.T, mobile bool) *Studio {
	t.Helper()
	a := test.NewTempApp(t)
	ws, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run := runner.New()
	t.Cleanup(run.StopAll)
	return newStudio(a, ws, run, mobile)
}

// waitFor polls cond: the runner notifies the UI from other goroutines.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		uiMu.Lock()
		ok := cond()
		uiMu.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func selectSource(f *newServerForm, src string) {
	for i, s := range sources {
		if s == src {
			f.source.SetSelectedIndex(i)
		}
	}
}

func TestCreateStartAndLog(t *testing.T) {
	s := newTestStudio(t, false)
	if s.Window().Title() != "Mock Studio" || len(s.servers) != 0 {
		t.Fatal("new studio")
	}
	f := s.newServerForm()
	if f.hasRow(f.urlRow) || f.hasRow(f.preRow) {
		t.Fatal("URL and preset rows shown for a blank document")
	}
	f.port.SetText("0")
	s.submitNewServer(f)
	if len(s.servers) != 1 || s.view == nil || s.servers[0].Name != "My API" || s.servers[0].Kind != workspace.KindOpenAPI {
		t.Fatalf("%+v", s.servers)
	}
	v := s.view
	if v.document == nil || len(v.tabs.Items) != 4 {
		t.Fatal("tabs")
	}
	if v.startBtn.Text != "Start" || v.link.Visible() || !v.routesNote.Visible() {
		t.Fatal("stopped view")
	}
	// Start.
	test.Tap(v.startBtn)
	waitFor(t, "the server to start", func() bool { return v.startBtn.Text == "Stop" && !v.startBtn.Disabled() })
	if !strings.HasPrefix(v.link.Text, "http://127.0.0.1:") || len(v.routes) != 1 || v.routes[0] != "GET /hello" {
		t.Fatalf("%q %q", v.link.Text, v.routes)
	}
	res, err := http.Get(v.link.Text + "/hello")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.ReadAll(res.Body)
	res.Body.Close()
	waitFor(t, "the request in the log", func() bool { return len(v.requests.entries) == 1 })
	if v.requests.count.Text != "1 request" {
		t.Fatal(v.requests.count.Text)
	}
	v.requests.list.Select(0)
	if !strings.Contains(v.requests.detail.Text, "GET /hello") || !strings.Contains(v.requests.detail.Text, "200 OK") {
		t.Fatal(v.requests.detail.Text)
	}
	// A refresh keeps the selection.
	v.requests.refresh()
	// The list row shows the address.
	row := newServerRow()
	row.update(s.servers[0], s.run.Status(s.servers[0].ID))
	if !strings.Contains(row.subtitle.Text, "OpenAPI · http://127.0.0.1:") {
		t.Fatal(row.subtitle.Text)
	}
	// Copy the URL.
	test.Tap(v.copyBtn)
	if s.app.Clipboard().Content() != v.link.Text {
		t.Fatal("clipboard")
	}
	// Clear the log.
	test.Tap(v.requests.clearBtn)
	if len(v.requests.entries) != 0 || v.requests.count.Text != "0 requests" {
		t.Fatal("clear")
	}
	// Stop.
	test.Tap(v.startBtn)
	waitFor(t, "the server to stop", func() bool { return v.startBtn.Text == "Start" })
	if v.status.Text != "Stopped" {
		t.Fatal(v.status.Text)
	}
}

func TestDocumentEditing(t *testing.T) {
	s := newTestStudio(t, false)
	f := s.newServerForm()
	f.port.SetText("0")
	f.name.SetText("Docs")
	s.submitNewServer(f)
	v := s.view
	d := v.document
	if d.saveBtn.Disabled() == false || d.state.Text != "openapi.yaml" {
		t.Fatalf("%v %q", d.saveBtn.Disabled(), d.state.Text)
	}
	d.editor.SetText(strings.Replace(workspace.TemplateOpenAPI, "/hello", "/bye", 1))
	if d.saveBtn.Disabled() || d.state.Text != "Unsaved changes" {
		t.Fatal("dirty")
	}
	d.check()
	d.save()
	data, _ := s.ws.ReadDocument("openapi.yaml")
	if !strings.Contains(string(data), "/bye") || !d.saveBtn.Disabled() {
		t.Fatal("saved")
	}
	// A running server restarts with the saved document.
	if err := s.start(v.id); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "routes", func() bool { return len(v.routes) == 1 })
	d.editor.SetText(strings.Replace(workspace.TemplateOpenAPI, "/hello", "/again", 1))
	d.save()
	waitFor(t, "the restart", func() bool { return len(v.routes) == 1 && v.routes[0] == "GET /again" })
	// Errors: a broken document asks before saving; revert brings the saved text back.
	s.run.Stop(v.id)
	d.editor.SetText("openapi: [")
	if _, err := d.build(); err == nil {
		t.Fatal("built a broken document")
	}
	d.check()
	d.save()
	d.write()
	d.editor.SetText("changed")
	test.Tap(d.revert)
	if d.editor.Text != "openapi: [" {
		t.Fatal(d.editor.Text)
	}
}

func TestSettings(t *testing.T) {
	s := newTestStudio(t, false)
	f := s.newServerForm()
	selectSource(f, sourceBlankPostman)
	f.port.SetText("0")
	s.submitNewServer(f)
	v := s.view
	st := v.settings
	if v.sv.Kind != workspace.KindPostman || st.mode.Selected != modePostmanLabel || !st.postmanGroup.Visible() || st.prismGroup.Visible() {
		t.Fatal("postman settings")
	}
	st.mode.SetSelected(modePrismLabel)
	if st.postmanGroup.Visible() || !st.prismGroup.Visible() {
		t.Fatal("prism settings")
	}
	st.mode.SetSelected(modePostmanLabel)
	st.name.SetText("Users")
	st.port.SetText("0")
	st.environment.SetText("# comment\nbaseUrl = http://api.test\n\nuserId=")
	st.matchHeaders.SetText("X-A, , X-B")
	st.delay.SetText("5")
	st.matchBody.SetChecked(true)
	st.pSeed.SetText("s")
	st.save()
	saved, _ := s.ws.Server(v.id)
	if saved.Name != "Users" || len(saved.Postman.Environment) != 2 || saved.Postman.Environment[0] != (workspace.Var{Key: "baseUrl", Value: "http://api.test"}) ||
		strings.Join(saved.Postman.MatchHeaders, "|") != "X-A|X-B" || saved.Postman.DelayMS != 5 || !saved.Postman.MatchBody || saved.Postman.Seed != "s" {
		t.Fatalf("%+v", saved)
	}
	if v.title.Text != "Users" || s.servers[0].Name != "Users" {
		t.Fatal("title")
	}
	// Invalid input is refused.
	for _, bad := range []func(){
		func() { st.name.SetText(" ") },
		func() { st.port.SetText("70000") },
		func() { st.environment.SetText("novalue") },
		func() { st.delay.SetText("-1") },
	} {
		st.load()
		bad()
		if _, err := st.settings(); err == nil {
			t.Error("accepted invalid settings")
		}
		st.save()
	}
	st.load()
	if st.delay.Text != "5" || st.environment.Text != "baseUrl=http://api.test\nuserId=" {
		t.Fatalf("%q %q", st.delay.Text, st.environment.Text)
	}
	// Mode Prism round trip.
	st.mode.SetSelected(modePrismLabel)
	st.save()
	if saved, _ := s.ws.Server(v.id); saved.Mode != workspace.ModePrism {
		t.Fatal("mode")
	}
	st.load()
	if st.mode.Selected != modePrismLabel {
		t.Fatal("mode shown")
	}
	st.delay.SetText("")
	if _, err := st.settings(); err != nil {
		t.Fatal(err)
	}
}

func TestPresetAndDelete(t *testing.T) {
	s := newTestStudio(t, false)
	f := s.newServerForm()
	selectSource(f, sourcePreset)
	if !f.hasRow(f.preRow) || f.hasRow(f.urlRow) {
		t.Fatal("preset row")
	}
	f.preset.SetSelectedIndex(4) // oauth2
	f.port.SetText("0")
	s.submitNewServer(f)
	v := s.view
	if v.sv.Preset != "oauth2" || v.sv.Name != "OAuth 2.0 / OpenID Connect" || v.document != nil || len(v.tabs.Items) != 3 {
		t.Fatalf("%+v", v.sv)
	}
	if v.settings.prismGroup.Visible() || v.settings.postmanGroup.Visible() {
		t.Fatal("option groups for oauth2")
	}
	if _, err := v.collection(); err == nil {
		t.Fatal("oauth2 has no collection")
	}
	// A server that fails to start shows the error.
	s.servers[0].Port = -1
	bad := v.sv.Clone()
	bad.Port = 1 // privileged or in use: listening fails
	_ = s.run.Start(&workspace.Server{ID: v.id, Kind: "nope"}, nil)
	waitFor(t, "the failure", func() bool { return strings.HasPrefix(v.status.Text, "Failed: ") })
	s.reload()
	// Delete.
	v.delete()
	if len(s.servers) != 0 || s.view != nil {
		t.Fatal("deleted")
	}
	// Start all / stop all with two servers, one broken.
	for _, src := range []string{sourceBlankOpenAPI, sourceBlankPostman} {
		f := s.newServerForm()
		selectSource(f, src)
		f.port.SetText("0")
		s.submitNewServer(f)
	}
	_ = s.ws.Put(&workspace.Server{ID: "broken", Name: "Broken", Kind: workspace.KindOpenAPI, Document: "missing.yaml"})
	s.reload()
	s.startAll()
	waitFor(t, "two servers", func() bool { return s.run.Running() == 2 })
	s.stopAll()
	if s.run.Running() != 0 {
		t.Fatal("stop all")
	}
	// Auto start.
	sv, _ := s.ws.Server(s.servers[0].ID)
	sv.AutoStart = true
	_ = s.ws.Put(sv)
	s.StartAutoStart()
	if s.run.Running() != 1 {
		t.Fatal("auto start")
	}
	if err := s.start("nope"); err == nil {
		t.Fatal("started a missing server")
	}
}

func TestExportCollection(t *testing.T) {
	s := newTestStudio(t, false)
	f := s.newServerForm()
	f.port.SetText("0")
	s.submitNewServer(f)
	data, err := s.view.collection()
	if err != nil || !strings.Contains(string(data), `"name": "My API"`) {
		t.Fatalf("%v %s", err, data)
	}
	s.view.exportCollection()
	s.view.background.Wait() // the conversion runs in the background
	f = s.newServerForm()
	selectSource(f, sourceBlankPostman)
	f.port.SetText("0")
	s.submitNewServer(f)
	data, err = s.view.collection()
	if err != nil || string(data) != workspace.TemplatePostman {
		t.Fatal(err)
	}
	// A missing document.
	sv := s.view.sv.Clone()
	sv.Document = "gone.json"
	s.view.sv = sv
	if _, err := s.view.collection(); err == nil {
		t.Fatal("collection of a missing document")
	}
}

func TestMobileAndSelection(t *testing.T) {
	s := newTestStudio(t, true)
	f := s.newServerForm()
	f.port.SetText("0")
	s.submitNewServer(f)
	if s.nav == nil || s.view == nil {
		t.Fatal("mobile view")
	}
	s.clearSelection()
	if s.view != nil {
		t.Fatal("cleared")
	}
	s.list.Select(0)
	if s.view == nil {
		t.Fatal("selected from the list")
	}
	s.selectServer("nope")
	s.showAbout()
	s.showNewServer()
	s.changed(s.servers[0].ID)
	waitFor(t, "a flush", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.pending) == 0
	})
}

func TestNewServerSources(t *testing.T) {
	s := newTestStudio(t, false)
	if p := s.nextPort(); p != 4010 {
		t.Fatal(p)
	}
	f := s.newServerForm()
	selectSource(f, sourceURL)
	if !f.hasRow(f.urlRow) {
		t.Fatal("URL row")
	}
	f.url.SetText("ftp://x")
	s.submitNewServer(f) // refused
	f.port.SetText("x")
	s.submitNewServer(f) // refused
	if len(s.servers) != 0 {
		t.Fatal("created")
	}
	selectSource(f, sourceFile)
	f.port.SetText("0")
	s.submitNewServer(f) // opens a file dialog
	// Documents from files and URLs.
	s.createFromDocument("", "pets.yaml", []byte(workspace.TemplateOpenAPI), "https://example.com/pets.yaml", 0)
	if s.view.sv.Name != "My API" || s.view.sv.SourceURL == "" || s.view.document == nil {
		t.Fatalf("%+v", s.view.sv)
	}
	s.createFromDocument("", "c.json", []byte(workspace.TemplatePostman), "", 0)
	if s.view.sv.Name != "My collection" || s.view.sv.Mode != workspace.ModePostman {
		t.Fatalf("%+v", s.view.sv)
	}
	s.createFromDocument("", "x.json", []byte(`{"nope": true}`), "", 0)
	if len(s.servers) != 2 {
		t.Fatal("created from junk")
	}
	if s.nextPort() != 4010 {
		t.Fatal("port")
	}
	_ = s.ws.Put(&workspace.Server{Name: "x", Kind: workspace.KindPreset, Preset: "github", Port: 4010})
	if s.nextPort() != 4011 {
		t.Fatal("next port")
	}
	// The fetch helper.
	if _, err := fetch("http://127.0.0.1:1/x"); err == nil {
		t.Fatal("fetched from a closed port")
	}
	if _, err := fetch("://bad"); err == nil {
		t.Fatal("fetched a bad URL")
	}
}

func TestHelpers(t *testing.T) {
	if k, err := detectKind([]byte(workspace.TemplatePostman)); err != nil || k != workspace.KindPostman {
		t.Fatal(k, err)
	}
	if k, err := detectKind([]byte(workspace.TemplateOpenAPI)); err != nil || k != workspace.KindOpenAPI {
		t.Fatal(k, err)
	}
	if _, err := detectKind([]byte("x: [")); err == nil {
		t.Fatal("junk detected")
	}
	if documentTitle(workspace.KindOpenAPI, []byte("x: ["), "dir/name.yaml") != "name" ||
		documentTitle(workspace.KindPostman, []byte("{}"), "c.json") != "c" {
		t.Fatal("documentTitle")
	}
	if fileName(` a/b:c `) != "a_b_c" || fileName("  ") != "mock" {
		t.Fatal("fileName")
	}
	for preset, want := range map[string]string{"stripe": "Stripe", "stripe:beta": "Stripe (beta)", "openai": "OpenAI", "github": "GitHub",
		"google:signin": "Google sign-in", "google:gmail:v1": "Google gmail:v1", "x": "x"} {
		if got := presetLabel(preset); got != want {
			t.Errorf("presetLabel(%s) = %s", preset, got)
		}
	}
	if kindLabel(&workspace.Server{Kind: workspace.KindPostman, Mode: workspace.ModePrism}) != "Postman · Prism" {
		t.Fatal("kindLabel")
	}
	if statusText(runner.Status{State: runner.Failed}) != "failed" || statusText(runner.Status{}) != "stopped" {
		t.Fatal("statusText")
	}
	if statusColor(runner.Failed) == statusColor(runner.Running) {
		t.Fatal("statusColor")
	}
	e := runner.Entry{Method: "POST", URI: "/x", Status: 201, RequestHeader: http.Header{"B": {"2"}, "A": {"1"}},
		RequestBody: []byte("hi"), ResponseBody: []byte{0xff, 0xfe}}
	text := describe(e)
	if !strings.Contains(text, "A: 1\nB: 2\n\nhi\n") || !strings.Contains(text, "201 Created") || !strings.Contains(text, "<2 bytes of binary data>") {
		t.Fatal(text)
	}
	if !usesPrism(&workspace.Server{Kind: workspace.KindPreset, Preset: "google:gmail:v1"}) || usesPrism(&workspace.Server{Kind: workspace.KindPreset, Preset: "google:signin"}) {
		t.Fatal("usesPrism")
	}
	if err := writeAll(failingWriter{}, []byte("x")); err == nil {
		t.Fatal("writeAll")
	}
	if orDefault("", "d") != "d" || orDefault("x", "d") != "x" {
		t.Fatal("orDefault")
	}
	if openAPITitle([]byte("info: {title: ' T '}")) != "T" {
		t.Fatal("openAPITitle")
	}
	if LoadTranslations() != nil {
		t.Fatal("translations")
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }
func (failingWriter) Close() error              { return nil }
