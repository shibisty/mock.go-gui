package ui

import (
	"errors"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"mock-studio/internal/workspace"
)

// settingsTab edits a server's settings: its connection and its mocking options.
type settingsTab struct {
	v       *serverView
	content fyne.CanvasObject

	name, host, port *widget.Entry
	hostSelect       *widget.SelectEntry
	cors, autoStart  *widget.Check

	https             *widget.Check
	certSource        *widget.RadioGroup
	certFile, keyFile *widget.Entry
	certFiles         *fyne.Container
	certRows          *fyne.Container

	mode                                    *widget.RadioGroup
	prismGroup, postmanGroup                *fyne.Container
	dynamic, errors, ignoreExamples, fill   *widget.Check
	prismSeed                               *widget.Entry
	environment, matchHeaders, delay, pSeed *widget.Entry
	matchBody                               *widget.Check
}

var (
	modePostmanLabel = "Postman mock server"
	modePrismLabel   = "Prism"

	certLocalCA = "Local CA"
	certOwn     = "My certificate files"
)

// usesPrism tells whether a server's answers come from the OpenAPI engine (Prism's
// options apply).
func usesPrism(sv *workspace.Server) bool {
	switch sv.Kind {
	case workspace.KindOpenAPI:
		return true
	case workspace.KindPostman:
		return sv.Mode == workspace.ModePrism
	}
	return sv.Preset == "openai" || (strings.HasPrefix(sv.Preset, "google:") && sv.Preset != "google:signin")
}

func newSettingsTab(v *serverView) *settingsTab {
	t := &settingsTab{v: v}
	t.name = widget.NewEntry()
	t.name.Validator = func(s string) error {
		if strings.TrimSpace(s) == "" {
			return errors.New(lang.L("Enter a name"))
		}
		return nil
	}
	t.hostSelect = widget.NewSelectEntry([]string{"127.0.0.1", "0.0.0.0", "localhost", "::1"})
	t.host = &t.hostSelect.Entry
	t.port = widget.NewEntry()
	t.port.Validator = validatePort
	t.cors = widget.NewCheck(lang.L("Answer CORS requests"), nil)
	t.autoStart = widget.NewCheck(lang.L("Start with Mock Studio"), nil)
	t.https = widget.NewCheck(lang.L("Serve HTTPS"), func(bool) { t.showCertRows() })
	t.certSource = widget.NewRadioGroup([]string{lang.L(certLocalCA), lang.L(certOwn)}, func(string) { t.showCertRows() })
	t.certSource.Horizontal = true
	t.certSource.Required = true
	t.certFile = widget.NewEntry()
	t.certFile.SetPlaceHolder("/path/to/cert.pem")
	t.keyFile = widget.NewEntry()
	t.keyFile.SetPlaceHolder("/path/to/key.pem")
	t.certFiles = container.NewVBox(widget.NewForm(
		widget.NewFormItem(lang.L("Certificate"), t.certFile),
		widget.NewFormItem(lang.L("Key"), t.keyFile),
	))

	t.dynamic = widget.NewCheck(lang.L("Generate responses from the schemas (dynamic)"), nil)
	t.errors = widget.NewCheck(lang.L("Report responses that violate the document (errors)"), nil)
	t.ignoreExamples = widget.NewCheck(lang.L("Ignore examples"), nil)
	t.fill = widget.NewCheck(lang.L("Fill optional properties"), nil)
	t.prismSeed = widget.NewEntry()
	t.prismSeed.SetPlaceHolder(lang.L("random"))
	t.prismGroup = container.NewVBox(widget.NewCard(lang.L("Responses"), "", widget.NewForm(
		widget.NewFormItem("", t.dynamic),
		widget.NewFormItem("", t.errors),
		widget.NewFormItem("", t.ignoreExamples),
		widget.NewFormItem("", t.fill),
		widget.NewFormItem(lang.L("Seed"), t.prismSeed),
	)))

	t.environment = widget.NewMultiLineEntry()
	t.environment.SetPlaceHolder("baseUrl=https://api.example.com")
	t.environment.SetMinRowsVisible(4)
	t.environment.Validator = func(s string) error { _, err := parseEnvironment(s); return err }
	t.matchBody = widget.NewCheck(lang.L("Match the request body"), nil)
	t.matchHeaders = widget.NewEntry()
	t.matchHeaders.SetPlaceHolder("X-Api-Version, Accept")
	t.delay = widget.NewEntry()
	t.delay.SetPlaceHolder("0")
	t.delay.Validator = func(s string) error {
		if strings.TrimSpace(s) == "" {
			return nil
		}
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < 0 || n > 600000 {
			return errors.New(lang.L("Enter milliseconds, 0 to 600000"))
		}
		return nil
	}
	t.pSeed = widget.NewEntry()
	t.pSeed.SetPlaceHolder(lang.L("random"))
	envItem := widget.NewFormItem(lang.L("Environment"), t.environment)
	envItem.HintText = lang.L("One variable per line: name=value")
	t.postmanGroup = container.NewVBox(widget.NewCard(lang.L(modePostmanLabel), "", widget.NewForm(
		envItem,
		widget.NewFormItem("", t.matchBody),
		widget.NewFormItem(lang.L("Match headers"), t.matchHeaders),
		widget.NewFormItem(lang.L("Delay, ms"), t.delay),
		widget.NewFormItem(lang.L("Seed"), t.pSeed),
	)))
	t.mode = widget.NewRadioGroup([]string{lang.L(modePostmanLabel), modePrismLabel}, func(string) { t.showGroups() })
	t.mode.Horizontal = true
	t.mode.Required = true

	portItem := widget.NewFormItem(lang.L("Port"), t.port)
	portItem.HintText = lang.L("0 picks a free port")
	form := widget.NewForm(
		widget.NewFormItem(lang.L("Name"), t.name),
		widget.NewFormItem(lang.L("Host"), t.hostSelect),
		portItem,
		widget.NewFormItem("", t.cors),
		widget.NewFormItem("", t.autoStart),
		widget.NewFormItem("", t.https),
	)
	tlsHint := widget.NewLabel(lang.L("The local CA issues a certificate for localhost, 127.0.0.1, ::1 and the host. Trust it once: HTTPS → Trust the local CA."))
	tlsHint.Wrapping = fyne.TextWrapWord
	t.certRows = container.NewVBox(t.certSource, t.certFiles, tlsHint)
	items := []fyne.CanvasObject{widget.NewCard(lang.L("Connection"), "", container.NewVBox(form, t.certRows))}
	sv := v.sv
	if sv.Kind == workspace.KindPostman {
		items = append(items, widget.NewCard(lang.L("Mode"), lang.L("How the collection is mocked"), t.mode))
	}
	items = append(items, t.prismGroup, t.postmanGroup)
	save := widget.NewButtonWithIcon(lang.L("Save"), theme.DocumentSaveIcon(), t.save)
	save.Importance = widget.HighImportance
	revert := widget.NewButtonWithIcon(lang.L("Revert"), theme.ContentUndoIcon(), t.load)
	t.content = container.NewBorder(container.NewHBox(save, revert), nil, nil, nil, container.NewVScroll(container.NewVBox(items...)))
	t.load()
	return t
}

