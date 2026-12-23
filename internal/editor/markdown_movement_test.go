package editor

import (
	"strings"
	"testing"
)

func TestMarkdownTableLinkMovement(t *testing.T) {
	for _, row := range []string{
		"| [Go](docs/start.md) | Next |",
		"|[Go](docs/start.md)|Next|",
		"| Go           | Next |",
		"| [Go](docs/start.md) | [Next](other.md) |",
	} {
		t.Run(row, func(t *testing.T) {
			te := newMarkdownTableTestEditor("| ID | Text |\n|---|---|\n" + row + "\n| Longer name | End |")
			start := strings.Index(row, "Go")
			next := strings.Index(row, "Next")
			divider := strings.Index(row[1:], "|") + 1
			te.SetCursorPosition(start, 2)
			step := func(key string, want int, glyph rune) {
				t.Helper()
				te.TypeKeys(key)
				te.renderPane()
				AssertCursorAt(t, te, want, 2)
				y, x := te.GetCursorVisualPosition()
				if got := te.mockScreen.GetContent()[y][x].Rune; got != glyph {
					t.Fatalf("after %s cursor on %q, want %q", key, got, glyph)
				}
			}
			step("w", next, 'N')
			step("b", start, 'G')
			step("right", start+1, 'o')
			end := len(strings.TrimRight(row[:divider], " "))
			begin := len(row) - len(strings.TrimLeft(row[divider+1:], " "))
			padding := len("Longer name") - len("Go") + 1
			for range padding {
				step("right", end, ' ')
			}
			step("right", divider, '┃')
			step("right", begin, ' ')
			step("right", next, 'N')
			step("left", begin, ' ')
			step("left", divider, '┃')
			for range padding {
				step("left", end, ' ')
			}
			step("left", start+1, 'o')
			step("W", next, 'N')
			step("B", start, 'G')
			te.SetCursorPosition(divider, 2)
			step("right", begin, ' ')
		})
	}
}

func TestMarkdownInlineLinkMovement(t *testing.T) {
	const text = "[Go_界](docs/start.md) to [end](target)"
	te := newMarkdownTableTestEditor(text)
	te.TypeKeys("right")
	AssertCursorAt(t, te, 2, 0)
	te.TypeKeys("W")
	AssertCursorAt(t, te, 3, 0)
	te.TypeKeys("right")
	AssertCursorAt(t, te, 4, 0)
	te.TypeKeys("right")
	AssertCursorAt(t, te, strings.Index(text, " to"), 0)
	te.TypeKeys("b")
	AssertCursorAt(t, te, 1, 0)
	te.TypeKeys("w")
	AssertCursorAt(t, te, strings.Index(text, "to "), 0)
	te.TypeKeys("w")
	AssertCursorAt(t, te, strings.Index(text, "end"), 0)
	te.TypeKeys("$")
	AssertCursorAt(t, te, strings.Index(text, "end")+2, 0)
	te.TypeKeys("right")
	AssertCursorAt(t, te, strings.Index(text, "end")+2, 0)
	te.TypeKeys("0")
	AssertCursorAt(t, te, 1, 0)
	te.TypeKeys("i")
	te.TypeKeys("left")
	AssertCursorAt(t, te, 0, 0)
}

func TestMarkdownWordMovementAcrossLines(t *testing.T) {
	te := newMarkdownTableTestEditor("[First](url)\n[Second](url)\n\n| A | B |\n|---|---|\n| [Go](url) | Next |")
	te.TypeKeys("w")
	AssertCursorAt(t, te, 5, 0)
	te.TypeKeys("w")
	AssertCursorAt(t, te, 1, 1)
	te.TypeKeys("w")
	AssertCursorAt(t, te, 2, 3)
	te.TypeKeys("2w")
	AssertCursorAt(t, te, 3, 5)
	te.TypeKeys("b")
	AssertCursorAt(t, te, 6, 3)
}

func TestMarkdownMovementIntoShortCell(t *testing.T) {
	const row = "| [Go](Next.md)    | Next |"
	te := newMarkdownTableTestEditor("| ID | Text |\n|---|---|\n" + row + "\n| Longer name | End |")
	end := strings.Index(row, "    |")
	te.SetCursorPosition(7, 3)
	_, col := te.GetCursorVisualPosition()
	te.TypeKeys("up")
	AssertCursorAt(t, te, end, 2)
	te.TypeKeys("left")
	AssertCursorAt(t, te, end, 2)
	if _, x := te.GetCursorVisualPosition(); x != col-1 {
		t.Fatalf("up then left landed at %d, want %d", x, col-1)
	}
	te.TypeKeys("tN")
	before := te.CurrentBuffer().CursorX
	te.TypeKeys("w")
	AssertCursorAt(t, te, strings.LastIndex(row, "Next"), 2)
	if te.CurrentBuffer().CursorX != before+1 {
		t.Fatal("w should move one space from the leading padding to Next")
	}
}

