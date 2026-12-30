package buffer

// DiffLineType indicates the type of difference
type DiffLineType int

const (
	DiffLineContext  DiffLineType = iota // Unchanged line
	DiffLineAdded                        // Line added in right file
	DiffLineDeleted                      // Line removed from left file
	DiffLineModified                     // Line changed between files
)

// DiffLine represents a single line in the diff with its status
type DiffLine struct {
	Content      string
	LineType     DiffLineType
	LeftLine     int         // Line number in left file (0-based), -1 if not present
	RightLine    int         // Line number in right file (0-based), -1 if not present
	IsFillerLine bool        // True for empty lines added for alignment
	WordRanges   []DiffRange // Character ranges that differ within the line (for DiffLineModified)
}

// DiffHunkStarts returns the 1-based gn/gp targets for the displayed diff.
// Alignments are replaced as a whole. Reuse the targets across redraws.
func (b *Buffer) DiffHunkStarts() []int {
	lines := b.DiffHints
	if len(lines) == 0 {
		return nil
	}
	if len(lines) == len(b.hunkSource) && &lines[0] == &b.hunkSource[0] {
		return b.hunkStarts
	}
	b.hunkSource = lines
	b.hunkStarts = nil
	for i := 0; i < len(lines); {
		if lines[i].LineType == DiffLineContext {
			i++
			continue
		}
		start := i
		// Prefer the first real row, falling back to the start of an
		// all-filler run for changes visible only in the opposite pane.
		for i < len(lines) && lines[i].LineType != DiffLineContext {
			if lines[start].IsFillerLine && !lines[i].IsFillerLine {
				start = i
			}
			i++
		}
		b.hunkStarts = append(b.hunkStarts, start+1)
	}
	return b.hunkStarts
}

// DiffRange represents a character range within a line that differs
type DiffRange struct {
	Start int // Start character position (inclusive)
	End   int // End character position (exclusive)
}

// DiffResult contains the result of comparing two texts
type DiffResult struct {
	LeftLines  []DiffLine // Lines for left side display
	RightLines []DiffLine // Lines for right side display
}
