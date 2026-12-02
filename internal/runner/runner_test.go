package runner

import (
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mock/tlscert"

	"mock-studio/internal/workspace"
)

func get(t *testing.T, url string, header ...string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestOpenAPIServer(t *testing.T) {
	r := New()
	defer r.StopAll()
	var changes atomic.Int32
	r.OnChange(func(string) { changes.Add(1) })
	s := &workspace.Server{ID: "a", Name: "Hello", Kind: workspace.KindOpenAPI, Document: "d.yaml", CORS: true}
	if err := r.Start(s, []byte(workspace.TemplateOpenAPI)); err != nil {
		t.Fatal(err)
	}
	st := r.Status("a")
	if st.State != Running || !strings.HasPrefix(st.URL, "http://127.0.0.1:") || len(st.Routes) != 1 || st.Routes[0] != "GET /hello" {
		t.Fatalf("%+v", st)
	}
	code, body := get(t, st.URL+"/hello?name=x")
	if code != 200 || body != `{"message":"Hello, world"}` {
		t.Fatalf("%d %s", code, body)
	}
	entries := r.LogOf("a").Entries()
	if len(entries) != 1 || entries[0].Method != "GET" || entries[0].URI != "/hello?name=x" || entries[0].Status != 200 ||
		string(entries[0].ResponseBody) != body || !strings.Contains(entries[0].String(), "GET /hello?name=x → 200") {
		t.Fatalf("%+v", entries)
	}
	if r.Running() != 1 {
		t.Fatal(r.Running())
	}
	// Starting again restarts it.
	if err := r.Start(s, []byte(workspace.TemplateOpenAPI)); err != nil {
		t.Fatal(err)
	}
	if !r.Stop("a") || r.Stop("a") {
		t.Fatal("stop")
	}
	if r.Status("a").State != Stopped {
		t.Fatal("still running")
	}
	if changes.Load() < 4 {
		t.Fatal(changes.Load())
	}
	// The log outlives the server; Forget drops it.
	if len(r.LogOf("a").Entries()) != 1 {
		t.Fatal("log lost")
	}
	r.Forget("a")
	if len(r.LogOf("a").Entries()) != 0 {
		t.Fatal("log kept")
	}
}

func TestFailures(t *testing.T) {
	r := New()
	defer r.StopAll()
	s := &workspace.Server{ID: "x", Name: "x", Kind: workspace.KindOpenAPI, Document: "d"}
	if err := r.Start(s, []byte("not: [an api")); err == nil {
		t.Fatal("started a broken document")
	}
	if st := r.Status("x"); st.State != Failed || st.Err == nil {
		t.Fatalf("%+v", st)
	}
	// A port in use.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	s2 := &workspace.Server{ID: "y", Name: "y", Kind: workspace.KindPreset, Preset: "oauth2", Port: ln.Addr().(*net.TCPAddr).Port}
	if err := r.Start(s2, nil); err == nil {
		t.Fatal("listened twice on a port")
	}
	for _, bad := range []*workspace.Server{
		{ID: "z", Kind: "nope"},
		{ID: "z", Kind: workspace.KindPreset, Preset: "nope"},
		{ID: "z", Kind: workspace.KindPostman, Mode: workspace.ModePostman},
		{ID: "z", Kind: workspace.KindPreset, Preset: "google:nope:v0"},
	} {
		if err := r.Start(bad, []byte("{}")); err == nil {
			t.Errorf("%+v started", bad)
		}
	}
	if err := r.Start(&workspace.Server{ID: "p", Kind: workspace.KindPostman, Mode: workspace.ModePrism}, []byte(`{"info":{"name":"x"},"item":[{"name":"x","request":{"url":"http://x/{{"}}]}`)); err != nil {
		t.Logf("prism: %v", err)
	}
}

func TestPostmanServer(t *testing.T) {
	r := New()
	defer r.StopAll()
	s := &workspace.Server{ID: "p", Name: "P", Kind: workspace.KindPostman, Document: "c.json", Mode: workspace.ModePostman, Host: "0.0.0.0",
		Postman: workspace.PostmanOptions{Environment: []workspace.Var{{Key: "baseUrl", Value: "http://x/api"}, {}}, DelayMS: 1, Seed: "s"}}
	if err := r.Start(s, []byte(workspace.TemplatePostman)); err != nil {
		t.Fatal(err)
	}
	st := r.Status("p")
	if !strings.HasPrefix(st.URL, "http://localhost:") || len(st.Routes) != 2 {
		t.Fatalf("%+v", st)
	}
	code, body := get(t, st.URL+"/api/users/7")
	if code != 200 || !strings.Contains(body, `"id": "7"`) {
		t.Fatalf("%d %s", code, body)
	}
	if code, _ = get(t, st.URL+"/api/users/7", "x-mock-response-code", "404"); code != 404 {
		t.Fatal(code)
	}
	// The same collection, mocked by Prism.
	s.ID, s.Mode, s.Host = "q", workspace.ModePrism, ""
	if err := r.Start(s, []byte(workspace.TemplatePostman)); err != nil {
		t.Fatal(err)
	}
	if st := r.Status("q"); len(st.Routes) != 1 || !strings.HasPrefix(st.Routes[0], "GET /users/") {
		t.Fatalf("%+v", st)
	}
}

func TestPresets(t *testing.T) {
	r := New()
	defer r.StopAll()
	cases := map[string]string{
		"oauth2":           "/.well-known/openid-configuration",
		"google:signin":    "/.well-known/openid-configuration",
		"github":           "/ping",
		"google:oauth2:v2": "",
	}
	for preset, path := range cases {
		s := &workspace.Server{ID: preset, Name: preset, Kind: workspace.KindPreset, Preset: preset}
		if err := r.Start(s, nil); err != nil {
			t.Fatal(preset, err)
		}
		st := r.Status(preset)
		if len(st.Routes) == 0 {
			t.Fatalf("%s: no routes", preset)
		}
		if path == "" {
			continue
		}
		code, body := get(t, st.URL+path)
		if code != 200 {
			t.Errorf("%s: %d %s", preset, code, body)
		}
		if preset != "github" && !strings.Contains(body, st.URL) {
			t.Errorf("%s: the issuer is not %s: %s", preset, st.URL, body)
		}
	}
	if testing.Short() {
		return
	}
	for _, preset := range []string{"stripe", "openai"} {
		s := &workspace.Server{ID: preset, Name: preset, Kind: workspace.KindPreset, Preset: preset}
		if err := r.Start(s, nil); err != nil {
			t.Fatal(preset, err)
		}
	}
	if code, _ := get(t, r.Status("stripe").URL+"/v1/customers", "Authorization", "Bearer sk_test_123"); code != 200 {
		t.Fatal("stripe", code)
	}
	if code, _ := get(t, r.Status("openai").URL+"/models", "Authorization", "Bearer x"); code != 200 {
		t.Fatal("openai", code)
	}
}

func TestSpec(t *testing.T) {
	for preset, want := range map[string]bool{"stripe": true, "stripe:beta": true, "openai": true, "google:gmail:v1": true, "google:signin": false, "github": false} {
		spec, ok, err := Spec(&workspace.Server{Kind: workspace.KindPreset, Preset: preset}, nil)
		if err != nil || ok != want || (ok && len(spec) < 1000) {
			t.Errorf("%s: %v %v", preset, ok, err)
		}
	}
	if spec, ok, _ := Spec(&workspace.Server{Kind: workspace.KindOpenAPI}, []byte("x")); !ok || string(spec) != "x" {
		t.Fatal("openapi")
	}
	if _, ok, _ := Spec(&workspace.Server{Kind: workspace.KindPostman}, nil); ok {
		t.Fatal("postman")
	}
	if _, _, err := Spec(&workspace.Server{Kind: workspace.KindPreset, Preset: "google:nope:v0"}, nil); err == nil {
		t.Fatal("unknown google api")
	}
}

func TestFormatDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{182345 * time.Nanosecond: "182µs", 3245 * time.Microsecond: "3.2ms", 1254 * time.Millisecond: "1.25s"} {
		if got := FormatDuration(d); got != want {
			t.Errorf("%v: %s", d, got)
		}
	}
}

