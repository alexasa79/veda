package editor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestProjectChangesListsAndSkipsDeletedFile ensures deleted files are listed
// in the Project Changes dialog but navigation (g n) skips them and jumps to
// the next available change.
func TestProjectChangesListsAndSkipsDeletedFile(t *testing.T) {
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

	// Initialize repo
	run("git", "init", ".")
	run("git", "config", "user.name", "Test User")
	run("git", "config", "user.email", "test@example.com")

	// Create two files, commit
	var f1 []byte
	for i := 1; i <= 120; i++ {
		f1 = append(f1, []byte(fmt.Sprintf("X %d\n", i))...)
	}
	if err := os.WriteFile(filepath.Join(repo, "deleted.txt"), f1, 0644); err != nil {
		t.Fatalf("write deleted: %v", err)
	}
	var f2 []byte
	for i := 1; i <= 120; i++ {
		f2 = append(f2, []byte(fmt.Sprintf("Y %d\n", i))...)
	}
	if err := os.WriteFile(filepath.Join(repo, "kept.txt"), f2, 0644); err != nil {
		t.Fatalf("write kept: %v", err)
	}
	run("git", "add", ".")
	run("git", "commit", "-m", "initial")

	// Modify kept.txt and delete deleted.txt (staged deletion)
	var f2mod []byte
	for i := 1; i <= 50; i++ {
		f2mod = append(f2mod, []byte(fmt.Sprintf("Y %d\n", i))...)
	}
	f2mod = append(f2mod, []byte("Y INSERT\n")...)
	for i := 50; i <= 120; i++ {
		f2mod = append(f2mod, []byte(fmt.Sprintf("Y %d\n", i))...)
	}
	if err := os.WriteFile(filepath.Join(repo, "kept.txt"), f2mod, 0644); err != nil {
		t.Fatalf("modify kept: %v", err)
	}
	run("git", "rm", "deleted.txt")

	// Open project changes
	te := NewTestEditor(120, 30)
	te.Editor.workingDirectory = repo
	te.TypeKeys("s C")
	t.Cleanup(te.Close)
	d := waitForChanges(t, te)
	if len(d.labels) != 2 || d.labels[0] != "deleted.txt" || d.labels[1] != "kept.txt" || d.summary != "D✓  +0 -120" {
		t.Fatalf("wrong changes: %v", d.labels)
	}
	te.TypeKeys("qgn")
	if filepath.Base(te.CurrentBuffer().FilePath) != "kept.txt" {
		t.Fatal("gn should skip deletion")
	}
	te.TypeKeys("gp")
	if filepath.Base(te.CurrentBuffer().FilePath) != "kept.txt" {
		t.Fatal("gp should skip deletion")
	}
}

func TestProjectChangesDeletedFileReadOnly(t *testing.T) {
	repo := NewGitTestRepo(t)
	runGit(t, repo, "init", ".")
	path := filepath.Join(repo, "removed-dir", "deleted.txt")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("removed\n"), 0644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "initial")
	runGit(t, repo, "rm", "removed-dir/deleted.txt")
	te := NewTestEditor(100, 24)
	t.Cleanup(te.Close)
	te.workingDirectory = repo
	te.TypeKeys("sC")
	d := waitForChanges(t, te)
	if d.preview == nil || d.preview.CurrentBuffer().Rope.String() != "removed" {
		t.Fatalf("deleted file missing: %s", d.message)
	}
	te.TypeKeys("sc")
	msg, _ := te.errorManager.GetCurrentBanner()
	if te.renderingState.GetOverlay() != d || !strings.Contains(msg, "deleted") {
		t.Fatalf("expected deleted file notification, got %q", msg)
	}
	te.TypeKeys("\n\n")
	if !te.readOnlyDiff() || te.CurrentBuffer().CursorIterator.Line() != "removed" {
		t.Fatal("expected read-only diff at deletion")
	}
	te.TypeKeys("g,")
	waitForChanges(t, te)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("deleted file recreated")
	}
}
