package ui

import (
	"image/png"
	"net/http"
	"os"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

// TestShot renders the screenshots of README.md and the store listings with the test
// driver: SHOT=docs/screenshots go test -run TestShot ./internal/ui/
func TestShot(t *testing.T) {
	if os.Getenv("SHOT") == "" {
		t.Skip()
	}
	s := newTestStudio(t, false)
	for _, src := range []string{sourceBlankPostman, sourcePreset, sourceBlankOpenAPI} {
		f := s.newServerForm()
		selectSource(f, src)
		f.port.SetText("0")
		s.submitNewServer(f)
	}
	_ = s.start(s.view.id)
	waitFor(t, "start", func() bool { return len(s.view.routes) > 0 })
	if res, err := http.Get(s.view.link.Text + "/hello?name=x"); err == nil {
		_ = res.Body.Close()
	}
	waitFor(t, "log", func() bool { return len(s.view.requests.entries) > 0 })
	w := test.NewWindow(s.win.Content())
	w.Resize(fyne.NewSize(1100, 650))
	names := []string{"routes", "requests", "document", "settings"}
	for i, tab := range []int{0, 1, 2, 3} {
		s.view.tabs.SelectIndex(tab)
		if tab == 1 {
			s.view.requests.list.Select(0)
		}
		img := w.Canvas().Capture()
		f, _ := os.Create(shotDir() + "/" + names[i] + ".png")
		_ = png.Encode(f, img)
		_ = f.Close()
	}
	s.win = w
	s.showNewServer()
	capture(w, shotDir()+"/new-server.png")
	m := newTestStudio(t, true)
	f := m.newServerForm()
	selectSource(f, sourceBlankPostman)
	f.port.SetText("0")
	m.submitNewServer(f)
	mw := test.NewWindow(m.win.Content())
	mw.Resize(fyne.NewSize(380, 720))
	m.view.tabs.SelectIndex(3)
	capture(mw, shotDir()+"/mobile.png")
}

// shotDir is where TestShot writes the screenshots (SHOT=<dir>; "1" means /tmp).
func shotDir() string {
	if d := os.Getenv("SHOT"); d != "1" {
		return d
	}
	return "/tmp"
}

func capture(w fyne.Window, name string) {
	f, _ := os.Create(name)
	_ = png.Encode(f, w.Canvas().Capture())
	_ = f.Close()
}
