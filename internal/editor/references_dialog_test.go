package editor

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
	"veda/internal/events"
	"veda/internal/proxy"
	"veda/internal/ui"
)

func referenceAt(path string, line, col int) proxy.Location {
	return proxy.Location{URI: "file://" + path, Range: proxy.Range{
		Start: proxy.Position{Line: line, Character: col},
		End:   proxy.Position{Line: line, Character: col + 3},
	}}
}

func openTestReferences(t *testing.T) (*TestEditor, *referencesDialog) {
	t.Helper()
	te := NewTestEditor(100, 20)
	t.Cleanup(te.Close)
	te.workingDirectory = "/project"
	const source, target = "/project/a/main.go", "/project/b/main.go"
	code := "package b\nfunc caller() {\n" + strings.Repeat("\t// unsaved\n", 20) + "\tfoo()\n\tfoo()\n" + strings.Repeat("\t// more\n", 18) + "}\n"
	te.finishOpenFile(target, code, nil, "", nil)
	te.CurrentBuffer().IsModified = true
	te.SetCursorPosition(4, 1)
	te.finishOpenFile(source, "package a\nfunc foo() {}\n", nil, "", nil)
	te.SetCursorPosition(6, 1)
	refs := &ReferencesBuffer{SourceFile: source, SourceLine: 1, SourceChar: 6, SymbolName: "foo",
		References: []proxy.Location{referenceAt(source, 1, 5), referenceAt(target, 22, 1), referenceAt(target, 23, 1)}}
	refs.CurrentIndex = refs.firstOther()
	te.showReferences(refs)
	te.render()
	return te, te.renderingState.GetOverlay().(*referencesDialog)
}

func TestReferencesDialogQuitAll(t *testing.T) {
	te, d := openTestReferences(t)
	for _, code := range []bool{false, true} {
		if code {
			te.PressKey(events.KeyTab, 0)
		}
		te.TypeKeys(":qa")
		te.render()
		if x, y := te.mockScreen.GetCursorPosition(); x != 3 || y != 19 || !strings.HasPrefix(te.mockScreen.GetLine(19), ":qa") {
			t.Fatalf("command line %q, cursor (%d,%d)", te.mockScreen.GetLine(19), x, y)
		}
		te.PressKey(events.KeyEscape, 0)
		if te.renderingState.GetOverlay() != d || d.codeFocus != code || te.shouldExit {
			t.Fatal("canceling command should restore pane focus")
		}
		te.TypeKeys(":qa\n")
		if _, ok := te.renderingState.GetOverlay().(*UnsavedBufferDialogOverlay); !ok || te.shouldExit {
			t.Fatal("expected unsaved changes warning")
		}
		te.PressKey(events.KeyEscape, 0)
		if te.renderingState.GetOverlay() != d || d.codeFocus != code || d.refs.CurrentIndex != 1 || te.shouldExit {
			t.Fatal("canceling quit should restore the same selection and pane")
		}
	}
	te.TypeKeys(":qa\ny")
	if !te.shouldExit || te.ReloadRequested() {
		t.Fatal("confirming quit should exit the editor")
	}
}

func TestReferencesDialogQuitAllClean(t *testing.T) {
	te, _ := openTestReferences(t)
	te.buffers["/project/b/main.go"].IsModified = false
	te.TypeKeys(":qa\n")
	if !te.shouldExit || te.renderingState.IsOverlayActive() {
		t.Fatal("expected immediate quit with no unsaved changes")
	}
}

func TestReferencesDialogReloadWhileOpen(t *testing.T) {
	te, d := openTestReferences(t)
	te.PressKey(events.KeyDown, 0)
	te.render()
	te.PressKey(events.KeyTab, 0)
	te.PressKey(events.KeyPgUp, 0)
	te.PressKey(events.KeyRight, 0)
	te.render()
	before := d.preview.CurrentBuffer()
	te.EnableReload(func() error { return nil })
	te.TypeKeys(":reload\n")
	if !te.ReloadRequested() {
		t.Fatal("reload was not requested")
	}
	e := roundTripSession(t, te.Editor)
	e.screen.(*MockScreen).SetSize(100, 20)
	e.handleResize()
	e.render()
	restored, ok := e.renderingState.GetOverlay().(*referencesDialog)
	if !ok || !restored.codeFocus || restored.refs.CurrentIndex != 2 || restored.preview == nil {
		t.Fatal("reload lost reference selection or code focus")
	}
	after := restored.preview.CurrentBuffer()
	if before.CursorIterator.LineNumber() != after.CursorIterator.LineNumber() || before.CursorX != after.CursorX || before.ViewIterator.LineNumber() != after.ViewIterator.LineNumber() {
		t.Fatalf("preview cursor and view before reload (%d,%d) %d, after (%d,%d) %d",
			before.CursorIterator.LineNumber(), before.CursorX, before.ViewIterator.LineNumber(),
			after.CursorIterator.LineNumber(), after.CursorX, after.ViewIterator.LineNumber())
	}
}

