package editor

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"veda/internal/buffer"
	"veda/internal/commands"
	"veda/internal/events"
	"veda/internal/proxy"
)

const projectChangesName = "*Project Changes*"

// Keep file summaries for navigation and reload. Only the selected file needs a diff.
type projectFile struct {
	Path, Name, Status       string
	Staged                   bool
	Added, Deleted, Modified int
	FirstLine, Groups        int
}

type projectChanges struct {
	Files                      []projectFile
	CurrentIndex, FirstVisible int
}

type projectChangesDialog struct {
	previewDialog
	changes   *projectChanges
	afterLoad string
}

func (e *Editor) showProjectChanges(args []string) error {
	const op = "project-changes"
	if _, busy := e.asyncOperations[op]; busy {
		return nil
	}
	e.startAsyncOperation(op, "loading project changes")
	dir, pm, overlay := e.workingDirectory, e.proxyManager, e.renderingState.GetOverlay()
	go func() {
		changes, err := pm.GetProjectChanges(dir)
		list := &projectChanges{}
		for _, change := range changes {
			list.Files = append(list.Files, projectFileSummary(change))
		}
		e.Post(func(e *Editor) {
			e.endAsyncOperation(op)
			if dir != e.workingDirectory || overlay != e.renderingState.GetOverlay() {
				return
			}
			if err != nil {
				e.ShowError("Failed to get project changes: %v", err)
				return
			}
			// Refresh by path so inserting a file above the selection doesn't move it.
			var position *previewPosition
			if old, ok := overlay.(*projectChangesDialog); ok && len(list.Files) > 0 {
				list.CurrentIndex = min(old.changes.CurrentIndex, len(list.Files)-1)
				list.FirstVisible = old.changes.FirstVisible
				for i, file := range list.Files {
					if file.Path == old.path {
						list.CurrentIndex = i
						position = old.position()
						break
					}
				}
			}
			e.openChangesDialog(list, position)
		})
	}()
	return nil
}

func projectFileSummary(c proxy.ProjectChange) projectFile {
	f := projectFile{Path: c.File, Name: c.RelativePath, Status: c.Status, Staged: c.Staged,
		Added: c.AddedCount, Deleted: len(c.DeletedLines), Modified: len(c.ModifiedLines)}
	first := 0
	for _, numbers := range [][]int{c.AddedLines, c.DeletedLines, c.ModifiedLines} {
		if len(numbers) > 0 && (first == 0 || numbers[0] < first) {
			first = numbers[0]
		}
	}
	// Git's patch headers may combine nearby changes. Count contiguous runs
	// instead. Removed lines in one run all share a single anchor.
	for _, lines := range [][]int{c.AddedLines, c.ModifiedLines} {
		for i, line := range lines {
			if i == 0 || line > lines[i-1]+1 {
				f.Groups++
			}
		}
	}
	for i, line := range c.DeletedLines {
		if i == 0 || line != c.DeletedLines[i-1] {
			f.Groups++
		}
	}
	if f.Status == "A" && f.Added > 0 {
		f.Groups = 1
	}
	f.FirstLine = max(0, first-1)
	return f
}

func (e *Editor) openChangesDialog(list *projectChanges, position *previewPosition) *projectChangesDialog {
	e.projectChanges, e.lastActiveSpecialBuffer = list, projectChangesName
	d := &projectChangesDialog{changes: list}
	d.help = " Enter diff   sc file   Tab preview   Ctrl+R refresh   q close "
	d.codeHelp = " Enter diff   sc file   gn/gp change   f find   Tab list "
	labels := make([]string, len(list.Files))
	for i, f := range list.Files {
		labels[i] = filepath.Base(f.Name)
	}
	d.open(d, e, labels, &list.CurrentIndex, &list.FirstVisible)
	d.restorePosition(position)
	return d
}

func (d *projectChangesDialog) heading() (string, string) {
	project, file := d.changeProgress()
	if file == "" {
		return "Project Changes", ""
	}
	return "Project Changes " + project, "File Changes " + file
}

func (d *projectChangesDialog) changeProgress() (string, string) {
	if d.preview == nil {
		return "", ""
	}
	b := d.preview.CurrentBuffer()
	row := b.CursorIterator.LineNumber()
	// The header and status bar render before drawCode restores the cursor.
	if d.restore != nil {
		row = d.restore.CursorLine
	}
	return d.changes.progress(b, row)
}

func (list *projectChanges) progress(b *buffer.Buffer, row int) (project, file string) {
	starts := b.DiffHunkStarts()
	if len(starts) == 0 {
		return "", ""
	}
	current := sort.Search(len(starts), func(i int) bool { return starts[i] > row+1 })
	current = max(1, current)
	before, total := 0, len(starts)
	for i := range list.Files {
		if i == list.CurrentIndex {
			continue
		}
		n := list.Files[i].Groups
		total += n
		if i < list.CurrentIndex {
			before += n
		}
	}
	return fmt.Sprintf("%d/%d", before+current, total), fmt.Sprintf("%d/%d", current, len(starts))
}

func (e *Editor) projectChangesStatus() string {
	list := e.projectChanges
	var project, file string
	if d, ok := e.renderingState.GetOverlay().(*projectChangesDialog); ok {
		project, file = d.changeProgress()
	} else if b := e.CurrentBuffer(); e.isDiffBuffer(b) {
		path := list.Files[list.CurrentIndex].Path
		if absoluteReferencePath(b.RealPath) == path || normalizeDiffPath(b.FilePath) == "*deleted:"+path {
			project, file = list.progress(b, b.CursorIterator.LineNumber())
		}
	}
	if file != "" {
		return fmt.Sprintf(" project changes %s  file changes %s ", project, file)
	}
	return fmt.Sprintf(" files %d/%d ", list.CurrentIndex+1, len(list.Files))
}

