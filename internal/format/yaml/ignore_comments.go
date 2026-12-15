package yaml

import (
	"github.com/system-inc/cohere/internal/format/printing"
)

// IgnoreComments is every format-ignore directive among a YAML file's comments: each comment hasPrettierIgnore
// would honor as a node's last leading comment or a document head's last end comment, a next-node directive in
// either words, in the order of the text. A file that does not parse fails as Format fails on it.
func IgnoreComments(text string) ([]printing.IgnoreComment, error) {
	if trim(text) == "" {
		return nil, nil
	}
	nodes := acquireNodes()
	defer releaseNodes(nodes)
	root, parseError := parseKeepingComments(text, nodes)
	if parseError != nil {
		return nil, parseError
	}
	var ignores []printing.IgnoreComment
	for _, comment := range root.Comments {
		ignore, isIgnore := printing.ParseFormatIgnore(comment.Value)
		if !isIgnore || ignore.Scope != printing.FormatIgnoreNext {
			continue
		}
		ignores = append(ignores, printing.IgnoreComment{
			Start:        locStart(comment),
			End:          locEnd(comment),
			FormatIgnore: ignore,
		})
	}
	return ignores, nil
}
