package javascript

import (
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/format/doc"
	"github.com/system-inc/cohere/internal/format/estree"
)

// print/literal.js. The Babel literal types never occur in a typescript-estree tree; only Literal does.

// printLiteral is upstream's printLiteral.
func printLiteral(path *Path, options *Options) Doc {
	current := node(path)
	if regex, isRegex := current.Get("regex").(*estree.Regex); isRegex {
		return concatIn(path, textDoc(printRegex(regex)))
	}
	if current.Truthy("bigint") {
		return concatIn(path, textDoc(printBigInteger(current.String("raw"))))
	}
	switch value := current.Get("value").(type) {
	case estree.Number:
		return concatIn(path, textDoc(printNumber(current.String("raw"))))
	case estree.String:
		if isDirective(path) {
			return concatIn(path, textDoc(printDirective(current.String("raw"), options)))
		}
		return replaceEndOfLine(printString(current.String("raw"), options))
	case estree.Boolean:
		if value {
			return concatIn(path, doc.Text("true"))
		}
		return concatIn(path, doc.Text("false"))
	case nil:
		return concatIn(path, doc.Text("null"))
	case estree.Integer, *estree.Node, estree.Nodes, estree.Record, *estree.Regex, *estree.TemplateValue, estree.Values:
		// A Literal's value is never one of these, so they fall to the invariant below.
	}
	// Invariant: estree builds a Literal's value as a number, string, boolean or null, or sets regex or bigint
	// above, as upstream's printLiteral assumes.
	panic("unknown literal value")
}

// isDirective is upstream's isDirective.
func isDirective(path *Path) bool {
	if keyOf(path) != "expression" {
		return false
	}
	parent := parentOf(path)
	_, isString := parent.Get("directive").(estree.String)
	return parent.Is("ExpressionStatement") && isString
}

// printBigInteger is upstream's printBigInt.
func printBigInteger(raw string) string {
	return strings.ToLower(raw)
}

// printRegex is upstream's printRegex: the flags sorted.
func printRegex(regex *estree.Regex) string {
	flags := strings.Split(regex.Flags, "")
	sort.Strings(flags)
	return "/" + regex.Pattern + "/" + strings.Join(flags, "")
}

// printDirective is upstream's printDirective.
func printDirective(rawText string, options *Options) string {
	rawContent := rawText[1 : len(rawText)-1]
	if rawContent == "use strict" || !(strings.Contains(rawContent, `"`) || strings.Contains(rawContent, "'")) {
		enclosingQuote := `"`
		if settingsOf(options).SingleQuote {
			enclosingQuote = "'"
		}
		return enclosingQuote + rawContent + enclosingQuote
	}
	return rawText
}
