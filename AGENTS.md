# Veda, terminal based editor

This file provides guidance to AI agents when working with code in this repository.

## Rules for AI agents
- Make your code as simple as possible. Oversimplifying is better than
  overcomplicating.
- Keep your explanations simple. Speak in plain language. Give examples.
- Keep your answers short and to the point.
- Do not commit the code to git without explicit request.
- Run `make test` after the last change to code, tests, or build inputs. Reuse
  a verified passing result for that same revision, even across sessions.
  Do not rerun the suite just to commit or push. If you cannot verify a
  passing result for the code being committed, run `make test` before committing.
- Keep each regression test and its fix in the same commit. Never commit a
  revision with a known failing test.
- Do not make changes to the code without explicit request.
- For safety guards, prefer asserting the condition cannot happen using utils.Assert instead of adding alternate code paths.
- Invariants are checked by a single, quick runInvariants function on every command; it covers the global always-true set for the active window/buffer, and any additional invariant checks should be dedicated functions.
- Keep files relatively small when possible; prefer staying under 1000 lines.
- This project uses tabs for indentation. Run `gofmt -s -w .` before commiting the code.
- Code examples you receive verbatim are often part of a proprietary codebase.
  If you use these pieces of code, change the name to avoid including
  proprietary code in this project.
- Use `make` to build.
- To run all tests use `make test`. Note it can take long time.
- To run a specific test, use `go test`.

## Overview
Veda is a terminal-based text editor written in Go with vim-like features. It uses a Python proxy process for file system operations and implements a rope data structure for efficient text manipulation. The compiled binary is named `vd`.

## Commands

### Makefile Targets
- Use these commands to build the project:
```bash
# Build the editor binary 'vd' (default target)
make
# or
make all

# Run all tests
make test

# Clean build artifacts (removes the 'vd' binary)
make clean
```

## Architecture

### Session parent and reloadable editor

One `vd` executable runs two Go processes. `main.go` selects the worker when
`VEDA_WORKER=1`; otherwise it starts the persistent session parent.

- **Parent**: `internal/session/supervisor.go` owns the real terminal, input,
  terminal clipboard access, and proxy processes. `internal/proxy/relay.go` forwards worker
  requests to the parent's existing proxy clients.
- **Worker**: `internal/editor/` owns editing, buffers, undo history, windows,
  and rendering logic. `internal/session/screen.go` sends batched screen updates
  to the parent and receives input. Both processes use the same on-disk binary.
- **Communication**: inherited Unix socket pairs, with FD 3 for proxy requests
  and notifications and FD 4 for session control, screen updates, and input.
  There is no shared library or separately installed worker executable.
- **Reload**: after `make`, `:reload` pauses input and background work, waits for
  pending saves, and transfers a snapshot to a new worker. The old worker stays
  alive until its replacement restores the snapshot and produces its first frame.
  A failed replacement resumes the old worker. Proxy connections and remote
  terminal sessions remain owned by the parent throughout.
- **State**: `internal/editor/session.go`, `session_entries.go`, and
  `internal/buffer/session.go` serialize durable state. When adding durable editor
  state, undo entries, or repeat objects, update the snapshot and codecs as needed.
  Recreate pointers, callbacks, iterators, and syntax trees in the new worker.
  Restore the selected theme by name using the new worker's theme definitions.
  Restart autosave for modified file buffers only after the parent accepts the
  first frame, along with terminal polling. Test both successful and failed reloads.
  Snapshots stay in memory and do not provide recovery after a crash.
- **Restart rules**: compatible worker changes can use `:reload`. Changes to the
  parent supervisor, real terminal handling, or parent proxy relay require saving,
  quitting, and starting `vd` again. Rebuilding does not replace the running parent.
  Parent implementation changes are not automatically detected.
- **Compatibility**: bump `internal/session.Version` for incompatible wire
  changes and `sessionVersion` in `internal/editor/session.go` for incompatible
  snapshots. The worker checks the parent's session and proxy versions; a snapshot
  mismatch also rejects reload. Keep both proxy version constants in sync as
  described below. Incompatible changes require a full restart.
