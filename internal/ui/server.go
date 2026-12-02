package ui

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"mock/postman"

	"mock-studio/internal/runner"
	"mock-studio/internal/workspace"
)

// serverView shows one server: a header with its status and actions, and tabs.
type serverView struct {
	s  *Studio
	id string
	sv *workspace.Server

	content fyne.CanvasObject

	title    *widget.Label
	status   *widget.Label
	link     *widget.Hyperlink
	startBtn *widget.Button
	copyBtn  *widget.Button
	openBtn  *widget.Button

	routes     []string
	routesList *widget.List
	routesNote *widget.Label

	background sync.WaitGroup // conversions running for this view

	requests *requestsTab
	document *documentTab
	settings *settingsTab
	tabs     *container.AppTabs
}

func newServerView(s *Studio, sv *workspace.Server) *serverView {
	v := &serverView{s: s, id: sv.ID, sv: sv}
	v.title = widget.NewLabelWithStyle(sv.Name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	v.title.SizeName = theme.SizeNameSubHeadingText
	v.title.Truncation = fyne.TextTruncateEllipsis
	v.status = widget.NewLabel("")
	v.status.Wrapping = fyne.TextWrapWord
	v.link = widget.NewHyperlink("", nil)
	v.link.OnTapped = func() { s.openURL(v.link.Text) }
	v.startBtn = widget.NewButtonWithIcon("", theme.MediaPlayIcon(), v.toggle)
	v.startBtn.Importance = widget.HighImportance
	v.copyBtn = widget.NewButtonWithIcon(lang.L("Copy URL"), theme.ContentCopyIcon(), func() {
		s.app.Clipboard().SetContent(v.link.Text)
	})
	v.openBtn = widget.NewButtonWithIcon(lang.L("Open"), theme.ComputerIcon(), func() { s.openURL(v.link.Text) })
	exportBtn := widget.NewButtonWithIcon(lang.L("Postman collection"), theme.DownloadIcon(), v.exportCollection)
	deleteBtn := widget.NewButtonWithIcon(lang.L("Delete"), theme.DeleteIcon(), v.confirmDelete)
	deleteBtn.Importance = widget.DangerImportance
	if _, ok, _ := runner.Spec(sv, nil); !ok && sv.Kind != workspace.KindPostman && sv.Kind != workspace.KindOpenAPI {
		exportBtn.Hide()
	}
	if s.mobile { // icons only: the screen is narrow
		for _, b := range []*widget.Button{v.copyBtn, v.openBtn, exportBtn, deleteBtn} {
			b.SetText("")
		}
	}
	actions := container.NewHBox(v.startBtn, v.copyBtn, v.openBtn, exportBtn, deleteBtn)
	header := container.NewVBox(v.title, container.NewHScroll(actions), container.NewHBox(v.link), v.status)

	v.routesList = widget.NewList(
		func() int { return len(v.routes) },
		func() fyne.CanvasObject {
			l := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(i widget.ListItemID, o fyne.CanvasObject) { o.(*widget.Label).SetText(v.routes[i]) },
	)
	v.routesNote = widget.NewLabel(lang.L("Start the server to see what it answers."))
	routesTab := container.NewBorder(v.routesNote, nil, nil, nil, v.routesList)

	v.requests = newRequestsTab(s.run.LogOf(sv.ID), s.win)
	v.settings = newSettingsTab(v)
	items := []*container.TabItem{
		container.NewTabItemWithIcon(lang.L("Routes"), theme.ListIcon(), routesTab),
		container.NewTabItemWithIcon(lang.L("Requests"), theme.HistoryIcon(), v.requests.content),
	}
	if sv.Document != "" {
		v.document = newDocumentTab(v)
		items = append(items, container.NewTabItemWithIcon(lang.L("Document"), theme.DocumentIcon(), v.document.content))
	}
	items = append(items, container.NewTabItemWithIcon(lang.L("Settings"), theme.SettingsIcon(), v.settings.content))
	v.tabs = container.NewAppTabs(items...)
	v.content = container.NewBorder(container.NewPadded(header), nil, nil, nil, v.tabs)
	v.refreshStatus()
	return v
}

// refreshStatus shows the runner's status of the server.
func (v *serverView) refreshStatus() {
	st := v.s.run.Status(v.id)
	running := st.State == runner.Running
	if running {
		v.startBtn.SetText(lang.L("Stop"))
		v.startBtn.SetIcon(theme.MediaStopIcon())
		v.startBtn.Importance = widget.MediumImportance
		v.link.SetText(st.URL)
		v.link.Show()
		v.copyBtn.Enable()
		v.openBtn.Enable()
		v.status.SetText(lang.L("Running since {{.Time}}", map[string]any{"Time": st.Started.Format(time.TimeOnly)}))
		v.routes = st.Routes
		v.routesNote.Hide()
	} else {
		v.startBtn.SetText(lang.L("Start"))
		v.startBtn.SetIcon(theme.MediaPlayIcon())
		v.startBtn.Importance = widget.HighImportance
		v.link.Hide()
		v.copyBtn.Disable()
		v.openBtn.Disable()
		v.routes = nil
		v.routesNote.Show()
		if st.State == runner.Failed {
			v.status.SetText(lang.L("Failed: {{.Error}}", map[string]any{"Error": st.Err.Error()}))
		} else {
			v.status.SetText(lang.L("Stopped"))
		}
	}
	v.startBtn.Refresh()
	v.routesList.Refresh()
	v.requests.refresh()
}

func (v *serverView) toggle() {
	if v.s.run.Status(v.id).State == runner.Running {
		v.s.run.Stop(v.id)
		return
	}
	v.startBtn.Disable()
	go func() {
		err := v.s.start(v.id)
		uiDo(func() {
			v.startBtn.Enable()
			if err != nil {
				v.s.showError(err)
			}
		})
	}()
}

// restartIfRunning applies saved changes to a running server.
func (v *serverView) restartIfRunning() {
	if v.s.run.Status(v.id).State != runner.Running {
		return
	}
	go func() {
		if err := v.s.start(v.id); err != nil {
			uiDo(func() { v.s.showError(err) })
		}
	}()
}

// saved re-reads the server after its settings or document were saved.
func (v *serverView) saved() {
	if sv, ok := v.s.ws.Server(v.id); ok {
		v.sv = sv
		v.title.SetText(sv.Name)
	}
	v.s.reload()
	v.restartIfRunning()
}

func (v *serverView) confirmDelete() {
	dialog.ShowConfirm(lang.L("Delete server"),
		lang.L("Delete {{.Name}} and its document?", map[string]any{"Name": v.sv.Name}),
		func(ok bool) {
			if ok {
				v.delete()
			}
		}, v.s.win)
}

func (v *serverView) delete() {
	v.s.run.Forget(v.id)
	if err := v.s.ws.Remove(v.id); err != nil {
		v.s.showError(err)
		return
	}
	v.s.reload()
	v.s.clearSelection()
}

func (v *serverView) close() {}

// collection is the server as a Postman collection: its own, or its OpenAPI document (or
// the preset's specification) converted as Postman imports it.
func (v *serverView) collection() ([]byte, error) {
	var doc []byte
	if v.sv.Document != "" {
		var err error
		if doc, err = v.s.ws.ReadDocument(v.sv.Document); err != nil {
			return nil, err
		}
	}
	if v.sv.Kind == workspace.KindPostman {
		return doc, nil
	}
	spec, ok, err := runner.Spec(v.sv, doc)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New(lang.L("This server has no OpenAPI document to convert."))
	}
	c, err := postman.FromOpenAPI(spec, postman.ConvertOptions{})
	if err != nil {
		return nil, err
	}
	return append(c.Indent("\t"), '\n'), nil
}

func (v *serverView) exportCollection() {
	progress := dialog.NewCustomWithoutButtons(lang.L("Converting…"), widget.NewProgressBarInfinite(), v.s.win)
	progress.Show()
	v.background.Add(1)
	go func() {
		defer v.background.Done()
		data, err := v.collection()
		uiDo(func() {
			progress.Hide()
			if err != nil {
				v.s.showError(err)
				return
			}
			saveFile(v.s.win, fileName(v.sv.Name)+".postman_collection.json", data, v.s.showError)
		})
	}()
}

// fileName makes a file name of a server name.
func fileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	if name == "" {
		return "mock"
	}
	return name
}

// saveFile asks where to save data and writes it.
func saveFile(win fyne.Window, name string, data []byte, onError func(error)) {
	d := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
		if err != nil {
			onError(err)
			return
		}
		if w == nil {
			return
		}
		if err := writeAll(w, data); err != nil {
			onError(err)
		}
	}, win)
	d.SetFileName(name)
	d.Show()
}

func writeAll(w io.WriteCloser, data []byte) error {
	_, err := w.Write(data)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("%s: %w", lang.L("Could not save the file"), err)
	}
	return nil
}
