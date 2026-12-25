package estree

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/format/printing"
)

// ParseTypeScript is Prettier's typescript parser, src/language-js/parse/typescript.js: parse, convert,
// postprocess. It returns the Program and the file's comments, ready for comment attachment, and the text
// stripped of those comments, for the printer to share with the postprocess.
//
// Prettier is given a file path, so JSX is decided by the extension, the way typescript-estree decides
// it for a known file type: .tsx parses with JSX and .ts without. A hashbang becomes a line comment,
// upstream's replaceHashbang, before parsing; the caller keeps the original text for printing.
func ParseTypeScript(fileName string, text string, nodes *Arena) (*Node, []*Node, *StrippedText, error) {
	return ParseTypeScriptFrom(fileName, text, nil, nodes)
}

// ParseTypeScriptFrom is ParseTypeScript given a tree someone already parsed, so the file is not parsed a
// second time: the fix pass's guard parses every TypeScript file it is handed, and the formatter parsed
// the same bytes again, 0.18 GB a cold run of a large project (#dk2502g).
//
// The tree is taken only where ParseSourceFile would have built the same one: the same bytes, no hashbang
// (which ParseTypeScript rewrites before parsing), the script kind this file's extension picks, and a name
// that is a declaration file exactly when this one is. Those are all the parser reads (parser/parser.go:
// the text, the kind, IsDeclarationFileName of the name, and the module-indicator options, which set a
// property of the file and no node), so a tree that matches them is the tree a fresh parse returns.
// Anything else is parsed here as before, so a nil tree, or the wrong one, costs a parse and never a
// different result.
//
// Prettier reads a .ts or .tsx file as a module first, and as commonjs only when that throws
// (parse/typescript.js's combinations). The module reading sets the file's external module indicator
// before TypeScript decides whether to reparse top-level statements in an await context, so a file with
// no import or export still reads `await (x)` as an await of x, where TypeScript's own detection reads a
// call to a function named await (#0yhe787). The module reading is ParseSourceFile's with the indicator
// forced, and the commonjs one is ParseSourceFile's, TypeScript's detection unforced. A file that fails
// both is refused with the module reading's error, the one Prettier reports.
//
// The tree handed in is parsed with TypeScript's detection, as the fix pass's guard parses, and is taken
// for the module reading only where forcing could not change it: see readsAlikeAsModule.
func ParseTypeScriptFrom(
	fileName string,
	text string,
	parsed *ast.SourceFile,
	nodes *Arena,
) (*Node, []*Node, *StrippedText, error) {
	handedIsFor := treeIsFor(fileName, text, parsed)
	moduleTree := parsed
	if !handedIsFor || !readsAlikeAsModule(parsed) {
		moduleTree = parseSourceFile(fileName, ReplaceHashbang(text), true)
	}
	program, comments, stripped, moduleError := convertTypeScript(moduleTree, text, nodes)
	// Only a file that is a module because it was forced to be one, and that names await, reads otherwise
	// as commonjs; any other failure would fail again, the same way, at the cost of a second parse.
	if moduleError == nil ||
		moduleTree.ExternalModuleIndicator != moduleTree.AsNode() ||
		!strings.Contains(text, "await") {
		return program, comments, stripped, moduleError
	}
	commonJsTree := parsed
	if !handedIsFor {
		commonJsTree = ParseSourceFile(fileName, ReplaceHashbang(text))
	}
	program, comments, stripped, commonJsError := convertTypeScript(commonJsTree, text, nodes)
	if commonJsError != nil {
		return nil, nil, nil, moduleError
	}
	return program, comments, stripped, nil
}

// readsAlikeAsModule reports whether parsed, a tree built with TypeScript's own module detection, is the tree
// the module reading builds. Forcing the indicator changes a tree only through the top-level await reparse,
// which runs for a module whose top-level statements hold an identifier named await. A declaration file is
// never reparsed, and a tree that is a module already was reparsed when it was built.
func readsAlikeAsModule(parsed *ast.SourceFile) bool {
	return parsed.IsDeclarationFile || parsed.ExternalModuleIndicator != nil || !namesAwait(parsed.AsNode())
}

// namesAwait reports whether an identifier named await is anywhere under node: what the parser records,
// statement by statement, to reparse in an await context.
func namesAwait(node *ast.Node) bool {
	if node.Kind == ast.KindIdentifier && node.Text() == "await" {
		return true
	}
	return node.ForEachChild(namesAwait)
}