func TestReferencesDialogEditorCommands(t *testing.T) {
	te, d := openTestReferences(t)
	t.Setenv("HOME", "") // Do not persist test theme changes.
	before := te.config.Theme
	te.TypeKeys(":theme nord\n")
	te.render()
	if te.renderingState.GetOverlay() != d || te.config.Theme == before || d.preview.config.Theme != te.config.Theme {
		t.Fatal("theme change should update the open preview")
	}
	source := te.CurrentBuffer()
	te.TypeKeys(":new-buffer\n")
	if te.CurrentBuffer() == source || te.renderingState.IsOverlayActive() {
		t.Fatal("switching buffers should dismiss references")
	}
}

func TestReferencesDialogRefreshDuringCommand(t *testing.T) {
	te, _ := openTestReferences(t)
	te.PressKey(events.KeyTab, 0)
	te.TypeKeys(":q")
	te.updateReferenceLocations([]proxy.Location{referenceAt("/project/a/main.go", 1, 5)})
	te.render()
	d := te.renderingState.GetOverlay().(*referencesDialog)
	if !d.codeFocus || d.refs.CurrentIndex != 0 || len(d.labels) != 1 || d.labels[0] != "main.go:2" || d.path != "/project/a/main.go" {
		t.Fatal("refresh lost focus or left stale reference details")
	}
	te.updateReferenceLocations(nil)
	if te.renderingState.IsOverlayActive() || te.commandLine.GetText() != ":q" {
		t.Fatal("empty results should dismiss references and leave the command intact")
	}
}

func TestReferencesDialogPreview(t *testing.T) {
	te, d := openTestReferences(t)
	source := te.CurrentBuffer()
	target := te.buffers["/project/b/main.go"]
	if d.refs.CurrentIndex != 1 || d.labels[0] != "a/main.go:2" || d.labels[1] != "b/main.go:23" {
		t.Fatalf("wrong selection/labels: %d %v", d.refs.CurrentIndex, d.labels)
	}
	if !strings.Contains(te.mockScreen.GetLine(2), "func caller()") {
		t.Fatalf("missing pinned context: %q", te.mockScreen.GetLine(2))
	}
	p := d.preview
	if p.CurrentBuffer() == target || !p.CurrentBuffer().IsReadOnly || !strings.Contains(p.CurrentBuffer().Rope.String(), "unsaved") {
		t.Fatal("preview should be an isolated copy of the unsaved file")
	}
	y, x := p.GetCursorVisualPosition()
	sub := p.screen.(*windowScreen)
	ch, style := te.mockScreen.GetCell(sub.x+x, sub.y+y)
	theme := te.config.Theme
	if ch != 'f' || style.Bg != theme.GetStyle(theme.SearchHighlight).Bg || style.Fg != theme.GetStyle(theme.SyntaxFunction).Fg {
		t.Fatalf("expected syntax-highlighted selected occurrence, got %q %+v", ch, style)
	}
	te.PressKey(events.KeyDown, 0)
	te.render()
	if d.preview.CurrentBuffer().CursorIterator.LineNumber() != 23 {
		t.Fatal("preview did not follow list")
	}
	te.PressKey(events.KeyRight, 0)
	if !d.codeFocus || d.preview.CurrentBuffer().CursorX != 1 {
		t.Fatal("Right should focus the selected reference without moving the cursor")
	}
	te.PressKey(events.KeyRight, 0)
	if d.preview.CurrentBuffer().CursorX != 2 {
		t.Fatal("Right in the preview should move the cursor")
	}
	te.PressKey(events.KeyPgUp, 0)
	te.TypeKeys("idx")
	te.render()
	if d.preview.CurrentBuffer().CursorIterator.LineNumber() >= 23 || !d.codeFocus || d.refs.CurrentIndex != 2 {
		t.Fatal("preview should scroll independently")
	}
	te.TypeKeys("q")
	if !te.renderingState.IsOverlayActive() || d.codeFocus {
		t.Fatal("q in code should return to list")
	}
	te.PressKey(events.KeyEscape, 0)
	if te.renderingState.IsOverlayActive() || len(te.navHistory) != 0 || len(te.buffers) != 2 || te.CurrentBuffer() != source || target.CursorX != 4 || target.CursorIterator.LineNumber() != 1 {
		t.Fatal("browsing modified the editor")
	}
	AssertCursorAt(t, te, 6, 1)
	te.TypeKeys("gp")
	if te.CurrentBuffer() != target {
		t.Fatal("gp did not jump into the saved results")
	}
	AssertCursorAt(t, te, 1, 22)
	te.TypeKeys("gn")
	AssertCursorAt(t, te, 1, 23)
}