func validatePort(s string) error {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 || n > 65535 {
		return errors.New(lang.L("Enter a port, 0 to 65535"))
	}
	return nil
}

// load shows the saved settings.
func (t *settingsTab) load() {
	sv := t.v.sv
	t.name.SetText(sv.Name)
	t.hostSelect.SetText(sv.Host)
	t.port.SetText(strconv.Itoa(sv.Port))
	t.cors.SetChecked(sv.CORS)
	t.autoStart.SetChecked(sv.AutoStart)
	t.https.SetChecked(sv.HTTPS)
	t.certFile.SetText(sv.CertFile)
	t.keyFile.SetText(sv.KeyFile)
	if sv.CertFile != "" || sv.KeyFile != "" {
		t.certSource.SetSelected(lang.L(certOwn))
	} else {
		t.certSource.SetSelected(lang.L(certLocalCA))
	}
	t.showCertRows()
	t.dynamic.SetChecked(sv.Prism.Dynamic)
	t.errors.SetChecked(sv.Prism.Errors)
	t.ignoreExamples.SetChecked(sv.Prism.IgnoreExamples)
	t.fill.SetChecked(!sv.Prism.NoFillProperties)
	t.prismSeed.SetText(sv.Prism.Seed)
	t.environment.SetText(formatEnvironment(sv.Postman.Environment))
	t.matchBody.SetChecked(sv.Postman.MatchBody)
	t.matchHeaders.SetText(strings.Join(sv.Postman.MatchHeaders, ", "))
	if sv.Postman.DelayMS > 0 {
		t.delay.SetText(strconv.Itoa(sv.Postman.DelayMS))
	} else {
		t.delay.SetText("")
	}
	t.pSeed.SetText(sv.Postman.Seed)
	if sv.Mode == workspace.ModePrism {
		t.mode.SetSelected(modePrismLabel)
	} else {
		t.mode.SetSelected(lang.L(modePostmanLabel))
	}
	t.showGroups()
}

