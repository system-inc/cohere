package javascript

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/format/doc"
	"github.com/system-inc/cohere/internal/format/estree"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/printing"
)

// estreePrinter is upstream's printer, src/language-js/printers.js: the hooks the print core calls.
var estreePrinter = &printing.Printer[*estree.Node, *settings, printArguments]{
	Print:                printEstree,
	LocStart:             estree.LocStart,
	LocEnd:               estree.LocEnd,
	VisitorKeys:          estree.VisitorKeys,
	HasPrettierIgnore:    hasPrettierIgnore,
	PrintPrettierIgnored: printEstree,
	WillPrintOwnComments: willPrintOwnComments,
	CanAttachComment:     canAttachComment,
	IsBlockComment:       isBlockComment,
	PrintComment:         printComment,
	GetCommentChildNodes: getCommentChildNodes,
	HandleComments: printing.CommentHandlers[*estree.Node, *settings, printArguments]{
		OwnLine:   handleOwnLineComment,
		EndOfLine: handleEndOfLineComment,
		Remaining: handleRemainingComment,
	},
	AvoidAstMutation: true,
	Embed:            embed,
	MayHoldEmbed:     holdsTemplateLiteral,
	TemplateQuasis: func(node Node) ([]Node, bool) {
		if !node.Is("TemplateLiteral") {
			return nil, false
		}
		return node.List("quasis"), true
	},
}

// Format is Prettier's format for a TypeScript file: parse, attach comments, print to a doc, and lay the
// doc out. fileName decides JSX and is what upstream's options.filepath carries. textToDoc formats the
// languages a file embeds (GraphQL in a gql template), or is nil.
func Format(
	fileName string,
	text string,
	options format_options.Options,
	textToDoc printing.TextToDoc,
) (string, error) {
	return format(fileName, text, nil, options, "typescript", textToDoc)
}

// FormatParsed is Format with a tree of the text someone already parsed, which the formatter takes rather
// than parsing the file again where it is the tree a parse here would build (estree.ParseTypeScriptFrom).
// parsed may be nil.
func FormatParsed(
	fileName string,
	text string,
	parsed *ast.SourceFile,
	options format_options.Options,
	textToDoc printing.TextToDoc,
) (string, error) {
	return format(fileName, text, parsed, options, "typescript", textToDoc)
}

// FormatJavaScript is Prettier's format for a .js, .mjs, .cjs or .jsx file, which upstream parses with
// babel. The parser name matters to the printer only in print/key.js: under babel a numeric string
// key unquotes (`{ "1": a }` prints `{ 1: a }`), which TypeScript forbids.
func FormatJavaScript(
	fileName string,
	text string,
	options format_options.Options,
	textToDoc printing.TextToDoc,
) (string, error) {
	return format(fileName, text, nil, options, "babel", textToDoc)
}

// FormatJson is Prettier's format for a JSON or JSON with comments file, with the parser JsonParser picks.
// JSON embeds nothing.
func FormatJson(fileName string, text string, options format_options.Options) (string, error) {
	return format(fileName, text, nil, options, JsonParser(fileName), nil)
}

// JsonParser is the parser language-json/languages gives a file: a .jsonc file is JSON with Comments,
// whose jsonc parser takes a text of comments alone and keeps trailing commas; the files package
// managers write (package.json, package-lock.json, composer.json) use json-stringify, which prints the
// way JSON.stringify does; and every other .json file uses json. All but json-stringify print with the
// JavaScript printer.
func JsonParser(fileName string) string {
	if strings.EqualFold(filepath.Ext(fileName), ".jsonc") {
		return "jsonc"
	}
	switch filepath.Base(fileName) {
	case "package.json", "package-lock.json", "composer.json":
		return "json-stringify"
	}
	return "json"
}

