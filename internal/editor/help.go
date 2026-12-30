package editor

import (
	"strings"
	"veda/internal/buffer"
)

// showHelp creates a buffer with all available commands and their descriptions
func (e *Editor) showHelp(args []string) error {
	// Create help content
	var helpText strings.Builder

	helpText.WriteString("=== Veda Editor Help ===\n\n")
	helpText.WriteString("Veda is a terminal-based text editor with vim-like features.\n\n")

	// Mode information
	helpText.WriteString("== Modes ==\n")
	helpText.WriteString("Normal Mode  - Default mode for navigation and commands (ESC to enter)\n")
	helpText.WriteString("Insert Mode  - Mode for inserting text (i to enter)\n")
	helpText.WriteString("Visual Mode  - Mode for selecting text (v to enter)\n")
	helpText.WriteString("Command Mode - Mode for executing commands (: to enter)\n")
	helpText.WriteString("Cursor Mode  - Mode for adding multiple cursors (m to enter)\n\n")
	helpText.WriteString("Terminal Mode - Terminal input mode for PTY buffers (ESC to return to Normal)\n\n")

	// Key bindings by category
	helpText.WriteString("== Key Bindings ==\n\n")

	helpText.WriteString("= Movement (Normal Mode) =\n")
	helpText.WriteString("↑/↓/←/→      - Move cursor up/down/left/right\n")
	helpText.WriteString("h/j/k/l      - Move cursor left/down/up/right (vim-style)\n")
	helpText.WriteString("w            - Move forward by word\n")
	helpText.WriteString("b            - Move backward by word\n")
	helpText.WriteString("f<char>      - Find next occurrence of character on current line\n")
	helpText.WriteString("t<char>      - Move to character before next occurrence of character\n")
	helpText.WriteString("0 or Home    - Move to beginning of line\n")
	helpText.WriteString("$ or End     - Move to end of line\n")
	helpText.WriteString("gg           - Go to beginning of file\n")
	helpText.WriteString("G            - Go to end of file\n")
	helpText.WriteString("PageUp       - Move up one page\n")
	helpText.WriteString("PageDown     - Move down one page\n\n")

	helpText.WriteString("= Editing =\n")
	helpText.WriteString("i            - Enter insert mode\n")
	helpText.WriteString("o            - Open new line below and enter insert mode\n")
	helpText.WriteString("O            - Open new line above and enter insert mode\n")
	helpText.WriteString("Ctrl+O       - From insert mode: execute one normal mode command\n")
	helpText.WriteString("x            - Delete character under cursor\n")
	helpText.WriteString("D            - Delete from cursor to end of line\n")
	helpText.WriteString("d<motion>    - Delete with motion (e.g., dw = delete word, dd = delete line)\n")
	helpText.WriteString("c<motion>    - Change with motion (e.g., cw = change word, cc = change line)\n")
	helpText.WriteString("y<motion>    - Yank with motion (e.g., yw = yank word, yy = yank line)\n")
	helpText.WriteString("p            - Paste after cursor/line\n")
	helpText.WriteString("P            - Paste before cursor/line\n")
	helpText.WriteString("u            - Undo last change\n")
	helpText.WriteString("U            - Redo undone change\n")
	helpText.WriteString(".            - Repeat last change\n")
	helpText.WriteString("v            - Enter visual mode for character selection\n")
	helpText.WriteString("V            - Enter visual line mode for line selection\n")
	helpText.WriteString("J            - Join current line with next line\n")
	helpText.WriteString("Alt+Q        - Rewrap paragraph or Markdown table (repeat for rulers)\n")
	helpText.WriteString("Outside insert mode, Markdown tables align and wrap cells to fit the window.\n")
	helpText.WriteString("               Tables may start with a separator, without a header.\n")
	helpText.WriteString("               Alt+Q marks wrapped rows with a trailing backslash, hidden in normal mode.\n")
	helpText.WriteString("               Words, links and inline code stay whole; they may exceed a ruler.\n")
	helpText.WriteString("Alt+S        - Spell check paragraph or selection (uses Ollama)\n")
	helpText.WriteString("Ctrl+/       - Toggle line comment at indentation (language-aware; prefix count for N lines)\n")
	helpText.WriteString(">>           - Indent current line (also works in VISUAL to indent selection)\n")
	helpText.WriteString("<<           - Unindent current line (also works in VISUAL to unindent selection)\n")
	helpText.WriteString("==           - Reindent current line based on context\n")
	helpText.WriteString("=            - Reindent current expression/block; repeat cycles width\n")
	helpText.WriteString("m            - Enter cursor mode for multiple cursors\n\n")

	helpText.WriteString("= Registers =\n")
	helpText.WriteString("'           - Registers prefix in Normal mode\n")
	helpText.WriteString("'d p/P      - Paste from delete register before/after (deletes are saved to 'd)\n")
	helpText.WriteString("'<X> y      - Yank into register X (e.g., 'ay)\n")
	helpText.WriteString("'0          - System clipboard (use with '0p / '0y)\n\n")

	helpText.WriteString("= Cursor Mode =\n")
	helpText.WriteString("Enter        - Add virtual cursor at current position and move down\n")
	helpText.WriteString("m or ESC     - Exit cursor mode\n")
	helpText.WriteString("Movement keys work normally (only primary cursor moves)\n")
	helpText.WriteString("Any editing command exits cursor mode\n")
	helpText.WriteString("Alt+A        - Align all cursors to rightmost position (adds spaces)\n\n")

	helpText.WriteString("= Search =\n")
	helpText.WriteString("/            - Enter search mode (forward)\n")
	helpText.WriteString("?            - Enter search mode (backward; n=forward, N=backward)\n")
	helpText.WriteString("*            - Search for word under cursor\n")
	helpText.WriteString("n            - Find next occurrence\n")
	helpText.WriteString("N            - Find previous occurrence\n")
	helpText.WriteString("ESC          - Clear search and virtual cursors\n\n")

	helpText.WriteString("= File Operations =\n")
	helpText.WriteString("Space s f    - Open file browser\n")
	helpText.WriteString("Ctrl+R       - Reload current file from disk or refresh Project Changes\n")
	helpText.WriteString(":reload      - Load the rebuilt vd executable, preserving this session\n")
	helpText.WriteString("s c          - Toggle diff against HEAD / editable working file at the corresponding line\n")
	helpText.WriteString("Space t      - Open terminal buffer (:term)\n")
	helpText.WriteString("  (Enter opens in current window; Shift+Enter opens in a new split)\n")
	helpText.WriteString("Space Space  - Show buffers (cursor on previous)\n")
	helpText.WriteString("  (Enter switches in current window; Shift+Enter opens buffer in a new split)\n")
	helpText.WriteString("Space x      - Close current buffer\n\n")

	helpText.WriteString("= Info =\n")
	helpText.WriteString("Ctrl+G       - Show current file info (temporary banner)\n")
	helpText.WriteString("Ctrl+L       - Redraw the entire screen\n\n")

	helpText.WriteString("= Windows =\n")
	helpText.WriteString("Space v      - Vertical split (new empty buffer on right)\n")
	helpText.WriteString("Space 1..9   - Switch to window N (1-based)\n")
	helpText.WriteString("Space o      - Switch to last window\n")
	helpText.WriteString("Space tab    - Switch to next window\n")
	helpText.WriteString("Space w left - Move buffer to left window\n")
	helpText.WriteString("Space w right - Move buffer to right window\n")
	helpText.WriteString("Space w c    - Move buffer to center window\n")
	helpText.WriteString("Space w x    - Close current window\n")
	helpText.WriteString("Space w f    - Toggle fullscreen for active window\n")
	helpText.WriteString("Space w z    - Toggle zen mode (center active window)\n")
	helpText.WriteString("Ctrl+M       - Toggle zen mode (hide other windows)\n\n")

	helpText.WriteString("= Code Navigation =\n")
	helpText.WriteString("gd           - Go to definition (requires LSP)\n")
	helpText.WriteString("g d          - Go to definition (current window)\n")
	helpText.WriteString("g Space d    - Go to definition (new split)\n")
	helpText.WriteString("g,           - Go back to previous location\n")
	helpText.WriteString("gs           - Show signature help\n")
	helpText.WriteString("gr           - Find all references to symbol under cursor\n")
	helpText.WriteString("ge           - Show project diagnostics/errors\n")
	helpText.WriteString("gt           - Show git changes in project\n")
	helpText.WriteString("s p          - Toggle global HEAD change preview (80 columns, grows into unused space)\n")
	helpText.WriteString("s t          - Show or hide gd callsites. Recording starts on first use and continues while hidden.\n")
	helpText.WriteString("s T          - Clear the trail and keep g, history.\n")
	helpText.WriteString("g b b        - Show git blame for current line\n")
	helpText.WriteString("g b s        - Show git commit for current line in current window\n")
	helpText.WriteString("g b S        - Show git commit for current line in new window\n")
	helpText.WriteString("gn           - Go to next reference (when references are found)\n")
	helpText.WriteString("gp           - Go to previous reference (when references are found)\n")
	helpText.WriteString("s w          - List project symbols\n")
	helpText.WriteString("  (Enter opens in current window; Shift+Enter opens in a new split)\n")
	helpText.WriteString("s d          - List document symbols\n\n")

	helpText.WriteString("= Calculator =\n")
	helpText.WriteString("- -          - Calculate expression and append result (e.g., 2+2 → 4)\n")
	helpText.WriteString("- =          - Calculate expression and replace with result\n")
	helpText.WriteString("Ctrl+E       - Calculate and append result (normal or insert mode)\n")
	helpText.WriteString("Ctrl+Q       - Calculate and replace with result (normal or insert mode)\n")
	helpText.WriteString("Ctrl+O - -   - Use from insert mode to calculate without leaving insert\n")
	helpText.WriteString("Ctrl+O - =   - Use from insert mode to replace without leaving insert\n")
	helpText.WriteString("Supports: +, -, *, /, ** (power), parentheses\n")
	helpText.WriteString("Number formats: decimal, 0xFF (hex), 0o77 (octal), 0b1010 (binary)\n")
	helpText.WriteString("Unit suffixes: k (10^3), m (10^6), g/b (10^9), t (10^12)\n")
	helpText.WriteString("Binary units: ki/kib (2^10), mi/mib (2^20), gi/gib (2^30), ti/tib (2^40), pi/pib (2^50), ei/eib (2^60)\n\n")

	helpText.WriteString("= References Buffer =\n")
	helpText.WriteString("Enter        - Jump to reference under cursor\n")
	helpText.WriteString("gn/gp        - Navigate through all references\n\n")

	helpText.WriteString("= Visual Mode =\n")
	helpText.WriteString("v            - Enter character visual mode\n")
	helpText.WriteString("V            - Enter line visual mode\n")
	helpText.WriteString("Shift+↑/↓/←/→ - Start selection and extend it (enters visual mode)\n")
	helpText.WriteString("ESC          - Exit visual mode\n")
	helpText.WriteString("d or x       - Delete selected text\n")
	helpText.WriteString("y            - Yank (copy) selected text to clipboard\n")
	helpText.WriteString("c            - Change selected text (delete and enter insert mode)\n")
	helpText.WriteString(">> / <<      - Indent/Unindent all selected lines\n")
	helpText.WriteString("All movement keys work in visual mode\n\n")

	helpText.WriteString("= Insert Mode =\n")
	helpText.WriteString("ESC          - Exit insert mode\n")
	helpText.WriteString("Enter        - Insert newline\n")
	helpText.WriteString("Tab          - Insert indentation (spaces or tab based on settings)\n")
	helpText.WriteString("Backspace    - Delete character before cursor (deletes one indent chunk in leading whitespace)\n")
	helpText.WriteString("Delete       - Delete character under cursor\n")
	helpText.WriteString("↑/↓/←/→      - Move cursor\n")
	helpText.WriteString("Home/End     - Move to beginning/end of line\n")
	helpText.WriteString("Alt+←/→      - Move cursor by word\n")
	helpText.WriteString("Alt+Backspace - Delete word before cursor\n")
	helpText.WriteString("Alt+Delete   - Delete word after cursor\n")
	helpText.WriteString("Ctrl+Space   - Show completion menu\n\n")

	helpText.WriteString("= Completion Menu =\n")
	helpText.WriteString("↑/↓          - Navigate through completion items\n")
	helpText.WriteString("Enter        - Accept selected completion\n")
	helpText.WriteString("ESC          - Close completion menu\n")
	helpText.WriteString("Typing       - Filters suggestions\n")
	helpText.WriteString("Space/Tab    - Close menu (no accept)\n")
	helpText.WriteString("Punctuation  - Close menu\n")
	helpText.WriteString("←/→/Home/End - Close menu and move cursor\n\n")

	helpText.WriteString("== Command Mode Commands ==\n")
	helpText.WriteString(":q           - Close current buffer (quits if last buffer)\n")
	helpText.WriteString(":q!          - Force quit (same as :Q)\n")
	helpText.WriteString(":Q or :Quit  - Quit the editor\n")
	helpText.WriteString(":w [filename] - Write current file (optionally to new filename)\n")
	helpText.WriteString(":wq [filename] - Write file and close buffer (optionally to new filename)\n")
	helpText.WriteString(":e <path>    - Edit file or directory\n")
	helpText.WriteString(":cd <path>   - Change working directory\n")
	helpText.WriteString(":help        - Show this help\n")
	helpText.WriteString(":term [cmd]  - Open a terminal (local or remote based on working dir)\n")
	helpText.WriteString(":help-keys   - Show all key bindings\n")
	helpText.WriteString(":diagnostics - Show project diagnostics/errors\n")
	helpText.WriteString(":show-project-changes - Show all git changes in project and initialized submodules\n")
	helpText.WriteString(":toggle-change-preview - Toggle floating preview of old changed/deleted code\n")
	helpText.WriteString(":toggle-navigation-trail - Show up to 10 rows (first, ..., last 8 on overflow)\n")
	helpText.WriteString(":reset-navigation-trail  - Clear displayed callsites without changing back history\n")
	helpText.WriteString(":review-prs (s P) - List open PRs requesting your review or assigned to you\n")
	helpText.WriteString("vd -p [directory] (or --prs) - Start with the PR list instead of the file picker\n")
	helpText.WriteString(":review-pr [number or URL] - Review a PR; prompts when omitted\n")
	helpText.WriteString("Opening a PR checks it out in the current project and updates nested submodules. Save buffers and commit or move local changes first. The branch remains checked out on exit.\n")
	helpText.WriteString("PR navigation uses checked-out files. Maintain compile_commands.json and build artifacts outside Veda.\n")
	helpText.WriteString("PR review: Enter follows PR and Diff links; Refresh reloads metadata. Both diff panes are read-only. Requires gh auth login on the project host.\n")
	helpText.WriteString(":theme [name] - Switch theme (monokai, dracula, nord, onedark, tender, koda, tokyonight, vscode)\n")
	helpText.WriteString(":spellcheck  - Check spelling/punctuation using Ollama (paragraph or selection)\n\n")
	helpText.WriteString(":reg         - Show register contents (includes '0: system clipboard)\n")
	helpText.WriteString(":regcopy <src> <dst> - Copy between registers (use '0 for system clipboard)\n\n")

	helpText.WriteString("== Configuration ==\n")
	helpText.WriteString(":indent=spaces:<n>        - Set indentation to N spaces (e.g. indent=spaces:4)\n")
	helpText.WriteString(":indent=tabs:<n>          - Set indentation to tabs with display width N\n")
	helpText.WriteString(":expandtab=true/false     - Use spaces instead of tabs\n")
	helpText.WriteString(":tabstop=<n> or :ts=<n>  - Set tab width\n")
	helpText.WriteString(":log=<level>              - Set log level (info, debug, trace)\n")
	helpText.WriteString(":rulers=<n>,<n>,...       - Set vertical ruler positions (e.g. rulers=78,80,100,120)\n\n")

	helpText.WriteString("== Tips ==\n")
	helpText.WriteString("- Press TAB in command mode for completion\n")
	helpText.WriteString("- Use HOST:PATH format to open remote files (e.g., server:/path/to/file)\n")
	helpText.WriteString("- The editor automatically detects file types and provides syntax highlighting\n")
	helpText.WriteString("- .h headers use C++ highlighting when their contents contain C++ constructs; otherwise C\n")
	helpText.WriteString("- CSV files are shown as aligned columns with a bold, tinted header outside Insert mode; Insert mode shows the raw CSV\n")
	helpText.WriteString("- Auto-pairs are enabled for (), [], {}, \"\", '', ``\n")

	// Save current buffer state
	e.saveCurrentBufferState()

	// Check if help buffer already exists
	helpBufferName := "*Help*"
	if buf, exists := e.buffers[helpBufferName]; exists {
		// Update existing buffer's content
		buf.Rope = buffer.NewRopeFromString(helpText.String())
		buf.CursorX = 0
		buf.ViewIterator = buffer.NewBufferIterator(buf)
		buf.CursorIterator = buffer.NewBufferIterator(buf)
		e.switchToBuffer(buf)
	} else {
		// Create new buffer
		newBuffer := buffer.NewBuffer(helpText.String(), helpBufferName, helpBufferName, e.config.DefaultIndentType, e.config.DefaultIndentWidth)
		newBuffer.IsInternal = true
		newBuffer.RealPath = ""
		e.buffers[helpBufferName] = newBuffer
		e.bufferOrder = append(e.bufferOrder, helpBufferName)
		e.switchToBuffer(newBuffer)
	}

	// Position at the top of the help
	e.CurrentBuffer().CursorIterator = buffer.NewBufferIterator(e.CurrentBuffer())
	e.CurrentBuffer().ViewIterator = buffer.NewBufferIterator(e.CurrentBuffer())
	e.CurrentBuffer().CursorX = 0

	return nil
}