func TestLog(t *testing.T) {
	l := NewLog(2)
	for i := 0; i < 3; i++ {
		l.Add(Entry{Method: "GET", URI: "/" + string(rune('a'+i)), Time: time.Unix(0, 0)})
	}
	e := l.Entries()
	if len(e) != 2 || e[0].URI != "/c" || e[1].URI != "/b" || e[0].Seq != 3 {
		t.Fatalf("%+v", e)
	}
	l.Clear()
	if len(l.Entries()) != 0 {
		t.Fatal("clear")
	}
	var b limited
	big := strings.Repeat("x", maxBody+10)
	if n, _ := b.Write([]byte(big)); n != len(big) || b.Len() != maxBody || !b.dropped {
		t.Fatal("limited")
	}
	if n, _ := b.Write([]byte("y")); n != 1 || b.Len() != maxBody {
		t.Fatal("limited full")
	}
	r := New()
	r.LogSize = 1
	if r.LogOf("x").size != 1 {
		t.Fatal("LogSize")
	}
}

func TestRecorderStreams(t *testing.T) {
	log := NewLog(10)
	h := record(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "a")
		w.(http.Flusher).Flush()
	}), log, func() {})
	srv := &http.Server{Handler: h}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()
	res, err := http.Post("http://"+ln.Addr().String()+"/x", "text/plain", strings.NewReader("body"))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	e := log.Entries()
	if len(e) != 1 || string(e[0].RequestBody) != "body" || string(e[0].ResponseBody) != "a" || e[0].Status != 200 {
		t.Fatalf("%+v", e)
	}
	// A handler that writes nothing answers 200.
	h2 := record(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), log, func() {})
	srv2 := &http.Server{Handler: h2}
	ln2, _ := net.Listen("tcp", "127.0.0.1:0")
	go func() { _ = srv2.Serve(ln2) }()
	defer srv2.Close()
	res, err = http.Get("http://" + ln2.Addr().String() + "/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if log.Entries()[0].Status != 200 {
		t.Fatal("status")
	}
}

