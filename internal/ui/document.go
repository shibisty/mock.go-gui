package ui

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"mock-studio/internal/runner"
)

// documentTab edits a server's document (OpenAPI document or Postman collection).
type documentTab struct {
	v       *serverView
	content fyne.CanvasObject
	editor  *widget.Entry
	state   *widget.Label
	saveBtn *widget.Button
	revert  *widget.Button
	saved   string // the text as saved
}

func newDocumentTab(v *serverView) *documentTab {
	t := &documentTab{v: v}
	t.editor = widget.NewMultiLineEntry()
	t.editor.TextStyle = fyne.TextStyle{Monospace: true}
	t.editor.Wrapping = fyne.TextWrapOff
	t.state = widget.NewLabel("")
	t.saveBtn = widget.NewButtonWithIcon(lang.L("Save"), theme.DocumentSaveIcon(), t.save)
	t.saveBtn.Importance = widget.HighImportance
	check := widget.NewButtonWithIcon(lang.L("Check"), theme.ConfirmIcon(), t.check)
	t.revert = widget.NewButtonWithIcon(lang.L("Revert"), theme.ContentUndoIcon(), func() { t.editor.SetText(t.saved) })
	importBtn := widget.NewButtonWithIcon(lang.L("Import file…"), theme.FolderOpenIcon(), t.importFile)
	exportBtn := widget.NewButtonWithIcon(lang.L("Export file…"), theme.DownloadIcon(), func() {
		saveFile(v.s.win, v.sv.Document, []byte(t.editor.Text), v.s.showError)
	})
	buttons := []fyne.CanvasObject{t.saveBtn, check, t.revert, importBtn, exportBtn}
	if v.sv.SourceURL != "" {
		buttons = append(buttons, widget.NewButtonWithIcon(lang.L("Reload from URL"), theme.ViewRefreshIcon(), t.reloadURL))
	}
	toolbar := container.NewHBox(append(buttons, layout.NewSpacer(), t.state)...)
	t.content = container.NewBorder(container.NewHScroll(toolbar), nil, nil, nil, t.editor)
	t.editor.OnChanged = func(string) { t.updateState() }
	t.load()
	return t
}

func (t *documentTab) load() {
	data, err := t.v.s.ws.ReadDocument(t.v.sv.Document)
	if err != nil {
		t.state.SetText(err.Error())
		return
	}
	t.saved = string(data)
	t.editor.SetText(t.saved)
	t.updateState()
}

func (t *documentTab) dirty() bool { return t.editor.Text != t.saved }

func (t *documentTab) updateState() {
	if t.dirty() {
		t.state.SetText(lang.L("Unsaved changes"))
		t.saveBtn.Enable()
	} else {
		t.state.SetText(t.v.sv.Document)
		t.saveBtn.Disable()
	}
}

// build checks the text: it is what the server would serve.
func (t *documentTab) build() (*runner.Built, error) {
	return runner.Build(t.v.sv, []byte(t.editor.Text), "http://localhost")
}

func (t *documentTab) check() {
	built, err := t.build()
	if err != nil {
		dialog.ShowError(err, t.v.s.win)
		return
	}
	dialog.ShowInformation(lang.L("Check"),
		lang.LocalizePlural("The document is valid: {{.Count}} routes.", len(built.Routes), map[string]any{"Count": len(built.Routes)}), t.v.s.win)
}

func (t *documentTab) save() {
	if _, err := t.build(); err != nil {
		dialog.ShowConfirm(lang.L("The document has errors"),
			lang.L("{{.Error}}\n\nSave it anyway?", map[string]any{"Error": err.Error()}),
			func(ok bool) {
				if ok {
					t.write()
				}
			}, t.v.s.win)
		return
	}
	t.write()
}

func (t *documentTab) write() {
	if _, err := t.v.s.ws.WriteDocument(t.v.sv.Document, []byte(t.editor.Text)); err != nil {
		t.v.s.showError(err)
		return
	}
	t.saved = t.editor.Text
	t.updateState()
	t.v.saved()
}

func (t *documentTab) importFile() {
	d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil {
			t.v.s.showError(err)
			return
		}
		if r == nil {
			return
		}
		data, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			t.v.s.showError(err)
			return
		}
		t.editor.SetText(string(data))
	}, t.v.s.win)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".json", ".yaml", ".yml"}))
	d.Show()
}

func (t *documentTab) reloadURL() {
	src := t.v.sv.SourceURL
	go func() {
		data, err := fetch(src)
		uiDo(func() {
			if err != nil {
				t.v.s.showError(err)
				return
			}
			t.editor.SetText(string(data))
		})
	}()
}

// fetch downloads a document.
func fetch(src string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("%s: %s", src, res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 64<<20))
}
