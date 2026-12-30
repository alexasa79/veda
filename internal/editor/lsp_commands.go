package editor

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"veda/internal/buffer"
	"veda/internal/events"
	"veda/internal/proxy"
)

const referencesName = "*References:*"

func (e *Editor) findReferences(args []string) error {
	path, line, column, err := e.getLSPTargetForBuffer(e.CurrentBuffer())
	if err != nil {
		return err
	}
	locations, err := e.proxyManager.FindReferences(path, line, column, true)
	if err != nil {
		return err
	}
	if len(locations) == 0 {
		e.ShowTransientInfo("No references found")
		return nil
	}
	refs := &ReferencesBuffer{
		References: locations, SourceFile: path, SourceLine: line, SourceChar: column,
		SymbolName: e.getSymbolAtCursor(),
	}
	refs.CurrentIndex = refs.firstOther()
	e.showReferences(refs)
	return nil
}

func referencePath(source, uri string) string {
	path := strings.TrimPrefix(uri, "file://")
	if decoded, err := url.PathUnescape(path); err == nil {
		path = decoded
	}
	if host, _, remote := parsePathComponents(source); remote {
		return host + ":" + path
	}
	return path
}

func absoluteReferencePath(path string) string {
	if _, _, remote := parsePathComponents(path); remote || filepath.IsAbs(path) {
		return path
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

// LSP paths are absolute even when vd was started with a relative path.
func (e *Editor) openReferenceBuffer(path string) *buffer.Buffer {
	if buf := e.CurrentBuffer(); buf != nil && buf.FilePath == path && !e.isDiffBuffer(buf) {
		return buf
	}
	if buf := e.buffers[path]; buf != nil && !e.isDiffBuffer(buf) {
		return buf
	}
	for _, buf := range e.buffers {
		if buf.HasFile() && !e.isDiffBuffer(buf) && absoluteReferencePath(buf.RealPath) == path {
			return buf
		}
	}
	return nil
}

// Keep LSP order and skip only the occurrence under the cursor.
func (r *ReferencesBuffer) firstOther() int {
	source := absoluteReferencePath(r.SourceFile)
	for i, loc := range r.References {
		path := referencePath(r.SourceFile, loc.URI)
		start, end := loc.Range.Start, loc.Range.End
		if (path != source && path != r.SourceFile) || start.Line != r.SourceLine ||
			r.SourceChar < start.Character || r.SourceChar >= end.Character {
			return i
		}
	}
	return 0
}

// getSymbolAtCursor tries to extract the symbol name at the current cursor position
func (e *Editor) getSymbolAtCursor() string {
	line := e.CurrentBuffer().CursorIterator.Line()
	x := e.CurrentBuffer().CursorX

	// Simple word extraction - find word boundaries
	start := x
	end := x

	// Move start backwards to beginning of word
	for start > 0 && isWordChar(rune(line[start-1])) {
		start--
	}

	// Move end forwards to end of word
	for end < len(line) && isWordChar(rune(line[end])) {
		end++
	}

	if start < end {
		return line[start:end]
	}
	return ""
}

// nextReference jumps to the next reference in the current references buffer
func (e *Editor) nextReference(args []string) error {
	if e.currentReferencesBuffer == nil || len(e.currentReferencesBuffer.References) == 0 {
		return fmt.Errorf("no references to navigate")
	}

	refs := e.currentReferencesBuffer
	refs.CurrentIndex++
	if refs.CurrentIndex >= len(refs.References) {
		refs.CurrentIndex = 0 // Wrap around
	}

	return e.jumpToLocation(refs.References[refs.CurrentIndex])
}

// previousReference jumps to the previous reference in the current references buffer
func (e *Editor) previousReference(args []string) error {
	if e.currentReferencesBuffer == nil || len(e.currentReferencesBuffer.References) == 0 {
		return fmt.Errorf("no references to navigate")
	}

	refs := e.currentReferencesBuffer
	refs.CurrentIndex--
	if refs.CurrentIndex < 0 {
		refs.CurrentIndex = len(refs.References) - 1 // Wrap around
	}

	return e.jumpToLocation(refs.References[refs.CurrentIndex])
}

// jumpToLocation jumps to a specific reference location
func (e *Editor) jumpToLocation(location proxy.Location) error {
	return e.jumpToReferenceLocation(location, nil)
}

func (e *Editor) jumpToReferenceLocation(location proxy.Location, reopen *ReferencesBuffer) error {
	// Parse the file URI
	if !strings.HasPrefix(location.URI, "file://") {
		return fmt.Errorf("unsupported URI scheme: %s", location.URI)
	}

	source := ""
	if e.currentReferencesBuffer != nil {
		source = e.currentReferencesBuffer.SourceFile
	}
	filePath := referencePath(source, location.URI)

	e.recordNavigation("", reopen, nil)

	if buf := e.openReferenceBuffer(filePath); buf != nil {
		if buf != e.CurrentBuffer() {
			e.switchToBuffer(buf)
		}
	} else {
		e.openFile(filePath)
	}

	// Jump to the location
	targetLine := location.Range.Start.Line
	e.CurrentBuffer().CursorX = location.Range.Start.Character

	// Create iterator at the target line directly
	e.CurrentBuffer().CursorIterator = buffer.NewBufferIteratorAtLine(e.CurrentBuffer(), targetLine)

	// Ensure cursor X is within bounds
	currentLine := e.CurrentBuffer().CursorIterator.Line()
	if e.CurrentBuffer().CursorX > len(currentLine) {
		e.CurrentBuffer().CursorX = len(currentLine)
		if e.CurrentBuffer().CursorX > 0 {
			e.CurrentBuffer().CursorX-- // Don't go past last character in normal mode
		}
	}

	// Position the reference at the center of the screen
	e.scrollToCenter()

	// Update window's cached state to match buffer
	if e.activeWindow >= 0 && e.activeWindow < len(e.windows) {
		win := e.windows[e.activeWindow]
		if win != nil && win.Buffer == e.CurrentBuffer() {
			win.ViewLine = e.CurrentBuffer().ViewIterator.LineNumber()
			win.CursorLine = e.CurrentBuffer().CursorIterator.LineNumber()
			win.CursorX = e.CurrentBuffer().CursorX
		}
	}

	// Wake main loop to render the jump
	e.asyncEvents <- events.NewCustomEvent("render", nil)

	return nil
}

// Refresh the active list after editing a file with a known occurrence.
func (e *Editor) refreshReferencesInBackground() {
	refs := e.currentReferencesBuffer
	if refs == nil || len(refs.References) == 0 || e.proxyManager == nil {
		return
	}
	path := e.CurrentBuffer().RealPath
	if path == "" {
		return
	}
	affected := path == refs.SourceFile
	path = absoluteReferencePath(path)
	for _, loc := range refs.References {
		if referencePath(refs.SourceFile, loc.URI) == path {
			affected = true
			break
		}
	}
	if !affected {
		return
	}
	pm := e.proxyManager
	go func() {
		locations, err := pm.FindReferences(refs.SourceFile, refs.SourceLine, refs.SourceChar, true)
		if err != nil {
			LL.Debug("refreshReferencesInBackground: LSP query failed: %v", err)
			return
		}
		e.Post(func(e *Editor) {
			if e.currentReferencesBuffer == refs {
				e.updateReferenceLocations(locations)
			}
		})
	}()
}

func (e *Editor) updateReferenceLocations(locations []proxy.Location) {
	refs := e.currentReferencesBuffer
	refs.References = locations
	refs.CurrentIndex = min(refs.CurrentIndex, len(locations)-1)
	// A command can edit the underlying file while references are visible.
	// Rebuild the labels and preview together with the refreshed locations.
	if d, ok := e.renderingState.GetOverlay().(*referencesDialog); ok {
		if len(locations) == 0 {
			e.renderingState.ClearOverlay()
			e.ShowTransientInfo("No references found")
			return
		}
		e.showReferences(refs).codeFocus = d.codeFocus
	}
}
