package editor

import (
	"path/filepath"
	"strings"
	"unicode/utf8"
	"veda/internal/buffer"
	"veda/internal/commands"
	"veda/internal/events"
	"veda/internal/ui"
	"veda/internal/widgets"
)

// Both lists use the same frame, read-only pane, input handling and scroll state.
type previewOverlay interface {
	Overlay
	selectItem(int)
	heading() (string, string)
	handleKey(*events.KeyEvent) (bool, string)
	jump(string)
	resumePreview()
}

type previewDialog struct {
	owner                   previewOverlay
	summary, help, codeHelp string
	index, first            *int
	pending                 rune
	editor                  *Editor
	labels                  []string
	listWidth               int
	codeFocus               bool
	cursorX, cursorY        int

	preview             *Editor
	base, path, message string
	restore             *previewPosition
}

func (d *previewDialog) open(owner previewOverlay, e *Editor, labels []string, index, first *int) {
	d.owner, d.editor, d.labels, d.index, d.first = owner, e, labels, index, first
	for _, label := range labels {
		d.listWidth = max(d.listWidth, wrapTextWidth(label)+3)
	}
	e.renderingState.SetOverlay(owner)
	owner.selectItem(*index)
	d.updateBase()
}

func (d *previewDialog) resumePreview() {
	d.editor.renderingState.SetOverlay(d.owner)
	if d.preview == nil {
		d.path = ""
		d.owner.selectItem(*d.index)
	}
}

func (d *previewDialog) updateBase() {
	e := d.editor
	d.base = absoluteReferencePath(e.workingDirectory)
	// A remote working directory such as host:~/src needs the proxy's home path.
	if host, dir, remote := parsePathComponents(e.workingDirectory); remote && !filepath.IsAbs(dir) {
		pm, base := e.proxyManager, e.workingDirectory
		go func() {
			if attrs, err := pm.GetFileAttributes(base); err == nil {
				e.Post(func(e *Editor) {
					if e.workingDirectory == base {
						d.base = host + ":" + attrs.Path
					}
				})
			}
		}()
	}
}

func (d *previewDialog) relativePath() string {
	if d.path == "" {
		return ""
	}
	host, base, _ := parsePathComponents(d.base)
	target, path, _ := parsePathComponents(d.path)
	if host == target {
		if rel, err := filepath.Rel(base, path); err == nil {
			return rel
		}
	}
	return d.path
}

// Isolate cursor, scrolling, syntax and context from every real editor window.
// Share the event queue so the yank highlight can expire.
func (d *previewDialog) newPreview(content string) *buffer.Buffer {
	e := d.editor
	b := buffer.NewBuffer(content, d.path, d.path, e.config.DefaultIndentType, e.config.DefaultIndentWidth)
	b.IsReadOnly = true
	data := []byte(content)
	_ = b.Highlighter.SetLanguageFromFileAndContent(d.path, data)
	_ = b.Highlighter.ParseFull(data)
	cfg := *e.config
	d.preview = &Editor{
		config: &cfg, perfTracker: e.perfTracker, whitespaceStyle: e.whitespaceStyle,
		asyncEvents: e.asyncEvents, keyHintsPopup: widgets.NewKeyHintsPopup(cfg.Theme),
		mode: commands.NormalMode, showContext: true, windows: []*Window{newWindow(b)},
	}
	return b
}

func (d *previewDialog) position() *previewPosition {
	saved := previewPosition{CursorLine: -1}
	if d.restore != nil {
		saved = *d.restore
	} else if d.preview != nil && d.preview.screen != nil {
		b := d.preview.CurrentBuffer()
		saved.CursorLine, saved.CursorX = b.CursorIterator.LineNumber(), b.CursorX
		saved.ViewLine = b.ViewIterator.LineNumber()
	}
	saved.CodeFocus = d.codeFocus
	return &saved
}

func (d *previewDialog) restorePosition(saved *previewPosition) {
	if saved == nil {
		return
	}
	d.codeFocus = saved.CodeFocus
	if saved.CursorLine >= 0 {
		d.restore = saved
	}
}

func (d *previewDialog) CheckContentUpdates() {}

func (d *previewDialog) GetCursorPosition() (int, int) {
	if d.editor.mode == commands.CommandMode {
		return d.editor.commandLine.GetCursorPosition()
	}
	return d.cursorX, d.cursorY
}

// Commands operate on the underlying editor. A new overlay (for example the
// unsaved-changes prompt) takes over input and must not be closed here.
func (d *previewDialog) commandKey(ev *events.KeyEvent) (bool, string) {
	e := d.editor
	if ev.Key == events.KeyEscape {
		e.exitCommandMode()
		return false, ""
	}
	before, dir := e.CurrentBuffer(), e.workingDirectory
	e.handleCommandMode(ev)
	if e.renderingState.GetOverlay() != d.owner {
		return false, ""
	}
	if e.CurrentBuffer() != before || (e.shouldExit && !e.reloadRequested) {
		return true, ""
	}
	if e.workingDirectory != dir {
		d.updateBase()
	}
	return false, ""
}

