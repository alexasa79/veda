package editor

import (
	"fmt"
	"sort"
	"strings"
	"veda/internal/buffer"
)

// Preview dialogs keep their navigation context independently of open buffers.
func (e *Editor) getNavigationContext() string {
	name := e.lastActiveSpecialBuffer
	if strings.HasPrefix(name, "*References:") && e.currentReferencesBuffer != nil && len(e.currentReferencesBuffer.References) > 0 {
		return "references"
	}
	if name == projectChangesName && e.projectChanges != nil && len(e.projectChanges.Files) > 0 {
		return "changes"
	}
	if name == "*Diagnostics*" && e.buffers[name] != nil {
		return "diagnostics"
	}
	return ""
}

func (e *Editor) nextContextualItem(args []string) error {
	if !e.isDiffBuffer(e.CurrentBuffer()) {
		switch e.getNavigationContext() {
		case "references":
			return e.nextReference(args)
		case "diagnostics":
			return e.nextDiagnosticInBuffer()
		case "changes":
			return e.moveProjectChange(1)
		}
	}
	return e.nextGitChange()
}

func (e *Editor) previousContextualItem(args []string) error {
	if !e.isDiffBuffer(e.CurrentBuffer()) {
		switch e.getNavigationContext() {
		case "references":
			return e.previousReference(args)
		case "diagnostics":
			return e.previousDiagnosticInBuffer()
		case "changes":
			return e.moveProjectChange(-1)
		}
	}
	return e.previousGitChange()
}

// getGitChangeHunks returns the start lines of each hunk (group of contiguous changed lines)
func (e *Editor) getGitChangeHunks() []int {
	buf := e.CurrentBuffer()
	if buf == nil {
		return nil
	}
	// Diff buffers contain filler rows, so navigate using aligned DiffHints
	// rather than GitChanges, whose line numbers refer to the original file.
	if len(buf.DiffHints) > 0 {
		return buf.DiffHunkStarts()
	}
	if buf.GitChanges == nil {
		return nil
	}

	// Combine and sort all changed lines
	allChanges := make([]int, 0)
	allChanges = append(allChanges, buf.GitChanges.Added...)
	allChanges = append(allChanges, buf.GitChanges.Modified...)

	if len(allChanges) == 0 {
		return nil
	}

	sort.Ints(allChanges)

	// Group into hunks (contiguous line groups)
	hunks := make([]int, 0)
	if len(allChanges) > 0 {
		hunks = append(hunks, allChanges[0])
		for i := 1; i < len(allChanges); i++ {
			// If there's a gap of more than 1 line, it's a new hunk
			if allChanges[i] > allChanges[i-1]+1 {
				hunks = append(hunks, allChanges[i])
			}
		}
	}

	return hunks
}

// nextGitChange jumps to the next git change hunk in the current buffer
func (e *Editor) nextGitChange() error {
	hunks := e.getGitChangeHunks()
	if len(hunks) == 0 {
		return fmt.Errorf("no git changes in current buffer")
	}

	// Get current line (1-based)
	currentLine := e.CurrentBuffer().CursorIterator.LineNumber() + 1

	// Find next hunk
	for _, hunkStart := range hunks {
		if hunkStart > currentLine {
			// Jump to this hunk (goToLine expects 0-based)
			e.goToLine(hunkStart - 1)
			return nil
		}
	}

	// Wrap around to first hunk
	e.goToLine(hunks[0] - 1)
	return nil
}

// previousGitChange jumps to the previous git change hunk in the current buffer
func (e *Editor) previousGitChange() error {
	hunks := e.getGitChangeHunks()
	if len(hunks) == 0 {
		return fmt.Errorf("no git changes in current buffer")
	}

	// Get current line (1-based)
	currentLine := e.CurrentBuffer().CursorIterator.LineNumber() + 1

	// Find the current hunk we're in (if any)
	currentHunkIdx := -1
	for i, hunkStart := range hunks {
		if hunkStart <= currentLine {
			currentHunkIdx = i
		} else {
			break
		}
	}

	// If we're at or after the start of a hunk, go to the previous hunk
	if currentHunkIdx > 0 {
		// If we're at the start of the current hunk, go to previous
		// Otherwise, go to the start of current hunk first
		if hunks[currentHunkIdx] == currentLine {
			e.goToLine(hunks[currentHunkIdx-1] - 1)
		} else {
			e.goToLine(hunks[currentHunkIdx] - 1)
		}
		return nil
	}

	// We're before all hunks or at the first hunk - wrap to last
	e.goToLine(hunks[len(hunks)-1] - 1)
	return nil
}

