package editor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestProjectChangesListsUntrackedAddedFile(t *testing.T) {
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

	// Initialize repository with a base commit
	run("git", "init", ".")
	run("git", "config", "user.name", "Test User")
	run("git", "config", "user.email", "test@example.com")

	// Create and commit an initial file
	if err := os.WriteFile(filepath.Join(repo, "base.txt"), []byte("base\n"), 0644); err != nil {
		t.Fatalf("write base: %v", err)
	}
	run("git", "add", "base.txt")
	run("git", "commit", "-m", "initial")

	// Create a new (untracked) file with sufficient size (100 lines)
	var content []byte
	for i := 1; i <= 100; i++ {
		content = append(content, []byte(fmt.Sprintf("N %d\n", i))...)
	}
	if err := os.WriteFile(filepath.Join(repo, "added.txt"), content, 0644); err != nil {
		t.Fatalf("write new file: %v", err)
	}

	// Start editor and open the Project Changes dialog via key binding "s C"
	te := NewTestEditor(120, 30)
	t.Cleanup(te.Close)
	te.Editor.workingDirectory = repo
	te.TypeKeys("s C")
	d := waitForChanges(t, te)
	if len(d.labels) != 1 || d.labels[0] != "added.txt" || d.summary != "A  +100 -0" || d.path != canonicalTestPath(filepath.Join(repo, "added.txt")) {
		t.Fatalf("wrong added file: %v %s", d.labels, d.path)
	}
	if d.preview == nil || len(d.preview.CurrentBuffer().DiffHints) != 100 {
		t.Fatalf("missing new file preview: %s", d.message)
	}
	te.TypeKeys("\n")
	if !d.codeFocus || te.renderingState.GetOverlay() != d {
		t.Fatal("Enter from the list should focus the preview")
	}
	te.TypeKeys("\n")
	if !te.isDiffViewActive() || te.CurrentBuffer().RealPath != d.path {
		t.Fatal("Enter didn't open added file diff")
	}
	te.TypeKeys("sc")
	if te.CurrentBuffer().FilePath != d.path || te.CurrentBuffer().IsReadOnly {
		t.Fatal("sc didn't open added file")
	}
}