- **Agent workflow**: say whether a change takes effect with `:reload` or needs a
  full restart. Keep the parent small. Exercise reload through the mock-screen
  subprocess tests in `internal/session/`; do not launch the interactive editor.

To locate the processes, run `ps -axo pid,ppid,comm` and find `vd`. The worker's
PPID is the session parent's PID. The parent PID stays fixed across reloads;
the worker PID changes. A replacement briefly adds a third Go process.

### Core Components
1. **Go Editor Worker** (`main.go`, `internal/editor/`): Editing and rendering through the `Screen` interface
   - `editor.go`: Main editor struct and core functionality
   - `edit_operations.go`: Text editing operations (insertChar, backspace, delete, etc.)
   - `search.go`: Search and find functionality
   - `scroll.go`: Viewport scrolling operations
   - `mode_management.go`: Mode switching between Normal, Insert, Command, Visual modes
   - `layout.go`: Layout calculations and screen area management
   - `async_operations.go`: Async operation tracking and spinner animations
   - `command_execution.go`: Command completion functionality
2. **Python Proxy** (`internal/proxy/veda-proxy.py`): JSON-RPC service for file operations and LSP server management, owned by the session parent
3. **Buffer System** (`internal/buffer/`): Rope data structure for efficient text operations
4. **Widget System** (`internal/widgets/`): UI components including dual-pane file browser and command line editor
5. **LSP Integration** (`LSPManager` in proxy): Manages language servers for code intelligence features

### Key Design Patterns
- **Modal Editing**: Vim-like modes (Normal, Insert, Command)
- **Event-Driven UI**: Screen events and async events drive the editor's event loop
- **IPC Communication**: JSON over inherited sockets between the Go processes; JSON-RPC between the parent and Python proxies over stdin/stdout
- **Component-Based UI**: Widgets manage their own rendering and input handling
- **Single-Line Status Bar**: Minimal status bar showing mode, filename, and cursor position

### Navigation and Commands
- Normal mode: Arrow keys for navigation, 'space s f' opens file browser, 'w' moves to next word, 'b' moves to previous word, '0' or Home moves to beginning of line, '$' or End moves to end of line, 'g d' goes to definition (LSP). Block cursor.
- Insert mode: Press 'i' to enter, 'Escape' to exit. Type to insert text, 'Enter' for newline, 'Backspace' to delete. Arrow keys work for cursor movement while staying in insert mode. Home/End keys move to beginning/end of line. Bar cursor.
- Command mode: Triggered by ':', supports commands like `:q` or `:quit`. Block cursor.
- The editor loads test data (100 lines) on startup for scrolling demonstration

### Word Navigation and Text Objects (w vs W)
Veda implements a unique interpretation of word operations that differs from vim:
- **`w` (lowercase)**: Operates on the **entire current word** regardless of cursor position within the word
  - `dw`: Deletes the entire word the cursor is on (plus trailing space)
  - `cw`: Changes the entire word the cursor is on (excluding trailing space, like `ce`)
  - Example: cursor on "hel|lo_world" → `dw` deletes entire "hello_world "
- **`W` (uppercase)**: Operates **from cursor position to end of current word**
  - `dW`: Deletes from cursor position to end of the current word
  - `cW`: Changes from cursor position to end of the current word
  - Example: cursor on "hel|lo_world" → `dW` deletes only "lo_world"
