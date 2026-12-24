package editor

import (
	"strings"
	"unicode/utf8"
	"veda/internal/buffer"
	"veda/internal/commands"
)

type markdownRenderCache struct {
	generation uint64
	width      int
	lines      []markdownPresentedLine
}

type markdownByteKind byte

const (
	markdownText markdownByteKind = iota
	markdownHidden
	markdownGrid
)

type markdownPresentedLine struct {
	source string
	kind   []markdownByteKind
	table  *markdownTableDisplay
	glyphs presentedLine // Built lazily for non-table lines
}

func (e *Editor) markdownPresentationActive() bool {
	buf := e.CurrentBuffer()
	if buf == nil || len(buf.DiffHints) != 0 || e.mode == commands.InsertMode {
		return false
	}
	return strings.HasPrefix(buf.FilePath, prLinkPrefix) || (!buf.IsInternal && e.isMarkdownFile())
}

func (e *Editor) markdownPresentedLines() []markdownPresentedLine {
	if !e.markdownPresentationActive() {
		return nil
	}
	buf := e.CurrentBuffer()
	cache, ok := e.markdownRenderCaches[buf]
	width := e.wrapScreenWidth() - buf.LineNumberWidth
	if !ok || cache.generation != buf.Generation || cache.width != width {
		old := cache
		cache = buildMarkdownRenderCache(buf, width)
		e.markdownRenderCaches[buf] = cache
		if ok && old.generation == buf.Generation {
			// Reflow changes displayed offsets. Keep cursors on their source text.
			e.mapCursors(func(row, x int) int {
				if row >= 0 && row < len(old.lines) && old.lines[row].table != nil {
					raw := old.lines[row].table.glyphs.atX(x).source
					return cache.lines[row].table.sourceX[raw]
				}
				return x
			})
		}
	}
	return cache.lines
}

func (e *Editor) markdownPresentedLine(lineNum int) *markdownPresentedLine {
	lines := e.markdownPresentedLines()
	if lineNum < 0 || lineNum >= len(lines) {
		return nil
	}
	return &lines[lineNum]
}

func buildMarkdownRenderCache(buf *buffer.Buffer, width int) markdownRenderCache {
	lines := make([]markdownPresentedLine, buf.LineCount)
	sourceLines := make([]string, buf.LineCount)
	for lineNum := range sourceLines {
		source := buffer.NewBufferIteratorAtLine(buf, lineNum).Line()
		sourceLines[lineNum] = source
		lines[lineNum] = markdownPresentedLine{
			source: source,
			kind:   make([]markdownByteKind, len(source)),
		}
		lines[lineNum].hideLinkMarkup()
	}

	alignMarkdownTables(sourceLines, lines, width)

	return markdownRenderCache{generation: buf.Generation, width: width, lines: lines}
}

func (line *markdownPresentedLine) hideLinkMarkup() {
	for _, match := range markdownLinkRegex.FindAllStringSubmatchIndex(line.source, -1) {
		if len(match) < 6 || match[2] < 0 || match[3] < 0 {
			continue
		}
		start := match[0]
		if start > 0 && line.source[start-1] == '!' {
			start--
		}
		line.hide(start, match[2])
		line.hide(match[3], match[1])
	}
}

func (line *markdownPresentedLine) hide(start, end int) {
	start = max(0, start)
	end = min(end, len(line.kind))
	for i := start; i < end; i++ {
		line.kind[i] = markdownHidden
	}
}

func (line *markdownPresentedLine) presentedRune(sourceByte int, sourceRune rune) (rune, bool) {
	if sourceByte >= 0 && sourceByte < len(line.kind) && line.kind[sourceByte] == markdownHidden {
		return 0, false
	}
	return sourceRune, true
}

func (line *markdownPresentedLine) displayWidth(start, end int) int {
	start = max(0, start)
	end = min(end, len(line.source))
	if line.table != nil {
		return line.table.width
	}
	width := 0
	for pos := start; pos < end; {
		r, size := utf8.DecodeRuneInString(line.source[pos:])
		if presented, visible := line.presentedRune(pos, r); visible {
			width += wrapRuneWidth(presented)
		}
		pos += size
	}
	return width
}

func (line *markdownPresentedLine) sourceOffsetAtDisplayColumn(start, end, target int) int {
	start = max(0, start)
	end = min(end, len(line.source))
	width := 0
	for pos := start; pos < end; {
		r, size := utf8.DecodeRuneInString(line.source[pos:])
		presented, visible := line.presentedRune(pos, r)
		if !visible {
			pos += size
			continue
		}
		if target <= width {
			return pos
		}
		runeWidth := wrapRuneWidth(presented)
		if target < width+runeWidth {
			return pos
		}
		width += runeWidth
		pos += size
	}
	return end
}

func (line *markdownPresentedLine) displayAndBoundaries() (string, map[int]int) {
	var display strings.Builder
	boundaries := map[int]int{0: 0}
	for pos := 0; pos < len(line.source); {
		r, size := utf8.DecodeRuneInString(line.source[pos:])
		presented, visible := line.presentedRune(pos, r)
		if !visible {
			pos += size
			boundaries[display.Len()] = pos
			continue
		}
		boundaries[display.Len()] = pos
		display.WriteRune(presented)
		pos += size
		boundaries[display.Len()] = pos
	}
	boundaries[display.Len()] = len(line.source)
	return display.String(), boundaries
}

func (line *markdownPresentedLine) wrap(wc *WrapCalculator, logicalLineNum int) []WrappedLine {
	if line.table != nil {
		// Each screen row can contain disjoint pieces of the same source line.
		wrapped := make([]WrappedLine, len(line.table.rows))
		for i := range wrapped {
			wrapped[i] = WrappedLine{LogicalLineNum: logicalLineNum, VisualLineNum: i, EndChar: len(line.source), IsFirstLine: i == 0, Text: line.source}
		}
		return wrapped
	}
	display, boundaries := line.displayAndBoundaries()
	if display == "" {
		return []WrappedLine{{
			LogicalLineNum: logicalLineNum,
			StartChar:      0,
			EndChar:        len(line.source),
			IsFirstLine:    true,
			Text:           line.source,
		}}
	}
	displayLines := wc.WrapLine(display, logicalLineNum)
	wrapped := make([]WrappedLine, len(displayLines))
	for i, displayLine := range displayLines {
		start := boundaries[displayLine.StartChar]
		end := boundaries[displayLine.EndChar]
		wrapped[i] = WrappedLine{
			LogicalLineNum: logicalLineNum,
			VisualLineNum:  displayLine.VisualLineNum,
			StartChar:      start,
			EndChar:        end,
			IsFirstLine:    displayLine.IsFirstLine,
			Text:           line.source[start:end],
		}
	}
	return wrapped
}
