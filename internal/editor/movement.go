package editor

import (
	"strings"
	"veda/internal/buffer"
	"veda/internal/commands"
)

func isWrapPadding(line WrappedLine) bool {
	return !line.IsFirstLine && line.StartChar == line.EndChar && line.Text == ""
}

// Clamp the displayed offset when moving to a shorter line.
func (e *Editor) finishLineMove() {
	buf := e.CurrentBuffer()
	if line := e.presentedLine(buf.CursorIterator.LineNumber()); line != nil {
		buf.CursorX = line.atX(buf.CursorX).x
	}
	e.updateCursorState()
}

// Resolve the displayed column before moving, while the old row still
// determines the table's horizontal scroll offset.
func (e *Editor) moveToPresentedLine(wl WrappedLine) bool {
	line := e.presentedLine(wl.LogicalLineNum)
	if line == nil {
		return false
	}
	buf := e.CurrentBuffer()
	col := e.desiredColumn - buf.LineNumberWidth
	if md := e.markdownPresentedLine(wl.LogicalLineNum); md != nil {
		col += e.markdownTableOffset(md)
		if md.table == nil {
			col = md.displayWidth(0, wl.StartChar) + min(col, md.displayWidth(wl.StartChar, wl.EndChar))
		}
	}
	buf.CursorIterator = buffer.NewBufferIteratorAtLine(buf, wl.LogicalLineNum)
	buf.CursorX = line.atColumn(col).x
	e.updateCursorState()
	return true
}

func (e *Editor) moveUp(args []string) error {
	t0 := e.perfTracker.Start()
	defer e.perfTracker.ReportSince("moveUp", t0)

	// Get current visual position
	// Get current visual position
	visualLine, visualCol := e.GetCursorVisualPosition()

	// Set desired column if not already set
	if e.desiredColumn == -1 {
		e.desiredColumn = visualCol
	}

	wrappedLines := e.CalculateWrappedLines()

	if visualLine > 0 {
		// Map to new position one visual line up, using desired column
		newVisualLine := visualLine - 1
		for newVisualLine >= 0 && isWrapPadding(wrappedLines[newVisualLine]) {
			newVisualLine--
		}
		if newVisualLine >= 0 {
			if e.moveToPresentedLine(wrappedLines[newVisualLine]) {
				return nil
			}
			newLogicalLine, newCharPos := e.MapVisualToLogical(newVisualLine, e.desiredColumn)

			// Update cursor position
			e.CurrentBuffer().CursorIterator = buffer.NewBufferIteratorAtLine(e.CurrentBuffer(), newLogicalLine)
			e.CurrentBuffer().CursorX = newCharPos

			// Ensure cursor is within bounds for normal mode
			if e.mode == commands.NormalMode && !e.CurrentBuffer().CursorIterator.IsEOF() {
				line := e.CurrentBuffer().CursorIterator.Line()
				if len(line) > 0 && e.CurrentBuffer().CursorX >= len(line) {
					e.CurrentBuffer().CursorX = len(line) - 1 // Place on last character
				}
			}
		}
	}

	// Debug printout: which buffer changed and new cursor position
	if e.CurrentBuffer() != nil {
		LL.Debug("moveUp: buffer=%s -> line=%d, cursorX=%d", e.CurrentBuffer().DisplayName(), e.CurrentBuffer().CursorIterator.LineNumber(), e.CurrentBuffer().CursorX)
	}
	e.finishLineMove()
	return nil
}

