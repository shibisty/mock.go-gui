package ui

import (
	"errors"
	"io"
	"net/url"
	"path"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"mock/openapi"
	"mock/postman"

	"mock-studio/internal/workspace"
)

// Sources of a new server.
const (
	sourceBlankOpenAPI = "Blank OpenAPI document"
	sourceBlankPostman = "Blank Postman collection"
	sourceFile         = "Import a file"
	sourceURL          = "Import from a URL"
	sourcePreset       = "Preset"
)

var sources = []string{sourceBlankOpenAPI, sourceBlankPostman, sourceFile, sourceURL, sourcePreset}

// detectKind tells a Postman collection from an OpenAPI document.
func detectKind(data []byte) (workspace.Kind, error) {
	if _, err := postman.Parse(data); err == nil {
		return workspace.KindPostman, nil
	}
	if _, err := openapi.Load(data); err != nil {
		return "", errors.New(lang.L("Not an OpenAPI document or a Postman collection: {{.Error}}", map[string]any{"Error": err.Error()}))
	}
	return workspace.KindOpenAPI, nil
}

// nextPort is a port no server uses yet, from 4010 on.
func (s *Studio) nextPort() int {
	used := map[int]bool{}
	for _, sv := range s.ws.Servers() {
		used[sv.Port] = true
	}
	p := 4010
	for used[p] {
		p++
	}
	return p
}

// newServerForm is the "New server" dialog's form.
type newServerForm struct {
	name   *widget.Entry
	source *widget.Select
	preset *widget.Select
	url    *widget.Entry
	port   *widget.Entry
	form   *widget.Form
	srcRow *widget.FormItem
	urlRow *widget.FormItem
	preRow *widget.FormItem
	rest   []*widget.FormItem
}

func (s *Studio) newServerForm() *newServerForm {
	f := &newServerForm{}
	f.name = widget.NewEntry()
	f.name.SetPlaceHolder(lang.L("from the source"))
	labels := make([]string, len(sources))
	for i, src := range sources {
		labels[i] = lang.L(src)
	}
	f.source = widget.NewSelect(labels, nil)
	presets := workspace.Presets()
	presetLabels := make([]string, len(presets))
	for i, p := range presets {
		presetLabels[i] = presetLabel(p)
	}
	f.preset = widget.NewSelect(presetLabels, nil)
	f.preset.SetSelectedIndex(0)
	f.url = widget.NewEntry()
	f.url.SetPlaceHolder("https://example.com/openapi.yaml")
	f.port = widget.NewEntry()
	f.port.SetText(strconv.Itoa(s.nextPort()))
	f.port.Validator = validatePort
	f.urlRow = widget.NewFormItem(lang.L("URL"), f.url)
	f.preRow = widget.NewFormItem(lang.L("Preset"), f.preset)
	f.srcRow = widget.NewFormItem(lang.L("Source"), f.source)
	f.rest = []*widget.FormItem{widget.NewFormItem(lang.L("Name"), f.name), widget.NewFormItem(lang.L("Port"), f.port)}
	f.form = widget.NewForm()
	f.source.OnChanged = func(string) { f.showRows() }
	f.source.SetSelectedIndex(0)
	return f
}

func (f *newServerForm) sourceKey() string {
	if i := f.source.SelectedIndex(); i >= 0 {
		return sources[i]
	}
	return sourceBlankOpenAPI
}

// showRows shows the rows the source needs: a preset or a URL.
func (f *newServerForm) showRows() {
	items := []*widget.FormItem{f.srcRow}
	switch f.sourceKey() {
	case sourceURL:
		items = append(items, f.urlRow)
	case sourcePreset:
		items = append(items, f.preRow)
	}
	f.form.Items = append(items, f.rest...)
	f.form.Refresh()
}

// hasRow tells whether the form shows a row.
func (f *newServerForm) hasRow(row *widget.FormItem) bool {
	for _, it := range f.form.Items {
		if it == row {
			return true
		}
	}
	return false
}

