package ui

import (
	"bytes"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"mock/tlscert"
)

// trustDialog shows the local CA HTTPS servers use: where it is, whether this system trusts
// it, and ways to make clients trust it.
type trustDialog struct {
	s       *Studio
	ca      *tlscert.CA
	status  *widget.Label
	install *widget.Button
	output  *widget.Label
}

func (s *Studio) showTrust() *trustDialog {
	ca, err := s.run.CA()
	if err != nil {
		s.showError(err)
		return nil
	}
	d := &trustDialog{s: s, ca: ca}
	d.status = widget.NewLabel("")
	d.status.Wrapping = fyne.TextWrapWord
	d.output = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
	d.output.Wrapping = fyne.TextWrapWord
	d.output.Selectable = true
	d.install = widget.NewButtonWithIcon(lang.L("Install in this system"), theme.ConfirmIcon(), d.runInstall)
	d.install.Importance = widget.HighImportance
	export := widget.NewButtonWithIcon(lang.L("Export the CA certificate…"), theme.DownloadIcon(), s.exportCA)
	folder := widget.NewLabel(lang.L("Local CA: {{.Root}}", map[string]any{"Root": ca.Root}))
	folder.Wrapping = fyne.TextWrapBreak
	help := widget.NewLabel(lang.L("HTTPS servers get certificates from this CA (mkcert's: a CA you trust with mkcert works here too). Clients trust them once the CA is installed: here, with \"mock cert -install\" or \"mkcert -install\" in a terminal (they may ask for an administrator password), or by importing the exported certificate — on phones, in the system's security settings."))
	help.Wrapping = fyne.TextWrapWord
	if s.mobile {
		d.install.Hide()
	}
	d.refresh()
	content := container.NewVBox(folder, d.status, help, container.NewHBox(d.install, export), d.output)
	dlg := dialog.NewCustom(lang.L("Trust the local CA"), lang.L("Close"), container.NewVScroll(content), s.win)
	dlg.Resize(fyne.NewSize(560, 420))
	dlg.Show()
	return d
}

func (d *trustDialog) refresh() {
	if d.ca.Trusted() {
		d.status.SetText(lang.L("This system trusts the local CA."))
		d.install.Disable()
	} else {
		d.status.SetText(lang.L("This system does not trust the local CA yet."))
		d.install.Enable()
	}
}

// runInstall installs the CA in the trust stores (mkcert -install) and shows what it said.
func (d *trustDialog) runInstall() {
	d.install.Disable()
	go func() {
		var out bytes.Buffer
		d.ca.Log = &out
		err := d.ca.Install("mock cert -install")
		d.ca.Log = nil
		uiDo(func() {
			text := strings.TrimSpace(out.String())
			if err != nil {
				text = strings.TrimSpace(text + "\n" + err.Error() + "\n\n" +
					lang.L("Run \"mock cert -install\" or \"mkcert -install\" in a terminal instead."))
			}
			d.output.SetText(text)
			d.refresh()
		})
	}()
}

// exportCA saves the CA certificate (rootCA.pem) for clients to import.
func (s *Studio) exportCA() {
	ca, err := s.run.CA()
	if err != nil {
		s.showError(err)
		return
	}
	saveFile(s.win, filepath.Base(filepath.Join(ca.Root, tlscert.RootName)), ca.CertPEM(), s.showError)
}