func (e *Editor) moveDown(args []string) error {
	t0 := e.perfTracker.Start()
	defer e.perfTracker.ReportSince("moveDown", t0)

	// Get current visual position
	visualLine, visualCol := e.GetCursorVisualPosition()

	// Set desired column if not already set
	if e.desiredColumn == -1 {
		e.desiredColumn = visualCol
	}

	// Calculate wrapped lines to check bounds
	wrappedLines := e.CalculateWrappedLines()

	if visualLine < len(wrappedLines)-1 {
		// Map to new position one visual line down, using desired column
		newVisualLine := visualLine + 1
		for newVisualLine < len(wrappedLines) && isWrapPadding(wrappedLines[newVisualLine]) {
			newVisualLine++
		}
		if newVisualLine < len(wrappedLines) {
			if e.moveToPresentedLine(wrappedLines[newVisualLine]) {
				return nil
			}
			newLogicalLine, newCharPos := e.MapVisualToLogical(newVisualLine, e.desiredColumn)

			// Update cursor position
			e.CurrentBuffer().CursorIterator = buffer.NewBufferIteratorAtLine(e.CurrentBuffer(), newLogicalLine)
			e.CurrentBuffer().CursorX = newCharPos

			// Ensure cursor is within bounds for normal mode
			if e.mode == commands.NormalMode && !e.CurrentBuffer().CursorIterator.IsEOF() {
				line := e.CurrentBuffer().CursorIterator.Line()
				if len(line) > 0 && e.CurrentBuffer().CursorX >= len(line) {
					e.CurrentBuffer().CursorX = len(line) - 1 // Place on last character
				}
			}
		}
	}

	if e.CurrentBuffer() != nil {
		LL.Debug("moveDown: buffer=%s -> line=%d, cursorX=%d", e.CurrentBuffer().DisplayName(), e.CurrentBuffer().CursorIterator.LineNumber(), e.CurrentBuffer().CursorX)
	} else {
		// At last visible wrapped row: advance to the next logical line to keep moving
		if !e.CurrentBuffer().CursorIterator.IsEOF() {
			e.CurrentBuffer().CursorIterator = e.CurrentBuffer().CursorIterator.Next()
			// Clamp X for normal mode to avoid going past last character
			if e.mode == commands.NormalMode {
				line := e.CurrentBuffer().CursorIterator.Line()
				if len(line) > 0 && e.CurrentBuffer().CursorX >= len(line) {
					e.CurrentBuffer().CursorX = len(line) - 1
				}
			}
		}
	}
	e.finishLineMove()
	return nil
}

func (e *Editor) moveLeft(args []string) error {
	buf := e.CurrentBuffer()
	if line := e.presentedLine(buf.CursorIterator.LineNumber()); line != nil {
		buf.CursorX = line.at(line.index(buf.CursorX) - 1).x
	} else {
		buf.CursorX = prevRuneStart(buf.CursorIterator.Line(), buf.CursorX)
	}
	e.desiredColumn = -1
	e.updateCursorState()
	return nil
}

func (e *Editor) moveRight(args []string) error {
	buf := e.CurrentBuffer()
	if line := e.presentedLine(buf.CursorIterator.LineNumber()); line != nil {
		buf.CursorX = line.at(line.index(buf.CursorX) + 1).x
	} else {
		line := buf.CursorIterator.Line()
		buf.CursorX = min(nextRuneStart(line, buf.CursorX), lastRuneStart(line))
	}
	e.desiredColumn = -1
	e.updateCursorState()
	return nil
}

func (e *Editor) wordForward(args []string) error {
	return e.moveWordForward(true)
}

func (e *Editor) wordForwardNoUnderscore(args []string) error {
	return e.moveWordForward(false)
}

func (e *Editor) moveWordForward(includeUnderscore bool) error {
	buf := e.CurrentBuffer()
	row, x := buf.CursorIterator.LineNumber(), buf.CursorX
	if line := e.presentedLine(row); line != nil {
		row, x = e.nextPresentedWord(line, row, line.index(buf.CursorX), includeUnderscore)
	} else if shouldStopAtEndOfLineWithOptions(buf, row, x, includeUnderscore) {
		x = len(buf.CursorIterator.Line()) - 1
	} else if next := FindNextWordBoundaryWithOptions(buf, row, x, includeUnderscore); next != nil {
		row, x = next.StartLine, next.StartChar
	}
	buf.CursorIterator = buffer.NewBufferIteratorAtLine(buf, row)
	buf.CursorX = x
	e.desiredColumn = -1
	e.updateCursorState()
	return nil
}

func (e *Editor) wordBackward(args []string) error {
	return e.moveWordBackward(true)
}

func (e *Editor) wordBackwardNoUnderscore(args []string) error {
	return e.moveWordBackward(false)
}

func (e *Editor) moveWordBackward(includeUnderscore bool) error {
	buf := e.CurrentBuffer()
	row, x := buf.CursorIterator.LineNumber(), buf.CursorX
	if line := e.presentedLine(row); line != nil {
		row, x = e.previousPresentedWord(line, row, line.index(buf.CursorX), includeUnderscore)
	} else if prev := FindPreviousWordBoundaryWithOptions(buf, row, x, includeUnderscore); prev != nil {
		row, x = prev.StartLine, prev.StartChar
	}
	buf.CursorIterator = buffer.NewBufferIteratorAtLine(buf, row)
	buf.CursorX = x
	e.desiredColumn = -1
	e.updateCursorState()
	return nil
}

