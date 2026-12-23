package editor

import "unicode"

// Table borders are reachable with the arrows but separate words like spaces.
func (line presentedLine) wordRune(x int) rune {
	if line[x].grid {
		return ' '
	}
	return line[x].r
}

func (line presentedLine) skipSpace(x int) int {
	for x < len(line) && unicode.IsSpace(line.wordRune(x)) {
		x++
	}
	return x
}

func (e *Editor) nextPresentedWord(line presentedLine, row, start int, includeUnderscore bool) (int, int) {
	pos := start + 1
	if start < len(line) && isWordCharWithOptions(line.wordRune(start), includeUnderscore) {
		for pos < len(line) && isWordCharWithOptions(line.wordRune(pos), includeUnderscore) {
			pos++
		}
		last := pos - 1
		// Preserve Veda's stop at the last character of a line-ending word.
		if pos == len(line) && last != start {
			next := e.presentedLine(row + 1)
			if next == nil || next.skipSpace(0) < len(next) {
				return row, line[last].x
			}
		}
	}
	for y := row; line != nil; y++ {
		if pos = line.skipSpace(pos); pos < len(line) {
			return y, line[pos].x
		}
		line = e.presentedLine(y + 1)
		pos = 0
	}
	return row, e.CurrentBuffer().CursorX
}

func (e *Editor) previousPresentedWord(line presentedLine, row, x int, includeUnderscore bool) (int, int) {
	for y := row; y >= 0; y-- {
		if y != row {
			line = e.presentedLine(y)
			x = len(line)
		}
		// When a line starts with punctuation (e.g. "# Title"), b can
		// still return to that prefix. Grid lines have no such target.
		prefix := -1
		for pos := x - 1; pos >= 0; pos-- {
			r := line.wordRune(pos)
			if unicode.IsSpace(r) {
				continue
			}
			if !includeUnderscore && r == '_' {
				return y, line[pos].x
			}
			if !isWordCharWithOptions(r, includeUnderscore) {
				prefix = pos
				continue
			}
			for pos > 0 && isWordCharWithOptions(line.wordRune(pos-1), includeUnderscore) {
				pos--
			}
			return y, line[pos].x
		}
		if prefix >= 0 {
			return y, line[prefix].x
		}
	}
	return row, e.CurrentBuffer().CursorX
}
