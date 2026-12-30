package buffer

import (
	"slices"
	"testing"
)

func TestDiffHunkStarts(t *testing.T) {
	filler := DiffLine{LineType: DiffLineDeleted, IsFillerLine: true}
	added := DiffLine{LineType: DiffLineAdded}
	b := &Buffer{DiffHints: []DiffLine{filler, added, added, {}, filler}}
	if got := b.DiffHunkStarts(); !slices.Equal(got, []int{2, 5}) {
		t.Fatalf("expected first real row and deletion-only group, got %v", got)
	}
	// Replacing the alignment can move or merge groups without changing its length.
	b.DiffHints = []DiffLine{{}, {}, added, added, added}
	if got := b.DiffHunkStarts(); !slices.Equal(got, []int{3}) {
		t.Fatalf("stale targets: %v", got)
	}
	b.DiffHints = nil
	if got := b.DiffHunkStarts(); len(got) != 0 {
		t.Fatalf("unexpected targets: %v", got)
	}
}