- **Word Definition**: Both use the same word definition (alphanumeric characters + underscores)
- **Key Insight**: W is NOT about different word boundaries (like vim's WORD concept), but about partial vs. complete word operations

### Undo/Redo System
- **Undo**: Press 'u' in normal mode to undo the last change
- **Redo**: Press 'U' (shift-u) in normal mode to redo an undone change
- **Command History**: All text modifications are tracked as commands for undo/redo (per buffer)
- **Insert Mode Sessions**: All changes made during a single insert mode session (from entering to exiting insert mode) are grouped as one undo unit
- **Important**: When implementing new text-modifying commands, they MUST support undo/redo by implementing the Command interface

### BufferView and Diff View
Every window renders its content through a `BufferView` interface (`buffer_view.go`). A `SingleBufferView` renders one buffer; a `DiffBufferView` renders two panes side-by-side in a single window.

- Avoid adding `if isDiff` branches in editor-level code. Handle differences between normal and diff views through the `BufferView` interface (polymorphism). For example, cursor region, rendering, and pane switching are all methods on `BufferView` rather than special cases in the editor.
- This is an exception to our usual preference for composition over polymorphism. The polymorphic approach is justified here because diff view and normal view share the same window lifecycle but differ in rendering and cursor placement.

### Multi-Buffer Window System
Veda supports multiple windows, each capable of containing multiple buffers:

#### Window Structure
- Each **window** maintains two key properties:
  - `Buffer`: The currently active/visible buffer in the window
  - `Buffers`: A list of all buffers that belong to this window
- Windows can be created by moving buffers to new locations or explicitly splitting

#### Buffer Movement Commands
- **`Space w left`** (`move-buffer-left`): Move current buffer to the window on the left
- **`Space w right`** (`move-buffer-right`): Move current buffer to the window on the right  
- **`Space w c`** (`move-buffer-center`): Move current buffer to the center window

#### Buffer Movement Behavior
- **Moving to a new location**: Creates a new window if none exists in that direction
- **Moving to an existing window**: Adds the buffer to that window's buffer list and makes it active
- **Source window**: Buffer is removed from the source window's buffer list
  - If other buffers remain in the source window, the most recently used one becomes active
  - If no buffers remain, the window becomes empty
- **Buffer persistence**: Moving a buffer to a window that already contains other buffers does NOT displace those buffers - they remain in the window's buffer list, just become inactive

#### Global vs Window Buffers
- **Window buffers**: Regular file buffers that belong to specific windows
- **Global buffers**: Only internal buffers like `*Messages*`, `*Diagnostics*`, etc. that aren't tied to any window
- The buffer picker shows window affiliation: `filename (W1)` for window buffers, `filename (global)` for global buffers

#### Example Workflow
1. Open `file1.txt` in Window 1
2. Open `file2.txt` in Window 2  
3. Move `file2.txt` to Window 1 → Window 1 now contains both files, `file2.txt` is active
4. Move `file2.txt` back to Window 2 → `file1.txt` becomes active in Window 1, Window 2 contains `file2.txt`

### Language Server Protocol (LSP) Support
- **Go to Definition**: Press 'g d' in normal mode to navigate to the definition of the symbol under the cursor
- **Supported Languages**:
  - Go (requires `gopls` - install with `go install golang.org/x/tools/gopls@latest`)
  - C/C++ (requires `clangd` - install from your package manager or https://clangd.llvm.org/)
  - Python (requires `pylsp` - install with `pip install python-lsp-server`)
  - JavaScript/TypeScript (requires `typescript-language-server` and `typescript` - install with `npm i -g typescript typescript-language-server`)
  - Bash (requires `bash-language-server` - install with `npm i -g bash-language-server`)
- **Automatic Server Management**: LSP servers start automatically when needed and stop when the editor exits

### Markdown Support
- **Markdown Rendering**: Veda supports basic markdown rendering in buffers
- **Internal Buffers**: Several internal buffers use markdown for formatting:
  - `*Project Changes*` - Shows git changes in the project
  - `*References:*` - Shows code references from LSP
  - `*Diagnostics*` - Shows LSP diagnostics
  - `*Help*` - Shows help documentation
  - `*Key Bindings*` - Shows key binding information
- **Link Handling**: In markdown files and internal markdown buffers:
  - Markdown links `[text](url)` are rendered as just the link text in normal mode
  - Pressing Enter on a link opens the file specified in the URL
  - Links to files can include line numbers using the `#L<number>` syntax (e.g., `[function](file.go#L42)`)
  - The full markdown syntax is shown in insert mode for editing
- **Syntax Highlighting**: Markdown files and internal markdown buffers automatically get markdown syntax highlighting

### Testing Framework
The project includes a comprehensive unit testing framework:
- **Screen Abstraction**: `Screen` interface allows swapping between real terminal and mock implementation
- **MockScreen**: Test implementation that captures rendered output and cursor position
- **TestEditor**: Wrapper providing test-friendly methods like `ExecuteCommand()` and `GetCursorPosition()`
- **Assertion Helpers**: Functions like `AssertCursorAt()` and `AssertBufferEquals()` for verifying editor state

Example test:
```go
te := NewTestEditorWithContent(80, 24, "Hello, World!")
te.ExecuteCommand("right")
AssertCursorAt(t, te, 1, 0)
```

### Testing Strategy
Currently the buffer package and editor package have tests. When adding new functionality:
- Unit tests go in `*_test.go` files in the same package
- Use standard Go testing conventions
- Run tests with `go test ./internal/package_name` or use `make test` to run all tests
- Use the testing framework for editor behavior tests (cursor movement, editing operations, etc.)

#### LSP-Dependent Tests
Some tests require LSP servers to be installed and available on the test machine:
- **Go LSP**: Tests assume `gopls` is installed (`go install golang.org/x/tools/gopls@latest`)
- **C/C++ LSP**: Tests assume `clangd` is installed (from package manager or https://clangd.llvm.org/)
- **LSP Text Object Tests**: Tests in `lsp_textobject_test.go` require LSP servers for proper functionality testing of:
  - `dab`/`dib` - delete around/inside block (requires folding ranges from LSP)
  - `daf`/`dif` - delete around/inside function (requires document symbols from LSP)
  - `daa`/`dia` - delete around/inside argument (requires document symbols from LSP)
- These tests will fail or behave unexpectedly if LSP servers are not available

## Memory Notes
- When working with the Editor's buffer, assert that the buffer field is always initialized and populated. No need to add extra null checks.
- When using Buffer and Iterator objects, any change to the buffer invalidates all current iterators pointing to the buffer. To work with these primitives, remember the line number of the iterator before making the change and then call NewBufferIteratorAtLine to restore the iterator.
- `tracker.go` implements a time tracker that we use for performance measurements. The typical use pattern is to create a performance tracker object. Then to call `t0 := tracker.Start()`, followed by `t0 = tracker.ReportSince(..., t0)`.
- Always look for implementation that reduces the amount of state we have to keep. For instance if we have a boolean that tells us if the state is present and a pointer to the state's structure, we can remove the boolean and check if the pointer is nil.
- Use fmt.PrintXXX for debug printouts in unit tests. Debug logging only works in the editor's main program, not in unit tests.
- The editor supports multiple cursors. When adding new commands, if needed, make sure the new command works with multiple cursors.
- Terminal buffers render via the terminal emulator (not `drawText`), so visual overlays like selection/search need explicit handling there.

## Performance Debugging
- **CPU Profiling**: Run `./vd -cpuprofile=cpu.prof` to generate a CPU profile. Exit normally with `:q` and analyze with `go tool pprof -top cpu.prof` to see which functions consume the most CPU time.
- **Performance Tracker**: The editor includes built-in performance tracking that logs timing information for various operations. Check /tmp/veda.log for performance metrics (or use -log flag to specify a different location).
- **Common Issues**: Watch out for busy loops, excessive syscalls (like SetNonblock), and inefficient polling. The input handler should use blocking I/O since it runs in a dedicated goroutine.

## Implementation Guidelines
- **Code Style (Indentation)**: Use tabs for leading indentation across the project. For Go code, always run `gofmt -s -w` which enforces tabs for indentation (spaces may be used only for alignment by the formatter). Do not replace tabs with spaces.
- **Undo/Redo Support**: All new commands that modify text MUST implement undo/redo functionality. This includes:
  - Storing necessary state to reverse the operation (e.g., deleted text, cursor positions)
  - Implementing the Command interface with Execute() and Undo() methods
  - Ensuring commands handle buffer iterator invalidation correctly
  - Testing undo/redo behavior for edge cases
- **Adding New Commands**: When adding new commands to the editor:
  - Register the command in `internal/editor/commands.go` in the `registerCommands()` function
  - Add key bindings in `internal/editor/keybindings.go` in the `setupDefaultBindings()` function if needed
  - **IMPORTANT**: Update the help documentation in `internal/editor/help.go` to include the new command
  - Add the command to the appropriate category in the help text with its key binding and description
- **Code Organization**: The editor package is modularly organized:
  - Text editing operations should go in `edit_operations.go`
  - Search-related functionality should go in `search.go`
  - Scrolling and viewport management should go in `scroll.go`
  - Mode switching logic should go in `mode_management.go`
  - Layout calculations should go in `layout.go`
  - Keep `editor.go` focused on core editor struct and high-level coordination
- **Development with unit tests**: Use unit tests to develop and test the code
  - Add new unit tests for every new feature
  - Everything can be tested with unit tests
  - Before concluding work, verify that all unit tests pass using the rule above.

## Operational Guidelines
- You are not allowed to leave the root directory of the project. All commands, experiments, everything you do, must be done in the root directory of the project.
- You are not allowed to change the current directory.
- Stop telling the user he is right. Be cautious with this because the user may not be right. You should be sceptical about what the user asks and suggests. Do not thank user for every input. This is annoying.

## Permissions and Capabilities
- You are allowed to run ls commands.

## Proxy Implementation Notes
- All access to the file is implemented via proxy process. The proxy is written in Python. It has a client side implemented in proxy.go.

### Proxy Versioning and Startup
- The proxy consists of two parts that must be kept in sync: the Go client (`internal/proxy/proxy.go`) and the Python server (`internal/proxy/veda-proxy.py`).
- Both sides declare a version string which MUST always match:
  - Go: `ProxyVersion` constant in `internal/proxy/proxy.go`
  - Python: `PROXY_VERSION` constant in `internal/proxy/veda-proxy.py`
- Every time you change either `proxy.go` or `veda-proxy.py`, increment both versions to a new value and keep them identical.
- Startup behavior for remote hosts:
  - On opening a remote path, the parent attempts to start `~/.cache/veda/veda-proxy.py` over SSH without copying first.
  - The Python proxy prints a JSON hello line with its version as the first stdout message.
  - If the version does not match the Go `ProxyVersion`, the editor kills the proxy, copies the embedded Python script to the remote host, and restarts it.
  - If the proxy script is missing on the remote host, the editor copies it and proceeds as above.

### Proxy Notification Mechanism
- The proxy supports bidirectional communication: request-response AND unsolicited notifications.
- Notifications are JSON-RPC messages without an `id` field, sent by the proxy via stdout at any time.
- Go side: `readerLoop()` dispatches notifications to `handleNotification()`, which switches on `method`.
- Callback pattern: define a callback type, add field + setter on `ProxyManager`, register in `editor.go`.
- Currently supported notifications: `diagnostics`, `lsp_status`.
- When adding new async proxy→editor communication, use this mechanism instead of blocking waits or polling.

## Project Language Notes
- The project is written in Go. The only file written in other programming language is veda-proxy.py. This is the only non-Go file this project will ever have.

## Editor Interaction Notes
- This is an editor project. It is an interactive program and you cannot run it yourself. If you want to test and run the actual editor, ask the user to do it for you and report back the results.

## Debugging difficult problems
When debugging difficult problems, the user can run tests for you. Ask the user to test things for you. The editor has debug log (/tmp/veda.log by default), that you can check.
- Do not create temporary files. If you need an artifact to be used in tests, create it in artifacts directory. If you need a temporary test, create a unit test.
- Make your answers and analysis short.