func (e *Editor) beginningOfLine(args []string) error {
	buf := e.CurrentBuffer()
	buf.CursorX = 0
	e.desiredColumn = -1
	e.updateCursorState()
	return nil
}

func (e *Editor) endOfLine(args []string) error {
	move := func() error {
		buf := e.CurrentBuffer()
		if line := e.presentedLine(buf.CursorIterator.LineNumber()); line != nil {
			buf.CursorX = line.at(len(line) - 1).x
		} else {
			buf.CursorX = lastRuneStart(buf.CursorIterator.Line())
		}
		return nil
	}
	if len(e.virtualCursors) > 0 && e.mode != commands.CursorMode {
		return e.executeMovementForAllCursors(move)
	}
	move()
	e.desiredColumn = -1
	e.updateCursorState()
	return nil
}

func (e *Editor) pageUp(args []string) error {
	t0 := e.perfTracker.Start()
	defer e.perfTracker.ReportSince("pageUp", t0)
	visibleLines := e.getVisibleLines()

	// Move cursor up by visible lines
	for i := 0; i < visibleLines && e.CurrentBuffer().CursorIterator.LineNumber() > 0; i++ {
		e.CurrentBuffer().CursorIterator = e.CurrentBuffer().CursorIterator.Previous()
	}

	// Adjust cursor X if needed
	line := e.CurrentBuffer().CursorIterator.Line()
	if e.CurrentBuffer().CursorX > len(line) && e.presentedLine(e.CurrentBuffer().CursorIterator.LineNumber()) == nil {
		e.CurrentBuffer().CursorX = len(line)
		if e.CurrentBuffer().CursorX > 0 {
			e.CurrentBuffer().CursorX--
		}
	}
	if e.CurrentBuffer() != nil {
		LL.Debug("pageUp: buffer=%s -> line=%d, cursorX=%d", e.CurrentBuffer().DisplayName(), e.CurrentBuffer().CursorIterator.LineNumber(), e.CurrentBuffer().CursorX)
	}
	e.finishLineMove()
	return nil
}

func (e *Editor) pageDown(args []string) error {
	t0 := e.perfTracker.Start()
	defer e.perfTracker.ReportSince("pageDown", t0)
	visibleLines := e.getVisibleLines()

	// Move cursor down by visible lines
	maxY := e.CurrentBuffer().LineCount - 1
	for i := 0; i < visibleLines && e.CurrentBuffer().CursorIterator.LineNumber() < maxY; i++ {
		e.CurrentBuffer().CursorIterator = e.CurrentBuffer().CursorIterator.Next()
	}

	// Adjust cursor X if needed
	line := e.CurrentBuffer().CursorIterator.Line()
	if e.CurrentBuffer().CursorX > len(line) && e.presentedLine(e.CurrentBuffer().CursorIterator.LineNumber()) == nil {
		e.CurrentBuffer().CursorX = len(line)
		if e.CurrentBuffer().CursorX > 0 {
			e.CurrentBuffer().CursorX--
		}
	}
	if e.CurrentBuffer() != nil {
		LL.Debug("pageDown: buffer=%s -> line=%d, cursorX=%d", e.CurrentBuffer().DisplayName(), e.CurrentBuffer().CursorIterator.LineNumber(), e.CurrentBuffer().CursorX)
	}
	e.finishLineMove()
	return nil
}

// goToBeginning moves the cursor to the beginning of the file
func (e *Editor) goToBeginning(args []string) error {
	e.CurrentBuffer().CursorX = 0
	e.CurrentBuffer().ViewIterator = buffer.NewBufferIterator(e.CurrentBuffer())
	e.CurrentBuffer().CursorIterator = buffer.NewBufferIterator(e.CurrentBuffer())
	if e.CurrentBuffer() != nil {
		LL.Debug("goToBeginning: buffer=%s -> line=%d, cursorX=%d", e.CurrentBuffer().DisplayName(), e.CurrentBuffer().CursorIterator.LineNumber(), e.CurrentBuffer().CursorX)
	}
	e.finishLineMove()
	return nil
}