func TestMarkdownWordMovementMultipleCursors(t *testing.T) {
	const first = "| [Go](docs/start.md) | Next |"
	const second = "| [Longer](more.md) | End |"
	te := newMarkdownTableTestEditor("| ID | Text |\n|---|---|\n" + first + "\n" + second)
	te.SetCursorPosition(3, 2)
	te.setVirtualCursorsFor(te.CurrentBuffer(), []VirtualCursor{{X: te.presentedX(3, 3), Y: 3}})
	te.TypeKeys("w")
	AssertCursorAt(t, te, strings.Index(first, "Next"), 2)
	cursors := te.GetVirtualCursors()
	if len(cursors) != 1 || te.rawX(3, cursors[0].X) != strings.Index(second, "End") || cursors[0].Y != 3 {
		t.Fatalf("expected virtual cursor on End, got %+v", cursors)
	}
}

func TestPresentedSpacesInsertAtSource(t *testing.T) {
	for _, tc := range []struct {
		name, path, text         string
		row, from, offset, steps int
		key                      string
	}{
		{"trailing", "a.md", "|Longer|B|\n|---|---|\n|Go|Next|", 2, 2, 3, 5, "right"},
		{"leading", "a.md", "|A|Longer|\n|---|---:|\n|Go|X|", 2, 4, 4, 6, "left"},
		{"empty", "a.md", "|A|B|\n|---|---|\n||X|", 2, 0, 1, 5, "right"},
		{"link", "a.md", "|Longer|B|\n|---|---|\n|[Go](url)|x|", 2, 3, 10, 5, "right"},
		{"no closing pipe", "a.md", "A | Longer\n--- | ---\nx | y", 2, 4, 5, 6, "right"},
		{"csv", "a.csv", "Longer,B\nGo,Next", 1, 1, 2, 6, "right"},
		{"quoted csv", "a.csv", "Longer,B\n\"Go\",Next", 1, 2, 4, 6, "right"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			te := NewTestEditorWithContent(80, 20, tc.text)
			te.CurrentBuffer().FilePath = tc.path
			te.SetCursorPosition(tc.from, tc.row)
			_, start := te.GetCursorVisualPosition()
			delta := 1
			if tc.key == "left" {
				delta = -1
			}
			for i := 1; i <= tc.steps; i++ {
				te.TypeKeys(tc.key)
				te.renderPane()
				y, x := te.GetCursorVisualPosition()
				if x != start+i*delta || te.mockScreen.GetContent()[y][x].Rune != ' ' {
					t.Fatalf("step %d expected a space at column %d, got %d", i, start+i*delta, x)
				}
				if row, offset := te.MapVisualToLogical(y, x); row != tc.row || offset != tc.offset {
					t.Fatalf("step %d maps to (%d,%d), want (%d,%d)", i, row, offset, tc.row, tc.offset)
				}
				AssertCursorAt(t, te, tc.offset, tc.row)
			}
			te.TypeKeys("i")
			AssertCursorAt(t, te, tc.offset, tc.row)
			AssertBufferEquals(t, te, tc.text)
			pos := strings.LastIndex(tc.text, "\n") + 1 + tc.offset
			te.TypeKeys("Z")
			AssertBufferEquals(t, te, tc.text[:pos]+"Z"+tc.text[pos:])
			te.ExecuteCommand("exit-insert-mode")
			te.ExecuteCommand("undo")
			AssertBufferEquals(t, te, tc.text)
		})
	}
}

func TestPresentedNormalModeEdits(t *testing.T) {
	const table = "|Long heading|B|\n|---|---|\n|Go|Next|"
	te := newMarkdownTableTestEditor(table)
	te.SetCursorPosition(1, 2)
	te.TypeKeys("wx")
	AssertBufferEquals(t, te, strings.Replace(table, "Next", "ext", 1))
	te.TypeKeys("u")
	AssertBufferEquals(t, te, table)
	te.SetCursorPosition(4, 2)
	te.TypeKeys("dw")
	AssertBufferEquals(t, te, strings.Replace(table, "Next", "", 1))
	te.TypeKeys("u")
	AssertBufferEquals(t, te, table)
	te.SetCursorPosition(4, 2)
	te.TypeKeys("cwZ")
	te.ExecuteCommand("exit-insert-mode")
	AssertBufferEquals(t, te, strings.Replace(table, "Next", "Z", 1))
	AssertCursorAt(t, te, 4, 2)
}

