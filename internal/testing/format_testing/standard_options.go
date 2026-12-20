// Package format_testing holds what the printers' tests share about the options they format with. It links no rule
// set, so a printer's test reads the standard format without installing the sets cohere carries, and an edit to a set
// reruns none of the printers' tests (#fhsb5ay).
package format_testing

import "github.com/system-inc/cohere/internal/format/format_options"

// StandardForPrinterTests are the standard format's options, the block cohere:typescript carries, spelled out for a
// test that has no sets installed to read it from. format_options.StandardOptions reads the block itself, and
// internal/format/native holds the two equal field by field. A function rather than a variable, so a test that
// changes one option changes its own copy and never another test's.
func StandardForPrinterTests() format_options.Options {
	return format_options.Options{
		TabWidth:        4,
		UseTabs:         false,
		Semi:            true,
		SingleQuote:     true,
		PrintWidth:      120,
		TrailingComma:   "all",
		BracketSpacing:  true,
		BracketSameLine: false,
		ArrowParens:     "always",
		EndOfLine:       "lf",
	}
}
