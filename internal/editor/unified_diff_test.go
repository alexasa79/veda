package editor

import (
	"strings"
	"testing"
	"veda/internal/buffer"
	"veda/internal/events"
	"veda/internal/ui"
)

func TestUnifiedDiffGutter(t *testing.T) {
	te := NewTestEditor(100, 24)
	t.Cleanup(te.Close)
	before := "package p\nvar old = 1\nvar previous = 2\n// unchanged\n"
	after := "package p\nvar current = 3\n// unchanged\n"
	diff := te.computeDiffViaProxy(before, after)
	d := &projectChangesDialog{}
	d.editor, d.path, d.codeFocus = te.Editor, "example.go", true
	d.setUnifiedDiff(diff)
	d.drawCode(0, 0, 60, 14)
	te.mockScreen.Show()
	if got := d.preview.CurrentBuffer().LineNumberWidth; got != 2 {
		t.Fatalf("gutter width %d", got)
	}
	for i, want := range []string{"1 package p", "2−var old = 1", "3−var previous = 2", "2+var current = 3", "3 // unchanged"} {
		if got := te.mockScreen.GetLine(i); !strings.HasPrefix(got, want) {
			t.Errorf("row %d: %q, want %q", i, got, want)
		}
	}
	theme := te.config.Theme
	for row, fg := range map[int]ui.Color{1: theme.GetStyle(theme.GitDeleted).Fg, 3: theme.GetStyle(theme.GitAdded).Fg} {
		_, number := te.mockScreen.GetCell(0, row)
		_, sign := te.mockScreen.GetCell(1, row)
		if sign.Fg != fg || sign.Bg != number.Bg || sign.Attrs&ui.AttrBold == 0 {
			t.Errorf("wrong change marker style on row %d: %v", row, sign)
		}
	}
	_, old := te.mockScreen.GetCell(2, 1)
	_, added := te.mockScreen.GetCell(2, 3)
	if old.Bg != ui.NewRGBColor(100, 40, 40) || added.Bg != ui.NewRGBColor(40, 100, 40) {
		t.Fatalf("missing diff colors: %v %v", old, added)
	}
	if old.Fg == te.config.Theme.GetStyle(te.config.Theme.Normal).Fg || added.Fg != old.Fg {
		t.Fatal("expected syntax highlighting on both versions")
	}
	if diff.RightLines[1].LineType != buffer.DiffLineModified {
		t.Fatal("unifying the preview changed the split diff")
	}
	d.drawCode(0, 0, 12, 14)
	te.mockScreen.Show()
	if !strings.HasPrefix(te.mockScreen.GetLine(2), "  ") {
		t.Fatalf("wrapped row repeated the gutter: %q", te.mockScreen.GetLine(2))
	}
}

func TestUnifiedDiffThreeDigitGutter(t *testing.T) {
	te := NewTestEditor(100, 24)
	t.Cleanup(te.Close)
	prefix := strings.Repeat("same\n", 199)
	d := &projectChangesDialog{}
	d.editor, d.path = te.Editor, "example.txt"
	d.setUnifiedDiff(te.computeDiffViaProxy(prefix+"old", prefix+"new"))
	d.drawCode(0, 0, 60, 14)
	te.mockScreen.Show()
	if width := d.preview.CurrentBuffer().LineNumberWidth; width != 4 {
		t.Fatalf("gutter width %d, want 4", width)
	}
	row, _ := d.preview.GetCursorVisualPosition()
	for i, want := range []string{"199 same", "200−old", "200+new"} {
		if got := te.mockScreen.GetLine(row - 1 + i); !strings.HasPrefix(got, want) {
			t.Errorf("got %q, want prefix %q", got, want)
		}
	}
}

func TestProjectChangesSameBasename(t *testing.T) {
	te := NewTestEditor(100, 24)
	t.Cleanup(te.Close)
	te.workingDirectory = "/project"
	list := &projectChanges{}
	for _, name := range []string{"alpha/main.go", "long/nested/path/main.go"} {
		path := "/project/" + name
		te.finishOpenFile(path, "package main", nil, "", nil)
		list.Files = append(list.Files, projectFile{Name: name, Path: path, Status: "A", Staged: true, Added: 1})
	}
	te.openChangesDialog(list, nil)
	for i, f := range list.Files {
		if i > 0 {
			te.PressKey(events.KeyDown, 0)
		}
		d := waitForChanges(t, te)
		left, top, _, _, _ := d.layout(te.screen.Size())
		header := te.mockScreen.GetLine(top - 1)
		if !strings.Contains(header, f.Name+" ─╮") || !strings.Contains(header, "A✓  +1 -0") {
			t.Fatalf("wrong header %q", header)
		}
		if i == 1 {
			_, _, _, _, narrow := d.layout(84, 24)
			_, _, _, _, wrapped := d.layout(62, 24)
			if len(wrapped) != 2 || !strings.Contains(wrapped[0], "Project Changes 2/2 · File Changes 1/1") || wrapped[1] != f.Name {
				t.Fatalf("expected adjacent counters above wrapped path: %q", wrapped)
			}
			if len(narrow) != 1 || !strings.Contains(narrow[0], f.Name) || strings.Contains(narrow[0], d.summary) {
				t.Fatalf("narrow header should prioritize the full path: %q", narrow)
			}
		}
		row := []rune(te.mockScreen.GetLine(top + i))
		if got := string(row[left : left+11]); got != "▸ main.go │" {
			t.Fatalf("list row %q", got)
		}
	}
}

