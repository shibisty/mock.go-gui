package ui

import (
	"crypto/tls"
	"io"
	"net/http"
	"strings"
	"testing"

	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/test"
)

func TestHTTPSSettingsAndTrust(t *testing.T) {
	t.Setenv("TRUST_STORES", "none") // no trust store is touched
	s := newTestStudio(t, false)
	s.run.CARoot = t.TempDir()
	f := s.newServerForm()
	f.port.SetText("0")
	s.submitNewServer(f)
	v := s.view
	st := v.settings
	if st.https.Checked || st.certRows.Visible() {
		t.Fatal("HTTPS shown for a new server")
	}
	st.https.SetChecked(true)
	if !st.certRows.Visible() || st.certFiles.Visible() || st.certSource.Selected != lang.L(certLocalCA) {
		t.Fatal("local CA rows")
	}
	st.certSource.SetSelected(lang.L(certOwn))
	if !st.certFiles.Visible() {
		t.Fatal("certificate file rows")
	}
	if _, err := st.settings(); err == nil {
		t.Fatal("accepted HTTPS without certificate files")
	}
	st.certFile.SetText("/tmp/cert.pem")
	st.keyFile.SetText("/tmp/key.pem")
	if sv, err := st.settings(); err != nil || sv.CertFile != "/tmp/cert.pem" || sv.KeyFile != "/tmp/key.pem" {
		t.Fatalf("%+v %v", sv, err)
	}
	st.certSource.SetSelected(lang.L(certLocalCA))
	st.save()
	saved, _ := s.ws.Server(v.id)
	if !saved.HTTPS || saved.CertFile != "" || saved.KeyFile != "" {
		t.Fatalf("%+v", saved)
	}
	st.load()
	if !st.https.Checked || st.certSource.Selected != lang.L(certLocalCA) {
		t.Fatal("reloaded settings")
	}

	// The server answers over HTTPS with a certificate from the local CA.
	test.Tap(v.startBtn)
	waitFor(t, "the server to start", func() bool { return v.startBtn.Text == "Stop" && !v.startBtn.Disabled() })
	if !strings.HasPrefix(v.link.Text, "https://127.0.0.1:") {
		t.Fatal(v.link.Text)
	}
	ca, err := s.run.CA()
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: ca.Pool()}}}
	res, err := client.Get(v.link.Text + "/hello")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatal(res.Status)
	}
	test.Tap(v.startBtn)
	waitFor(t, "the server to stop", func() bool { return v.startBtn.Text == "Start" })

	// The trust dialog and the export.
	d := s.showTrust()
	if d == nil || d.install.Hidden || d.install.Disabled() || !strings.Contains(d.status.Text, "does not trust") {
		t.Fatal("trust dialog")
	}
	test.Tap(d.install)
	waitFor(t, "the install to finish", func() bool { return !d.install.Disabled() })
	s.exportCA()
	s.mobile = true
	if d := s.showTrust(); d == nil || !d.install.Hidden {
		t.Fatal("install shown on mobile")
	}
	s.mobile = false
	// A CA that cannot be made is reported.
	bad := newTestStudio(t, false)
	bad.run.CARoot = "\x00"
	if bad.showTrust() != nil {
		t.Fatal("trust dialog without a CA")
	}
	bad.exportCA()
}
