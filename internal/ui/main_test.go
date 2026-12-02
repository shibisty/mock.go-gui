package ui

import (
	"os"
	"sync"
	"testing"
)

// uiMu stands in for the UI goroutine in tests: the test driver runs fyne.Do at once, on
// the caller's goroutine.
var uiMu sync.Mutex

func TestMain(m *testing.M) {
	uiDo = func(fn func()) {
		uiMu.Lock()
		defer uiMu.Unlock()
		fn()
	}
	if err := LoadTranslations(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
