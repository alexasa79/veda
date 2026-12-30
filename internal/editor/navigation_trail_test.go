package editor

import (
	"strings"
	"testing"
	"veda/internal/theme"
)

func TestNavigationTrailResetPreservesBackHistory(t *testing.T) {
	te := NewTestEditor(120, 30)
	te.finishOpenFile("artifacts/path.go", "package p\nfunc root() { next() }\nfunc next() { leaf() }\nfunc leaf() {}", nil, "", nil)
	te.SetCursorPosition(14, 1)
	te.pushDefinitionHistory()
	te.TypeKeys("st")
	if te.trail == nil || !te.trail.Visible || len(te.trailRows(10)) != 0 {
		t.Fatal("first st should start an empty trail")
	}
	te.SetCursorPosition(14, 2)
	te.TypeKeys("st")
	te.pushDefinitionHistory()
	te.SetCursorPosition(5, 3)
	te.pushNavigationHistory() // e.g. a symbol picker jump
	te.TypeKeys("g,")
	te.TypeKeys("st")
	if rows := te.trailRows(10); len(rows) != 1 || rows[0] != (trailRow{"next()", "path.go:3"}) {
		t.Fatalf("wrong trail after a hidden jump and non-gd round trip: %+v", rows)
	}
	te.TypeKeys("sT")
	if !te.trail.Visible || len(te.trailRows(10)) != 0 || len(te.navHistory) != 2 {
		t.Fatal("sT should clear only the displayed path")
	}
	te.TypeKeys("g,")
	AssertCursorAt(t, te, 14, 2)
	te.TypeKeys("g,")
	AssertCursorAt(t, te, 14, 1)
	if len(te.trailRows(10)) != 0 {
		t.Fatal("going back resurrected a cleared callsite")
	}
}

func TestNavigationTrailOverflowAndBack(t *testing.T) {
	te := NewTestEditor(100, 30)
	te.finishOpenFile("artifacts/path.go", strings.Repeat("func f() { f() }\n", 55), nil, "", nil)
	te.TypeKeys("st")
	push := func(start, end int) {
		for i := start; i < end; i++ {
			te.SetCursorPosition(11, i)
			te.pushDefinitionHistory()
		}
	}
	push(0, 10)
	if rows := te.trailRows(10); len(rows) != 10 || rows[1].location != "path.go:2" {
		t.Fatalf("ten callsites should fit: %+v", rows)
	}
	push(10, 11)
	rows := te.trailRows(10)
	if len(rows) != 10 || rows[0].location != "path.go:1" || rows[1].caller != "..." ||
		rows[2].location != "path.go:4" || rows[9].location != "path.go:11" {
		t.Fatalf("expected first, ..., last eight: %+v", rows)
	}
	push(11, 55) // Only the last 50 positions remain in back history.
	if rows := te.trailRows(10); len(rows) != 10 || rows[0].location != "path.go:6" || rows[9].location != "path.go:55" {
		t.Fatalf("trail out of sync with history: %+v", rows)
	}
	for i := 0; i < 40; i++ {
		te.TypeKeys("g,")
	}
	if rows := te.trailRows(10); len(rows) != 10 || rows[1].location != "path.go:7" {
		t.Fatalf("earlier callsites should reappear: %+v", rows)
	}
}

func TestNavigationTrailOverlay(t *testing.T) {
	te := NewTestEditor(120, 30)
	buf := previewTestBuffer("package p\nfunc (e Editor) run() {\n\tnext()\n}\nfunc next() {}")
	te.switchToBuffer(buf)
	te.TypeKeys("st")
	te.SetCursorPosition(2, 2)
	te.pushDefinitionHistory()
	te.SetCursorPosition(5, 4)
	seedChangePreview(te, buf, "package p\nfunc (e Editor) run() {\n\tnext()\n}\nfunc old() {}")
	te.render()
	win := te.windows[0]
	top := win.Y + len(buf.ContextCache) + 2
	title := te.mockScreen.GetLine(top)
	row := te.mockScreen.GetLine(top + 1)
	if !strings.Contains(title, "Navigation Trail") || []rune(title)[win.X+win.Width-4] != '╮' ||
		!strings.Contains(row, "run()") || !strings.Contains(row, "preview.go:3") || strings.Contains(row, "next()") {
		t.Fatalf("wrong trail placement or callsite:\n%s\n%s", title, row)
	}
	if _, y := previewTitle(te.mockScreen); y <= top+2 {
		t.Fatalf("expected change preview below trail, got y=%d", y)
	}
	te.TypeKeys("st")
	te.render()
	if _, y := previewTitle(te.mockScreen); y != top {
		t.Fatalf("expected change preview at top after hiding trail, got y=%d", y)
	}
}

func TestNavigationTrailIndentation(t *testing.T) {
	te := NewTestEditor(100, 30)
	te.switchToBuffer(previewTestBuffer("package p"))
	te.TypeKeys("st")
	for range 10 {
		te.pushNavigationEntry("run()")
	}
	te.drawNavigationTrail(te.mockScreen, 0)
	for i := range 10 {
		row := te.mockScreen.buildLine(i + 1)
		if !strings.Contains(row, "│"+strings.Repeat(" ", i+1)+"run()") {
			t.Fatalf("wrong indentation at depth %d: %q", i, row)
		}
	}
}

func TestNavigationTrailHighlighting(t *testing.T) {
	te := NewTestEditor(100, 30)
	te.switchToBuffer(previewTestBuffer("package p"))
	te.TypeKeys("st")
	for i := 0; i < 10; i++ {
		te.pushNavigationEntry("run()")
	}
	te.pushNavigationEntry("?")
	for _, colors := range []*theme.Theme{theme.NewMonokaiTheme(), theme.NewNordTheme()} {
		te.config.Theme = colors
		te.drawNavigationTrail(te.mockScreen, 0)
		background := colors.GetStyle(colors.Normal).Bg
		for _, tc := range []struct {
			y     int
			text  string
			style theme.StyleDef
		}{
			{1, "run", colors.SyntaxFunction},
			{1, "()", colors.SyntaxPunctuation},
			{1, "preview.go:", colors.SyntaxComment},
			{1, "1", colors.SyntaxNumber},
			{2, "...", colors.SyntaxComment},
			{10, "?", colors.SyntaxComment},
		} {
			row := te.mockScreen.buildLine(tc.y)
			offset := strings.Index(row, tc.text)
			if offset < 0 {
				t.Fatalf("missing %q in %q", tc.text, row)
			}
			start := wrapTextWidth(row[:offset])
			want := colors.GetStyle(tc.style).Background(background)
			for i := range tc.text {
				if _, got := te.mockScreen.GetCell(start+i, tc.y); got != want {
					t.Errorf("%s %q at %d: got %v, want %v", colors.Name, tc.text, i, got, want)
				}
			}
		}
	}
}

func TestNavigationTrailReload(t *testing.T) {
	e := newSessionTestEditor(t, "one\ntwo")
	e.toggleNavigationTrail(nil)
	e.pushNavigationEntry("caller()")
	e.pushNavigationHistory()
	r := roundTripSession(t, e)
	if r.trail == nil || !r.trail.Visible {
		t.Fatal("trail visibility lost on reload")
	}
	r.goBack(nil)
	if rows := r.trailRows(10); len(rows) != 1 || rows[0].caller != "caller()" {
		t.Fatalf("wrong trail after reload: %+v", rows)
	}
}