// getDiagnosticsProgress returns (currentIndex, total) of diagnostic entries
// within the *Diagnostics* buffer based on the current selection. It treats
// any line with a markdown file link that includes a #L anchor as an entry.
func (e *Editor) getDiagnosticsProgress() (int, int, bool) {
	buf, exists := e.buffers["*Diagnostics*"]
	if !exists || buf == nil {
		return 0, 0, false
	}
	sel := buf.CursorIterator.LineNumber()
	// Count total diagnostic entries (lines with a link + #L anchor)
	total := 0
	for i := 0; i < buf.LineCount; i++ {
		iter := buffer.NewBufferIteratorAtLine(buf, i)
		line := iter.Line()
		if strings.Contains(line, "](") && strings.Contains(line, "#L") {
			total++
		}
	}
	if total == 0 {
		return 0, 0, false
	}
	// Only show progress if selection is on a diagnostic entry line
	selIter := buffer.NewBufferIteratorAtLine(buf, sel)
	selLine := selIter.Line()
	if !(strings.Contains(selLine, "](") && strings.Contains(selLine, "#L")) {
		return 0, total, false
	}
	// Compute 1-based index
	idx := 0
	for i := 0; i <= sel; i++ {
		iter := buffer.NewBufferIteratorAtLine(buf, i)
		line := iter.Line()
		if strings.Contains(line, "](") && strings.Contains(line, "#L") {
			idx++
		}
	}
	if idx < 1 {
		return 0, total, false
	}
	return idx, total, true
}

// nextDiagnosticInBuffer navigates to next diagnostic entry in *Diagnostics* buffer
func (e *Editor) nextDiagnosticInBuffer() error {
	buf, exists := e.buffers["*Diagnostics*"]
	if !exists {
		return fmt.Errorf("diagnostics buffer not open")
	}

	// Switch to diagnostics buffer if not current
	if e.CurrentBuffer() != buf {
		e.switchToBuffer(buf)
	}

	// Move to next line that starts with a file path (diagnostic entry)
	currentLine := buf.CursorIterator.LineNumber()
	for i := currentLine + 1; i < buf.LineCount; i++ {
		iter := buffer.NewBufferIteratorAtLine(buf, i)
		line := iter.Line()
		// Check if line contains a markdown link (diagnostic entry)
		if strings.Contains(line, "](") && strings.Contains(line, "#L") {
			buf.CursorIterator = iter
			buf.CursorX = 0
			return nil
		}
	}

	// Wrap around to first diagnostic
	for i := 0; i <= currentLine; i++ {
		iter := buffer.NewBufferIteratorAtLine(buf, i)
		line := iter.Line()
		if strings.Contains(line, "](") && strings.Contains(line, "#L") {
			buf.CursorIterator = iter
			buf.CursorX = 0
			return nil
		}
	}

	return fmt.Errorf("no diagnostics to navigate")
}

// previousDiagnosticInBuffer navigates to previous diagnostic entry in *Diagnostics* buffer
func (e *Editor) previousDiagnosticInBuffer() error {
	buf, exists := e.buffers["*Diagnostics*"]
	if !exists {
		return fmt.Errorf("diagnostics buffer not open")
	}

	// Switch to diagnostics buffer if not current
	if e.CurrentBuffer() != buf {
		e.switchToBuffer(buf)
	}

	// Move to previous line that starts with a file path (diagnostic entry)
	currentLine := buf.CursorIterator.LineNumber()
	for i := currentLine - 1; i >= 0; i-- {
		iter := buffer.NewBufferIteratorAtLine(buf, i)
		line := iter.Line()
		// Check if line contains a markdown link (diagnostic entry)
		if strings.Contains(line, "](") && strings.Contains(line, "#L") {
			buf.CursorIterator = iter
			buf.CursorX = 0
			return nil
		}
	}

	// Wrap around to last diagnostic
	for i := buf.LineCount - 1; i >= currentLine; i-- {
		iter := buffer.NewBufferIteratorAtLine(buf, i)
		line := iter.Line()
		if strings.Contains(line, "](") && strings.Contains(line, "#L") {
			buf.CursorIterator = iter
			buf.CursorX = 0
			return nil
		}
	}

	return fmt.Errorf("no diagnostics to navigate")
}
