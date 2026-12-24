package editor

import (
	"iter"
	"sort"
	"unicode/utf8"
)

type markdownTableDisplay struct {
	// Cursor offsets span the whole grid row, but columns restart on each
	// screen line. The slices in rows share storage with glyphs.
	glyphs  presentedLine
	rows    []presentedLine
	sourceX []int
	width   int
}

func (d *markdownTableDisplay) position(x int) (int, int) {
	row := sort.Search(len(d.rows), func(i int) bool { return d.rows[i][0].x > x }) - 1
	return max(0, row), d.glyphs.atX(x).column
}

func markdownDisplaySeparator(table markdownTable, row int) bool {
	_, separator := markdownTableRowSeparator(table.rows[row], len(table.alignments))
	return separator && !table.rows[row].continues && (row == 0 || !table.rows[row-1].continues)
}

func alignMarkdownTables(source []string, lines []markdownPresentedLine, available int) {
	for delimiter := 0; delimiter < len(source); delimiter++ {
		table, found := markdownTableAtDelimiter(source, delimiter)
		if !found {
			continue
		}
		delimiter = table.endLine
		if !table.valid {
			continue
		}
		widths := make([]int, len(table.alignments))
		minimums := make([]int, len(widths))
		continued := false
		for _, row := range table.rows {
			continued = continued || row.continues
		}
		for col, alignment := range table.alignments {
			widths[col] = markdownTableMinimumWidth(alignment)
			minimums[col] = 1
		}
		for rowIndex, row := range table.rows {
			separator := markdownDisplaySeparator(table, rowIndex)
			if separator && !continued {
				continue
			}
			line := &lines[table.startLine+rowIndex]
			for col, cell := range row.cells {
				// Alt+Q encodes its chosen widths in the delimiter. Preserve
				// these for explicitly continued rows instead of shrinking them.
				widths[col] = max(widths[col], line.displayWidth(cell.contentStart, cell.contentEnd))
				for pos, r := range cell.text {
					if line.kind[cell.contentStart+pos] != markdownHidden {
						minimums[col] = max(minimums[col], wrapRuneWidth(r))
					}
				}
			}
		}
		// Reserve borders and indentation. Drop the spaces around cell text
		// only when the narrowest possible columns would otherwise overflow.
		budget := available - wrapTextWidth(table.rows[0].indent) - len(widths) - 1
		padding := 1
		needed := 2 * len(widths)
		for _, width := range minimums {
			needed += width
		}
		if budget < needed {
			padding = 0
		}
		shrinkMarkdownColumns(widths, minimums, budget-2*padding*len(widths))
		for rowIndex := range table.rows {
			lines[table.startLine+rowIndex].buildTableDisplay(table, rowIndex, widths, padding)
		}
	}
}

// Wrap the visible label of a link, keeping offsets in the original cell.
func (line *markdownPresentedLine) tableCellParts(cell markdownTableCell, width int) []WrappedLine {
	if line.displayWidth(cell.contentStart, cell.contentEnd) <= width {
		return []WrappedLine{{EndChar: len(cell.text)}}
	}
	content := markdownPresentedLine{source: cell.text, kind: line.kind[cell.contentStart:cell.contentEnd]}
	return content.wrap(NewWrapCalculator(width, 0), 0)
}

