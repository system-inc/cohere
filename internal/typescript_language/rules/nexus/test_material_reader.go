package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// testMaterialReader is the file a path is resolved for.
type testMaterialReader struct {
	// projectRoot is the root a glob's wildcard is looked for from (testMaterialGlobFree).
	projectRoot string
	fileName    string
	directory   string
}

// relativeLiteral is a literal starting `./` or `../` resolved against the reader's directory, and false for any
// other string. A string with whitespace or a scheme is prose or a URL, never a path.
func (reader testMaterialReader) relativeLiteral(text string) (string, bool) {
	if !strings.HasPrefix(text, "./") && !strings.HasPrefix(text, "../") {
		return "", false
	}
	if len(text) > 400 || strings.ContainsAny(text, " \t\r\n") || strings.Contains(text, "://") {
		return "", false
	}
	return testMaterialGlobFree(reader.projectRoot,
		tspath.ResolvePathWithoutTrailingDirectorySeparator(reader.directory, text)), true
}

// path evaluates an expression that builds a path, by the forms testMaterialReachesOf lists, and false for any other.
// A literal answers its own text, which only a path built on an anchor makes absolute; a URL answers the path it
// names, so `import.meta.url` is the reader's own file.
func (reader testMaterialReader) path(node *ast.Node, depth int) (string, bool) {
	if node == nil || depth > testMaterialPathDepth {
		return "", false
	}
	expression := ast.SkipParentheses(node)
	switch expression.Kind {
	case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		return expression.Text(), true
	case ast.KindIdentifier:
		switch expression.Text() {
		case "__dirname":
			return reader.directory, true
		case "__filename":
			return reader.fileName, true
		}
		return reader.path(testMaterialConstantInitializer(expression), depth+1)
	case ast.KindPropertyAccessExpression:
		access := expression.AsPropertyAccessExpression()
		object := ast.SkipParentheses(access.Expression)
		if object.Kind == ast.KindMetaProperty && object.AsMetaProperty().KeywordToken == ast.KindImportKeyword {
			switch access.Name().Text() {
			case "dirname":
				return reader.directory, true
			case "filename", "url":
				return reader.fileName, true
			}
			return "", false
		}
		if access.Name().Text() == "pathname" {
			return reader.path(object, depth+1)
		}
	case ast.KindCallExpression:
		return reader.call(expression, depth)
	case ast.KindNewExpression:
		return reader.url(expression, depth)
	case ast.KindTemplateExpression:
		template := expression.AsTemplateExpression()
		text := template.Head.Text()
		for _, span := range template.TemplateSpans.Nodes {
			part, built := reader.path(span.AsTemplateSpan().Expression, depth+1)
			if !built {
				return "", false
			}
			text += part + span.AsTemplateSpan().Literal.Text()
		}
		if !tspath.IsRootedDiskPath(text) {
			return "", false
		}
		return tspath.ResolvePathWithoutTrailingDirectorySeparator(text), true
	}
	return "", false
}

// call evaluates `join`, `resolve`, `dirname` and `fileURLToPath`, by the name they are called under, so
// `path.join`, `NodePath.join` and a bare imported `join` read alike. A join must start at an absolute path: one
// that starts anywhere else, the working directory, names no file the rule can find.
func (reader testMaterialReader) call(node *ast.Node, depth int) (string, bool) {
	arguments := node.Arguments()
	switch testMaterialCalleeName(node) {
	case "join", "resolve":
		if len(arguments) == 0 {
			return "", false
		}
		segments := make([]string, 0, len(arguments))
		for _, argument := range arguments {
			segment, built := reader.path(argument, depth+1)
			if !built {
				return "", false
			}
			segments = append(segments, segment)
		}
		if !tspath.IsRootedDiskPath(segments[0]) {
			return "", false
		}
		return tspath.ResolvePathWithoutTrailingDirectorySeparator(segments[0], segments[1:]...), true
	case "dirname":
		if len(arguments) != 1 {
			return "", false
		}
		file, built := reader.path(arguments[0], depth+1)
		if !built || !tspath.IsRootedDiskPath(file) {
			return "", false
		}
		return tspath.GetDirectoryPath(file), true
	case "fileURLToPath":
		if len(arguments) != 1 {
			return "", false
		}
		return reader.path(arguments[0], depth+1)
	}
	return "", false
}

// url evaluates `new URL(<relative>, import.meta.url)`, the path relative to the reader's directory.
func (reader testMaterialReader) url(node *ast.Node, depth int) (string, bool) {
	expression := node.AsNewExpression().Expression
	if expression.Kind != ast.KindIdentifier || expression.Text() != "URL" {
		return "", false
	}
	arguments := node.Arguments()
	if len(arguments) != 2 {
		return "", false
	}
	base, built := reader.path(arguments[1], depth+1)
	if !built || base != reader.fileName {
		return "", false
	}
	relative, built := reader.path(arguments[0], depth+1)
	if !built || tspath.IsRootedDiskPath(relative) {
		return "", false
	}
	return tspath.ResolvePathWithoutTrailingDirectorySeparator(reader.directory, relative), true
}