// treeIsFor reports whether parsed is the tree ParseTypeScript would build for text: see ParseTypeScriptFrom.
func treeIsFor(fileName string, text string, parsed *ast.SourceFile) bool {
	return parsed != nil &&
		parsed.Text() == text &&
		parsed.ScriptKind == scriptKindOf(fileName) &&
		!strings.HasPrefix(text, "#!") &&
		tspath.IsDeclarationFileName(parsed.FileName().AsString()) == tspath.IsDeclarationFileName(fileName)
}

// convertTypeScript is the convert and postprocess half of ParseTypeScript, over a tree in hand.
func convertTypeScript(sourceFile *ast.SourceFile, text string, nodes *Arena) (*Node, []*Node, *StrippedText, error) {
	program, comments, convertError := Convert(sourceFile, nodes)
	if convertError != nil {
		return nil, nil, nil, convertError
	}
	program, comments, stripped := Postprocess(program, comments, text)
	return program, comments, stripped, nil
}

// ParseJavaScript stands in for Prettier's babel parser, which it uses for .js, .mjs, .cjs and .jsx.
//
// The file is parsed as TSX rather than as JavaScript. In JavaScript mode typescript-go reparses
// JSDoc into the tree: `@param {string}` becomes a parameter's type, `@typedef` a type alias
// statement, `@type` a cast. Babel's tree has none of that, so a converter reading typescript-go's
// would print types the source never wrote. TSX mode reparses nothing, and accepts JSX the way
// Babel does for these files.
//
// TypeScript's grammar is a superset of JavaScript's with one class of exception: text both read
// differently, chiefly `a < b > (c)`, comparisons to Babel and a generic call to TypeScript. Valid
// JavaScript never contains a TypeScript-only node, so one in the tree is either such an ambiguity
// or a file Babel would reject. The file is then read again as JavaScript (parseComparisons), and one that
// still holds such a node is refused rather than printed as TypeScript.
//
// The tree is typescript-estree's with Babel's one postprocess difference: see ConvertForBabel.
func ParseJavaScript(fileName string, text string, nodes *Arena) (*Node, []*Node, *StrippedText, error) {
	sourceFile := ParseSourceFile(fileName, ReplaceHashbang(text))
	program, comments, convertForBabelError := ConvertForBabel(sourceFile, nodes)
	if convertForBabelError != nil {
		return nil, nil, nil, convertForBabelError
	}
	if found := findTypeScriptNode(program); found != nil {
		compared, areComparisons := parseComparisons(sourceFile, fileName, comments, nodes)
		if !areComparisons {
			// A file Babel would refuse, so it's marked as one that doesn't parse, never as a broken formatter.
			// Flow's annotations read as TypeScript's here, so the words name neither.
			reason := "a JavaScript file can't hold type annotations or other typed syntax (" + found.Type() + ")"
			return nil, nil, nil, printing.SyntaxAtOffset(
				fmt.Errorf("%s: %s", fileName, reason), reason, text, found.Start())
		}
		program = compared
	}
	program, comments, stripped := Postprocess(program, comments, text)
	return program, comments, stripped, nil
}

// parseComparisons is the tree of a JavaScript file in which TypeScript's grammar reads comparisons as type arguments,
// as in `f(a < b, c > (d))` (#ac18der), and false when it's no such file. read is the file as that grammar read it, and
// comments are its own, as collected.
//
// TypeScript's parser never reads type arguments in a file it's told is JavaScript, but there it also makes syntax of
// what JSDoc comments say, and it takes those to be the comments that open with two stars. So it's handed the text with
// each one's second star blanked, which moves nothing, and the caller's comments keep theirs. Two readings that find
// different comments don't agree on what is code, and then neither is trusted. In a Flow file `f<string>(value)` is the
// typed call it looks like, so that is refused as it was, never printed as comparisons. So is one in a file that holds
// what only TypeScript or Flow has, `import type` or `private`, which the parser lists for a file it's told is
// JavaScript (and what it leaves off that list, holdsUnlistedTypedSyntax).
func parseComparisons(read *ast.SourceFile, fileName string, comments []*Node, nodes *Arena) (*Node, bool) {
	if isFlowFile(read, comments) {
		return nil, false
	}
	unstarred := []byte(read.Text())
	for _, comment := range comments {
		if comment.Is("Block") && strings.HasPrefix(comment.String("value"), "*") {
			unstarred[comment.Start()+len("/*")] = ' '
		}
	}
	// Collected again, since looking for casts merges comments that touch, in place.
	castEnds := typeCastCommentEndsOf(collectComments(read))
	asJavaScript := parseAs(fileName, string(unstarred), core.ScriptKindJS, false)
	if len(asJavaScript.JSDiagnostics()) > 0 {
		return nil, false
	}
	program, found, convertError := convert(asJavaScript, castEnds, nodes)
	if convertError != nil || findTypeScriptNode(program) != nil || holdsUnlistedTypedSyntax(program) {
		return nil, false
	}
	return program, slices.EqualFunc(comments, found, func(first *Node, second *Node) bool {
		return first.Range == second.Range
	})
}

