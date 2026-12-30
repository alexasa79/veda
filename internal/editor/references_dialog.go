package editor

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
	"veda/internal/buffer"
	"veda/internal/commands"
	"veda/internal/events"
	"veda/internal/proxy"
	"veda/internal/ui"
	"veda/internal/widgets"
)

type referencesDialog struct {
	editor              *Editor
	refs                *ReferencesBuffer
	labels              []string
	listWidth           int
	codeFocus, pendingG bool
	cursorX, cursorY    int

	preview             *Editor
	base, path, message string
	restore             *sessionReferencesDialog
}

func (e *Editor) showReferences(refs *ReferencesBuffer) *referencesDialog {
	e.currentReferencesBuffer = refs
	e.lastActiveSpecialBuffer = referencesName
	d := &referencesDialog{editor: e, refs: refs, labels: referenceLabels(refs)}
	for _, label := range d.labels {
		d.listWidth = max(d.listWidth, wrapTextWidth(label)+3)
	}
	e.renderingState.SetOverlay(d)
	d.selectReference(refs.CurrentIndex)
	d.updateBase()
	return d
}

func (d *referencesDialog) updateBase() {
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

func (d *referencesDialog) relativePath() string {
	host, base, _ := parsePathComponents(d.base)
	target, path, _ := parsePathComponents(d.path)
	if host == target {
		if rel, err := filepath.Rel(base, path); err == nil {
			return rel
		}
	}
	return d.path
}

// Count suffixes once per distinct path, not once per occurrence.
func referenceLabels(refs *ReferencesBuffer) []string {
	paths := make(map[string][]string)
	counts := make(map[string]int)
	for _, loc := range refs.References {
		if _, seen := paths[loc.URI]; seen {
			continue
		}
		path := referencePath("", loc.URI)
		parts := strings.Split(path, "/")
		for j := len(parts) - 1; j >= 0; j-- {
			suffix := strings.Join(parts[j:], "/")
			paths[loc.URI] = append(paths[loc.URI], suffix)
			counts[suffix]++
		}
	}
	labels := make([]string, len(refs.References))
	for i, loc := range refs.References {
		for _, suffix := range paths[loc.URI] {
			if counts[suffix] == 1 {
				labels[i] = fmt.Sprintf("%s:%d", suffix, loc.Range.Start.Line+1)
				break
			}
		}
	}
	return labels
}

func (d *referencesDialog) jump() {
	// Freeze the selection for g, even if gn/gp or another gr follows.
	saved := *d.refs
	if err := d.editor.jumpToReferenceLocation(saved.References[saved.CurrentIndex], &saved); err != nil {
		d.editor.ShowError("%v", err)
	}
}

func (d *referencesDialog) selectReference(index int) {
	d.restore = nil
	r := d.refs
	r.CurrentIndex = max(0, min(index, len(r.References)-1))
	loc := r.References[r.CurrentIndex]
	if !strings.HasPrefix(loc.URI, "file://") {
		d.path, d.preview, d.message = "", nil, "Preview unavailable for this location"
		return
	}
	path := referencePath(r.SourceFile, loc.URI)
	if path == d.path {
		if d.preview != nil {
			d.positionPreview()
		}
		return
	}
	d.path, d.preview = path, nil
	e := d.editor
	if buf := e.openReferenceBuffer(path); buf != nil {
		d.setPreview(buf.Rope.String(), buf.GitChanges, buf.Diagnostics)
		return
	}

	// Loading a remote file must not block list navigation.
	d.message = "Loading…"
	pm := e.proxyManager
	go func() {
		file, err := pm.GetFile(path, false)
		e.Post(func(e *Editor) {
			if e.renderingState.GetOverlay() != d || d.path != path {
				return
			}
			if err != nil {
				d.message = fmt.Sprintf("Cannot preview %s: %v", path, err)
				return
			}
			d.setPreview(file.Content, &file.Changes, file.Diagnostics)
		})
	}()
}

// Isolate cursor, scrolling, syntax and context from every real editor window.
// The preview only needs the pane renderer and read-only movement commands.
func (d *referencesDialog) setPreview(content string, changes *proxy.FileChanges, diagnostics []proxy.Diagnostic) {
	e := d.editor
	b := buffer.NewBuffer(content, d.path, d.path, e.config.DefaultIndentType, e.config.DefaultIndentWidth)
	b.IsReadOnly = true
	b.GitChanges = changes
	b.Diagnostics = diagnostics
	data := []byte(content)
	_ = b.Highlighter.SetLanguageFromFileAndContent(d.path, data)
	_ = b.Highlighter.ParseFull(data)
	cfg := *e.config
	d.preview = &Editor{
		config: &cfg, perfTracker: e.perfTracker, whitespaceStyle: e.whitespaceStyle,
		mode: commands.NormalMode, showContext: true, windows: []*Window{newWindow(b)},
	}
	d.positionPreview()
}

func (d *referencesDialog) positionPreview() {
	p := d.preview
	ref := d.refs.References[d.refs.CurrentIndex].Range
	p.referenceHighlight = &ref
	p.desiredColumn = -1
	buf := p.CurrentBuffer()
	buf.CursorIterator = buffer.NewBufferIteratorAtLine(buf, min(ref.Start.Line, buf.LineCount-1))
	buf.CursorX = min(ref.Start.Character, len(buf.CursorIterator.Line()))
	// The first draw will center the occurrence using the actual pane size.
	buf.ContextLine = -1
	p.screen = nil
}

func (d *referencesDialog) CheckContentUpdates() {}

func (d *referencesDialog) GetCursorPosition() (int, int) {
	if d.editor.mode == commands.CommandMode {
		return d.editor.commandLine.GetCursorPosition()
	}
	return d.cursorX, d.cursorY
}

// Commands operate on the underlying editor. A new overlay (for example the
// unsaved-changes prompt) takes over input and must not be closed here.
func (d *referencesDialog) commandKey(ev *events.KeyEvent) (bool, string) {
	e := d.editor
	if ev.Key == events.KeyEscape {
		e.exitCommandMode()
		return false, ""
	}
	before, dir := e.CurrentBuffer(), e.workingDirectory
	e.handleCommandMode(ev)
	if e.renderingState.GetOverlay() != d {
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

func (d *referencesDialog) HandleEvent(event interface{}) (bool, string) {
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
		back := d.pendingG && ev.Key == events.KeyRune && ev.Rune == ','
		d.pendingG = ev.Key == events.KeyRune && ev.Rune == 'g'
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
			return true, "jump"
		case events.KeyTab, events.KeyBacktab:
			d.codeFocus = !d.codeFocus
		default:
			d.move(ev.Key)
		}
	}
	return false, ""
}

// The first header line shares the frame. Wrap long paths above the panes.
func (d *referencesDialog) layout(w, h int) (left, top, width, height int, header []string) {
	left, top = max(1, w/16)+1, max(1, h/10)+1
	width, height = w-2*left, h-2*top
	title := fmt.Sprintf(" References to %s · %d/%d ", d.refs.SymbolName, d.refs.CurrentIndex+1, len(d.labels))
	header = []string{title}
	path := d.relativePath()
	if path == "" || width < 4 || height < 2 {
		return
	}
	if gap := width - 3 - wrapTextWidth(title) - wrapTextWidth(path); gap >= 2 {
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

func (d *referencesDialog) move(key events.Key) {
	if !d.codeFocus {
		_, _, _, height, _ := d.layout(d.editor.screen.Size())
		i := d.refs.CurrentIndex
		switch key {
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
		d.selectReference(i)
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

func (d *referencesDialog) Draw(screen widgets.Screen) {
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
	index := d.refs.CurrentIndex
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
	help := " Tab code   Enter jump   q/Esc close "
	if d.codeFocus {
		help = " Tab/q/Esc list   Enter jump "
	}
	write(left+1, top+height, right, help, border)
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
	first := max(index-height+1, min(d.refs.FirstVisible, index))
	d.refs.FirstVisible = min(first, max(0, len(d.labels)-height))
	for row := 0; row < height; row++ {
		y := row + top
		if divider < right {
			screen.SetContent(divider, y, '│', nil, border)
		}
		i := d.refs.FirstVisible + row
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
		label := d.labels[i]
		// Keep the line number visible when the pane is narrow.
		for n := wrapTextWidth(label); n > listWidth-2 && len(label) > 0; {
			ch, size := utf8.DecodeRuneInString(label)
			label = label[size:]
			n -= wrapRuneWidth(ch)
		}
		write(left+2, y, divider, label, style)
	}
	if divider >= right {
		return
	}
	d.drawCode(divider+1, top, right-divider-1, height)
}

func (d *referencesDialog) drawCode(x, y, width, height int) {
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
		// Leave room between the scroll margins for the selected reference.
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
