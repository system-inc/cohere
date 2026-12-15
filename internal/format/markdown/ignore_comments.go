package markdown

import (
	"fmt"

	"github.com/system-inc/cohere/internal/format/arena"
	"github.com/system-inc/cohere/internal/format/markdown/mdast"
	"github.com/system-inc/cohere/internal/format/printing"
)

// IgnoreComments is every format-ignore directive among a markdown file's html comments, in the order of the
// text: a `<!-- cohere-format-ignore -->` before a block anywhere, and a range's start and end, which printRoot
// honors among the root's children alone, in either words (isPrettierIgnore).
func IgnoreComments(text string) (ignores []printing.IgnoreComment, parseError error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			ignores, parseError = nil, fmt.Errorf("markdown: %v", recovered)
		}
	}()
	nodes, isNodeArena := nodeArenas.Get().(*arena.Arena[Node])
	if !isNodeArena {
		// Invariant: the pool's New makes only node arenas, and the release below puts back only the one taken here.
		panic("markdown: the node arena pool held something other than a node arena")
	}
	defer func() {
		nodes.Reset()
		nodeArenas.Put(nodes)
	}()
	root, parseError := mdast.ParseMarkdown(text, nodes)
	if parseError != nil {
		return nil, parseError
	}
	var walk func(node *Node, atRoot bool)
	walk = func(node *Node, atRoot bool) {
		for _, child := range node.Children {
			if ignore, isIgnore := htmlCommentIgnore(child); isIgnore &&
				(atRoot || ignore.Scope == printing.FormatIgnoreNext) {
				ignores = append(ignores, printing.IgnoreComment{
					Start:        child.Position.Start.Offset,
					End:          child.Position.End.Offset,
					FormatIgnore: ignore,
				})
			}
			walk(child, false)
		}
	}
	walk(root, true)
	return ignores, nil
}
