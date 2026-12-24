package editor

import (
	"sort"
	"unicode/utf8"
)

// x and source are UTF-8 byte offsets. column counts terminal cells before
// wrapping and scrolling. Only source can be used to index the buffer.
type displayRune struct {
	r                 rune
	x, source, column int
	grid, synthetic   bool
}

type presentedLine []displayRune

func (line *presentedLine) add(r rune, source int, grid, synthetic bool) {
	g := displayRune{r: r, source: source, grid: grid, synthetic: synthetic}
	if n := len(*line); n > 0 {
		prev := (*line)[n-1]
		g.x = prev.x + utf8.RuneLen(prev.r)
		g.column = prev.column + wrapRuneWidth(prev.r)
	}
	*line = append(*line, g)
}

// nil means the presented line is identical to the source.
func (e *Editor) presentedLine(row int) presentedLine {
	if md := e.markdownPresentedLine(row); md != nil {
		if md.table != nil {
			return md.table.glyphs
		}
		if md.glyphs == nil {
			md.glyphs = make(presentedLine, 0, len(md.source))
			for glyph := range md.renderedRunes(md.source, 0, 0) {
				md.glyphs.add(glyph.r, glyph.source, false, false)
			}
		}
		return md.glyphs
	}
	if e.csvPresentationActive() {
		return e.csvTable().presentedLine(row)
	}
	return nil
}

func (line presentedLine) index(x int) int {
	return max(0, sort.Search(len(line), func(i int) bool { return line[i].x > x })-1)
}

func (line presentedLine) at(i int) displayRune {
	if len(line) == 0 {
		return displayRune{}
	}
	return line[max(0, min(i, len(line)-1))]
}

func (line presentedLine) atColumn(column int) displayRune {
	return line.at(sort.Search(len(line), func(i int) bool { return line[i].column > column }) - 1)
}

func (line presentedLine) atX(x int) displayRune {
	return line.at(line.index(x))
}

func (e *Editor) rawX(row, x int) int {
	line := e.presentedLine(row)
	if line == nil {
		return x
	}
	return line.atX(x).source
}

// RawCursorX returns the insertion point in the original, unformatted text.
func (e *Editor) RawCursorX() int {
	buf := e.CurrentBuffer()
	return e.rawX(buf.CursorIterator.LineNumber(), buf.CursorX)
}

// A source jump prefers actual text over padding at the same offset. Hidden
// markup maps to the next visible character or the last one at end of line.
func (e *Editor) presentedX(row, raw int) int {
	if md := e.markdownPresentedLine(row); md != nil && md.table != nil {
		return md.table.sourceX[max(0, min(raw, len(md.source)))]
	}
	line := e.presentedLine(row)
	if line == nil {
		return raw
	}
	i := sort.Search(len(line), func(i int) bool { return line[i].source >= raw })
	for j := i; j < len(line) && line[j].source == line[i].source; j++ {
		if !line[j].synthetic {
			return line[j].x
		}
	}
	return line.at(i).x
}

func (e *Editor) mapCursors(convert func(row, x int) int) {
	if !e.markdownPresentationActive() && !e.csvPresentationActive() {
		return
	}
	buf := e.CurrentBuffer()
	buf.CursorX = convert(buf.CursorIterator.LineNumber(), buf.CursorX)
	if len(e.virtualCursors) > 0 {
		cursors := append([]VirtualCursor(nil), e.virtualCursors...)
		for i, cursor := range cursors {
			cursors[i].X = convert(cursor.Y, cursor.X)
		}
		e.setVirtualCursorsFor(buf, cursors)
	}
}

// Convert once at command entry. Operators (including C) have their own
// entry point, so they must not be included here.
func usesSourceCursors(command string) bool {
	switch command {
	case "enter-insert-mode", "append-after-cursor", "append-at-end-of-line", "open-line-below", "open-line-above",
		"join-lines", "rewrap-paragraph", "delete-current-character", "delete-to-end-of-line",
		"yank-to-end-of-line", "paste-after", "paste-before",
		"yank-selection", "delete-selection", "change-selection", "indent-selection", "unindent-selection",
		"toggle-comment", "move-lines-up", "move-lines-down", "indent-line", "unindent-line",
		"reindent-expression", "align-cursors", "calculate-append", "calculate-replace",
		"find-next", "find-previous", "search-word-under-cursor", "spellcheck",
		"to-upper", "to-lower", "undo", "redo", "repeat-last-change":
		return true
	}
	return false
}
