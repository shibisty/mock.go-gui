// Mock Studio is a desktop and mobile app for mock HTTP APIs: it runs any number of mock
// servers from OpenAPI documents, Postman collections and presets of popular services
// (Stripe, OpenAI, GitHub, Google ...), built on mock.go.
package main

import (
	"log"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/dialog"

	"mock-studio/internal/runner"
	"mock-studio/internal/ui"
	"mock-studio/internal/workspace"
)

// AppID is the application's ID in the stores (FyneApp.toml).
const AppID = "io.github.shibisty.mockstudio"

func main() {
	a := app.NewWithID(AppID)
	if err := ui.LoadTranslations(); err != nil {
		log.Println("translations:", err)
	}
	ui.Version = a.Metadata().Version
	ws, err := workspace.Open(filepath.Join(a.Storage().RootURI().Path(), "workspace"))
	run := runner.New()
	if err != nil {
		// A broken workspace.json: show the error in an empty window rather than nothing.
		w := a.NewWindow("Mock Studio")
		w.Resize(fyne.NewSize(600, 300))
		dialog.ShowError(err, w)
		w.SetOnClosed(a.Quit)
		w.ShowAndRun()
		return
	}
	studio := ui.New(a, ws, run)
	a.Lifecycle().SetOnStopped(run.StopAll)
	a.Lifecycle().SetOnStarted(studio.StartAutoStart)
	studio.Window().SetMaster()
	studio.Window().ShowAndRun()
}