// showCertRows shows the certificate options when HTTPS is on, and the file entries when
// the certificate comes from files.
func (t *settingsTab) showCertRows() {
	if t.certRows == nil {
		return
	}
	if !t.https.Checked {
		t.certRows.Hide()
		return
	}
	t.certRows.Show()
	if t.certSource.Selected == lang.L(certOwn) {
		t.certFiles.Show()
	} else {
		t.certFiles.Hide()
	}
}

func (t *settingsTab) selectedMode() workspace.Mode {
	if t.mode.Selected == modePrismLabel {
		return workspace.ModePrism
	}
	return workspace.ModePostman
}

func (t *settingsTab) showGroups() {
	sv := t.v.sv.Clone()
	if sv.Kind == workspace.KindPostman {
		sv.Mode = t.selectedMode()
	}
	if usesPrism(sv) {
		t.prismGroup.Show()
	} else {
		t.prismGroup.Hide()
	}
	if sv.Kind == workspace.KindPostman && sv.Mode == workspace.ModePostman {
		t.postmanGroup.Show()
	} else {
		t.postmanGroup.Hide()
	}
}

// settings are the server's settings as entered.
func (t *settingsTab) settings() (*workspace.Server, error) {
	for _, e := range []*widget.Entry{t.name, t.port, t.environment, t.delay} {
		if err := e.Validate(); err != nil {
			return nil, err
		}
	}
	sv := t.v.sv.Clone()
	sv.Name = strings.TrimSpace(t.name.Text)
	sv.Host = strings.TrimSpace(t.host.Text)
	sv.Port, _ = strconv.Atoi(strings.TrimSpace(t.port.Text))
	sv.CORS = t.cors.Checked
	sv.AutoStart = t.autoStart.Checked
	sv.HTTPS = t.https.Checked
	sv.CertFile, sv.KeyFile = "", ""
	if sv.HTTPS && t.certSource.Selected == lang.L(certOwn) {
		sv.CertFile, sv.KeyFile = strings.TrimSpace(t.certFile.Text), strings.TrimSpace(t.keyFile.Text)
		if sv.CertFile == "" || sv.KeyFile == "" {
			return nil, errors.New(lang.L("Enter the certificate and key files"))
		}
	}
	sv.Prism = workspace.PrismOptions{
		Dynamic: t.dynamic.Checked, Errors: t.errors.Checked, IgnoreExamples: t.ignoreExamples.Checked,
		NoFillProperties: !t.fill.Checked, Seed: strings.TrimSpace(t.prismSeed.Text),
	}
	env, _ := parseEnvironment(t.environment.Text)
	var headers []string
	for _, h := range strings.Split(t.matchHeaders.Text, ",") {
		if h = strings.TrimSpace(h); h != "" {
			headers = append(headers, h)
		}
	}
	delay, _ := strconv.Atoi(strings.TrimSpace(t.delay.Text))
	sv.Postman = workspace.PostmanOptions{Environment: env, MatchBody: t.matchBody.Checked, MatchHeaders: headers,
		DelayMS: delay, Seed: strings.TrimSpace(t.pSeed.Text)}
	if sv.Kind == workspace.KindPostman {
		sv.Mode = t.selectedMode()
	}
	return sv, sv.Validate()
}

func (t *settingsTab) save() {
	sv, err := t.settings()
	if err != nil {
		t.v.s.showError(err)
		return
	}
	if err := t.v.s.ws.Put(sv); err != nil {
		t.v.s.showError(err)
		return
	}
	t.v.saved()
}

// parseEnvironment reads "name=value" lines; blank lines and lines starting with # are
// skipped.
func parseEnvironment(text string) ([]workspace.Var, error) {
	var out []workspace.Var
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, errors.New(lang.L("Line {{.Line}}: write name=value", map[string]any{"Line": i + 1}))
		}
		out = append(out, workspace.Var{Key: strings.TrimSpace(k), Value: strings.TrimSpace(v)})
	}
	return out, nil
}

func formatEnvironment(vars []workspace.Var) string {
	lines := make([]string, len(vars))
	for i, v := range vars {
		lines[i] = v.Key + "=" + v.Value
	}
	return strings.Join(lines, "\n")
}