// goToEnd moves the cursor to the end of the file
func (e *Editor) goToEnd(args []string) error {
	// Robust, iterator-independent logic under newline-as-boundary semantics
	// Determine target logical line index
	lineCount := e.CurrentBuffer().LineCount
	if lineCount <= 0 {
		// Defensive: fall back to origin
		e.CurrentBuffer().CursorIterator = buffer.NewBufferIterator(e.CurrentBuffer())
		e.CurrentBuffer().CursorX = 0
	} else {
		lastIndex := lineCount - 1
		targetLine := lastIndex
		// If buffer ends with a newline, the last line is empty; pick previous line when possible
		if e.CurrentBuffer().Rope.Length() > 0 {
			if e.CurrentBuffer().Rope.ByteAt(e.CurrentBuffer().Rope.Length()-1) == '\n' && lastIndex > 0 {
				targetLine = lastIndex - 1
			}
		}

		// Move cursor to target line
		e.CurrentBuffer().CursorIterator = buffer.NewBufferIteratorAtLine(e.CurrentBuffer(), targetLine)
		// Move to end of line (normal mode: last character)
		lastLine := e.CurrentBuffer().CursorIterator.Line()
		e.CurrentBuffer().CursorX = len(lastLine)
		if line := e.presentedLine(targetLine); line != nil {
			e.CurrentBuffer().CursorX = line.at(len(line) - 1).x
		} else if e.CurrentBuffer().CursorX > 0 && e.mode == commands.NormalMode {
			e.CurrentBuffer().CursorX--
		}
	}

	// Scroll to show the cursor
	e.ScrollToShowAtBottom()
	if e.CurrentBuffer() != nil {
		LL.Debug("goToEnd: buffer=%s -> line=%d, cursorX=%d", e.CurrentBuffer().DisplayName(), e.CurrentBuffer().CursorIterator.LineNumber(), e.CurrentBuffer().CursorX)
	}
	e.finishLineMove()

	return nil
}

// goToLine moves the cursor to a specific line number (0-based)
func (e *Editor) goToLine(lineNum int) {
	// Clamp line number to valid range
	if lineNum < 0 {
		lineNum = 0
	} else if lineNum >= e.CurrentBuffer().LineCount {
		lineNum = e.CurrentBuffer().LineCount - 1
	}

	// Move cursor to beginning of the target line
	e.CurrentBuffer().CursorIterator = buffer.NewBufferIteratorAtLine(e.CurrentBuffer(), lineNum)
	e.CurrentBuffer().CursorX = 0

	// Update the view to ensure the cursor is visible
	e.scrollToCenter()
	if e.CurrentBuffer() != nil {
		LL.Debug("goToLine: buffer=%s -> line=%d, cursorX=%d", e.CurrentBuffer().DisplayName(), e.CurrentBuffer().CursorIterator.LineNumber(), e.CurrentBuffer().CursorX)
	}
	e.finishLineMove()
}

func (e *Editor) findCharacter(args []string) error {
	return e.moveToCharacter(args, false)
}

func (e *Editor) tillCharacter(args []string) error {
	return e.moveToCharacter(args, true)
}

func (e *Editor) moveToCharacter(args []string, till bool) error {
	if len(args) == 0 || args[0] == "" {
		return nil
	}
	buf := e.CurrentBuffer()
	if line := e.presentedLine(buf.CursorIterator.LineNumber()); line != nil {
		i := line.index(buf.CursorX) + 1
		for ; i < len(line); i++ {
			glyph := line[i]
			if string(glyph.r) == args[0] || (glyph.grid && glyph.r == '┃' && args[0] == "|") {
				break
			}
		}
		if i >= len(line) {
			return nil
		}
		if till {
			i--
		}
		buf.CursorX = line[i].x
	} else {
		text := buf.CursorIterator.Line()
		start := nextRuneStart(text, buf.CursorX)
		i := strings.Index(text[start:], args[0])
		if i < 0 {
			return nil
		}
		buf.CursorX = start + i
		if till {
			buf.CursorX = prevRuneStart(text, buf.CursorX)
		}
	}
	e.desiredColumn = -1
	e.updateCursorState()
	return nil
}

// startFindCharacterOperation begins a find character operation, waiting for character input
func (e *Editor) startFindCharacterOperation(args []string) error {
	e.pendingKeys = []string{"f"}
	return nil
}

// startTillCharacterOperation begins a till character operation, waiting for character input
func (e *Editor) startTillCharacterOperation(args []string) error {
	e.pendingKeys = []string{"t"}
	return nil
}
