// Package format_options is what a file formats with: the options, Prettier's names for them, and how a
// directory resolves them from its repository's config.
//
// It carries no formatter, so the printers and the tests' recorded oracle answers, keyed by these
// options, share them without either importing the other.
package format_options

// Options are the Prettier settings a file formats with.
//
// The last five are the options a config in our repositories names beyond the five the standard format sets. Four
// of them are Prettier 3's defaults, so setting them changes nothing, and they are carried anyway so a resolved
// config is passed whole rather than filtered by someone's belief about which keys matter.
// BracketSameLine is the one that is not a default, and leaving it out makes a project's JSX that sets it
// measure against the wrong formatter.
type Options struct {
	TabWidth    int
	UseTabs     bool
	Semi        bool
	SingleQuote bool
	PrintWidth  int

	TrailingComma   string
	BracketSpacing  bool
	BracketSameLine bool
	ArrowParens     string
	EndOfLine       string
}
