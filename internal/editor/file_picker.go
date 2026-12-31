package editor

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"veda/internal/events"
	"veda/internal/fuzzysearch"
	"veda/internal/proxy"
	"veda/internal/widgets"
)

// The editor owns the walk so it can finish warming the cache after Enter or Esc.
type fileScan struct {
	directory, mode string
	cursor          string
	sortedFiles
}

// Only an active scan needs timestamps. The cache retains the ordered paths.
type sortedFiles struct {
	proxy.DirectoryListing
	mtimes []int64
}

func compareFile(aTime int64, aPath string, bTime int64, bPath string) int {
	if c := cmp.Compare(bTime, aTime); c != 0 {
		return c
	}
	return strings.Compare(aPath, bPath)
}

// Merge off the UI thread. Never mutate a snapshot still being drawn or searched.
func (old sortedFiles) merge(page proxy.DirectoryPage) sortedFiles {
	batch := slices.DeleteFunc(page.Files, func(file proxy.ScannedFile) bool {
		return shouldSkipFile(proxy.FileInfo{Type: "file", Path: file.Path})
	})
	if len(batch) == 0 {
		old.Root = page.Root
		return old
	}
	slices.SortFunc(batch, func(a, b proxy.ScannedFile) int {
		return compareFile(a.MtimeNS, a.Path, b.MtimeNS, b.Path)
	})

	n := len(old.Paths) + len(batch)
	result := sortedFiles{
		DirectoryListing: proxy.DirectoryListing{Root: page.Root, Paths: make([]string, n)},
		mtimes:           make([]int64, n),
	}
	i, j := 0, 0
	for _, file := range batch {
		for i < len(old.Paths) && compareFile(old.mtimes[i], old.Paths[i], file.MtimeNS, file.Path) < 0 {
			result.Paths[j], result.mtimes[j] = old.Paths[i], old.mtimes[i]
			i++
			j++
		}
		result.Paths[j], result.mtimes[j] = file.Path, file.MtimeNS
		j++
	}
	copy(result.Paths[j:], old.Paths[i:])
	copy(result.mtimes[j:], old.mtimes[i:])
	return result
}

func (s *fileScan) key() string { return s.directory + ":" + s.mode }

type filePicker struct {
	*FuzzyListOverlay
	editor    *Editor
	scan      *fileScan
	checked   int
	filtering bool
	err       error
}

func (e *Editor) ShowFuzzyListWidget() {
	width, height := e.screen.Size()
	w, h := width*4/5, height*7/10
	widget := widgets.NewFuzzyListWidget((width-w)/2, (height-h)/2, w, h, e.config.Theme)
	widget.SetDecorationMode(widgets.DecorationFileIcon)
	p := &filePicker{editor: e}
	p.FuzzyListOverlay = NewFuzzyListOverlay(widget, func(string) { p.resetFilter() }, nil)
	e.renderingState.SetOverlay(p)
	p.start("supported", false)
}

func (p *filePicker) start(mode string, refresh bool) {
	e := p.editor
	s := &fileScan{directory: e.workingDirectory, mode: mode}
	p.err = nil
	if refresh {
		delete(e.dirCache, s.key())
	}
	if cached, ok := e.dirCache[s.key()]; ok {
		s.DirectoryListing = cached
	} else if !refresh && e.fileScan != nil && e.fileScan.key() == s.key() {
		s = e.fileScan
	} else {
		e.fileScan = s
	}
	p.scan = s
	p.resetFilter()
	e.requestFilePage()
}

func (p *filePicker) HandleEvent(event interface{}) (bool, string) {
	if key, ok := event.(*events.KeyEvent); ok {
		switch key.Key {
		case events.KeyCtrlR:
			p.start(p.scan.mode, true)
			return false, ""
		case events.KeyTab:
			mode := "all"
			if p.scan.mode == "all" {
				mode = "supported"
			}
			p.start(mode, false)
			return false, ""
		case events.KeyEnter:
			if p.widget.GetSelectedRawLine() == "" {
				return false, ""
			}
		}
	}
	return p.FuzzyListOverlay.HandleEvent(event)
}

func (p *filePicker) open(result string) {
	path, split := strings.CutPrefix(result, "__SHIFT__\n")
	if split {
		p.editor.createRightmostWindow(nil)
	}
	p.editor.openFile(strings.TrimSuffix(p.scan.Root, "/") + "/" + path)
	if split {
		p.editor.recomputeWindowsLayout()
	}
}

func (e *Editor) requestFilePage() {
	s := e.fileScan
	if s == nil || e.scanPending {
		return
	}
	priority := ""
	if p, ok := e.renderingState.GetOverlay().(*filePicker); ok && p.scan == s {
		query := p.widget.GetBottomEditor().GetText()
		priority = query[:strings.LastIndexByte(query, '/')+1]
	}
	e.scanPending = true
	go func() {
		page, cursor, err := e.proxyManager.ScanDirectory(s.directory, s.mode, s.cursor, priority)
		merged := s.sortedFiles
		if err == nil {
			merged = merged.merge(page)
		}
		e.asyncEvents <- events.NewCustomEvent("file-picker", func() {
			e.scanPending = false
			if e.fileScan == s {
				e.acceptFilePage(s, merged, cursor, err)
			}
			e.requestFilePage()
		})
	}()
}

func (e *Editor) acceptFilePage(s *fileScan, merged sortedFiles, cursor string, err error) {
	if err == nil {
		s.sortedFiles = merged
		s.cursor = cursor
		if cursor == "" {
			e.dirCache[s.key()] = s.DirectoryListing
		}
	}
	if err != nil || cursor == "" {
		e.fileScan = nil
		s.mtimes = nil
	}
	if p, ok := e.renderingState.GetOverlay().(*filePicker); ok && p.scan == s {
		p.err = err
		if err != nil {
			e.ShowError("Directory listing failed: %v", err)
		}
		p.update()
	}
}

func (p *filePicker) resetFilter() {
	p.widget.ClearTop()
	p.checked = 0
	p.update()
}

// A new page can insert matches anywhere. Keep the last complete result visible
// while filtering the latest snapshot, coalescing updates if pages arrive faster.
func (p *filePicker) update() {
	paths := p.scan.Paths
	query := p.widget.GetBottomEditor().GetText()
	if query == "" {
		p.widget.SetMatches(paths)
	} else if !p.filtering && p.checked < len(paths) {
		if len(paths) <= 4096 {
			p.widget.SetMatches(fuzzysearch.Filter(paths, query))
			p.checked = len(paths)
		} else {
			p.filtering = true
			s := p.scan
			go func() {
				matches := fuzzysearch.Filter(paths, query)
				p.editor.asyncEvents <- events.NewCustomEvent("file-picker", func() {
					if p.editor.renderingState.GetOverlay() != p {
						return
					}
					p.filtering = false
					if p.scan == s && query == p.widget.GetBottomEditor().GetText() {
						p.widget.SetMatches(matches)
						p.checked = len(paths)
					}
					p.update()
				})
			}()
		}
	}

	status := "files"
	switch {
	case p.err != nil:
		status = "partial (Ctrl+R)"
	case p.editor.fileScan == p.scan:
		status = "scanning..."
	case p.filtering:
		status = "filtering..."
	case len(paths) == 0:
		status = "files found"
	}
	p.widget.SetTitle(fmt.Sprintf("Files (%s) - %d %s", p.scan.mode, len(paths), status))
}
