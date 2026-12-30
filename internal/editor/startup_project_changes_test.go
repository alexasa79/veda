package editor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenProjectChangesStartsWithoutFileList(t *testing.T) {
	repo := NewGitTestRepo(t)
	runGit(t, repo, "init", ".")

	if err := os.WriteFile(filepath.Join(repo, "new.txt"), []byte("new\n"), 0644); err != nil {
		t.Fatalf("write new file: %v", err)
	}

	te := NewTestEditor(80, 24)
	t.Cleanup(te.Close)
	te.windows = []*Window{newWindow(nil)}
	te.OpenProjectChanges(repo)
	te.handlePendingPath()
	d := waitForChanges(t, te)
	if te.workingDirectory != repo || len(d.labels) != 1 || d.changes.Files[0].Name != "new.txt" || d.preview == nil {
		t.Fatalf("expected project dialog for %s, got %q %v %s", repo, te.workingDirectory, d.labels, d.message)
	}
	te.TypeKeys("scg,")
	waitForChanges(t, te)
}