func TestPresentedSearchAndTemporaryNormal(t *testing.T) {
	te := newCSVTestEditor(80, 20, "Longer,B\nGo,Next\nOk,Next")
	te.TypeKeys("/Next\n")
	AssertCursorAt(t, te, 3, 1)
	te.ExecuteCommand("find-next")
	AssertCursorAt(t, te, 3, 2)
	te.TypeKeys("i")
	te.TypeKeys("ctrl+o right")
	te.TypeKeys("Z")
	AssertBufferEquals(t, te, "Longer,B\nGo,Next\nOk,NZext")
}

func TestPresentedCursorSurvivesReload(t *testing.T) {
	e := newSessionTestEditor(t, "Longer,B\nGo,Next")
	e.CurrentBuffer().FilePath = "a.csv"
	for _, key := range []string{"down", "right", "right", "right"} {
		if err := e.executeWithRepeatCount(key); err != nil {
			t.Fatal(err)
		}
	}
	restored := roundTripSession(t, e)
	if restored.CurrentBuffer().CursorX != 3 || restored.RawCursorX() != 2 {
		t.Fatalf("restored offset %d, raw %d", restored.CurrentBuffer().CursorX, restored.RawCursorX())
	}
}

func TestPresentedCursorUndoClear(t *testing.T) {
	te := newCSVTestEditor(80, 20, "Long heading,B\nGo,Next\nOk,Last")
	te.SetCursorPosition(3, 1)
	te.enterCursorMode()
	te.addVirtualCursor()
	te.exitCursorMode()
	te.clearVirtualCursors()
	te.TypeKeys("u")
	AssertCursorAt(t, te, 3, 2)
	if cursors := te.GetVirtualCursors(); len(cursors) != 1 || cursors[0].X != len("Long heading  ") {
		t.Fatalf("expected secondary cursor on Next, got %+v", cursors)
	}
}

func TestCSVDisplayedMovement(t *testing.T) {
	te := newCSVTestEditor(80, 20, "Longer,Name\nGo,\"Next\"")
	te.SetCursorPosition(4, 0)
	_, col := te.GetCursorVisualPosition()
	te.TypeKeys("down")
	AssertCursorAt(t, te, 2, 1)
	if _, got := te.GetCursorVisualPosition(); got != col {
		t.Fatalf("down changed column from %d to %d", col, got)
	}
	te.TypeKeys("w")
	AssertCursorAt(t, te, 4, 1)
	te.TypeKeys("bfN")
	AssertCursorAt(t, te, 4, 1)
	te.TypeKeys("left")
	if te.CurrentBuffer().CursorX != 7 {
		t.Fatal("left should move one space into the gap")
	}
	te.TypeKeys("up")
	AssertCursorAt(t, te, 6, 0)
	te.TypeKeys("down")
	te.TypeKeys("wi")
	if te.CurrentBuffer().CursorX != 4 {
		t.Fatal("insert mode should start at the source offset of Next")
	}
	te.TypeKeys("Z")
	te.ExecuteCommand("exit-insert-mode")
	if te.CurrentBuffer().CursorX != 8 || te.RawCursorX() != 4 {
		t.Fatal("expected Z at displayed offset 8, source offset 4")
	}
}

func TestPresentedSpacesMultipleCursors(t *testing.T) {
	te := newMarkdownTableTestEditor("|Longer|B|\n|---|---|\n|X|a|\n|Go|b|")
	te.SetCursorPosition(1, 2)
	te.setVirtualCursorsFor(te.CurrentBuffer(), []VirtualCursor{{X: te.presentedX(3, 2), Y: 3}})
	for i := 1; i <= 4; i++ {
		te.TypeKeys("right")
		te.renderPane()
		_, x := te.GetCursorVisualPosition()
		if x != te.CurrentBuffer().LineNumberWidth+2+i || !te.hasVirtualCursorCell(x+1, 3+te.getContentStartY()) {
			t.Fatalf("step %d lost a cursor in padding at %d", i, x)
		}
	}
	te.TypeKeys("i")
	AssertCursorAt(t, te, 2, 2)
	if vc := te.GetVirtualCursors()[0]; vc.X != 3 || vc.Y != 3 {
		t.Fatalf("secondary source position = %+v", vc)
	}
}

func TestPresentedUnicodeAndHiddenQuotes(t *testing.T) {
	te := newCSVTestEditor(80, 10, "\"界\"\"x\",B")
	te.TypeKeys("0")
	AssertCursorAt(t, te, 1, 0)
	_, x := te.GetCursorVisualPosition()
	te.TypeKeys("right")
	AssertCursorAt(t, te, 4, 0)
	if _, got := te.GetCursorVisualPosition(); got != x+2 {
		t.Fatalf("wide rune advanced %d columns", got-x)
	}
	te.TypeKeys("right")
	AssertCursorAt(t, te, 6, 0)
	te.TypeKeys("right")
	AssertCursorAt(t, te, 8, 0)
	te.TypeKeys("left")
	AssertCursorAt(t, te, 6, 0)
}