func (f projectFile) summary() string {
	status := f.Status
	if f.Staged {
		status += "✓"
	}
	text := fmt.Sprintf("%s  +%d -%d", status, f.Added, f.Deleted)
	if f.Modified > 0 {
		text += fmt.Sprintf(" ≋%d", f.Modified)
	}
	return text
}

func (d *projectChangesDialog) selectItem(index int) {
	list := d.changes
	if len(list.Files) == 0 {
		d.message = "No changes found."
		d.help = " Ctrl+R refresh   q close "
		return
	}
	list.CurrentIndex = max(0, min(index, len(list.Files)-1))
	file := list.Files[list.CurrentIndex]
	if d.path == file.Path {
		return
	}
	d.summary = file.summary()
	d.path, d.message, d.preview, d.restore = file.Path, "Loading…", nil, nil
	d.loadPreview()
}

// Coalesce list movement while a remote file is loading. Only the latest
// selection gets a preview, even if several arrow keys were pressed.
func (d *projectChangesDialog) loadPreview() {
	e := d.editor
	op := fmt.Sprintf("project-preview-%p", d)
	if _, busy := e.asyncOperations[op]; busy {
		return
	}
	file := d.changes.Files[d.changes.CurrentIndex]
	var content *string
	if b := e.openReferenceBuffer(file.Path); b != nil && file.Status != "D" {
		text := b.Rope.String()
		content = &text
	}
	e.startAsyncOperation(op, "loading diff")
	go func() {
		diff, err := e.projectDiff(file, content)
		e.Post(func(e *Editor) {
			e.endAsyncOperation(op)
			if e.renderingState.GetOverlay() != d {
				return
			}
			if d.path != file.Path {
				d.loadPreview()
				return
			}
			if err != nil {
				d.message = fmt.Sprintf("Cannot preview %s: %v", file.Name, err)
				return
			}
			d.setUnifiedDiff(diff)
			// The displayed alignment includes unsaved edits in open buffers.
			d.changes.Files[d.changes.CurrentIndex].Groups = len(d.preview.CurrentBuffer().DiffHunkStarts())
			if d.afterLoad != "" {
				e.renderingState.CompleteOverlay(d.afterLoad)
			}
		})
	}()
}

func (e *Editor) projectDiff(file projectFile, openContent *string) (*buffer.DiffResult, error) {
	var head, current string
	var err error
	if file.Status != "A" {
		head, err = e.proxyManager.GetGitFileVersion(file.Path, "HEAD")
		if err != nil {
			return nil, err
		}
	}
	if openContent != nil {
		current = *openContent
	} else if file.Status != "D" {
		f, err := e.proxyManager.GetFile(file.Path, false)
		if err != nil {
			return nil, err
		}
		current = f.Content
	}
	if strings.ContainsRune(current, 0) || strings.ContainsRune(head, 0) {
		return nil, fmt.Errorf("binary file")
	}
	return e.computeDiffViaProxy(head, current), nil
}

func (d *projectChangesDialog) HandleEvent(event interface{}) (bool, string) {
	ev, ok := event.(*events.KeyEvent)
	if !ok || d.editor.mode == commands.CommandMode {
		return d.previewDialog.HandleEvent(event)
	}
	d.afterLoad = ""
	if ev.Key == events.KeyCtrlR {
		d.pending = 0
		_ = d.editor.showProjectChanges(nil)
		return false, ""
	}
	if ev.Key == events.KeyEnter {
		d.pending = 0
		return d.openSelection("jump")
	}
	if ev.Key == events.KeyRune {
		p := d.preview
		switch {
		case d.pending == 'f':
			d.pending = 0
			if p != nil && p.screen != nil {
				_ = p.findCharacter([]string{string(ev.Rune)})
				p.scroll()
			}
			return false, ""
		case d.pending == 's' && ev.Rune == 'c':
			d.pending = 0
			return d.openSelection("file")
		case d.pending == 'g' && (ev.Rune == 'n' || ev.Rune == 'p'):
			d.pending = 0
			if p != nil && p.screen != nil {
				if ev.Rune == 'n' {
					_ = p.nextGitChange()
				} else {
					_ = p.previousGitChange()
				}
			}
			return false, ""
		case ev.Rune == 's' || (ev.Rune == 'f' && d.codeFocus):
			d.pending = ev.Rune
			return false, ""
		}
	}
	return d.previewDialog.HandleEvent(event)
}

func (d *projectChangesDialog) openSelection(action string) (bool, string) {
	if len(d.labels) == 0 {
		return false, ""
	}
	if action == "file" && d.changes.Files[d.changes.CurrentIndex].Status == "D" {
		d.editor.ShowInfo("File was deleted: %s", d.path)
		return false, ""
	}
	if d.preview == nil {
		d.afterLoad = action
		return false, ""
	}
	return true, action
}

// Outside the dialog, gn/gp continue through the working files in list order.
func (e *Editor) moveProjectChange(step int) error {
	list := e.projectChanges
	n := len(list.Files)
	for i := 1; i <= n; i++ {
		index := (list.CurrentIndex + step*i + n) % n
		file := list.Files[index]
		if file.Status == "D" {
			continue
		}
		list.CurrentIndex = index
		e.openFile(file.Path)
		if e.CurrentBuffer().FilePath == file.Path {
			e.goToLine(file.FirstLine)
		}
		return nil
	}
	return fmt.Errorf("no working files to navigate")
}