func TestReferencesDialogGutter(t *testing.T) {
	te := NewTestEditor(100, 20)
	t.Cleanup(te.Close)
	theme := *te.config.Theme
	theme.DiagnosticWarning.Background = "#654321" // Distinguish it from normal text.
	te.config.Theme = &theme
	const path = "/project/example.txt"
	changes := &proxy.FileChanges{
		Added: []int{1}, Modified: []int{2}, StagedModified: []int{2},
		DeletedHunks: []proxy.DeletedHunk{{Line: 3, Lines: []string{"removed"}}},
	}
	diagnostics := []proxy.Diagnostic{
		{Line: 1, Severity: "warning", StartChar: 1, EndChar: 3},
		{Line: 2, Severity: "error", StartChar: 0, EndChar: 3},
		{Line: 3, Severity: "hint"},
	}
	te.finishOpenFile(path, "added\nchanged\nkept", changes, "", diagnostics)
	d := te.showReferences(&ReferencesBuffer{References: []proxy.Location{referenceAt(path, 1, 0)}})
	te.render()
	pane := d.preview.screen.(*windowScreen)
	x := pane.x + d.preview.CurrentBuffer().LineNumberWidth - 3
	for i, want := range []string{"+● ", "≋●✓", "−  "} {
		line := []rune(te.mockScreen.GetLine(pane.y + i))
		if got := string(line[x : x+3]); got != want {
			t.Errorf("preview gutter on line %d = %q, want %q", i+1, got, want)
		}
	}
	warning := theme.GetStyle(theme.DiagnosticWarning)
	for i, want := range []ui.Style{warning, theme.GetStyle(theme.DiagnosticError)} {
		if _, style := te.mockScreen.GetCell(x+1, pane.y+i); style.Fg != want.Fg {
			t.Errorf("wrong diagnostic color on line %d", i+1)
		}
	}
	if _, style := te.mockScreen.GetCell(x+4, pane.y); style.Bg != warning.Bg {
		t.Error("missing warning background")
	}
	if _, style := te.mockScreen.GetCell(x+3, pane.y+1); style.Bg != theme.GetStyle(theme.SearchHighlight).Bg {
		t.Error("error obscured the selected reference")
	}
}

func TestReferencesDialogDimsBackground(t *testing.T) {
	te, d := openTestReferences(t)
	te.TypeKeys("q")
	te.windows = append(te.windows, newWindow(te.buffers["/project/b/main.go"]))
	te.minActiveWindowWidth = 40
	te.recomputeWindowsLayout()
	te.render()
	left := te.windows[0].Buffer.LineNumberWidth
	right := te.windows[1].X + te.windows[1].Buffer.LineNumberWidth
	ch, active := te.mockScreen.GetCell(left, 0)
	other, inactive := te.mockScreen.GetCell(right, 0)
	if ch != 'p' || other != 'p' || active == inactive {
		t.Fatal("expected bright and dim package keywords before opening references")
	}
	te.showReferences(d.refs)
	te.render()
	if _, got := te.mockScreen.GetCell(left, 0); got != dimStyle(active, inactiveWindowBrightness) {
		t.Fatal("active window did not dim behind references")
	}
	if _, got := te.mockScreen.GetCell(right, 0); got != inactive {
		t.Fatal("inactive window was dimmed twice")
	}
	te.TypeKeys("q")
	te.render()
	if _, got := te.mockScreen.GetCell(left, 0); got != active {
		t.Fatal("closing references did not restore the active window")
	}
}

