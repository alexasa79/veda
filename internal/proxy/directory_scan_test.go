package proxy

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestDirectoryScanPagesAndPriority(t *testing.T) {
	dir, err := os.MkdirTemp("../../artifacts", "scan-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for _, name := range []string{"root.txt", "other/a.go", "src/deep/b.go", "src/c.go", ".hidden/test.go", "build/test.go", ".gitignore"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("hello"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("..", filepath.Join(dir, "src", "loop")); err != nil {
		t.Fatal(err)
	}
	manager, err := NewProxyManager()
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	relay := NewRelay(manager)
	defer relay.Close()
	parent, worker := net.Pipe()
	go relay.Serve(parent)
	pm, err := newRelayManager(worker)
	if err != nil {
		t.Fatal(err)
	}
	defer pm.Close()
	for _, priority := range []string{"", "SRC/"} {
		page, cursor, err := pm.ScanDirectory(dir, "supported", "", "")
		if err != nil || cursor == "" || len(page.Files) != 2 {
			t.Fatalf("root page: %v %q %v", page, cursor, err)
		}
		for _, file := range page.Files {
			info, err := os.Stat(filepath.Join(dir, file.Path))
			if err != nil {
				t.Fatal(err)
			}
			if file.MtimeNS != info.ModTime().UnixNano() {
				t.Fatalf("relay changed mtime of %s", file.Path)
			}
		}
		f, err := pm.GetFile(filepath.Join(dir, "root.txt"), false)
		if err != nil || f.Content != "hello" {
			t.Fatalf("interleaved file read: %v, %v", f, err)
		}
		var rest []string
		for cursor != "" {
			page, cursor, err = pm.ScanDirectory(dir, "supported", cursor, priority)
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range page.Files {
				rest = append(rest, file.Path)
			}
			if len(rest) > 3 {
				t.Fatal("duplicate entries or symlink loop")
			}
		}
		if priority == "" {
			if len(rest) != 3 || rest[2] != "src/deep/b.go" {
				t.Fatalf("expected breadth-first walk: %v", rest)
			}
		} else if !slices.Equal(rest, []string{"src/c.go", "src/deep/b.go", "other/a.go"}) {
			t.Fatalf("priority ignored: %v", rest)
		}
	}
	if _, _, err := pm.ScanDirectory(dir, "supported", "expired", ""); err == nil {
		t.Fatal("invalid cursor accepted")
	}
}

func TestDirectoryScanInterruptsLargeDirectory(t *testing.T) {
	dir, err := os.MkdirTemp("../../artifacts", "large-scan-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for _, sub := range []string{"many", "src"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0755); err != nil {
			t.Fatal(err)
		}
	}
	const batchSize = 16384
	const count = batchSize + 1000
	for i := 0; i < count; i++ {
		if err := os.WriteFile(filepath.Join(dir, "many", fmt.Sprintf("%d.txt", i)), nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "src/wanted.go"), nil, 0644); err != nil {
		t.Fatal(err)
	}

	pm, err := NewProxyManager()
	if err != nil {
		t.Fatal(err)
	}
	defer pm.Close()
	start := time.Now()
	page, cursor, err := pm.ScanDirectory(dir, "supported", "", "many/")
	t.Logf("first page: %d files in %v", len(page.Files), time.Since(start))
	if err != nil || cursor == "" || len(page.Files) > batchSize {
		t.Fatalf("first page: %d paths, %q, %v", len(page.Files), cursor, err)
	}
	seen := make(map[string]bool)
	for _, file := range page.Files {
		path := file.Path
		seen[path] = true
	}
	for cursor != "" {
		start = time.Now()
		page, cursor, err = pm.ScanDirectory(dir, "supported", cursor, "src/")
		t.Logf("continuation: %d files in %v", len(page.Files), time.Since(start))
		if len(page.Files) > batchSize {
			t.Fatal("continuation exceeded the batch limit")
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range page.Files {
			path := file.Path
			if !seen["src/wanted.go"] && path != "src/wanted.go" {
				t.Fatalf("expected priority path, got %s", path)
			}
			if seen[path] {
				t.Fatalf("duplicate %s", path)
			}
			seen[path] = true
		}
	}
	if len(seen) != count+1 {
		t.Fatalf("got %d distinct paths", len(seen))
	}
}
