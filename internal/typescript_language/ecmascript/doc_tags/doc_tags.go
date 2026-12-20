// Package doc_tags finds the `@name <why>` tags doc comments carry. The contract tags it finds are refused, since
// each contract is a marker in the type now (type_checking.ContractMarkers, #6bjfem3): a tag is invisible to
// TypeScript and names its subject as text, so a rename would turn it off silently.
// nexus/correctness-no-caller-data-mutation refuses `@processState`, `@mutates` and `@installsAccessor`,
// nexus/performance-no-independent-await-in-loop `@runsInOrder`, @typescript-eslint/no-empty-object-type
// `@augmentationTarget`, and adamic/single-spread `@exact`, each wherever a file writes it (InFile).
//
// It lives on the shared shelf so each rule reads a tag as the JSDoc parser does, one way.
package doc_tags

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// InFile returns the tags of one name in every doc comment of a file, in source order, whatever declaration or
// statement each comment sits on, so a rule finds a tag it refuses wherever it is written. A tag is one the JSDoc
// parser reads as a tag, so a mention in backticks, one inside a word and a string such as `'@exact'` are none.
//
// The names these rules refuse are ones TypeScript does not define, so its parser keeps each as an unknown tag; a tag
// TypeScript defines under the same name is never one of these.
//
// A file whose text never spells `@name` holds no such tag, so it is answered without a walk.
func InFile(file *ast.SourceFile, name string) []*ast.Node {
	if file == nil || !strings.Contains(file.Text(), "@"+name) {
		return nil
	}
	var tags []*ast.Node
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		for _, doc := range node.JSDoc(file) {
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
		return node.ForEachChild(visit)
	}
	visit(file.AsNode())
	return tags
}
