// Package ui is Mock Studio's interface: a list of mock servers, and for the selected one
// its status, routes, request log, document and settings.
package ui

import (
	"embed"
	"fmt"
	"image/color"
	"net/url"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"mock-studio/internal/runner"
	"mock-studio/internal/workspace"
)

//go:embed translations
var translations embed.FS

// LoadTranslations adds Mock Studio's translations (Ukrainian, Russian) to Fyne's.
func LoadTranslations() error { return lang.AddTranslationsFS(translations, "translations") }

// uiDo runs fn on the UI goroutine (tests serialize it with their checks).
var uiDo = fyne.Do

// Studio is Mock Studio's main window.
type Studio struct {
	app    fyne.App
	win    fyne.Window
	ws     *workspace.Workspace
	run    *runner.Runner
	mobile bool

	servers  []*workspace.Server // the workspace's servers, as listed
	selected string              // the selected server's ID

	list   *widget.List
	detail *fyne.Container // holds the selected server's view
	nav    *container.Navigation
	view   *serverView // the selected server's view

	onServersChanged func() // runs after the server list changes

	mu      sync.Mutex
	pending map[string]bool // servers with changes waiting for the UI
}

// New builds the window. The runner's servers are shown live.
func New(a fyne.App, ws *workspace.Workspace, run *runner.Runner) *Studio {
	return newStudio(a, ws, run, fyne.CurrentDevice().IsMobile())
}

// newStudio builds the window for a phone (a navigation stack) or a desktop (a split).
func newStudio(a fyne.App, ws *workspace.Workspace, run *runner.Runner, mobile bool) *Studio {
	s := &Studio{app: a, ws: ws, run: run, pending: map[string]bool{}, mobile: mobile}
	s.win = a.NewWindow("Mock Studio")
	s.servers = ws.Servers()
	s.list = widget.NewList(
		func() int { return len(s.servers) },
		func() fyne.CanvasObject { return newServerRow() },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			if i < len(s.servers) {
				o.(*serverRow).update(s.servers[i], s.run.Status(s.servers[i].ID))
			}
		},
	)
	s.list.OnSelected = func(i widget.ListItemID) {
		if i < len(s.servers) {
			s.selectServer(s.servers[i].ID)
		}
	}
	toolbar := widget.NewToolbar(
		widget.NewToolbarAction(theme.ContentAddIcon(), s.showNewServer),
		widget.NewToolbarSeparator(),
		widget.NewToolbarAction(theme.MediaPlayIcon(), s.startAll),
		widget.NewToolbarAction(theme.MediaStopIcon(), s.stopAll),
	)
	empty := widget.NewLabel(lang.L("No servers yet. Press + to create one."))
	empty.Wrapping = fyne.TextWrapWord
	left := container.NewBorder(toolbar, nil, nil, nil, container.NewStack(s.list, container.NewVBox(empty)))
	empty.Hidden = len(s.servers) > 0
	s.onServersChanged = func() { empty.Hidden = len(s.servers) > 0 }

	placeholder := container.NewCenter(widget.NewLabel(lang.L("Select a server, or create one with +.")))
	s.detail = container.NewStack(placeholder)
	if s.mobile {
		s.nav = container.NewNavigationWithTitle(left, "Mock Studio")
		s.win.SetContent(s.nav)
	} else {
		split := container.NewHSplit(left, s.detail)
		split.Offset = 0.3
		s.win.SetContent(split)
		s.win.Resize(fyne.NewSize(1100, 700))
	}
	s.win.SetMainMenu(s.mainMenu())
	run.OnChange(s.changed)
	return s
}

// Window is the main window.
func (s *Studio) Window() fyne.Window { return s.win }

func (s *Studio) mainMenu() *fyne.MainMenu {
	return fyne.NewMainMenu(
		fyne.NewMenu(lang.L("Server"),
			fyne.NewMenuItem(lang.L("New server…"), s.showNewServer),
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem(lang.L("Start all"), s.startAll),
			fyne.NewMenuItem(lang.L("Stop all"), s.stopAll),
		),
		fyne.NewMenu("HTTPS",
			fyne.NewMenuItem(lang.L("Trust the local CA…"), func() { s.showTrust() }),
			fyne.NewMenuItem(lang.L("Export the CA certificate…"), s.exportCA),
		),
		fyne.NewMenu(lang.L("Help"),
			fyne.NewMenuItem(lang.L("About Mock Studio"), s.showAbout),
		),
	)
}

// Version is shown in the About dialog (set by main).
var Version = "dev"

func (s *Studio) showAbout() {
	text := widget.NewRichTextFromMarkdown(fmt.Sprintf("**Mock Studio** %s\n\n%s\n\n[github.com/shibisty/mock.go-gui](https://github.com/shibisty/mock.go-gui)",
		Version, lang.L("Mock HTTP APIs from OpenAPI documents, Postman collections and presets of popular services. Built on mock.go and Fyne.")))
	text.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustom(lang.L("About Mock Studio"), lang.L("Close"), text, s.win)
	d.Resize(fyne.NewSize(420, 220))
	d.Show()
}

// changed is the runner's notification (any goroutine): the UI catches up on the main
// goroutine, once per burst of changes.
func (s *Studio) changed(id string) {
	s.mu.Lock()
	first := len(s.pending) == 0
	s.pending[id] = true
	s.mu.Unlock()
	if first {
		uiDo(s.flush)
	}
}

func (s *Studio) flush() {
	s.mu.Lock()
	ids := s.pending
	s.pending = map[string]bool{}
	s.mu.Unlock()
	s.list.Refresh()
	if s.view != nil && ids[s.view.id] {
		s.view.refreshStatus()
	}
}

