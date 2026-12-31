package editor

import (
	"fmt"
	"strings"
	"veda/internal/buffer"
	"veda/internal/proxy"
)

type referencesDialog struct {
	previewDialog
	refs *ReferencesBuffer
}

func (e *Editor) showReferences(refs *ReferencesBuffer) *referencesDialog {
	e.currentReferencesBuffer = refs
	e.lastActiveSpecialBuffer = referencesName
	d := &referencesDialog{refs: refs}
	d.help = " →/Tab code   Enter jump   q/Esc close "
	d.codeHelp = " Tab/q/Esc list   Enter jump "
	d.open(d, e, referenceLabels(refs), &refs.CurrentIndex, &refs.FirstVisible)
	return d
}

func (d *referencesDialog) heading() (string, string) {
	return fmt.Sprintf("References to %s · %d/%d", d.refs.SymbolName, d.refs.CurrentIndex+1, len(d.labels)), ""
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

func (d *referencesDialog) jump(_ string) {
	// Freeze the selection for g, even if gn/gp or another gr follows.
	saved := *d.refs
	if err := d.editor.jumpToReferenceLocation(saved.References[saved.CurrentIndex], &saved); err != nil {
		d.editor.ShowError("%v", err)
	}
}

func (d *referencesDialog) selectItem(index int) {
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

func (d *referencesDialog) setPreview(content string, changes *proxy.FileChanges, diagnostics []proxy.Diagnostic) {
	b := d.newPreview(content)
	b.GitChanges = changes
	b.Diagnostics = diagnostics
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
