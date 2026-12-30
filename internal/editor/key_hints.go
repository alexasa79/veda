package editor

import (
	"fmt"
	"veda/internal/commands"
	"veda/internal/widgets"
)

// getCommandDescriptions returns a map of command names to user-friendly descriptions
func (e *Editor) getCommandDescriptions() map[string]string {
	return map[string]string{
		// Movement commands
		"word-forward":                "next word",
		"word-backward":               "previous word",
		"word-forward-no-underscore":  "next word (underscore boundary)",
		"word-backward-no-underscore": "previous word (underscore boundary)",
		"beginning-of-line":           "beginning of line",
		"end-of-line":                 "end of line",
		"up":                          "move up",
		"down":                        "move down",
		"left":                        "move left",
		"right":                       "move right",
		"page-up":                     "page up",
		"page-down":                   "page down",
		"go-to-beginning":             "beginning of file",
		"go-to-end":                   "end of file",
		"move-lines-up":               "move lines up",
		"move-lines-down":             "move lines down",

		// Mode commands
		"enter-command-mode":     "command mode",
		"enter-search-mode":      "search mode",
		"enter-insert-mode":      "insert mode",
		"append-after-cursor":    "append after cursor",
		"append-at-end-of-line":  "append at end of line",
		"enter-visual-mode":      "visual mode",
		"enter-visual-line-mode": "visual line mode",
		"open-line-below":        "open line below",
		"open-line-above":        "open line above",
		"join-lines":             "join lines",
		"enter-cursor-mode":      "cursor mode",

		// Edit commands
		"delete-current-character": "delete character",
		"delete-to-end-of-line":    "delete to end of line",
		"change-to-end-of-line":    "change to end of line",
		"start-delete":             "delete (with motion)",
		"start-change":             "change (with motion)",
		"start-yank":               "yank (copy)",
		"paste-after":              "paste after",
		"paste-before":             "paste before",

		// Undo/Redo
		"undo":               "undo",
		"redo":               "redo",
		"repeat-last-change": "repeat last change",

		// LSP commands
		"go-to-definition":            "go to definition",
		"go-to-definition-new-window": "go to definition (new window)",
		"find-references":             "find references",
		"show-signature":              "show signature",
		"diagnostics":                 "show diagnostics",

		// File/Buffer commands
		"open-file":                 "open file",
		"reload-file":               "reload file",
		"switch-to-previous-buffer": "previous buffer",
		"new-buffer":                "new buffer",
		"show-project-changes":      "project changes",
		"review-prs":                "review PRs",
		"diff-current-buffer":       "toggle diff",

		// Search commands
		"find-next":                "find next",
		"find-previous":            "find previous",
		"clear-search":             "clear search",
		"clear-state":              "clear search and cursors",
		"search-word-under-cursor": "search word under cursor",

		// Symbol commands
		"list-project-symbols":  "project symbols",
		"list-document-symbols": "document symbols",

		// Navigation
		"go-back":                 "go back",
		"toggle-navigation-trail": "toggle navigation trail",
		"reset-navigation-trail":  "reset navigation trail",
		"next-item":               "next item",
		"previous-item":           "previous item",
		"jump-to-reference":       "jump to reference",

		// Git staging
		"toggle-stage-hunk": "toggle staging hunk",
		"toggle-stage-line": "toggle staging line",

		// Some weird comment
		// Git drop
		"drop-change-hunk": "drop hunk (revert)",
		"drop-change-line": "drop line (revert)",

		// Indentation
		"indent-line":         "indent line",
		"unindent-line":       "unindent line",
		"reindent-expression": "reindent expression",

		// Comments
		"toggle-comment": "toggle comment",

		// Character commands
		"find-character":       "find character",
		"till-character":       "till character",
		"start-find-character": "find character",
		"start-till-character": "till character",

		// Calculation
		"calculate-append":  "calculate and append",
		"calculate-replace": "calculate and replace",

		// Rewrap
		"rewrap-paragraph": "rewrap paragraph",

		// Window management commands
		"move-buffer-left":         "move buffer left",
		"move-buffer-right":        "move buffer right",
		"move-buffer-center":       "move buffer center",
		"toggle-window-fullscreen": "toggle fullscreen",
		"toggle-zen-mode":          "toggle zen mode",

		// Terminal
		"term":            "open terminal",
		"term-new-window": "open terminal (new window)",

		// Buffer management
		"q": "close buffer",

		// Window switching
		"window-next": "next window",
	}
}

// getCategoryDescriptions returns a map of partial key sequences to category descriptions
func (e *Editor) getCategoryDescriptions() map[string]string {
	return map[string]string{
		"space w": "window management",
	}
}

// showKeyHints displays the key hints popup for the current pending key sequence
func (e *Editor) showKeyHints() {
	// Only show hints in normal mode
	if e.mode != commands.NormalMode {
		e.keyHintsPopup.Hide()
		return
	}

	// Get pending keys from key mapper
	pendingKeys := e.keyMapper.GetPendingKeys()
	if len(pendingKeys) == 0 {
		e.keyHintsPopup.Hide()
		return
	}

	// Get available key hints
	commandDescs := e.getCommandDescriptions()
	// Ensure terminal commands have descriptions
	if _, ok := commandDescs["term"]; !ok {
		commandDescs["term"] = "open terminal"
	}
	if _, ok := commandDescs["term-new-window"]; !ok {
		commandDescs["term-new-window"] = "open terminal (new window)"
	}

	// Add descriptions for existing windows only
	numWindows := len(e.windows)
	if numWindows == 0 {
		numWindows = 1 // Single window mode
	}
	for i := 1; i <= numWindows && i <= 9; i++ {
		cmd := fmt.Sprintf("window-%d", i)
		commandDescs[cmd] = fmt.Sprintf("switch to window %d", i)
	}

	categoryDescs := e.getCategoryDescriptions()
	hints := widgets.GetAvailableKeyHints(e.keyMapper, pendingKeys, e.mode, commandDescs, categoryDescs)

	// Filter out hints for non-existent windows
	filteredHints := []widgets.KeyHint{}
	for _, hint := range hints {
		// Check if this is a window number key after "space"
		if len(pendingKeys) == 1 && pendingKeys[0].Rune == ' ' {
			// If the hint is a digit, check if it corresponds to an existing window
			if len(hint.Key) == 1 && hint.Key[0] >= '1' && hint.Key[0] <= '9' {
				windowNum := int(hint.Key[0] - '0')
				if windowNum > numWindows {
					continue // Skip this window hint
				}
			}
		}
		filteredHints = append(filteredHints, hint)
	}

	if len(filteredHints) == 0 {
		e.keyHintsPopup.Hide()
		return
	}

	// Position popup in top-right corner
	screenWidth, _ := e.screen.Size()
	popupX := screenWidth - 35 // Leave some margin from the right edge
	if popupX < 0 {
		popupX = 0
	}
	popupY := 1 // Just below the top edge

	e.keyHintsPopup.SetPosition(popupX, popupY)
	e.keyHintsPopup.SetHints(filteredHints)
	e.keyHintsPopup.Show()
}