func TestReferencesDialogRelativePath(t *testing.T) {
	te, d := openTestReferences(t)
	if !strings.Contains(te.mockScreen.GetLine(1), "b/main.go") || strings.Contains(te.mockScreen.GetLine(1), "/project/") {
		t.Fatalf("path should be relative to /project: %q", te.mockScreen.GetLine(1))
	}
	d.base = "/"
	te.render()
	if !strings.Contains(te.mockScreen.GetLine(1), "project/b/main.go") {
		t.Fatalf("missing selected path: %q", te.mockScreen.GetLine(1))
	}
	te.PressKey(events.KeyUp, 0)
	te.render()
	if !strings.Contains(te.mockScreen.GetLine(1), "project/a/main.go") {
		t.Fatalf("path did not follow selection: %q", te.mockScreen.GetLine(1))
	}
	d.base = "dev:/project/src"
	d.path = "dev:/project/lib/deeply/nested/package/main.go"
	_, _, _, _, header := d.layout(34, 20)
	if got := strings.Join(header[1:], ""); got != "../lib/deeply/nested/package/main.go" {
		t.Fatalf("wrapped relative path = %q", got)
	}
}

func TestReferencesDialogBack(t *testing.T) {
	for _, focusCode := range []bool{false, true} {
		te, dialog := openTestReferences(t)
		source := te.CurrentBuffer()
		if focusCode {
			te.PressKey(events.KeyTab, 0)
			te.PressKey(events.KeyDown, 0)
		} else {
			te.PressKey(events.KeyEnter, 0)
			if !dialog.codeFocus || te.renderingState.GetOverlay() != dialog || te.CurrentBuffer() != source || len(te.navHistory) != 0 {
				t.Fatal("Enter from the list should focus the preview without jumping")
			}
		}
		te.PressKey(events.KeyEnter, 0)
		AssertCursorAt(t, te, 1, 22)
		if len(te.navHistory) != 1 || te.renderingState.IsOverlayActive() {
			t.Fatal("Enter must create exactly one jump")
		}
		te.pushDefinitionHistory()
		te.SetCursorPosition(2, 30)
		te.TypeKeys("g,")
		AssertCursorAt(t, te, 1, 22)
		if te.renderingState.IsOverlayActive() {
			t.Fatal("gd should return straight to code")
		}
		te.TypeKeys("g,")
		d, ok := te.renderingState.GetOverlay().(*referencesDialog)
		if !ok || d.refs.CurrentIndex != 1 || d.codeFocus || len(te.navHistory) != 0 {
			t.Fatal("missing restored list")
		}
		te.PressKey(events.KeyTab, 0)
		te.TypeKeys("g,")
		if d.codeFocus || !te.renderingState.IsOverlayActive() {
			t.Fatal("g, in preview should focus the list")
		}
		te.TypeKeys("g,")
		if te.renderingState.IsOverlayActive() || te.CurrentBuffer() != source {
			t.Fatal("g, should close list over source")
		}
		AssertCursorAt(t, te, 6, 1)
	}
}

func TestReferencesDialogReload(t *testing.T) {
	te, _ := openTestReferences(t)
	te.TypeKeys("\n\n")
	te.TypeKeys("gn")
	r := roundTripSession(t, te.Editor)
	r.goBack(nil)
	if r.renderingState.IsOverlayActive() {
		t.Fatal("gn should return to code")
	}
	r.goBack(nil)
	d, ok := r.renderingState.GetOverlay().(*referencesDialog)
	if !ok || d.refs.CurrentIndex != 1 || d.refs.SymbolName != "foo" {
		t.Fatal("lost original reference selection on reload")
	}
}

func TestReferencesDialogResize(t *testing.T) {
	te, d := openTestReferences(t)
	te.PressKey(events.KeyTab, 0)
	for _, size := range []struct{ width, height, marginX, marginY int }{
		{20, 12, 1, 0}, {34, 20, 2, 1}, {100, 20, 6, 1}, {100, 21, 6, 1}, {160, 40, 10, 3},
	} {
		width, height := size.width, size.height
		te.mockScreen.SetSize(width, height)
		te.handleTestEvent(events.NewResizeEvent(width, height))
		tl, _ := te.mockScreen.GetCell(size.marginX, size.marginY)
		br, _ := te.mockScreen.GetCell(width-size.marginX-1, te.getStatusBarY()-size.marginY-1)
		if tl != '╭' || br != '╯' {
			t.Fatalf("dialog not centered at %dx%d", width, height)
		}
		x, y := d.GetCursorPosition()
		if ch, _ := te.mockScreen.GetCell(x, y); ch != 'f' {
			t.Fatalf("width %d: cursor at (%d,%d) on %q instead of foo", width, x, y, ch)
		}
	}
	te.PressKey(events.KeyTab, 0)
	if d.codeFocus || d.refs.CurrentIndex != 1 {
		t.Fatal("Tab should return to the same reference")
	}
}

