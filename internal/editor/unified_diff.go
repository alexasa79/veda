package editor

import (
	"fmt"
	"strconv"
	"veda/internal/buffer"
)

// Flatten each run of changes in patch order: all old lines, then all new
// lines. Keep the source line numbers for the gutter and both jump targets.
func unifiedLines(diff *buffer.DiffResult) []buffer.DiffLine {
	var lines []buffer.DiffLine
	for i := 0; i < len(diff.RightLines); {
		if diff.RightLines[i].LineType == buffer.DiffLineContext {
			lines = append(lines, diff.RightLines[i])
			i++
			continue
		}
		start := i
		for i < len(diff.RightLines) && diff.RightLines[i].LineType != buffer.DiffLineContext {
			i++
		}
		for _, old := range diff.LeftLines[start:i] {
			if !old.IsFillerLine {
				old.LineType = buffer.DiffLineDeleted
				lines = append(lines, old)
			}
		}
		for _, newLine := range diff.RightLines[start:i] {
			if !newLine.IsFillerLine {
				newLine.LineType = buffer.DiffLineAdded
				lines = append(lines, newLine)
			}
		}
	}
	return lines
}

func (d *projectChangesDialog) setUnifiedDiff(diff *buffer.DiffResult) {
	lines := unifiedLines(diff)
	b := d.newPreview(createBufferContent(lines))
	p := d.preview
	p.unifiedDiff = diff
	p.showContext = false
	p.desiredColumn = -1
	b.DiffHints = lines
	maxLine := 1
	for _, line := range lines {
		maxLine = max(maxLine, max(line.LeftLine, line.RightLine)+1)
	}
	b.LineNumberWidth = len(strconv.Itoa(maxLine)) + 1
	if starts := b.DiffHunkStarts(); len(starts) > 0 {
		b.CursorIterator = buffer.NewBufferIteratorAtLine(b, starts[0]-1)
	}
}

func (e *Editor) drawUnifiedGutter(wl WrappedLine, y int) {
	b := e.CurrentBuffer()
	t := e.config.Theme
	style := t.GetStyle(t.LineNumber)
	row := wl.LogicalLineNum
	if row == b.CursorIterator.LineNumber() {
		style = t.GetStyle(t.CurrentLineNumber)
	}
	for x := 0; x < b.LineNumberWidth; x++ {
		e.screen.SetContent(x, y, ' ', nil, style)
	}
	if !wl.IsFirstLine || row >= len(b.DiffHints) {
		return
	}
	line := b.DiffHints[row]
	number := line.RightLine + 1
	if line.LineType == buffer.DiffLineDeleted {
		number = line.LeftLine + 1
	}
	digits := b.LineNumberWidth - 1
	for x, ch := range fmt.Sprintf("%*d", digits, number) {
		e.screen.SetContent(x, y, ch, nil, style)
	}
	e.drawGitMarkers(digits, y, b.LineNumberWidth, line.LineType, false, style.Bg)
}

type projectJump struct {
	List     projectChanges
	Position *previewPosition
}

func (e *Editor) reopenProject(j *projectJump) {
	e.openChangesDialog(&j.List, j.Position)
}

func (d *projectChangesDialog) jump(action string) {
	e, p := d.editor, d.preview
	file := d.changes.Files[d.changes.CurrentIndex]
	buf, diff := p.CurrentBuffer(), p.unifiedDiff
	row, x := buf.CursorIterator.LineNumber(), buf.CursorX
	aligned, left := 0, false
	if row < len(buf.DiffHints) {
		line := buf.DiffHints[row]
		left = line.LineType == buffer.DiffLineDeleted
		for i := range diff.RightLines {
			if (left && diff.LeftLines[i].LeftLine == line.LeftLine) || (!left && diff.RightLines[i].RightLine == line.RightLine) {
				aligned = i
				break
			}
		}
	}
	saved := d.position()
	saved.CodeFocus = false
	e.recordNavigation("", nil, &projectJump{List: *d.changes, Position: saved})
	if file.Status == "D" {
		e.openReadOnlyDiff("*deleted:"+file.Path, file.Path, file.Name+" [deleted]", "HEAD", "deleted", diff, "")
	} else {
		if b := e.openReferenceBuffer(file.Path); b != nil {
			e.switchToBuffer(b)
		} else {
			e.openFile(file.Path)
			if e.CurrentBuffer().FilePath != file.Path {
				return
			}
		}
		e.goToLine(workingLineForDiffRow(diff.RightLines, aligned))
		if action == "file" {
			e.CurrentBuffer().CursorX = clampCursorToRuneStart(e.CurrentBuffer().CursorIterator.Line(), x)
			e.updateCursorState()
			return
		}
		visual, _ := e.GetCursorVisualPosition()
		e.openAlignedDiff(diff, aligned, visual)
	}
	v := e.findDiffViewForBuffer(e.CurrentBuffer())
	if left {
		v.ActivePane = 0
		e.switchToBuffer(v.LeftBuffer)
	}
	e.goToLine(aligned)
	e.CurrentBuffer().CursorX = clampCursorToRuneStart(e.CurrentBuffer().CursorIterator.Line(), x)
	e.updateCursorState()
}