func (line *markdownPresentedLine) buildTableDisplay(table markdownTable, rowIndex int, widths []int, margin int) {
	row := table.rows[rowIndex]
	separator := markdownDisplaySeparator(table, rowIndex)
	parts := make([][]WrappedLine, len(widths))
	height := 1
	if !separator {
		for col, cell := range row.cells {
			parts[col] = line.tableCellParts(cell, widths[col])
			height = max(height, len(parts[col]))
		}
	}
	display := &markdownTableDisplay{sourceX: make([]int, len(line.source)+1)}
	for i := range display.sourceX {
		display.sourceX[i] = -1
	}
	starts := make([]int, height+1)
	add := func(r rune, source int, grid, synthetic bool) {
		display.glyphs.add(r, source, grid, synthetic)
		g := &display.glyphs[len(display.glyphs)-1]
		g.column = display.width
		display.width += wrapRuneWidth(r)
		if !synthetic && display.sourceX[source] < 0 {
			display.sourceX[source] = g.x
			if grid && source < len(line.source) {
				line.kind[source] = markdownGrid
			}
		}
	}
	border := func(col int) rune {
		if !separator {
			return '┃'
		}
		left, middle, right := '┣', '╋', '┫'
		if rowIndex == 0 {
			left, middle, right = '┏', '┳', '┓'
		} else if rowIndex == len(table.rows)-1 {
			left, middle, right = '┗', '┻', '┛'
		}
		switch col {
		case 0:
			return left
		case len(widths):
			return right
		default:
			return middle
		}
	}
	for part := range height {
		starts[part] = len(display.glyphs)
		display.width = 0
		for pos, r := range table.rows[0].indent {
			add(r, min(pos, len(row.indent)), false, pos >= len(row.indent))
		}
		first := len(row.indent)
		add(border(0), first, true, line.source[first] != '|')
		for col, width := range widths {
			cell := markdownTableCell{segmentStart: len(line.source), segmentEnd: len(line.source), contentStart: len(line.source), contentEnd: len(line.source)}
			if col < len(row.cells) {
				cell = row.cells[col]
			}
			if separator {
				for i := 0; i < width+2*margin; i++ {
					add('━', min(cell.segmentStart+i, max(cell.segmentStart, cell.segmentEnd-1)), true, false)
				}
			} else {
				if part < len(parts[col]) {
					fragment := parts[col][part]
					cell.contentEnd = cell.contentStart + fragment.EndChar
					cell.contentStart += fragment.StartChar
				} else {
					cell.contentStart = cell.contentEnd
				}
				padding := width - line.displayWidth(cell.contentStart, cell.contentEnd)
				left := 0
				switch table.alignments[col] {
				case markdownTableAlignRight:
					left = padding
				case markdownTableAlignCenter:
					left = padding / 2
				}
				for i := 0; i < left+margin; i++ {
					add(' ', cell.contentStart, false, true)
				}
				for pos := cell.contentStart; pos < cell.contentEnd; {
					r, size := utf8.DecodeRuneInString(line.source[pos:])
					if presented, visible := line.presentedRune(pos, r); visible {
						add(presented, pos, false, false)
					}
					pos += size
				}
				for i := 0; i < padding-left+margin; i++ {
					add(' ', cell.contentEnd, false, true)
				}
			}
			add(border(col+1), cell.segmentEnd, true, cell.segmentEnd == len(line.source))
		}
	}
	starts[height] = len(display.glyphs)
	for i := range height {
		display.rows = append(display.rows, display.glyphs[starts[i]:starts[i+1]])
	}
	// Hidden markup and spaces at wrap points map to the next visible glyph.
	display.sourceX[len(line.source)] = display.rows[0][len(display.rows[0])-1].x
	for pos := len(line.source) - 1; pos >= 0; pos-- {
		if display.sourceX[pos] < 0 {
			display.sourceX[pos] = display.sourceX[pos+1]
		}
	}
	line.table = display
}

func (line *markdownPresentedLine) renderedRunes(text string, start, visualRow int) iter.Seq[displayRune] {
	return func(yield func(displayRune) bool) {
		if line != nil && line.table != nil {
			end := start + len(text)
			for _, glyph := range line.table.rows[visualRow] {
				if glyph.source < start || glyph.source > end || (glyph.source == end && end != len(line.source)) {
					continue
				}
				if !yield(glyph) {
					return
				}
			}
			return
		}
		for pos, r := range text {
			if line != nil {
				var visible bool
				r, visible = line.presentedRune(start+pos, r)
				if !visible {
					continue
				}
			}
			if !yield(displayRune{r: r, source: start + pos}) {
				return
			}
		}
	}
}