func (d *previewDialog) HandleEvent(event interface{}) (bool, string) {
	switch ev := event.(type) {
	case *events.ResizeEvent:
		d.editor.handleResize()
	case *events.CustomEvent:
		if ev.Type != "render" {
			d.editor.handleEvent(ev)
		}
	case *events.KeyEvent:
		if d.editor.mode == commands.CommandMode {
			return d.commandKey(ev)
		}
		if d.codeFocus && d.pending == 0 && d.preview != nil && d.yankKey(ev) {
			return false, ""
		}
		return d.owner.handleKey(ev)
	}
	return false, ""
}

// Use the editor's operator parser, keeping all pending keys on the preview.
// A motion such as yf<char> must consume its target before dialog shortcuts.
func (d *previewDialog) yankKey(ev *events.KeyEvent) bool {
	p := d.preview
	if ev.Key == events.KeyRune && ev.Rune >= '0' && ev.Rune <= '9' && len(p.pendingKeys) < 2 {
		p.countPrefix += string(ev.Rune)
		return true
	}
	if !p.hasPendingOperation() {
		if ev.Key == events.KeyRune && ev.Rune == 'y' {
			p.applyInfixCount()
			_ = p.startYankOperation(nil)
			return true
		}
		p.countPrefix = ""
		return false
	}
	var key string
	switch ev.Key {
	case events.KeyRune:
		key = string(ev.Rune)
	case events.KeyLeft, events.KeyRight, events.KeyUp, events.KeyDown:
		key = strings.ToLower(ev.Key.String())
	default:
		p.clearPendingOperation()
		return ev.Key == events.KeyEscape
	}
	if err := p.handlePendingOperation(key); err != nil {
		d.editor.ShowError("%v", err)
	}
	return true
}

func (d *previewDialog) handleKey(ev *events.KeyEvent) (bool, string) {
	back := d.pending == 'g' && ev.Key == events.KeyRune && ev.Rune == ','
	d.pending = 0
	if ev.Key == events.KeyRune && ev.Rune == 'g' {
		d.pending = 'g'
	}
	if ev.Key == events.KeyRune && ev.Rune == ':' {
		d.editor.enterCommandMode()
		return false, ""
	}
	if back || ev.Key == events.KeyEscape || (ev.Key == events.KeyRune && ev.Rune == 'q') {
		if !d.codeFocus {
			return true, ""
		}
		d.codeFocus = false
		return false, ""
	}
	switch ev.Key {
	case events.KeyEnter:
		if d.codeFocus {
			return true, "jump"
		}
		fallthrough
	case events.KeyTab, events.KeyBacktab:
		if len(d.labels) > 0 {
			d.codeFocus = !d.codeFocus
		}
	default:
		d.move(ev.Key)
	}
	return false, ""
}

// The first header line shares the frame. Wrap long paths above the panes.
func (d *previewDialog) layout(w, h int) (left, top, width, height int, header []string) {
	// Center the frame in the editor area above the one-row status bar.
	left, top = max(1, w/16)+1, max(1, h/10)
	width, height = w-2*left, h-1-2*top
	title, detail := d.owner.heading()
	title = " " + title + " "
	header = []string{title}
	path := d.relativePath()
	if path == "" || width < 4 || height < 2 {
		return
	}
	if detail != "" {
		if combined := title + "· " + detail + " "; wrapTextWidth(combined) <= width-2 {
			header[0] = combined
		} else {
			path = detail + " · " + path
		}
	}
	room := width - 3 - wrapTextWidth(header[0])
	if gap := room - wrapTextWidth(path); gap >= 2 {
		// Keep the path at the right edge. Drop optional details before wrapping it.
		if details := "· " + d.summary + " "; d.summary != "" && wrapTextWidth(details)+2 <= gap {
			header[0] += details
			gap -= wrapTextWidth(details)
		}
		header[0] += strings.Repeat("─", gap-1) + " " + path + " "
	} else {
		for _, row := range NewWrapCalculator(width-2, 0).WrapLine(path, 0) {
			if height == 1 {
				break
			}
			header = append(header, row.Text)
			top++
			height--
		}
	}
	return
}

func (d *previewDialog) move(key events.Key) {
	if !d.codeFocus {
		_, _, _, height, _ := d.layout(d.editor.screen.Size())
		i := *d.index
		switch key {
		case events.KeyRight:
			d.codeFocus = len(d.labels) > 0
			return
		case events.KeyUp:
			i--
		case events.KeyDown:
			i++
		case events.KeyPgUp:
			i -= max(1, height)
		case events.KeyPgDn:
			i += max(1, height)
		case events.KeyHome:
			i = 0
		case events.KeyEnd:
			i = len(d.labels) - 1
		default:
			return
		}
		d.owner.selectItem(i)
		return
	}
	p := d.preview
	if p == nil || p.screen == nil {
		return
	}
	switch key {
	case events.KeyUp:
		p.moveUp(nil)
	case events.KeyDown:
		p.moveDown(nil)
	case events.KeyLeft:
		p.moveLeft(nil)
	case events.KeyRight:
		p.moveRight(nil)
	case events.KeyHome:
		p.beginningOfLine(nil)
	case events.KeyEnd:
		p.endOfLine(nil)
	case events.KeyPgUp:
		p.pageUp(nil)
	case events.KeyPgDn:
		p.pageDown(nil)
	}
	p.scroll()
}

