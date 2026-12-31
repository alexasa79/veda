package editor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"veda/internal/events"
	"veda/internal/proxy"
)

func waitForChanges(t *testing.T, te *TestEditor) *projectChangesDialog {
	t.Helper()
	te.WaitForAsyncOperationsTimeout(5 * time.Second)
	d, ok := te.renderingState.GetOverlay().(*projectChangesDialog)
	if !ok || te.hasAsyncOperations() {
		t.Fatalf("expected Project Changes, got %T, error %q", te.renderingState.GetOverlay(), te.errorManager.GetCurrentError())
	}
	te.render()
	return d
}

func TestProjectChangeGroups(t *testing.T) {
	// Separate edits can share a single Git patch header. A deletion repeats
	// the anchor number once for each deleted line.
	f := projectFileSummary(proxy.ProjectChange{
		Status: "M", AddedLines: []int{2, 3, 7}, DeletedLines: []int{6, 6, 9, 10}, ModifiedLines: []int{12, 13},
	})
	if f.Groups != 6 || f.FirstLine != 1 {
		t.Fatalf("wrong change summary: %+v", f)
	}
	if added := projectFileSummary(proxy.ProjectChange{Status: "A", AddedCount: 50}); added.Groups != 1 {
		t.Fatalf("added file has %d groups", added.Groups)
	}
}

