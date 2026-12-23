package native

import (
	"strings"

	"github.com/system-inc/cohere/internal/format/doc"
	"github.com/system-inc/cohere/internal/format/printing"
	ecmascripttext "github.com/system-inc/cohere/internal/text"
)

// refusingFrontMatter is format over text, a Markdown or CSS file, refused as a file that doesn't parse when its yaml
// front matter doesn't, at the line of the file where that stopped (#5cpafvg).
//
// Upstream prints front matter it can't read as written, and says nothing. Nothing else in a repository's checks reads
// it either, so the file would be called formatted with its front matter broken. The front matter is parsed once, by
// the embed that prints it, and its refusal is heard on the way: textToDoc is what format embeds other languages with.
func refusingFrontMatter(
	text string,
	textToDoc printing.TextToDoc,
	format func(textToDoc printing.TextToDoc) (string, error),
) (string, error) {
	var refusal error
	formatted, formatError := format(func(embedded string, parser string) (doc.Doc, error) {
		document, textToDocError := textToDoc(embedded, parser)
		if failure, isSyntax := printing.SyntaxFailureOf(textToDocError); isSyntax &&
			parser == printing.FrontMatterYamlParser {
			refusal = printing.SyntaxAt(textToDocError, inFile(text, embedded, failure))
		}
		return document, textToDocError
	})
	if formatError == nil {
		formatError = refusal
	}
	if formatError != nil {
		return "", formatError
	}
	return formatted, nil
}

// opensWithRule is whether text, a Markdown file's, opens with a horizontal rule: a `---` with an empty line after it.
// The printer reads everything from there to the next `---` as front matter, as upstream does, and prints it as written
// when it's no yaml, which is right for prose between two rules and nothing to report. Front matter is written against
// its `---`, so one broken behind an empty line is the only thing this leaves unsaid.
func opensWithRule(text string) bool {
	_, afterOpening, _ := strings.Cut(text, "\n")
	second, _, _ := strings.Cut(afterOpening, "\n")
	return ecmascripttext.TrimWhitespace(second) == ""
}

// inFile is failure, a refusal of the front matter alone, at its place in text, the file that opens with it.
func inFile(text string, frontMatter string, failure printing.SyntaxFailure) printing.SyntaxFailure {
	failure.Reason = "its front matter: " + failure.Reason
	before, _, isFound := strings.Cut(text, frontMatter)
	if !isFound || failure.Line == 0 {
		return failure
	}
	if failure.Line == 1 {
		failure.Column += len(before) - strings.LastIndexByte(before, '\n') - 1
	}
	failure.Line += strings.Count(before, "\n")
	return failure
}