// reload re-reads the servers from the workspace.
func (s *Studio) reload() {
	s.servers = s.ws.Servers()
	s.list.Refresh()
	if s.onServersChanged != nil {
		s.onServersChanged()
	}
}

func (s *Studio) indexOf(id string) int {
	for i, sv := range s.servers {
		if sv.ID == id {
			return i
		}
	}
	return -1
}

// selectServer shows a server.
func (s *Studio) selectServer(id string) {
	sv, ok := s.ws.Server(id)
	if !ok {
		return
	}
	s.selected = id
	if s.view != nil {
		s.view.close()
	}
	s.view = newServerView(s, sv)
	if s.mobile {
		s.nav.PushWithTitle(s.view.content, sv.Name)
		s.list.UnselectAll()
		return
	}
	s.detail.Objects = []fyne.CanvasObject{s.view.content}
	s.detail.Refresh()
	if i := s.indexOf(id); i >= 0 {
		s.list.Select(i)
	}
}

// clearSelection shows nothing (after a deletion).
func (s *Studio) clearSelection() {
	if s.view != nil {
		s.view.close()
	}
	s.view = nil
	s.selected = ""
	s.list.UnselectAll()
	if s.mobile {
		s.nav.Back()
		return
	}
	s.detail.Objects = []fyne.CanvasObject{container.NewCenter(widget.NewLabel(lang.L("Select a server, or create one with +.")))}
	s.detail.Refresh()
}

// start starts a server from its saved settings.
func (s *Studio) start(id string) error {
	sv, ok := s.ws.Server(id)
	if !ok {
		return fmt.Errorf("no server %s", id)
	}
	var doc []byte
	if sv.Document != "" {
		var err error
		if doc, err = s.ws.ReadDocument(sv.Document); err != nil {
			return err
		}
	}
	return s.run.Start(sv, doc)
}

// StartAutoStart starts the servers marked to start with Mock Studio.
func (s *Studio) StartAutoStart() {
	for _, sv := range s.ws.Servers() {
		if sv.AutoStart {
			_ = s.start(sv.ID) // a failure shows in the list
		}
	}
}

func (s *Studio) startAll() {
	var failed []string
	for _, sv := range s.ws.Servers() {
		if s.run.Status(sv.ID).State == runner.Running {
			continue
		}
		if err := s.start(sv.ID); err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", sv.Name, err))
		}
	}
	if len(failed) > 0 {
		s.showError(fmt.Errorf("%s", joinLines(failed)))
	}
}

func (s *Studio) stopAll() { s.run.StopAll() }

func (s *Studio) showError(err error) { dialog.ShowError(err, s.win) }

func joinLines(lines []string) string {
	out := ""
	for i, l := range lines {
		if i > 0 {
			out += "\n"
		}
		out += l
	}
	return out
}

func (s *Studio) openURL(raw string) {
	if u, err := url.Parse(raw); err == nil {
		_ = s.app.OpenURL(u)
	}
}

// serverRow is a row of the server list: a status dot, the name and a subtitle.
type serverRow struct {
	widget.BaseWidget
	dot      *canvas.Circle
	name     *widget.Label
	subtitle *widget.Label
}

func newServerRow() *serverRow {
	r := &serverRow{
		dot:      canvas.NewCircle(color.Transparent),
		name:     widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		subtitle: widget.NewLabel(""),
	}
	r.name.Truncation = fyne.TextTruncateEllipsis
	r.subtitle.Truncation = fyne.TextTruncateEllipsis
	r.subtitle.SizeName = theme.SizeNameCaptionText
	r.ExtendBaseWidget(r)
	return r
}

func (r *serverRow) CreateRenderer() fyne.WidgetRenderer {
	dot := container.NewCenter(container.NewGridWrap(fyne.NewSize(10, 10), r.dot))
	return widget.NewSimpleRenderer(container.NewBorder(nil, nil, dot, nil, container.NewVBox(r.name, r.subtitle)))
}

func (r *serverRow) update(sv *workspace.Server, st runner.Status) {
	r.name.SetText(sv.Name)
	r.dot.FillColor = statusColor(st.State)
	r.dot.Refresh()
	r.subtitle.SetText(kindLabel(sv) + " · " + statusText(st))
}

func statusColor(state runner.State) color.Color {
	switch state {
	case runner.Running:
		return theme.Color(theme.ColorNameSuccess)
	case runner.Failed:
		return theme.Color(theme.ColorNameError)
	}
	return theme.Color(theme.ColorNameDisabled)
}

func statusText(st runner.Status) string {
	switch st.State {
	case runner.Running:
		return st.URL
	case runner.Failed:
		return lang.L("failed")
	}
	return lang.L("stopped")
}

func kindLabel(sv *workspace.Server) string {
	switch sv.Kind {
	case workspace.KindOpenAPI:
		return "OpenAPI"
	case workspace.KindPostman:
		if sv.Mode == workspace.ModePrism {
			return "Postman · Prism"
		}
		return "Postman"
	}
	return presetLabel(sv.Preset)
}

// presetLabel is a preset's display name.
func presetLabel(p string) string {
	switch p {
	case "stripe":
		return "Stripe"
	case "stripe:beta":
		return "Stripe (beta)"
	case "openai":
		return "OpenAI"
	case "github":
		return "GitHub"
	case "oauth2":
		return "OAuth 2.0 / OpenID Connect"
	case "google:signin":
		return "Google " + lang.L("sign-in")
	}
	if len(p) > len("google:") && p[:len("google:")] == "google:" {
		return "Google " + p[len("google:"):]
	}
	return p
}
