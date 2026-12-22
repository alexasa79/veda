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
			step("right", divider, '┃')
			step("right", next, 'N')
			step("left", divider, '┃')
			step("left", start+1, 'o')
			step("W", next, 'N')
			step("B", start, 'G')
			te.SetCursorPosition(divider-2, 2)
			step("right", next, 'N')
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
	divider := strings.Index(row, "| Next")
	te.SetCursorPosition(7, 3)
	te.TypeKeys("up")
	AssertCursorAt(t, te, divider, 2)
	te.TypeKeys("left")
	AssertCursorAt(t, te, 4, 2)
	te.TypeKeys("tN")
	AssertCursorAt(t, te, divider, 2)
	te.TypeKeys("left")
	te.TypeKeys("fN")
	AssertCursorAt(t, te, strings.LastIndex(row, "Next"), 2)
}

func TestMarkdownWordMovementMultipleCursors(t *testing.T) {
	const first = "| [Go](docs/start.md) | Next |"
	const second = "| [Longer](more.md) | End |"
	te := newMarkdownTableTestEditor("| ID | Text |\n|---|---|\n" + first + "\n" + second)
	te.SetCursorPosition(3, 2)
	te.setVirtualCursorsFor(te.CurrentBuffer(), []VirtualCursor{{X: 3, Y: 3}})
	te.TypeKeys("w")
	AssertCursorAt(t, te, strings.Index(first, "Next"), 2)
	cursors := te.GetVirtualCursors()
	if len(cursors) != 1 || cursors[0].X != strings.Index(second, "End") || cursors[0].Y != 3 {
		t.Fatalf("expected virtual cursor on End, got %+v", cursors)
	}
}
