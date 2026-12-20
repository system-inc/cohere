// Package doc_tags reads the tags doc comments carry in the form `@name <why>`, the way a contract was once written
// where it is declared: nexus/correctness-no-caller-data-mutation's `@processState`, `@mutates` and
// `@installsAccessor`, nexus/performance-no-independent-await-in-loop's `@runsInOrder`,
// @typescript-eslint/no-empty-object-type's `@augmentationTarget`, and adamic's `@exact`.
//
// A tag is invisible to TypeScript and names its subject as text, so a rename turns it off silently, and each
// contract is a marker in the type now (type_checking.ContractMarkers, #6bjfem3). The rules that read the first five
// find them only to refuse them, wherever a file writes them (InFile). It lives on the shared shelf so each rule
// reads a tag as the JSDoc parser does, one way.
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

// InFile returns the tags of one name in every doc comment of a file, in source order, whatever declaration or
// statement each comment sits on: how a rule finds a tag it refuses wherever it is written, not only where a rule once
// read it. A tag is one the JSDoc parser reads as a tag, so a mention in backticks, one inside a word and a string
// such as `'@exact'` are none.
//
// A file whose text never spells `@name` holds no such tag, so it is answered without a walk.
func InFile(file *ast.SourceFile, name string) []*ast.Node {
	if file == nil || !strings.Contains(file.Text(), "@"+name) {
		return nil
	}
	var tags []*ast.Node
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		tags = append(tags, Named(file, node, name)...)
		return node.ForEachChild(visit)
	}
	visit(file.AsNode())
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
