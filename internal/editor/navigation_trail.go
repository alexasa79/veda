package editor

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
	"veda/internal/ui"
)

type navigationTrail struct {
	Visible bool
	// Aligned with the tail of navHistory since the last reset. Non-gd
	// jumps have an empty name so going back over them preserves the path.
	Callers []string
}

func (e *Editor) toggleNavigationTrail([]string) error {
	if e.trail == nil {
		e.trail = &navigationTrail{}
	}
	e.trail.Visible = !e.trail.Visible
	if e.trail.Visible {
		e.ShowTransientInfo("Navigation trail enabled")
	} else {
		e.ShowTransientInfo("Navigation trail hidden")
	}
	return nil
}

func (e *Editor) resetNavigationTrail([]string) error {
	if e.trail != nil {
		e.trail.Callers = nil
	}
	e.ShowTransientInfo("Navigation trail cleared")
	return nil
}

func (e *Editor) pushDefinitionHistory() {
	if e.trail == nil {
		e.pushNavigationHistory()
		return
	}
	buf := e.CurrentBuffer()
	name := buf.Highlighter.EnclosingFunction(buf.CursorIterator.LineNumber(), buf.CursorX)
	if name == "" {
		name = "?"
	} else {
		name += "()"
	}
	e.pushNavigationEntry(name)
}

type trailRow struct {
	caller, location string
}

func (e *Editor) trailRows(limit int) []trailRow {
	names := e.trail.Callers
	history := e.navHistory[len(e.navHistory)-len(names):]
	var rows []trailRow
	for i, name := range names {
		if name == "" {
			continue
		}
		entry := history[i]
		file := filepath.Base(normalizeDiffPath(entry.filePath))
		rows = append(rows, trailRow{name, fmt.Sprintf("%s:%d", file, entry.fallbackCursorLine+1)})
	}
	if len(rows) > limit {
		rows[1] = trailRow{caller: "..."}
		rows = append(rows[:2], rows[len(rows)-limit+2:]...)
	}
	return rows
}

// Return the space occupied so the change preview can sit below the trail.
func (e *Editor) drawNavigationTrail(screen Screen, top int) int {
	width, height := screen.Size()
	limit := min(10, height-top-4)
	if limit < 3 {
		return 0
	}
	rows := e.trailRows(limit)
	if len(rows) == 0 {
		return 0
	}
	const title = " Navigation Trail "
	panelWidth := len(title) + 2
	for i, row := range rows {
		panelWidth = max(panelWidth, i+wrapTextWidth(row.caller)+wrapTextWidth(row.location)+6)
	}
	panelWidth = min(panelWidth, width-4)
	x := width - panelWidth - 3
	theme := e.config.Theme
	style := theme.GetStyle(theme.Normal)
	function := theme.GetStyle(theme.SyntaxFunction).Background(style.Bg)
	punctuation := theme.GetStyle(theme.SyntaxPunctuation).Background(style.Bg)
	number := theme.GetStyle(theme.SyntaxNumber).Background(style.Bg)
	muted := theme.GetStyle(theme.SyntaxComment).Background(style.Bg)
	drawPreviewFrame(screen, x, top, panelWidth, len(rows)+2, title, style)
	for i, row := range rows {
		// Keep the line number visible even on narrow screens.
		n := wrapTextWidth(row.location)
		for n > panelWidth-10 {
			ch, size := utf8.DecodeRuneInString(row.location)
			row.location = row.location[size:]
			n -= wrapRuneWidth(ch)
		}
		right := x + panelWidth - 2 - n
		left := x + 2 + min(i, max(0, panelWidth-n-10))
		draw := func(col, end int, text string, cellStyle ui.Style) int {
			for _, ch := range text {
				w := wrapRuneWidth(ch)
				if col+w > end {
					break
				}
				screen.SetContent(col, top+1+i, ch, nil, cellStyle)
				col += w
			}
			return col
		}
		if name, ok := strings.CutSuffix(row.caller, "()"); ok {
			col := draw(left, right-1, name, function)
			draw(col, right-1, "()", punctuation)
		} else {
			draw(left, right-1, row.caller, muted)
		}
		line := strings.LastIndexByte(row.location, ':') + 1
		col := draw(right, x+panelWidth-2, row.location[:line], muted)
		draw(col, x+panelWidth-2, row.location[line:], number)
	}
	return len(rows) + 3
}