func TestProjectChangesGnNavigation(t *testing.T) {
	repo := NewGitTestRepo(t)

	run := func(name string, args ...string) {
		cmd := exec.Command(name, args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("command failed: %s %v\n%s", name, args, string(out))
		}
	}

	// Initialize repo and an initial commit with two files
	run("git", "init", ".")
	run("git", "config", "user.name", "Test User")
	run("git", "config", "user.email", "test@example.com")

	// file1 with 100 lines
	var f1Lines []byte
	for i := 1; i <= 100; i++ {
		f1Lines = append(f1Lines, []byte(fmt.Sprintf("A %d\n", i))...)
	}
	if err := os.WriteFile(filepath.Join(repo, "file1.txt"), f1Lines, 0644); err != nil {
		t.Fatalf("write file1: %v", err)
	}
	// file2 with 120 lines (ensure large file)
	var f2Lines []byte
	for i := 1; i <= 120; i++ {
		f2Lines = append(f2Lines, []byte(fmt.Sprintf("B %d\n", i))...)
	}
	if err := os.WriteFile(filepath.Join(repo, "file2.txt"), f2Lines, 0644); err != nil {
		t.Fatalf("write file2: %v", err)
	}
	run("git", "add", ".")
	run("git", "commit", "-m", "initial")

	// Stage only the first change. Both hunks must count against HEAD.
	staged := strings.Replace(string(f1Lines), "A 10\n", "A ten\n", 1)
	if err := os.WriteFile(filepath.Join(repo, "file1.txt"), []byte(staged), 0644); err != nil {
		t.Fatal(err)
	}
	run("git", "add", "file1.txt")
	// Modify file1 at two far-apart lines (creates two hunks)
	// Change line 10 and 90
	var f1Mod []byte
	for i := 1; i <= 100; i++ {
		if i == 10 {
			f1Mod = append(f1Mod, []byte("A ten\n")...)
		} else if i == 90 {
			f1Mod = append(f1Mod, []byte("A ninety\n")...)
		} else {
			f1Mod = append(f1Mod, []byte(fmt.Sprintf("A %d\n", i))...)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "file1.txt"), f1Mod, 0644); err != nil {
		t.Fatalf("modify file1: %v", err)
	}

	// Insert a new line into file2 around line 60 (pure insertion hunk)
	var f2Mod []byte
	for i := 1; i <= 59; i++ {
		f2Mod = append(f2Mod, []byte(fmt.Sprintf("B %d\n", i))...)
	}
	f2Mod = append(f2Mod, []byte("B INSERT\n")...)
	for i := 60; i <= 120; i++ {
		f2Mod = append(f2Mod, []byte(fmt.Sprintf("B %d\n", i))...)
	}
	if err := os.WriteFile(filepath.Join(repo, "file2.txt"), f2Mod, 0644); err != nil {
		t.Fatalf("modify file2: %v", err)
	}

	// Start editor, set working directory to the repo, and open Project Changes via key binding "s C"
	te := NewTestEditor(120, 30)
	te.Editor.workingDirectory = canonicalTestPath(repo)

	t.Cleanup(te.Close)
	source := te.CurrentBuffer()
	te.TypeKeys("s C")
	d := waitForChanges(t, te)
	if te.CurrentBuffer() != source || te.buffers[projectChangesName] != nil || len(d.labels) != 2 ||
		d.labels[0] != "file1.txt" || d.labels[1] != "file2.txt" || d.summary != "M✓  +0 -0 ≋2" {
		t.Fatalf("unexpected file list: %v", d.labels)
	}
	if d.preview == nil || !d.preview.CurrentBuffer().IsReadOnly {
		t.Fatalf("expected read-only preview: %s", d.message)
	}
	assertProgress := func(project, file string) {
		t.Helper()
		te.render()
		if te.renderingState.IsOverlayActive() {
			got := te.mockScreen.GetLine(2)
			if !strings.Contains(got, "Project Changes "+project+" · File Changes "+file+" ") || !strings.Contains(got, "── "+d.relativePath()) {
				t.Fatalf("wrong header: %q", got)
			}
		}
		if got := te.mockScreen.GetLine(te.getStatusBarY()); !strings.Contains(got, "project changes "+project+"  file changes "+file) {
			t.Fatalf("wrong status: %q", got)
		}
	}
	AssertPreviewAt(t, d, 9, 0, "A 10")
	assertProgress("1/3", "1/2")
	te.TypeKeys("gn")
	assertProgress("2/3", "2/2")
	te.TypeKeys("gn")
	assertProgress("1/3", "1/2")
	te.PressKey(events.KeyRight, 0)
	if !d.codeFocus {
		t.Fatal("Right should focus the selected file's diff")
	}
	AssertPreviewAt(t, d, 9, 0, "A 10")
	te.TypeKeys("gn")
	AssertPreviewAt(t, d, 90, 0, "A 90")
	assertProgress("2/3", "2/2")
	te.TypeKeys("gp")
	AssertPreviewAt(t, d, 9, 0, "A 10")
	te.PressKey(events.KeyDown, 0)
	te.TypeKeys("ft")
	AssertPreviewAt(t, d, 10, 2, "A ten")
	assertProgress("1/3", "1/2")
	te.PressKey(events.KeyEnter, 0)
	if !te.isDiffViewActive() || te.CurrentBuffer().RealPath != d.path {
		t.Fatal("Enter did not open diff")
	}
	AssertCursorAt(t, te, 2, 9)
	assertProgress("1/3", "1/2")
	te.TypeKeys("gn")
	assertProgress("2/3", "2/2")
	te.TypeKeys("gpft")
	te.TypeKeys("sc")
	if te.CurrentBuffer().FilePath != d.path {
		t.Fatal("expected working file")
	}
	AssertCursorAt(t, te, 2, 9)
	te.TypeKeys("g,")
	d = waitForChanges(t, te)
	AssertPreviewAt(t, d, 10, 2, "A ten")
	te.PressKey(events.KeyDown, 0)
	d = waitForChanges(t, te)
	AssertPreviewAt(t, d, 59, 0, "B INSERT")
	assertProgress("3/3", "1/1")
	te.PressKey(events.KeyUp, 0)
	d = waitForChanges(t, te)
	assertProgress("1/3", "1/2")
	te.PressKey(events.KeyDown, 0)
	d = waitForChanges(t, te)
	assertProgress("3/3", "1/1")
	if d.summary != "M  +1 -0" {
		t.Fatal("missing second file counts")
	}
	te.TypeKeys("sc")
	if te.CurrentBuffer().FilePath != d.path {
		t.Fatal("sc did not open file 2")
	}
	AssertCursorAt(t, te, 0, 59)
	te.TypeKeys("gn")
	if filepath.Base(te.CurrentBuffer().FilePath) != "file1.txt" {
		t.Fatal("gn did not wrap to first file")
	}
	AssertCursorAt(t, te, 0, 9)
	te.TypeKeys("gp")
	AssertCursorAt(t, te, 0, 59)
	te.TypeKeys("g,")
	d = waitForChanges(t, te)
	if d.changes.CurrentIndex != 1 {
		t.Fatal("g, lost selection")
	}
}

func AssertPreviewAt(t *testing.T, d *projectChangesDialog, row, x int, text string) {
	t.Helper()
	b := d.preview.CurrentBuffer()
	if b.CursorIterator.LineNumber() != row || b.CursorX != x || b.CursorIterator.Line() != text {
		t.Fatalf("preview at (%d,%d) %q, expected (%d,%d) %q", b.CursorIterator.LineNumber(), b.CursorX, b.CursorIterator.Line(), row, x, text)
	}
}
