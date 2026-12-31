package editor

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
	"veda/internal/events"
	"veda/internal/proxy"
)

func TestOpenNonExistentFile(t *testing.T) {
	// Create a test editor
	te := NewTestEditor(80, 24)

	// Generate a temporary file name that doesn't exist
	tempDir := t.TempDir()
	nonExistentFile := filepath.Join(tempDir, "new_file.txt")

	// Ensure the file doesn't exist
	if _, err := os.Stat(nonExistentFile); !os.IsNotExist(err) {
		t.Fatalf("Test file already exists: %s", nonExistentFile)
	}

	// Open the non-existent file
	te.openFile(nonExistentFile)

	// Check that a buffer was created with the correct file path
	if te.CurrentBuffer() == nil {
		t.Fatal("Expected buffer to be created for non-existent file")
	}

	if te.CurrentBuffer().FilePath != nonExistentFile {
		t.Errorf("Expected buffer file path to be %s, got %s", nonExistentFile, te.CurrentBuffer().FilePath)
	}

	// Check that the buffer is empty
	if te.CurrentBuffer().Rope.String() != "" {
		t.Errorf("Expected empty buffer for new file, got: %s", te.CurrentBuffer().Rope.String())
	}

	// Type some content
	te.ExecuteCommand("enter-insert-mode")
	te.InsertChar('H')
	te.InsertChar('e')
	te.InsertChar('l')
	te.InsertChar('l')
	te.InsertChar('o')
	te.ExecuteCommand("exit-insert-mode")

	// Check the content
	if te.CurrentBuffer().Rope.String() != "Hello" {
		t.Errorf("Expected buffer content to be 'Hello', got: %s", te.CurrentBuffer().Rope.String())
	}

	// Buffer should be marked as modified
	if !te.CurrentBuffer().IsModified {
		t.Error("Expected buffer to be marked as modified")
	}
}

func TestOpenNonExistentFileWithSubdirectory(t *testing.T) {
	// Create a test editor
	te := NewTestEditor(80, 24)

	// Generate a file path in a subdirectory that doesn't exist
	tempDir := t.TempDir()
	nonExistentFile := filepath.Join(tempDir, "subdir", "another", "new_file.txt")

	// Ensure the file and directories don't exist
	if _, err := os.Stat(nonExistentFile); !os.IsNotExist(err) {
		t.Fatalf("Test file already exists: %s", nonExistentFile)
	}

	// Open the non-existent file
	te.openFile(nonExistentFile)

	// Check that a buffer was created with the correct file path
	if te.CurrentBuffer() == nil {
		t.Fatal("Expected buffer to be created for non-existent file")
	}

	if te.CurrentBuffer().FilePath != nonExistentFile {
		t.Errorf("Expected buffer file path to be %s, got %s", nonExistentFile, te.CurrentBuffer().FilePath)
	}

	// Check that the buffer is empty
	if te.CurrentBuffer().Rope.String() != "" {
		t.Errorf("Expected empty buffer for new file, got: %s", te.CurrentBuffer().Rope.String())
	}

	// Type some simple content
	te.ExecuteCommand("enter-insert-mode")
	content := "This is a new file in a subdirectory"
	for _, ch := range content {
		te.InsertChar(ch)
	}
	te.ExecuteCommand("exit-insert-mode")

	// Check the content
	if te.CurrentBuffer().Rope.String() != content {
		t.Errorf("Expected buffer content to be:\n%s\nGot:\n%s", content, te.CurrentBuffer().Rope.String())
	}

	// Buffer should be marked as modified
	if !te.CurrentBuffer().IsModified {
		t.Error("Expected buffer to be marked as modified")
	}
}

func waitForPicker(t *testing.T, te *TestEditor, ready func() bool) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for !ready() {
		select {
		case ev := <-te.asyncEvents:
			te.handleEvent(ev)
		case <-timeout:
			t.Fatal("file picker did not update")
		}
	}
}