func TestReferencesDialogUnopenedFile(t *testing.T) {
	te := NewTestEditor(100, 20)
	t.Cleanup(te.Close)
	path, err := filepath.Abs("references_dialog.go")
	if err != nil {
		t.Fatal(err)
	}
	te.showReferences(&ReferencesBuffer{References: []proxy.Location{referenceAt(path, 0, 0)}})
	d := te.renderingState.GetOverlay().(*referencesDialog)
	timeout := time.After(5 * time.Second)
	for d.preview == nil {
		select {
		case ev := <-te.asyncEvents:
			te.handleTestEvent(ev)
		case <-timeout:
			t.Fatalf("preview failed: %s", d.message)
		}
	}
	if !strings.HasPrefix(d.preview.CurrentBuffer().Rope.String(), "package editor") || te.buffers[path] != nil {
		t.Fatal("preview should load via proxy without opening a buffer")
	}
	if d.preview.CurrentBuffer().GitChanges == nil {
		t.Fatal("preview lost Git changes returned by the proxy")
	}
	te.render()
	te.PressKey(events.KeyTab, 0)
	te.PressKey(events.KeyEscape, 0)
	te.TypeKeys("q")
	if te.renderingState.IsOverlayActive() {
		t.Fatal("q should close the list")
	}
}

func TestReferencesDialogNestedLists(t *testing.T) {
	te, outer := openTestReferences(t)
	te.TypeKeys("\n\n")
	inner := &ReferencesBuffer{SourceFile: te.CurrentBuffer().FilePath, SymbolName: "bar"}
	for line := 2; line <= 40; line++ {
		inner.References = append(inner.References, referenceAt(inner.SourceFile, line, 1))
	}
	te.showReferences(inner)
	te.PressKey(events.KeyPgDn, 0)
	te.render()
	if inner.FirstVisible == 0 || inner.CurrentIndex != 15 {
		t.Fatalf("failed to page the list: top=%d index=%d", inner.FirstVisible, inner.CurrentIndex)
	}
	te.TypeKeys("\n\n")
	te.TypeKeys("g,")
	te.render()
	reopened := te.renderingState.GetOverlay().(*referencesDialog)
	if reopened.refs.SymbolName != "bar" || reopened.refs.FirstVisible != inner.FirstVisible || reopened.refs.CurrentIndex != 15 {
		t.Fatal("did not restore the inner list")
	}
	te.TypeKeys("q")
	AssertCursorAt(t, te, 1, 22)
	te.TypeKeys("g,")
	reopened = te.renderingState.GetOverlay().(*referencesDialog)
	if reopened.refs.SymbolName != outer.refs.SymbolName || reopened.refs.CurrentIndex != 1 {
		t.Fatal("inner search replaced the outer list")
	}
}

func TestReferencesDialogRemoteAndRelativePaths(t *testing.T) {
	refs := &ReferencesBuffer{SourceFile: "dev:/project/file name.go", SourceLine: 1, SourceChar: 3,
		References: []proxy.Location{referenceAt("/project/file%20name.go", 1, 2), referenceAt("/project/file%20name.go", 1, 9)}}
	if refs.firstOther() != 1 || referenceLabels(refs)[0] != "file name.go:2" {
		t.Fatal("expected the other occurrence on the same line")
	}
	refs.References = refs.References[:1]
	if refs.firstOther() != 0 {
		t.Fatal("the sole occurrence should remain accessible")
	}
	te := NewTestEditor(80, 20)
	t.Cleanup(te.Close)
	te.finishOpenFile("relative.go", "package p\nfunc foo() {}", nil, "", nil)
	source := te.CurrentBuffer()
	te.showReferences(&ReferencesBuffer{References: []proxy.Location{referenceAt(absoluteReferencePath("relative.go"), 1, 5)}})
	if te.renderingState.GetOverlay().(*referencesDialog).preview == nil {
		t.Fatal("relative path should reuse open content immediately")
	}
	te.TypeKeys("\n\n")
	if te.CurrentBuffer() != source {
		t.Fatal("relative path opened a duplicate buffer")
	}
	AssertCursorAt(t, te, 5, 1)
}
