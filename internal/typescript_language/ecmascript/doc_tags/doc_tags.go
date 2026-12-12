// Package doc_tags reads the tags a declaration's own doc comment carries in the form `@name <why>`, the way a
// rule lets a declaration say once, where it is declared, what would otherwise be a suppression at every use:
// nexus/correctness-no-caller-data-mutation's `@processState` and `@mutates`,
// nexus/performance-no-independent-await-in-loop's `@runsInOrder`, and
// @typescript-eslint/no-empty-object-type's `@augmentationTarget`.
//
// It lives on the shared shelf because each of those rules holds a tag to the same grammar, a name and then a
// reason, and a reason read two ways would let one rule accept a tag another calls bare.
package doc_tags

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text"
)

// Named returns the tags of one name in a declaration's doc comments, in source order.
//
// The names these rules use are ones TypeScript does not define, so its parser keeps each as an unknown tag; a
// tag TypeScript defines under the same name is never one of these.
func Named(file *ast.SourceFile, declaration *ast.Node, name string) []*ast.Node {
	if file == nil {
		return nil
	}
	var tags []*ast.Node
	for _, doc := range declaration.JSDoc(file) {
		list := doc.AsJSDoc().Tags
		if list == nil {
			continue
		}
		for _, tag := range list.Nodes {
			if tag.Kind != ast.KindJSDocUnknownTag {
				continue
			}
			if tagName := tag.TagName(); tagName != nil && tagName.Text() == name {
				tags = append(tags, tag)
			}
		}
	}
	return tags
}

// Reason is the text a tag carries after its name, with the comment's line-leading asterisks and the surrounding
// space removed and its lines joined by one space. Empty for a bare tag.
//
// It is read from the source between the tag's ends rather than from the parsed comment, so a reason that runs
// onto the comment's next lines reads as the one sentence it is.
func Reason(file *ast.SourceFile, tag *ast.Node) string {
	tagSource := file.Text()[tag.Pos():tag.End()]
	_, reason, _ := strings.Cut(tagSource, "@"+tag.TagName().Text())
	reason = strings.TrimSuffix(text.TrimWhitespace(reason), "*/")
	var words []string
	for _, line := range strings.Split(reason, "\n") {
		line = text.TrimWhitespace(strings.TrimLeft(text.TrimWhitespace(line), "*"))
		if line != "" {
			words = append(words, line)
		}
	}
	return strings.Join(words, " ")
}