func TestFuzzyFileListCacheAndRefresh(t *testing.T) {
	dir, err := os.MkdirTemp("../../artifacts", "picker-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	root, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "child"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first.txt", "child/second.txt", "child/third.unknown"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("sample"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	newer := time.Unix(1_700_000_000, 0)
	if err := os.Chtimes(filepath.Join(root, "first.txt"), newer.Add(-time.Hour), newer.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(root, "child/second.txt"), newer, newer); err != nil {
		t.Fatal(err)
	}
	te := NewTestEditor(100, 30)
	t.Cleanup(te.Close)
	te.workingDirectory = dir
	te.TypeKeys("s f")
	p := te.renderingState.GetOverlay().(*filePicker)
	te.PressKey(events.KeyEnter, 0)
	if te.renderingState.GetOverlay() != p {
		t.Fatal("Enter on loading should leave the picker open")
	}
	waitForPicker(t, te, func() bool { return len(p.scan.Paths) > 0 })
	if te.fileScan == nil || p.widget.GetSelectedRawLine() != "first.txt" {
		t.Fatal("expected root file before scan completion")
	}
	te.PressKey(events.KeyEnter, 0)
	if te.CurrentBuffer().FilePath != filepath.Join(root, "first.txt") || te.GetBufferContent() != "sample" {
		t.Fatal("could not read the first file during the scan")
	}
	waitForPicker(t, te, func() bool { return te.fileScan == nil })
	te.ShowFuzzyListWidget()
	p = te.renderingState.GetOverlay().(*filePicker)
	if te.fileScan != nil || len(p.scan.Paths) != 2 || p.widget.GetSelectedRawLine() != "child/second.txt" {
		t.Fatalf("bad cached listing: %v", p.scan.Paths)
	}

	if err := os.WriteFile(filepath.Join(root, "child/new.txt"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	te.TypeKeys("child/")
	te.PressKey(events.KeyCtrlR, 0)
	waitForPicker(t, te, func() bool { return te.fileScan == nil })
	if len(p.widget.GetContent()) != 2 {
		t.Fatalf("bad refresh: %v", p.widget.GetContent())
	}
	te.PressKey(events.KeyTab, 0)
	waitForPicker(t, te, func() bool { return te.fileScan == nil })
	if len(p.widget.GetContent()) != 3 {
		t.Fatalf("bad filter change: %v", p.widget.GetContent())
	}
	te.TypeKeys("third")
	te.PressKey(events.KeyEnter, events.ModShift)
	if te.CurrentBuffer().FilePath != filepath.Join(root, "child/third.unknown") || len(te.windows) != 2 {
		t.Fatal("Shift+Enter did not open the filtered file in a split")
	}
}

func TestFilePickerFilteringLargeCache(t *testing.T) {
	te := NewTestEditor(100, 30)
	t.Cleanup(te.Close)
	te.workingDirectory = "server:~/"
	files := make([]string, 1_000_000)
	for i := range files {
		files[i] = "deep/project/example.go"
	}
	files[len(files)-1] = "src/needle.txt"
	te.dirCache[te.workingDirectory+":supported"] = proxy.DirectoryListing{Root: "server:/home/user", Paths: files}
	te.ShowFuzzyListWidget()
	p := te.renderingState.GetOverlay().(*filePicker)
	te.TypeKeys("SRC/ needle")
	waitForPicker(t, te, func() bool { return !p.filtering })
	if p.widget.GetSelectedRawLine() != "src/needle.txt" || len(p.widget.GetContent()) != 1 {
		t.Fatal("latest filter did not select the last file")
	}
}

func TestFilePickerReordersMatchesAndKeepsPartialResultsOnTimeout(t *testing.T) {
	te := NewTestEditor(100, 30)
	t.Cleanup(te.Close)
	s := &fileScan{directory: te.workingDirectory, mode: "supported"}
	te.fileScan = s
	te.scanPending = true
	te.ShowFuzzyListWidget()
	p := te.renderingState.GetOverlay().(*filePicker)
	te.TypeKeys("test")
	add := func(files ...proxy.ScannedFile) {
		t.Helper()
		merged := s.merge(proxy.DirectoryPage{Root: "/project", Files: files})
		te.acceptFilePage(s, merged, "next", nil)
	}
	add(proxy.ScannedFile{Path: "a_test.go", MtimeNS: 10}, proxy.ScannedFile{Path: "b_test.go", MtimeNS: 20})
	if p.widget.GetSelectedRawLine() != "b_test.go" {
		t.Fatal("first batch was not sorted newest first")
	}
	te.PressKey(events.KeyDown, 0)
	add(proxy.ScannedFile{Path: "c_test.go", MtimeNS: 30}, proxy.ScannedFile{Path: "other.go", MtimeNS: 40})
	if p.widget.GetSelectedRawLine() != "b_test.go" || p.scan.Paths[0] != "other.go" {
		t.Fatalf("newer files did not move up while navigating: %v", p.scan.Paths)
	}
	te.scanPending = false
	te.acceptFilePage(s, sortedFiles{}, "", os.ErrDeadlineExceeded)
	if p.err == nil || p.widget.GetSelectedRawLine() != "b_test.go" || len(p.widget.GetContent()) != 3 {
		t.Fatal("scan error discarded partial results")
	}
	if _, cached := te.dirCache[s.key()]; cached || te.fileScan != nil {
		t.Fatal("partial result treated as complete")
	}
	te.PressKey(events.KeyEscape, 0)
}

func TestFilePickerMergesWhileFiltering(t *testing.T) {
	te := NewTestEditor(100, 30)
	t.Cleanup(te.Close)
	s := &fileScan{directory: te.workingDirectory, mode: "supported"}
	te.fileScan, te.scanPending = s, true
	te.ShowFuzzyListWidget()
	p := te.renderingState.GetOverlay().(*filePicker)
	te.TypeKeys("match")
	files := make([]proxy.ScannedFile, 5000)
	for i := range files {
		files[i] = proxy.ScannedFile{Path: "ignore.go", MtimeNS: 50}
	}
	files[0] = proxy.ScannedFile{Path: "b_match.go", MtimeNS: 20}
	files[1] = proxy.ScannedFile{Path: "z_match.go", MtimeNS: 10}
	first := s.merge(proxy.DirectoryPage{Root: "/project", Files: files})
	te.acceptFilePage(s, first, "next", nil)
	// Leave the first filter result queued until the next page has arrived.
	last := s.merge(proxy.DirectoryPage{Root: "/project", Files: []proxy.ScannedFile{
		{Path: "m_match.go", MtimeNS: 15},
		{Path: "a_match.go", MtimeNS: 20},
		{Path: "new_match.go", MtimeNS: 100},
	}})
	te.scanPending = false
	te.acceptFilePage(s, last, "", nil)
	waitForPicker(t, te, func() bool { return !p.filtering })
	want := []string{"new_match.go", "a_match.go", "b_match.go", "m_match.go", "z_match.go"}
	var got []string
	for i := range p.widget.GetContent() {
		p.widget.SetSelectedIndex(i)
		got = append(got, p.widget.GetSelectedRawLine())
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
