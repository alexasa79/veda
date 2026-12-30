package editor

import (
	"testing"
	"time"
	"veda/internal/clipboard"
	"veda/internal/events"
)

type testClipboard struct{ text string }

func (c *testClipboard) CopyToClipboard(text string) error              { c.text = text; return nil }
func (c *testClipboard) QueryClipboard(_ time.Duration) (string, error) { return c.text, nil }

func useTestClipboard(t *testing.T) *testClipboard {
	t.Helper()
	clip := &testClipboard{}
	clipboard.ResetNativeClipboardState()
	clipboard.SetTerminalClipboard(clip)
	t.Cleanup(func() { clipboard.SetTerminalClipboard(nil); clipboard.ResetNativeClipboardState() })
	t.Setenv("PATH", "")
	return clip
}

func TestReferencesDialogYank(t *testing.T) {
	te, d := openTestReferences(t)
	clip := useTestClipboard(t)
	te.PressKey(events.KeyTab, 0)
	te.PressKey(events.KeyRight, 0)
	for keys, want := range map[string]string{
		"yw": "foo", "yW": "oo", "yiw": "foo", "y$": "oo()",
		"yy": "\tfoo()\n", "2yy": "\tfoo()\n\tfoo()\n",
	} {
		clip.text = ""
		te.TypeKeys(keys)
		if clip.text != want {
			t.Fatalf("%s copied %q, want %q", keys, clip.text, want)
		}
	}
	te.TypeKeys("y")
	te.PressKey(events.KeyEscape, 0)
	if !d.codeFocus || d.preview.hasPendingOperation() || te.hasPendingOperation() {
		t.Fatal("Escape should cancel the yank and stay in the preview")
	}
	if b := d.preview.CurrentBuffer(); b.CursorIterator.LineNumber() != 22 || b.CursorX != 2 {
		t.Fatal("yank moved the preview cursor")
	}
	AssertCursorAt(t, te, 6, 1)
	if d.preview.flashEndTime == 0 || te.flashEndTime != 0 {
		t.Fatal("only the preview should highlight the copied text")
	}
	timeout := time.After(2 * time.Second)
	for d.preview.flashEndTime != 0 {
		select {
		case ev := <-te.asyncEvents:
			te.handleTestEvent(ev)
		case <-timeout:
			t.Fatal("preview highlight did not expire")
		}
	}
}

func TestProjectChangesPreviewYank(t *testing.T) {
	te := NewTestEditor(100, 24)
	t.Cleanup(te.Close)
	const path = "/project/file.txt"
	te.finishOpenFile(path, "new value\n", nil, "", nil)
	d := te.openChangesDialog(&projectChanges{Files: []projectFile{{Path: path, Name: "file.txt", Status: "A"}}}, nil)
	waitForChanges(t, te)
	d.setUnifiedDiff(te.computeDiffViaProxy("old value\n", "new value\n"))
	te.render()
	clip := useTestClipboard(t)
	te.PressKey(events.KeyTab, 0)
	te.TypeKeys("yw")
	if clip.text != "old " {
		t.Fatalf("copied %q from deleted row", clip.text)
	}
	te.PressKey(events.KeyDown, 0)
	te.TypeKeys("yfv")
	if clip.text != "new v" {
		t.Fatalf("copied %q from added row", clip.text)
	}
	te.TypeKeys("yy")
	if clip.text != "new value\n" {
		t.Fatalf("copied line %q", clip.text)
	}
	AssertBufferEquals(t, te, "new value\n")
	AssertCursorAt(t, te, 0, 0)
}

func TestNumberedYankOperations(t *testing.T) {
	t.Run("2yy yanks two lines", func(t *testing.T) {
		// Create editor with test content
		te := NewTestEditorWithContent(80, 24, "line one\nline two\nline three\nline four")

		// Directly call handleEvent to simulate the real key handling
		te.handleEvent(&events.KeyEvent{Key: events.KeyRune, Rune: '2'})
		te.handleEvent(&events.KeyEvent{Key: events.KeyRune, Rune: 'y'})
		te.handleEvent(&events.KeyEvent{Key: events.KeyRune, Rune: 'y'})

		// Get clipboard content
		content, err := clipboard.Paste()
		if err != nil {
			t.Fatalf("Failed to get clipboard content: %v", err)
		}

		// Should have yanked two lines with newlines
		expected := "line one\nline two\n"
		if content != expected {
			t.Errorf("Expected clipboard content:\n%q\nGot:\n%q", expected, content)
		}

		// Cursor should remain at the same position
		AssertCursorAt(t, te, 0, 0)
	})

	t.Run("3yy yanks three lines", func(t *testing.T) {
		// Create editor with test content
		te := NewTestEditorWithContent(80, 24, "first\nsecond\nthird\nfourth\nfifth")

		// Move to second line
		te.ExecuteCommand("down")

		// Yank three lines starting from the second line
		te.handleEvent(&events.KeyEvent{Key: events.KeyRune, Rune: '3'})
		te.handleEvent(&events.KeyEvent{Key: events.KeyRune, Rune: 'y'})
		te.handleEvent(&events.KeyEvent{Key: events.KeyRune, Rune: 'y'})

		// Get clipboard content
		content, err := clipboard.Paste()
		if err != nil {
			t.Fatalf("Failed to get clipboard content: %v", err)
		}

		// Should have yanked three lines
		expected := "second\nthird\nfourth\n"
		if content != expected {
			t.Errorf("Expected clipboard content:\n%q\nGot:\n%q", expected, content)
		}

		// Cursor should remain at the same position (line 1, char 0)
		AssertCursorAt(t, te, 0, 1)
	})

	t.Run("yank count exceeds available lines", func(t *testing.T) {
		// Create editor with only 3 lines
		te := NewTestEditorWithContent(80, 24, "one\ntwo\nthree")

		// Move to second line
		te.ExecuteCommand("down")

		// Try to yank 5 lines (more than available)
		te.handleEvent(&events.KeyEvent{Key: events.KeyRune, Rune: '5'})
		te.handleEvent(&events.KeyEvent{Key: events.KeyRune, Rune: 'y'})
		te.handleEvent(&events.KeyEvent{Key: events.KeyRune, Rune: 'y'})

		// Get clipboard content
		content, err := clipboard.Paste()
		if err != nil {
			t.Fatalf("Failed to get clipboard content: %v", err)
		}

		// Should yank only the available lines (lines 2 and 3) with trailing newline
		expected := "two\nthree\n"
		if content != expected {
			t.Errorf("Expected clipboard content:\n%q\nGot:\n%q", expected, content)
		}
	})

	t.Run("1yy behaves same as yy", func(t *testing.T) {
		// Create editor with test content
		te := NewTestEditorWithContent(80, 24, "hello\nworld")

		// Yank one line with count
		te.handleEvent(&events.KeyEvent{Key: events.KeyRune, Rune: '1'})
		te.handleEvent(&events.KeyEvent{Key: events.KeyRune, Rune: 'y'})
		te.handleEvent(&events.KeyEvent{Key: events.KeyRune, Rune: 'y'})

		// Get clipboard content
		content, err := clipboard.Paste()
		if err != nil {
			t.Fatalf("Failed to get clipboard content: %v", err)
		}

		// Should have yanked one line with newline
		expected := "hello\n"
		if content != expected {
			t.Errorf("Expected clipboard content:\n%q\nGot:\n%q", expected, content)
		}
	})
}
