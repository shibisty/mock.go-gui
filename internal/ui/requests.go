package ui

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"mock-studio/internal/runner"
)

// requestsTab is a server's request log: the requests, newest first, and the selected
// one's request and response.
type requestsTab struct {
	log      *runner.Log
	entries  []runner.Entry
	selected int // Seq of the selected entry, 0 for none
	content  fyne.CanvasObject
	list     *widget.List
	detail   *widget.Label
	count    *widget.Label
	clearBtn *widget.Button
}

func newRequestsTab(log *runner.Log, win fyne.Window) *requestsTab {
	t := &requestsTab{log: log}
	t.list = widget.NewList(
		func() int { return len(t.entries) },
		func() fyne.CanvasObject {
			l := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(i widget.ListItemID, o fyne.CanvasObject) { o.(*widget.Label).SetText(t.entries[i].String()) },
	)
	t.list.OnSelected = func(i widget.ListItemID) {
		if i < len(t.entries) {
			t.selected = t.entries[i].Seq
			t.detail.SetText(describe(t.entries[i]))
		}
	}
	t.detail = widget.NewLabelWithStyle(lang.L("Select a request to see it."), fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
	t.detail.Selectable = true
	t.detail.Wrapping = fyne.TextWrapBreak
	t.count = widget.NewLabel("")
	t.clearBtn = widget.NewButtonWithIcon(lang.L("Clear"), theme.DeleteIcon(), func() {
		t.log.Clear()
		t.selected = 0
		t.detail.SetText(lang.L("Select a request to see it."))
		t.refresh()
	})
	split := container.NewVSplit(t.list, container.NewVScroll(t.detail))
	split.Offset = 0.45
	t.content = container.NewBorder(container.NewHBox(t.count, layout.NewSpacer(), t.clearBtn), nil, nil, nil, split)
	t.refresh()
	return t
}

func (t *requestsTab) refresh() {
	t.entries = t.log.Entries()
	t.count.SetText(lang.LocalizePlural("{{.Count}} requests", len(t.entries), map[string]any{"Count": len(t.entries)}))
	t.list.Refresh()
	if t.selected == 0 {
		return
	}
	for i, e := range t.entries {
		if e.Seq == t.selected {
			t.list.Select(i)
			return
		}
	}
}

// describe is an entry as text: the request and the response, headers sorted.
func describe(e runner.Entry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", e.Method, e.URI)
	writeHeaders(&b, e.RequestHeader)
	writeBody(&b, e.RequestBody)
	fmt.Fprintf(&b, "\n%d %s  (%s, %s)\n", e.Status, http.StatusText(e.Status), runner.FormatDuration(e.Duration), e.Time.Format("2006-01-02 15:04:05"))
	writeHeaders(&b, e.ResponseHeader)
	writeBody(&b, e.ResponseBody)
	return b.String()
}

func writeHeaders(b *strings.Builder, h http.Header) {
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, v := range h[k] {
			fmt.Fprintf(b, "%s: %s\n", k, v)
		}
	}
}

func writeBody(b *strings.Builder, body []byte) {
	if len(body) == 0 {
		return
	}
	b.WriteString("\n")
	if utf8.Valid(body) {
		b.Write(body)
		if body[len(body)-1] != '\n' {
			b.WriteString("\n")
		}
		return
	}
	fmt.Fprintf(b, "<%s>\n", lang.LocalizePlural("{{.Count}} bytes of binary data", len(body), map[string]any{"Count": len(body)}))
}
