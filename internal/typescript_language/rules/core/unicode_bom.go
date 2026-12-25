package core

import (
	"encoding/json"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

var messageUnicodeBomExpected = rule.Message{
	Id: "expected",
	Description: "This file is configured to start with a byte order mark and does not. The mark " +
		"is what tells a reader that has no other signal which encoding and endianness the bytes " +
		"are in, so a project that requires it wants every file to carry it rather than most.",
}

var messageUnicodeBomUnexpected = rule.Message{
	Id: "unexpected",
	Description: "This file starts with a byte order mark. In a project that is already UTF-8 " +
		"everywhere the mark carries no information and is invisible in an editor, while tools " +
		"that read the first bytes literally see it: a shell script stops being executable, a " +
		"concatenated bundle gains a stray character mid-file, and a diff shows a change on a " +
		"line nobody edited.",
}

// UnicodeBomSetting is which of the two things this rule enforces.
//
// A string rather than a bool because upstream's option is a string enum and the two spellings are
// what a config author writes. Keeping the name means a misconfiguration reads as a misconfiguration
// rather than as a silently-false flag.
type UnicodeBomSetting string

const (
	// UnicodeBomAlways requires every file to begin with the mark.
	UnicodeBomAlways UnicodeBomSetting = "always"

	// UnicodeBomNever forbids it, which is upstream's default.
	UnicodeBomNever UnicodeBomSetting = "never"
)

// UnicodeBomOptions carries upstream's single positional option.
//
// The pointer is the point. Upstream's `defaultOptions: ["never"]` means an absent option forbids
// the mark, so the zero value of a plain `UnicodeBomSetting` field is the empty string, which
// matches neither arm and makes the rule silent on every file it is meant to catch. A rule
// configured as bare `"error"` in the live config is exactly that case, and it is the common one.
// Keeping the wire value nullable is what lets `DefaultUnicodeBomSettings` fill it in rather than
// having an inversion decided by Go's zero value.
type UnicodeBomOptions struct {
	Require *UnicodeBomSetting
}

// DefaultUnicodeBomSettings is what an unconfigured rule enforces: upstream's `never`.
func DefaultUnicodeBomSettings() UnicodeBomOptions {
	never := UnicodeBomNever
	return UnicodeBomOptions{Require: &never}
}

// DecodeUnicodeBomOptions turns the configured value into options.
//
// Hand-rolled rather than `rule.DecodeOptionsInto` for two reasons that both matter here and only
// the first is the usual one.
//
// The generic helper errors on empty input, the config layer turns that error into nil for a rule
// whose options are not required, and the rule then reads nil as a zero value. For an option
// defaulting to `false` that is harmless; for this one it is an inversion, because the default is
// `never` and the zero value is the empty string, which reports nothing at all.
//
// The second reason is the wire shape. Upstream's option is a bare string at the top of its schema
// array, so a config writes `["error", "always"]` and cohere's config layer strips the tuple before
// dispatch: what arrives here is the JSON `"always"`, not `["always"]` and not `{"require":...}`.
// A decoder built by naming a struct field could not read that at all.
//
// An unrecognised string is an error rather than a silent fallback to the default. A config saying
// `"alway"` is a mistake somebody made, and turning it into `never` would enforce the opposite of
// what they wrote with nothing anywhere saying so.
func DecodeUnicodeBomOptions(raw []byte) (UnicodeBomOptions, error) {
	if len(raw) == 0 {
		return DefaultUnicodeBomSettings(), nil
	}

	var configured string
	if decodeError := json.Unmarshal(raw, &configured); decodeError != nil {
		return DefaultUnicodeBomSettings(), decodeError
	}

	setting := UnicodeBomSetting(configured)
	switch setting {
	case UnicodeBomAlways, UnicodeBomNever:
		return UnicodeBomOptions{Require: &setting}, nil
	}
	return DefaultUnicodeBomSettings(), &unicodeBomUnknownSetting{configured: configured}
}

// UnicodeBom requires or forbids a byte order mark at the start of a file.
//
//	valid (always):   <mark> var a = 123;
//	valid (never):    var a = 123;
//	valid (never):    var a = 123; <mark>   the mark only counts at position zero
//	invalid (always): var a = 123;
//	invalid (never):  <mark> var a = 123;
//
// # The default is `never` and getting that wrong makes the rule silent rather than loud
//
// Upstream declares `defaultOptions: ["never"]`, so a rule configured as a bare severity forbids the
// mark. Measured against the installed build at 10.8.1: `unicode-bom: "error"` on a marked file
// reports `unexpected`, identically to the explicit `["error", "never"]`. That is the case the live
// config produces and the case a zero-valued options struct would get wrong, which is why the
// decoder above is hand-rolled and why a fixture routes nil through it.
//
// # Where the mark is
//
// Not in the file's text. The compiler's reader drops it, as ESLint's does into a `hasBOM` flag, so
// the rule asks rule.Context.ByteOrderMark, which holds what the run saw in the bytes it read. Only a
// mark at the file's first byte is one. Anywhere else, at the end of a file say, it is an ordinary
// zero-width no-break space, and clean under `never`, which is upstream's own third valid case.
//
// A UTF-16 file has a mark of its own that says how to read it. It satisfies `always`, and `never`
// leaves it alone: without it the file couldn't be read, and ESLint, which reads every file as UTF-8,
// has no such file to answer for.
//
// # Where the finding points
//
// Upstream reports with an explicit `loc: {line: 1, column: 0}` and no end, which is line 1 column
// 1 in the one-based numbering a reader sees, and it does that for both arms including the one where
// the mark is absent. The empty range at the start of the text is that place.
//
// # The repair, and why one pass removes one mark
//
// Both arms are fixable and upstream declares `fixable: "whitespace"`. The mark is no part of the text
// a fix's range counts in, so the repair says what becomes of it (rule.ByteOrderMarkEdit), as
// upstream's says it with the range `[-1, 0)`.
//
// A file beginning with the mark twice reports once and this rule's single fix removes one of them,
// leaving a file that still begins with a mark. That is not a defect and it matches upstream:
// measured, `linter.cohere` on a doubled mark returns exactly one message carrying one fix, and it
// is `cohereAndFix`'s re-lint loop, not the rule, that strips the second on a later pass. A port
// removing both in one edit would be doing something upstream's rule never does.
var UnicodeBom = rule.Rule[UnicodeBomOptions]{
	Name: "unicode-bom",
	Run: func(ruleContext rule.Context, options rule.Given[UnicodeBomOptions]) rule.Listeners {
		// A rule configured as a bare severity is handed nil, which the type assertion turns into a
		// zero-valued struct whose Require is nil. That is the live config's shape, so the fallback
		// below is the ordinary path rather than a defensive one.
		settings, _ := options.Read()
		if settings.Require == nil {
			settings = DefaultUnicodeBomSettings()
		}
		require := *settings.Require

		return rule.Listeners{
			ast.KindSourceFile: func(node *ast.Node) {
				start := core.NewTextRange(0, 0)
				switch {
				case require == UnicodeBomAlways && ruleContext.ByteOrderMark == rule.ByteOrderMarkNone:
					ruleContext.ReportRangeWithFixes(start, messageUnicodeBomExpected, rule.InsertByteOrderMark())
				case require == UnicodeBomNever && ruleContext.ByteOrderMark == rule.ByteOrderMarkUtf8:
					ruleContext.ReportRangeWithFixes(start, messageUnicodeBomUnexpected, rule.RemoveByteOrderMark())
				}
			},
		}
	},
}
