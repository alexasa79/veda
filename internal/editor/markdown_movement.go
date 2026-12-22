package editor

import (
	"unicode"
	"unicode/utf8"
)

// Hidden bytes share the screen position of the next visible character.
// Keep all movement offsets in source bytes so editing and selections still
// operate on the original Markdown.
func (line *markdownPresentedLine) visibleAtOrAfter(x int) int {
	x = clampCursorToRuneStart(line.source, x)
	for x < len(line.source) && line.kind[x] == markdownHidden {
		x++
	}
	return x
}

func (line *markdownPresentedLine) visibleBefore(x int) int {
	for x > 0 {
		x = prevRuneStart(line.source, x)
		if line.kind[x] != markdownHidden {
			return x
		}
	}
	return -1
}

func (line *markdownPresentedLine) cursorOffset(x int) int {
	if x = line.visibleAtOrAfter(x); x < len(line.source) {
		return x
	}
	return max(0, line.visibleBefore(x))
}

func (line *markdownPresentedLine) nextVisible(x int) int {
	return line.visibleAtOrAfter(nextRuneStart(line.source, x))
}

// Table borders are reachable with the arrows but separate words like spaces.
func (line *markdownPresentedLine) wordRune(x int) rune {
	if line.kind[x] == markdownGrid {
		return ' '
	}
	r, _ := utf8.DecodeRuneInString(line.source[x:])
	return r
}

func (line *markdownPresentedLine) skipSpace(x int) int {
	x = line.visibleAtOrAfter(x)
	for x < len(line.source) && unicode.IsSpace(line.wordRune(x)) {
		x = line.nextVisible(x)
	}
	return x
}

func (e *Editor) nextMarkdownWord(row, x int, includeUnderscore bool) (int, int) {
	line := e.markdownPresentedLine(row)
	start := line.visibleAtOrAfter(x)
	pos := line.nextVisible(start)
	if start < len(line.source) && isWordCharWithOptions(line.wordRune(start), includeUnderscore) {
		last := start
		for pos < len(line.source) && isWordCharWithOptions(line.wordRune(pos), includeUnderscore) {
			last = pos
			pos = line.nextVisible(pos)
		}
		// Preserve Veda's stop at the last character of a line-ending word.
		if pos == len(line.source) && last != start {
			next := e.markdownPresentedLine(row + 1)
			if next == nil || next.skipSpace(0) < len(next.source) {
				return row, last
			}
		}
	}
	for y := row; line != nil; y++ {
		if pos = line.skipSpace(pos); pos < len(line.source) {
			return y, pos
		}
		line = e.markdownPresentedLine(y + 1)
		pos = 0
	}
	return row, x
}

func (e *Editor) previousMarkdownWord(row, x int, includeUnderscore bool) (int, int) {
	for y := row; y >= 0; y-- {
		line := e.markdownPresentedLine(y)
		pos := len(line.source)
		if y == row {
			pos = x
		}
		// When a line starts with punctuation (e.g. "# Title"), b can
		// still return to that prefix. Grid lines have no such target.
		prefix := -1
		for pos = line.visibleBefore(pos); pos >= 0; pos = line.visibleBefore(pos) {
			r := line.wordRune(pos)
			if unicode.IsSpace(r) {
				continue
			}
			if !includeUnderscore && r == '_' {
				return y, pos
			}
			if !isWordCharWithOptions(r, includeUnderscore) {
				prefix = pos
				continue
			}
			for {
				prev := line.visibleBefore(pos)
				if prev < 0 || !isWordCharWithOptions(line.wordRune(prev), includeUnderscore) {
					return y, pos
				}
				pos = prev
			}
		}
		if prefix >= 0 {
			return y, prefix
		}
	}
	return row, x
}