// format parses, prints and lays out one file. Byte order marks and line endings, main/core.js's part,
// are normalized by the caller, native.Formatter, once for every printer.
func format(
	fileName string,
	text string,
	parsed *ast.SourceFile,
	options format_options.Options,
	parser string,
	textToDoc printing.TextToDoc,
) (string, error) {
	// The tree lives until the doc is laid out, and not a moment longer, so its nodes come from an arena
	// released once the text is printed (#fyw36kf).
	nodes := estree.AcquireArena()
	defer nodes.Release()
	// The doc's parts come from a slab released with the tree, for the same reason.
	docs := acquireDocMemory()
	defer docs.release()
	document, printToDocError := printToDoc(fileName, text, parsed, options, parser, "", textToDoc, nodes, docs)
	if printToDocError != nil {
		return "", printToDocError
	}
	return doc.Print(
		document,
		doc.Options{PrintWidth: options.PrintWidth, TabWidth: options.TabWidth, UseTabs: options.UseTabs,
			ExpectedLength: len(text)},
	), nil
}

// PrintToDoc is upstream's textToDoc (src/main/multiparser.js) for a JavaScript-family parser: the doc
// for text embedded in another language's file, with its trailing hardline stripped, for the outer
// printer to lay out at its own indentation. parser is "typescript", "babel", "json", "jsonc" or
// "json-stringify"; parentParser is the outer file's parser, which upstream sets on every embed.
func PrintToDoc(fileName string, text string, options format_options.Options, parser string, parentParser string,
	textToDoc printing.TextToDoc) (doc.Doc, error) {
	// The doc is laid out later, by the outer printer, so its tree outlives this call and comes from the heap.
	document, printToDocError := printToDoc(fileName, text, nil, options, parser, parentParser, textToDoc, nil, nil)
	if printToDocError != nil {
		return nil, printToDocError
	}
	return doc.StripTrailingHardline(document), nil
}

// printToDoc parses with the parser and prints the tree to a doc.
//
// The tree's nodes come from nodes, and the doc's parts from docs, or the heap when either is nil. A caller
// that passes them releases them only once the doc is laid out, since the doc is printed from the tree and
// is made of those parts. parsed is a tree of the text from the caller, or nil; the typescript parser takes
// it only where it is the tree it would build.
func printToDoc(
	fileName string,
	text string,
	parsed *ast.SourceFile,
	options format_options.Options,
	parser string,
	parentParser string,
	textToDoc printing.TextToDoc,
	nodes *estree.Arena,
	docs *docMemory,
) (document doc.Doc, printToDocError error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			document, printToDocError = nil, fmt.Errorf("formatting %s: %v", fileName, recovered)
		}
	}()

	var root *estree.Node
	var comments []*estree.Node
	var strippedText *estree.StrippedText
	printer := estreePrinter
	switch parser {
	case "typescript":
		root, comments, strippedText, printToDocError = estree.ParseTypeScriptFrom(fileName, text, parsed, nodes)
	case "babel":
		root, comments, strippedText, printToDocError = estree.ParseJavaScript(fileName, text, nodes)
	case "json":
		root, comments, printToDocError = estree.ParseJson(text, estree.JsonOptions{AllowComments: true})
		// main/normalize-format-options.js: the json parser never prints a trailing comma. jsonc is not
		// named there, so it prints one wherever trailingComma asks for it.
		options.TrailingComma = "none"
	case "jsonc":
		root, comments, printToDocError = estree.ParseJson(
			text,
			estree.JsonOptions{AllowComments: true, AllowEmpty: true},
		)
	case "json-stringify":
		root, comments, printToDocError = estree.ParseJson(text, estree.JsonOptions{})
		printer = estreeJsonPrinter
	default:
		printToDocError = fmt.Errorf("no parser %q", parser)
	}
	if printToDocError != nil {
		return nil, printToDocError
	}
	printOptions := &Options{
		Printer:      printer,
		OriginalText: text,
		Settings: &settings{
			Options:      options,
			FilePath:     fileName,
			Parser:       parser,
			ParentParser: parentParser,
			docs:         docs,
			strippedText: strippedText,
		},
		EmbeddedLanguageFormatting: "auto",
		TextToDoc:                  textToDoc,
		NodeCount:                  nodes.Length(),
	}
	return printing.PrintAstToDoc(root, comments, printOptions)
}

// hasPrettierIgnore is upstream's hasPrettierIgnore, utilities/is-ignored.js through printers.js.
func hasPrettierIgnore(path *Path) bool {
	return isIgnored(path)
}
