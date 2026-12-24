package syntax

import (
	"bytes"
	"context"

	sitter "github.com/smacker/go-tree-sitter"
	markdownBlock "github.com/smacker/go-tree-sitter/markdown/tree-sitter-markdown"
)

// The inline grammar sees individual punctuation marks, not thematic breaks.
// Recognize the whole line before treating its first dash or star as a bullet.
func markdownHorizontalRule(line []byte) (Token, bool) {
	start := len(line) - len(bytes.TrimLeft(line, " "))
	end := len(bytes.TrimRight(line, " \t\r"))
	if start > 3 || end-start < 3 {
		return Token{}, false
	}
	marker := line[start]
	if marker != '-' && marker != '*' && marker != '_' {
		return Token{}, false
	}
	count := 0
	for _, c := range line[start:end] {
		switch c {
		case marker:
			count++
		case ' ', '\t':
		default:
			return Token{}, false
		}
	}
	return Token{Start: start, End: end, TokenType: TokenTypeMarkdownHorizontalRule}, count >= 3
}

// Consult the block grammar only for potential rules. It distinguishes a
// break from a heading underline or the contents of a fenced code block.
func (h *Highlighter) isThematicBreak(lineStart, col int) bool {
	if h.markdownBlocks == nil {
		parser := sitter.NewParser()
		defer parser.Close()
		parser.SetLanguage(markdownBlock.GetLanguage())
		// The block grammar needs a line ending to recognize a rule at EOF.
		source := h.currentSource
		if source[len(source)-1] != '\n' {
			source = append(source[:len(source):len(source)], '\n')
		}
		tree, err := parser.ParseCtx(context.Background(), nil, source)
		if err != nil {
			return false
		}
		h.markdownBlocks = tree
	}
	row := bytes.Count(h.currentSource[:lineStart], []byte{'\n'})
	point := sitter.Point{Row: uint32(row), Column: uint32(col)}
	node := h.markdownBlocks.RootNode().NamedDescendantForPointRange(point, point)
	if node == nil {
		return false
	}
	// A pair of --- lines at the top can also delimit YAML front matter.
	// Give the closing delimiter the same style as the opening one.
	return node.Type() == "thematic_break" || (node.Type() == "minus_metadata" && node.EndPoint().Row == point.Row+1)
}
