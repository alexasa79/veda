package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"veda/internal/events"
)

func TestProjectChangesReloadWithCtrlR(t *testing.T) {
	repo := NewGitTestRepo(t)
	runGit(t, repo, "init", ".")
	runGit(t, repo, "commit", "--allow-empty", "-m", "initial")

	te := NewTestEditor(100, 24)
	t.Cleanup(te.Close)
	te.workingDirectory = repo
	source := te.CurrentBuffer()
	te.TypeKeys("s C")
	d := waitForChanges(t, te)
	if len(d.labels) != 0 || !strings.Contains(strings.Join(te.GetScreenContent(), "\n"), "No changes found.") {
		t.Fatal("expected empty project changes dialog")
	}
	path := filepath.Join(repo, "new.txt")
	if err := os.WriteFile(path, []byte("new\n"), 0644); err != nil {
		t.Fatal(err)
	}
	te.PressKey(events.KeyCtrlR, 0)
	d = waitForChanges(t, te)
	if len(d.labels) != 1 || d.preview == nil || d.preview.CurrentBuffer().Rope.String() != "new" {
		t.Fatalf("refresh failed: %v %s", d.labels, d.message)
	}
	te.PressKey(events.KeyTab, 0)
	te.PressKey(events.KeyRight, 0)
	other := filepath.Join(repo, "a.txt")
	if err := os.WriteFile(other, []byte("first\n"), 0644); err != nil {
		t.Fatal(err)
	}
	te.PressKey(events.KeyCtrlR, 0)
	d = waitForChanges(t, te)
	if d.changes.CurrentIndex != 1 || !d.codeFocus {
		t.Fatal("refresh lost selection or focus")
	}
	AssertPreviewAt(t, d, 0, 1, "new")
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	te.PressKey(events.KeyCtrlR, 0)
	d = waitForChanges(t, te)
	if len(d.labels) != 0 || d.preview != nil || te.CurrentBuffer() != source {
		t.Fatal("refresh retained a stale change or switched the underlying buffer")
	}
	te.TypeKeys("q")
	if te.renderingState.IsOverlayActive() {
		t.Fatal("empty dialog did not close")
	}
}