func TestHTTPS(t *testing.T) {
	r := New()
	r.CARoot = t.TempDir()
	defer r.StopAll()
	s := &workspace.Server{ID: "s", Name: "S", Kind: workspace.KindOpenAPI, Document: "d.yaml", HTTPS: true}
	if err := r.Start(s, []byte(workspace.TemplateOpenAPI)); err != nil {
		t.Fatal(err)
	}
	st := r.Status("s")
	if !strings.HasPrefix(st.URL, "https://127.0.0.1:") {
		t.Fatal(st.URL)
	}
	ca, err := r.CA()
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: ca.Pool()}}}
	res, err := client.Get(st.URL + "/hello")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	// A preset that puts its address in its answers: the issuer is https.
	o := &workspace.Server{ID: "o", Name: "O", Kind: workspace.KindPreset, Preset: "oauth2", HTTPS: true}
	if err := r.Start(o, nil); err != nil {
		t.Fatal(err)
	}
	res, err = client.Get(r.Status("o").URL + "/.well-known/openid-configuration")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(b), `"issuer":"https://127.0.0.1:`) {
		t.Fatal(string(b))
	}
	// Certificate files of one's own.
	c, err := ca.Issue([]string{"localhost"}, tlscert.Options{})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	key, _ := c.KeyPEM()
	certFile, keyFile := filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem")
	_ = os.WriteFile(certFile, c.CertPEM(), 0o644)
	_ = os.WriteFile(keyFile, key, 0o600)
	f := &workspace.Server{ID: "f", Name: "F", Kind: workspace.KindPreset, Preset: "github", HTTPS: true, CertFile: certFile, KeyFile: keyFile, Host: "localhost"}
	if err := r.Start(f, nil); err != nil {
		t.Fatal(err)
	}
	res, err = client.Get(r.Status("f").URL + "/ping")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	// Missing files, and a CA that cannot be made.
	f.CertFile = filepath.Join(dir, "nope.pem")
	if err := r.Start(f, nil); err == nil {
		t.Fatal("started with a missing certificate")
	}
	bad := New()
	bad.CARoot = filepath.Join(certFile, "under-a-file")
	if err := bad.Start(s, []byte(workspace.TemplateOpenAPI)); err == nil {
		t.Fatal("started without a CA")
	}
	def := New()
	t.Setenv("CAROOT", t.TempDir())
	if ca, err := def.CA(); err != nil || ca.Root != os.Getenv("CAROOT") {
		t.Fatal(err)
	}
}