// Keep the filename and line number visible on narrow terminals.
func previewSuffix(label string, width int) string {
	for n := wrapTextWidth(label); n > width && len(label) > 0; {
		ch, size := utf8.DecodeRuneInString(label)
		label = label[size:]
		n -= wrapRuneWidth(ch)
	}
	return label
}

func (d *previewDialog) Draw(screen widgets.Screen) {
	left, top, width, height, header := d.layout(screen.Size())
	d.cursorX, d.cursorY = -1, -1
	if width < 4 || height < 1 {
		return
	}
	right := left + width
	t := d.editor.config.Theme
	base := t.GetStyle(t.Normal)
	border := t.GetStyle(t.DialogBorder).Background(base.Bg)
	selected := t.GetStyle(t.FuzzyListSelection)
	index := *d.index
	drawPreviewFrame(d.editor.screen, left-1, top-len(header), width+2, height+len(header)+1, "", base)
	write := func(x, y, end int, text string, style ui.Style) {
		for _, ch := range text {
			width := wrapRuneWidth(ch)
			if x+width > end {
				break
			}
			screen.SetContent(x, y, ch, nil, style)
			x += width
		}
	}
	for i, line := range header {
		write(left+1, top-len(header)+i, right, line, border)
	}
	help := d.help
	if d.codeFocus {
		help = d.codeHelp + "  yw word   yy line "
	}
	write(left+1, top+height, right, help, border)
	if len(d.labels) == 0 {
		d.drawCode(left, top, width, height)
		return
	}
	listWidth := min(d.listWidth, (width-1)/2)
	if width-1-listWidth < 12 {
		// On a very narrow terminal show only the focused pane.
		if d.codeFocus {
			d.drawCode(left, top, width, height)
			return
		}
		listWidth = width
	}
	divider := left + listWidth
	first := max(index-height+1, min(*d.first, index))
	*d.first = min(first, max(0, len(d.labels)-height))
	for row := 0; row < height; row++ {
		y := row + top
		if divider < right {
			screen.SetContent(divider, y, '│', nil, border)
		}
		i := *d.first + row
		if i >= len(d.labels) {
			continue
		}
		style := base
		if i == index {
			style = selected
			for x := left; x < divider; x++ {
				screen.SetContent(x, y, ' ', nil, style)
			}
			screen.SetContent(left, y, '▸', nil, style)
			if !d.codeFocus {
				d.cursorX, d.cursorY = left, y
			}
		}
		write(left+2, y, divider, previewSuffix(d.labels[i], listWidth-2), style)
	}
	if divider >= right {
		return
	}
	d.drawCode(divider+1, top, right-divider-1, height)
}

func (d *previewDialog) drawCode(x, y, width, height int) {
	screen := newWindowScreen(d.editor.screen, x, y, width, height, false)
	if d.preview == nil {
		style := d.editor.config.Theme.GetStyle(d.editor.config.Theme.Normal)
		col := 1
		for _, ch := range d.message {
			screen.SetContent(col, 0, ch, nil, style)
			col += wrapRuneWidth(ch)
		}
		return
	}
	p := d.preview
	if p.config.Theme != d.editor.config.Theme {
		p.config.Theme = d.editor.config.Theme
		p.whitespaceStyle = newWhitespaceStyle(p.config.Theme.GetStyle(p.config.Theme.Whitespace))
	}
	win := p.windows[0]
	recenter := p.screen == nil || win.Width != width || win.Height != height
	p.screen = screen
	if recenter {
		win.Width, win.Height = width, height
		// Leave space between scroll margins for the cursor.
		p.config.ScrollOffset = min(d.editor.config.ScrollOffset, (height-1)/2)
		buf := p.CurrentBuffer()
		buf.ContextLine = -1
		if saved := d.restore; saved != nil {
			buf.CursorIterator = buffer.NewBufferIteratorAtLine(buf, min(saved.CursorLine, buf.LineCount-1))
			buf.CursorX = min(saved.CursorX, len(buf.CursorIterator.Line()))
			buf.ViewIterator = buffer.NewBufferIteratorAtLine(buf, min(saved.ViewLine, buf.CursorIterator.LineNumber()))
			d.restore = nil
			// Reapplying scroll margins before context is drawn shifts the saved view.
			if row, _ := p.GetCursorVisualPosition(); row >= height {
				p.scroll()
			}
		} else {
			p.scrollToCenter()
			p.scroll()
		}
	}
	p.renderPane()
	p.drawContext()
	if d.codeFocus {
		row, col := p.GetCursorVisualPosition()
		d.cursorX, d.cursorY = x+min(col, width-1), y+min(row, height-1)
	}
}