func TestProjectChangesFastSelection(t *testing.T) {
	te := NewTestEditor(62, 20)
	t.Cleanup(te.Close)
	list := &projectChanges{}
	for _, name := range []string{"one.txt", "two.txt", "very/long/directory/three.txt"} {
		path := "/project/" + name
		te.finishOpenFile(path, "example", nil, "", nil)
		list.Files = append(list.Files, projectFile{Path: path, Name: name, Status: "A", Staged: true, Added: 1})
	}
	d := te.openChangesDialog(list, nil)
	te.PressKey(events.KeyDown, 0)
	te.PressKey(events.KeyDown, 0)
	if d.labels[2] != "three.txt" || d.listWidth != len("three.txt")+3 {
		t.Fatalf("list should fit basenames, got %v width %d", d.labels, d.listWidth)
	}
	te.TypeKeys("\n")
	if !d.codeFocus || d.afterLoad != "" || te.renderingState.GetOverlay() != d {
		t.Fatal("Enter from the list should focus the loading preview without opening a diff")
	}
	te.TypeKeys("\n")
	te.WaitForAsyncOperations()
	if te.renderingState.IsOverlayActive() || te.CurrentBuffer().FilePath != list.Files[2].Path+"@current" {
		t.Fatalf("Enter should follow final selection, got %s", te.CurrentBuffer().FilePath)
	}
}

func TestUnifiedDiffDeletionJump(t *testing.T) {
	te := NewTestEditor(100, 24)
	t.Cleanup(te.Close)
	const path = "/project/example.txt"
	te.finishOpenFile(path, "first\nlast", nil, "", nil)
	d := &projectChangesDialog{changes: &projectChanges{Files: []projectFile{{Path: path}}}}
	d.editor, d.path = te.Editor, path
	d.setUnifiedDiff(te.computeDiffViaProxy("first\nremoved\nlast", "first\nlast"))
	d.drawCode(0, 0, 60, 14)
	te.mockScreen.Show()
	d.jump("jump")
	if b := te.CurrentBuffer(); !strings.HasSuffix(b.FilePath, "@HEAD") || b.CursorIterator.Line() != "removed" {
		t.Fatalf("expected selected deleted row, got %s %s", b.FilePath, b.CursorIterator.Line())
	}
	te.TypeKeys("sc")
	AssertCursorAt(t, te, 0, 1)
	d.jump("file")
	AssertCursorAt(t, te, 0, 1)
}

func TestProjectChangesSession(t *testing.T) {
	te := NewTestEditor(100, 30)
	t.Cleanup(te.Close)
	const path = "/project/unsaved.txt"
	te.finishOpenFile(path, "one\ntwo\nthree", nil, "", nil)
	te.CurrentBuffer().IsModified = true
	list := &projectChanges{Files: []projectFile{{Path: "/project/other.txt", Status: "A", Groups: 1}, {Path: path, Status: "A", Name: "unsaved.txt"}}, CurrentIndex: 1}
	te.openChangesDialog(list, nil)
	waitForChanges(t, te)
	te.PressKey(events.KeyTab, 0)
	te.PressKey(events.KeyDown, 0)
	te.TypeKeys("fw")
	restore := func(source *Editor) *TestEditor {
		e := roundTripSession(t, source)
		return &TestEditor{Editor: e, mockScreen: e.screen.(*MockScreen)}
	}
	reloaded := restore(te.Editor)
	d := waitForChanges(t, reloaded)
	if !d.codeFocus || d.changes.CurrentIndex != 1 {
		t.Fatal("lost selection or preview focus")
	}
	AssertPreviewAt(t, d, 1, 1, "two")
	if project, file := d.changeProgress(); project != "2/2" || file != "1/1" {
		t.Fatalf("lost progress on reload: %s %s", project, file)
	}
	reloaded.TypeKeys("sc")
	AssertCursorAt(t, reloaded, 1, 1)
	back := restore(reloaded.Editor)
	back.TypeKeys("g,")
	d = waitForChanges(t, back)
	if d.codeFocus || d.changes.CurrentIndex != 1 {
		t.Fatal("expected list focus on previously selected file")
	}
	AssertPreviewAt(t, d, 1, 1, "two")
}