// holdsUnlistedTypedSyntax is whether the tree under node holds what only TypeScript has, though the parser doesn't
// list it for a JavaScript file and no node's type says so: a definite `b!` with no type, or a parameter named `this`.
// A property named `this` is JavaScript, so only a function's parameters are asked.
func holdsUnlistedTypedSyntax(node *Node) bool {
	return node.Bool("definite") ||
		slices.ContainsFunc(node.List("params"), func(parameter *Node) bool {
			return parameter.Is("Identifier") && parameter.String("name") == "this"
		}) ||
		slices.ContainsFunc(ChildNodes(node), holdsUnlistedTypedSyntax)
}

var flowPragmaPattern = regexp.MustCompile(`@(?:no)?flow\b`)

// isFlowFile is upstream's isFlowFile, src/language-js/parse/babel.js: a comment ahead of the file's first code names
// Flow. comments are the file's own, in order.
func isFlowFile(sourceFile *ast.SourceFile, comments []*Node) bool {
	firstCode := scanner.SkipTrivia(sourceFile.Text(), 0)
	return slices.ContainsFunc(comments, func(comment *Node) bool {
		return comment.Start() < firstCode && flowPragmaPattern.MatchString(comment.String("value"))
	})
}

// findTypeScriptNode is the first node, depth first, whose type is one only TypeScript produces.
func findTypeScriptNode(node *Node) *Node {
	if strings.HasPrefix(node.Type(), "TS") {
		return node
	}
	for _, child := range ChildNodes(node) {
		if found := findTypeScriptNode(child); found != nil {
			return found
		}
	}
	return nil
}

// ParseSourceFile parses one file with typescript-go, choosing the script kind by extension, and leaving
// whether it is a module to TypeScript's own detection.
func ParseSourceFile(fileName string, text string) *ast.SourceFile {
	return parseSourceFile(fileName, text, false)
}

// parseSourceFile is ParseSourceFile, with the file a module whatever it holds when asModule is set:
// typescript-estree's sourceType "module", which sets every file's external module indicator.
func parseSourceFile(fileName string, text string, asModule bool) *ast.SourceFile {
	return parseAs(fileName, text, scriptKindOf(fileName), asModule)
}

// parseAs is parseSourceFile with the script kind given.
func parseAs(fileName string, text string, scriptKind core.ScriptKind, asModule bool) *ast.SourceFile {
	rooted := fileName
	if !tspath.IsRootedDiskPath(rooted) {
		rooted = "/" + strings.TrimPrefix(rooted, "/")
	}
	rooted = tspath.NormalizePath(rooted)
	return parser.ParseSourceFile(
		ast.SourceFileParseOptions{
			FileName:                       tspath.RootedFilePath(rooted),
			PathKey:                        tspath.PathKey(rooted),
			ExternalModuleIndicatorOptions: ast.ExternalModuleIndicatorOptions{Force: asModule},
		},
		text,
		scriptKind,
	)
}

// scriptKindOf is the script kind ParseSourceFile parses a file as, chosen by extension.
func scriptKindOf(fileName string) core.ScriptKind {
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".tsx":
		return core.ScriptKindTSX
	case ".js", ".jsx", ".mjs", ".cjs":
		// TSX, not JS: see ParseJavaScript.
		return core.ScriptKindTSX
	}
	return core.ScriptKindTS
}

// ReplaceHashbang is upstream's replaceHashbang: `#!` becomes `//`, the same length.
func ReplaceHashbang(text string) string {
	if strings.HasPrefix(text, "#!") {
		return "//" + text[2:]
	}
	return text
}