func (s *Studio) showNewServer() {
	f := s.newServerForm()
	d := dialog.NewCustomConfirm(lang.L("New server"), lang.L("Create"), lang.L("Cancel"), f.form, func(ok bool) {
		if ok {
			s.submitNewServer(f)
		}
	}, s.win)
	d.Resize(fyne.NewSize(480, 340))
	d.Show()
}

// submitNewServer creates the server the form describes; files and URLs are read first.
func (s *Studio) submitNewServer(f *newServerForm) {
	port, err := strconv.Atoi(strings.TrimSpace(f.port.Text))
	if err != nil {
		s.showError(validatePort(f.port.Text))
		return
	}
	name := strings.TrimSpace(f.name.Text)
	switch f.sourceKey() {
	case sourceBlankOpenAPI:
		s.createFromDocument(orDefault(name, lang.L("My API")), "openapi.yaml", []byte(workspace.TemplateOpenAPI), "", port)
	case sourceBlankPostman:
		s.createFromDocument(orDefault(name, lang.L("My collection")), "collection.json", []byte(workspace.TemplatePostman), "", port)
	case sourcePreset:
		preset := workspace.Presets()[max(f.preset.SelectedIndex(), 0)]
		s.createServer(&workspace.Server{Name: orDefault(name, presetLabel(preset)), Kind: workspace.KindPreset, Preset: preset, Port: port})
	case sourceURL:
		src := strings.TrimSpace(f.url.Text)
		u, err := url.Parse(src)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			s.showError(errors.New(lang.L("Enter an http or https URL")))
			return
		}
		go func() {
			data, err := fetch(src)
			uiDo(func() {
				if err != nil {
					s.showError(err)
					return
				}
				base := path.Base(u.Path)
				if base == "/" || base == "." {
					base = u.Host + ".json"
				}
				s.createFromDocument(name, base, data, src, port)
			})
		}()
	case sourceFile:
		d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
			if err != nil {
				s.showError(err)
				return
			}
			if r == nil {
				return
			}
			data, err := io.ReadAll(r)
			_ = r.Close()
			if err != nil {
				s.showError(err)
				return
			}
			s.createFromDocument(name, r.URI().Name(), data, "", port)
		}, s.win)
		d.SetFilter(storage.NewExtensionFileFilter([]string{".json", ".yaml", ".yml"}))
		d.Show()
	}
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// createFromDocument stores a document and creates a server for it; an empty name is taken
// from the document's title or the file name.
func (s *Studio) createFromDocument(name, fileName string, data []byte, sourceURL string, port int) {
	kind, err := detectKind(data)
	if err != nil {
		s.showError(err)
		return
	}
	if name == "" {
		name = documentTitle(kind, data, fileName)
	}
	doc, err := s.ws.WriteDocument(s.ws.NewDocumentName(fileName), data)
	if err != nil {
		s.showError(err)
		return
	}
	sv := &workspace.Server{Name: name, Kind: kind, Document: doc, SourceURL: sourceURL, Port: port}
	if kind == workspace.KindPostman {
		sv.Mode = workspace.ModePostman
	}
	s.createServer(sv)
}

// documentTitle is a collection's name, an OpenAPI document's info.title, or the file name.
func documentTitle(kind workspace.Kind, data []byte, fileName string) string {
	if kind == workspace.KindPostman {
		if c, err := postman.Parse(data); err == nil && c.Name() != "" {
			return c.Name()
		}
	} else if title := openAPITitle(data); title != "" {
		return title
	}
	return strings.TrimSuffix(path.Base(fileName), path.Ext(fileName))
}

func (s *Studio) createServer(sv *workspace.Server) {
	sv.Host = "127.0.0.1"
	sv.CORS = true
	if err := s.ws.Put(sv); err != nil {
		s.showError(err)
		return
	}
	s.reload()
	s.selectServer(sv.ID)
}
