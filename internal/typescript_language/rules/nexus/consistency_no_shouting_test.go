package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const shoutingFile = "/repository/source/Thing.ts"

func TestConsistencyNoShoutingFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		words      []string
	}{
		{"shouted word in a line comment", "// NEVER cache this\nexport const Value = 1;\n", []string{"NEVER"}},
		{
			"shouted word in a block comment",
			"/* this is REALLY important */\nexport const Value = 1;\n",
			[]string{"REALLY"},
		},
		{"banner line", "// DO NOT EDIT\nexport const Value = 1;\n", []string{"DO", "NOT", "EDIT"}},
		{"shouted two-letter word", "// this IS the one\nexport const Value = 1;\n", []string{"IS"}},
		{"shouted word in jsdoc", "/** ALWAYS returns a copy */\nexport const Value = 1;\n", []string{"ALWAYS"}},
		// An unterminated backtick must not mask the rest of the comment. If it did, opening a
		// backtick would be a way to turn the rule off for everything after it.
		{
			"unclosed backtick does not mask the rest",
			"// `code and then NEVER do this\nexport const Value = 1;\n",
			[]string{"NEVER"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			expectShoutedWords(test, result, testCase.sourceText, testCase.words...)
		})
	}
}

func TestConsistencyNoShoutingStaysSilent(test *testing.T) {
	test.Parallel()

	// These are the discriminating cases. A rule that only detects capitals would fire on every
	// one of them, and a rule that fires on ordinary technical prose is a rule people disable.
	cases := []struct {
		name       string
		sourceText string
	}{
		{"ordinary prose", "// parse the body before validating it\nexport const Value = 1;\n"},
		{"allowlisted acronyms", "// the JSON body arrives over HTTP from the API\nexport const Value = 1;\n"},
		{"consonant cluster acronym", "// send it over RPC to the DB\nexport const Value = 1;\n"},
		{"backticked identifier", "// the `NOT_FOUND` branch returns early\nexport const Value = 1;\n"},
		{"backticked shouted word", "// the `NEVER` constant is a sentinel\nexport const Value = 1;\n"},
		{"identifier with underscore", "// read DATABASE_URL from the environment\nexport const Value = 1;\n"},
		{"identifier with a digit", "// the H3 heading and the C1 column\nexport const Value = 1;\n"},
		{"currency code", "// amounts in KRW have no minor unit\nexport const Value = 1;\n"},
		{"local area network", "// reachable once the LAN is up\nexport const Value = 1;\n"},
		{"double quoted literal", "// \"ORDER STATUS\" is the column label\nexport const Value = 1;\n"},
		{"single quoted token", "// pass 'US' as the region\nexport const Value = 1;\n"},
		{"fenced block", "/*\n * ```\n * NEVER DO THIS\n * ```\n */\nexport const Value = 1;\n"},
		{"command line", "/*\n * git commit --amend NEVER\n */\nexport const Value = 1;\n"},
		{"two-letter abbreviation", "// the IP address and the OS version\nexport const Value = 1;\n"},
		{"notation shorthand", "// TODO: handle the empty case\nexport const Value = 1;\n"},
		{"no comments at all", "export const Value = 1;\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// The 2026-10-01 rule review hand-checked every finding. Five were acronyms the vowel test misread as
// raised voice, and each of those acronyms sits here in a comment of its own, in the same comment form
// the review found it in. `TUI` and `FHIR` are on the safe list and stay silent bare. `ARP`, `CDATA` and
// `CAF` left it when it was kept to the words every reader knows (#158ma2r), so each stays silent spelled
// out once or in backticks, and reports bare. Each kind of true positive from the same review sits
// beside them, so the safe list growing can never quietly swallow a real shout or a code constant that
// still owes its backticks.
func TestConsistencyNoShoutingKnowsTheAcronymsTheReviewFound(test *testing.T) {
	test.Parallel()

	silent := []struct {
		name       string
		sourceText string
	}{
		{"TUI in a jsdoc block",
			"/**\n * A weather station's TUI redraws the barometer pane before the first reading arrives\n */\nexport const Value = 1;\n"},
		{"TUI in a line comment",
			"// every sensor draws its gauge into the TUI through the same two panes.\nexport const Value = 1;\n"},
		{"ARP spelled out once in a block comment",
			"/*\n * the gauge answered on port 4100 for a whole season, seen by the address resolution protocol (ARP)\n * as ARP who-has every\n */\nexport const Value = 1;\n"},
		{"CDATA in backticks in a line comment",
			"// angle brackets are literal inside `CDATA`. Strip the one wrapper the feed adds\nexport const Value = 1;\n"},
		{"CAF spelled out once beside backticked names",
			"// Saves the chime named by `tone` (a file name or a preset) as a Core Audio Format (CAF) file,\n// a CAF at `destinationPath`\nexport const Value = 1;\n"},
		// Added after the review: the health-records interoperability standard, beside double-quoted
		// capital codes.
		{"FHIR beside double-quoted codes",
			"// FHIR observation status: \"F\" = Final, \"P\"/\"PP\"/\"C\"/\"CC\" = preliminary or corrected.\nexport const Value = 1;\n"},
	}
	for _, testCase := range silent {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}

	fires := []struct {
		name       string
		sourceText string
		words      []string
	}{
		// The acronyms the list no longer keeps report bare, in the comment forms the review found them in.
		{"ARP bare in a block comment",
			"/*\n * the gauge answered on port 4100 for a whole season (seen on the wire 2026-03-14 as ARP who-has every\n */\nexport const Value = 1;\n",
			[]string{"ARP"}},
		{"CDATA bare in a line comment",
			"// angle brackets are literal inside CDATA. Strip the one wrapper the feed adds\nexport const Value = 1;\n",
			[]string{"CDATA"}},
		{"CAF bare beside backticked names",
			"// Saves the chime named by `tone` (a file name or a preset) as a CAF file at `destinationPath`\nexport const Value = 1;\n",
			[]string{"CAF"}},
		// An errno name is a literal the reader matches against what the system emits, so it is code
		// and owes backticks. A dictionary test would read it as an acronym and let it through.
		{"errno name in a block comment",
			"/*\n * opening a pipe that has no reader fails ENXIO and the sampler drops the frame. Harmless,\n */\nexport const Value = 1;\n",
			[]string{"ENXIO"}},
		{"emphasis in a block comment",
			"/*\n * the cache may lag BECAUSE the poll is only a hint: the stored reading\n */\nexport const Value = 1;\n",
			[]string{"BECAUSE"}},
		{"emphasis in a jsdoc block",
			"/**\n * This YIELDS. It says nothing about which reading arrived, since it cannot tell\n */\nexport const Value = 1;\n",
			[]string{"YIELDS"}},
		{"banner, a two-letter word and a later shout",
			"/*\n * EXPORTS MUST BE READABLE TWICE. A station name prints in FULL, never trim() to the column width: a\n */\nexport const Value = 1;\n",
			[]string{"EXPORTS", "MUST", "BE", "READABLE", "TWICE", "FULL"}},
		{"emphasis before a backticked name",
			"/*\n * DO NOT rename this field to `gustSpeedMaximum` along with the rest of the\n */\nexport const Value = 1;\n",
			[]string{"DO", "NOT"}},
		{"emphasis beside a two-letter abbreviation",
			"// right back out. A gap is a LOUD failure with nearby stations named by ID, never a quiet\nexport const Value = 1;\n",
			[]string{"LOUD"}},
	}
	for _, testCase := range fires {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			expectShoutedWords(test, result, testCase.sourceText, testCase.words...)
		})
	}
}

// The ruling on the review: all caps belongs in backticks, single quotes or double quotes unless
// it is on the safe list. An apostrophe is the same character as an opening quote, and a naive
// pair-match swallows the rest of a sentence, so these pin the boundaries nexus reads a single-quoted
// phrase by: the opening quote follows no letter or digit and precedes no space, the closing one
// follows no space and precedes no letter or digit, all on one line.
func TestConsistencyNoShoutingMasksASingleQuotedPhrase(test *testing.T) {
	test.Parallel()

	silent := []struct {
		name       string
		sourceText string
	}{
		{"quoted sql phrase", "// a 'RENAME COLUMN' statement is not idempotent\nexport const Value = 1;\n"},
		{
			"quoted phrase at the start of the comment",
			"// 'ON CONFLICT DO NOTHING' keeps the first row\nexport const Value = 1;\n",
		},
		{
			"quoted phrase before punctuation",
			"// the pragma reads 'SYNCHRONOUS FULL', then commits\nexport const Value = 1;\n",
		},
		// A leading apostrophe after a space and a plural possessive later on the line meet both
		// boundaries, so they read as a quoted phrase of any length, as nexus reads them (Nexus
		// 81002da). The price of passing 'do NOT disturb' is this pair.
		{
			"a leading apostrophe and a plural possessive pair",
			"// the '90s were LOUD and the users' data was quiet\nexport const Value = 1;\n",
		},
	}
	for _, testCase := range silent {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}

	fires := []struct {
		name       string
		sourceText string
		words      []string
	}{
		// A plural possessive is an apostrophe after a letter. It must not open a quote that the
		// next apostrophe closes, or the shout between them disappears.
		{
			"possessive apostrophe opens nothing",
			"// the users' data is NEVER cached by the dogs' walker\nexport const Value = 1;\n",
			[]string{"NEVER"},
		},
		{
			"contraction opens nothing",
			"// don't EVER cache what isn't yours\nexport const Value = 1;\n",
			[]string{"EVER"},
		},
		// The apostrophe after `BOSS` follows a letter, so it opens nothing, and the closing apostrophe
		// after `ORDERS` must not pair with it to hide `ORDERS`.
		{
			"opening quote glued to a letter",
			"// the BOSS'S ORDERS' wording\nexport const Value = 1;\n",
			[]string{"BOSS", "ORDERS"},
		},
		{
			"closing quote glued to a letter",
			"// a 'RENAME COLUMN'd table is NEVER safe\nexport const Value = 1;\n",
			[]string{"RENAME", "COLUMN", "NEVER"},
		},
		{
			"lowercase inside the quotes",
			"// the 'tis season, NEVER the 'quiet' one\nexport const Value = 1;\n",
			[]string{"NEVER"},
		},
		{
			"shout outside a quoted phrase",
			"// 'NOT NULL' is ALWAYS enforced\nexport const Value = 1;\n",
			[]string{"ALWAYS"},
		},
	}
	for _, testCase := range fires {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			expectShoutedWords(test, result, testCase.sourceText, testCase.words...)
		})
	}
}

// An indented code block is code, like a fence (#vy055vj): a sandbox command's `TMPDIR` and `$HOME` are
// not a raised voice. The blank line before it is what makes it a block; an indented line straight
// after prose continues the paragraph and is still read. A block comment's own indentation is set
// aside first, so only a block indented past the gutter counts. Mirrors nexus's Shouting.test.ts.
func TestConsistencyNoShoutingMasksAnIndentedCodeBlock(test *testing.T) {
	test.Parallel()

	silent := []struct {
		name       string
		sourceText string
	}{
		{
			"indented block in a block comment",
			"/**\n * Run it sandboxed:\n *\n *     TMPDIR=$HOME/tmp sandbox-exec -f profile.sb node run.mjs\n */\nexport const Value = 1;\n",
		},
		{"tab-indented block", "/*\nRun it:\n\n\tHOME=/x TMPDIR=/y node run.mjs\n*/\nexport const Value = 1;\n"},
		{
			"fenced block, the control",
			"/**\n * Run it:\n * ```\n * TMPDIR=$HOME/tmp node run.mjs\n * ```\n */\nexport const Value = 1;\n",
		},
	}
	for _, testCase := range silent {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}

	fires := []struct {
		name       string
		sourceText string
		words      []string
	}{
		{
			"indented line straight after prose",
			"/*\nThis is prose\n    and you must NEVER do it\n*/\nexport const Value = 1;\n",
			[]string{"NEVER"},
		},
		{
			"prose after an indented block",
			"/**\n * Run:\n *\n *     HOME=/x run\n *\n * Then ALWAYS check.\n */\nexport const Value = 1;\n",
			[]string{"ALWAYS"},
		},
		{
			"a deeply indented comment line is prose",
			"export function run() {\n    /**\n     * You must NEVER do this.\n     */\n    return 1;\n}\n",
			[]string{"NEVER"},
		},
	}
	for _, testCase := range fires {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			expectShoutedWords(test, result, testCase.sourceText, testCase.words...)
		})
	}
}

// The ruling: a quoted all-caps phrase is a literal, and a block comment that reflows a quote onto the
// next line has not unquoted it. The first silent row is a four-line block comment whose quote opens on
// one line and closes behind the next line's gutter, with an apostrophe inside the quote and another
// after it, so the apostrophes cannot pair into a mask of their own. The reporting rows pin the
// edges: capitals after the closing quote, a stray inch mark with nothing on the next line to close
// it, and a quote that only closes two lines later (one wrap is the limit).
func TestConsistencyNoShoutingMasksADoubleQuoteThatWraps(test *testing.T) {
	test.Parallel()

	silent := []struct {
		name       string
		sourceText string
	}{
		{"a quote wrapped behind a gutter",
			"/*\n * The station log keeps each alarm whole, so a reader sees the text the way the device sent it,\n * which on the night the rain gauge flooded was \"the sensor's\n * lid is OPEN\" until the drain cleared. Matches the gauge's own panel.\n */\nexport const Value = 1;\n"},
		{"a wrapped quote after a one-line quote on the same line",
			"/*\n * \"ok\" then \"a phrase that\n * says NEVER\" here\n */\nexport const Value = 1;\n"},
	}
	for _, testCase := range silent {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}

	fires := []struct {
		name       string
		sourceText string
		words      []string
	}{
		{"capitals after the closing quote on the next line",
			"/*\n * the \"quiet\n * phrase\" is NEVER loud\n */\nexport const Value = 1;\n", []string{"NEVER"}},
		{"a stray inch mark opens nothing",
			"/*\n * a 5\" board\n * is NEVER warped\n */\nexport const Value = 1;\n", []string{"NEVER"}},
		{"a quote that closes two lines later",
			"/*\n * the \"first\n * line is NEVER\n * closed\" here\n */\nexport const Value = 1;\n",
			[]string{"NEVER"}},
	}
	for _, testCase := range fires {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			expectShoutedWords(test, result, testCase.sourceText, testCase.words...)
		})
	}
}

// The message has to name what it saw, and the finding has to sit on it. A finding that says only
// "this comment shouts", over the whole comment, makes the reader rescan a paragraph to find the
// word that tripped it.
func TestConsistencyNoShoutingReportsEachWordAtTheWord(test *testing.T) {
	test.Parallel()

	sourceText := "// NEVER cache this, it is REALLY bad, NEVER\nexport const Value = 1;\n"
	result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, sourceText)
	expectShoutedWords(test, result, sourceText, "NEVER", "REALLY", "NEVER")
	// The second `NEVER` is the comment's last word, so a finding still covering the comment would
	// start where the first one does.
	if result.Diagnostics[0].Range.Pos() == result.Diagnostics[2].Range.Pos() {
		test.Fatalf("both findings on `NEVER` start at %d", result.Diagnostics[0].Range.Pos())
	}
}

// A run of // lines is one text, as a block comment is, so a backtick pair or a fence wrapped across
// its lines masks what it holds (the corpus's sh04, sh05 and sh14). What ends a run is structure: a
// blank line, code between the comments, or a block comment, and each pins one of those edges with
// the words its two halves then report alone.
func TestConsistencyNoShoutingMasksARunOfLineCommentsAsOneText(test *testing.T) {
	test.Parallel()

	silent := []struct {
		name       string
		sourceText string
	}{
		{"a backtick pair across two lines", "// The flag `KEEP\n// GOING` stays set.\nexport const Value = 1;\n"},
		{"a fence across the lines", "// Run this:\n// ```\n// MAKE BUILD\n// ```\nexport const Value = 1;\n"},
		// Pairing backticks alone would join the fence's third with the stray one and read what
		// follows it, so this holds the fence mask itself.
		{
			"a fence holding a stray backtick",
			"// Run this:\n// ```\n// say ` then STOP\n// ```\nexport const Value = 1;\n",
		},
		{"a double quote across two lines", "// the \"quiet\n// PHRASE\" stays\nexport const Value = 1;\n"},
		{
			"an indented run",
			"export function run() {\n    // The flag `KEEP\n    // GOING` stays set.\n    return 1;\n}\n",
		},
		{"a run after a trailing comment", "export const Value = 1; // The flag `KEEP\n// GOING` stays set.\n"},
	}
	for _, testCase := range silent {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}

	fires := []struct {
		name       string
		sourceText string
		words      []string
	}{
		{
			"a blank line ends the run",
			"// The flag `KEEP\n\n// GOING` stays set.\nexport const Value = 1;\n",
			[]string{"KEEP", "GOING"},
		},
		{
			"code between the comments ends the run",
			"export const First = 1; // The flag `KEEP\nexport const Second = 2; // GOING` stays set.\n",
			[]string{"KEEP", "GOING"},
		},
		{
			"a block comment is not part of a run",
			"/* The flag `KEEP */\n// GOING` stays set.\nexport const Value = 1;\n",
			[]string{"KEEP", "GOING"},
		},
		{
			"each line reports its own words where they are",
			"// The first line is quiet,\n// and this one is NEVER quiet.\nexport const Value = 1;\n",
			[]string{"NEVER"},
		},
	}
	for _, testCase := range fires {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			expectShoutedWords(test, result, testCase.sourceText, testCase.words...)
		})
	}
}

// A comment is masked without its delimiters (#xfa3q6w), as cohere-go reads a `//` line and ESLint a
// comment's value. The command patterns anchor at a line's start, so read with its slashes a `//` command
// line, or a one-line block comment holding one, was prose and its capitals shouted, while the same line
// behind a block comment's gutter was masked. The reporting rows pin that a shout is still found, at the
// word, now that every finding maps back through what the body cut from the front.
func TestConsistencyNoShoutingReadsACommentWithoutItsDelimiters(test *testing.T) {
	test.Parallel()

	silent := []struct {
		name       string
		sourceText string
	}{
		{"a command on a line comment", "// git commit --amend NEVER\nexport const Value = 1;\n"},
		{
			"a command behind a block comment's gutter",
			"/*\n * git commit --amend NEVER\n */\nexport const Value = 1;\n",
		},
		{"a command in a one-line block comment", "/* git commit --amend NEVER */\nexport const Value = 1;\n"},
		{"a command in a one-line jsdoc", "/** git commit --amend NEVER */\nexport const Value = 1;\n"},
		{
			"a command on a run's second line",
			"// Amend the last commit:\n// git commit --amend NEVER\nexport const Value = 1;\n",
		},
		{
			"a command on an indented run's second line",
			"export function run() {\n    // Amend it:\n    // git commit --amend NEVER\n    return 1;\n}\n",
		},
	}
	for _, testCase := range silent {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}

	fires := []struct {
		name       string
		sourceText string
		words      []string
	}{
		{"a shout on a line comment", "// this is NEVER ok\nexport const Value = 1;\n", []string{"NEVER"}},
		{
			"a shout in a one-line block comment",
			"/* this is NEVER ok */\nexport const Value = 1;\n",
			[]string{"NEVER"},
		},
		{"a shout in a one-line jsdoc", "/** this is NEVER ok */\nexport const Value = 1;\n", []string{"NEVER"}},
		{"a trailing line comment", "export const Value = 1; // this is NEVER ok\n", []string{"NEVER"}},
		// Two spaces after the slashes are one past the space every comment opens with, not an indented
		// code block, which blanking the slashes to spaces would have made of them.
		{
			"two spaces after the slashes",
			"//  this is NEVER ok\nexport const Value = 1;\n",
			[]string{"NEVER"},
		},
		{
			"two spaces after a block comment opens",
			"/*  this is NEVER ok */\nexport const Value = 1;\n",
			[]string{"NEVER"},
		},
		{
			"a shout after a command on a run",
			"// Amend it:\n// git commit --amend NEVER\n// and ALWAYS check.\nexport const Value = 1;\n",
			[]string{"ALWAYS"},
		},
	}
	for _, testCase := range fires {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			expectShoutedWords(test, result, testCase.sourceText, testCase.words...)
		})
	}

	// The exact column, written out: in both forms `NEVER` opens byte 11 of the line, its twelfth column, the
	// two delimiter bytes and the space after them before `this is `.
	for _, sourceText := range []string{"// this is NEVER ok\nexport const Value = 1;\n", "/* this is NEVER ok */\n"} {
		result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, sourceText)
		rule_testing.ExpectFindings(test, result, "shoutingInComment")
		if start := result.Diagnostics[0].Range.Pos(); start != 11 {
			test.Fatalf("the finding in %q starts at byte %d, not at `NEVER`'s byte 11", sourceText, start)
		}
	}
}

// The generated-code marker's capitals are fixed by go.dev/s/generatedcode, which tools match
// exactly, so the line is not read (the corpus's sh10). The convention counts it only before the
// file's first token and only as a line comment spelled exactly, so the same words anywhere else
// still report.
func TestConsistencyNoShoutingSetsAsideTheGeneratedMarker(test *testing.T) {
	test.Parallel()

	silent := []struct {
		name       string
		sourceText string
	}{
		{"the marker", "// Code generated by probe. DO NOT EDIT.\nexport const Value = 1;\n"},
		{
			"the marker after a header comment",
			"// Copyright the authors.\n// Code generated by probe. DO NOT EDIT.\nexport const Value = 1;\n",
		},
		{
			"the marker after a shebang",
			"#!/usr/bin/env node\n// Code generated by probe. DO NOT EDIT.\nconsole.log(1);\n",
		},
		{"the marker in a file with no code", "// Code generated by probe. DO NOT EDIT.\n"},
	}
	for _, testCase := range silent {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}

	fires := []struct {
		name       string
		sourceText string
		words      []string
	}{
		{
			"the marker's words after the first token",
			"export const Value = 1;\n// Code generated by probe. DO NOT EDIT.\n",
			[]string{"DO", "NOT", "EDIT"},
		},
		{
			"the marker's words in a block comment",
			"/* Code generated by probe. DO NOT EDIT. */\nexport const Value = 1;\n",
			[]string{"DO", "NOT", "EDIT"},
		},
		{
			"the marker without its period",
			"// Code generated by probe. DO NOT EDIT\nexport const Value = 1;\n",
			[]string{"DO", "NOT", "EDIT"},
		},
		{
			"the line after the marker is read",
			"// Code generated by probe. DO NOT EDIT.\n// and NEVER by hand\nexport const Value = 1;\n",
			[]string{"NEVER"},
		},
	}
	for _, testCase := range fires {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoShouting, shoutingFile, testCase.sourceText)
			expectShoutedWords(test, result, testCase.sourceText, testCase.words...)
		})
	}
}

// The ruling of 2026-11-06 (#4b337jk) is that shouting has no per-project allow list, so the rule registers
// with no decoder and the config layer refuses any option written for it, `allow` included. This reads the
// registration the catalog holds, as a lint run does; the config layer's refusal for that arity is
// TestTheShoutingRuleRefusesAnAllowList's, in the registry, through a written Cohere.jsonc. The
// text rules corpus cannot carry the row: a case's outcome is its findings, and its adapter stops at a
// refused option rather than judging it.
func TestConsistencyNoShoutingTakesNoOptions(test *testing.T) {
	test.Parallel()
	for _, entry := range rule.Registered() {
		if entry.Name != ConsistencyNoShouting.Name {
			continue
		}
		if entry.Arity != rule.OptionArityNone {
			test.Fatalf("%s registers a decoder of arity %q, so a config's `allow` list would load", entry.Name,
				entry.Arity)
		}
		return
	}
	test.Fatalf("%s is not registered", ConsistencyNoShouting.Name)
}

// expectShoutedWords asserts one finding per word, in order, each covering exactly that word in the
// source and naming it in its message.
func expectShoutedWords(test *testing.T, result rule_testing.Result, sourceText string, words ...string) {
	test.Helper()

	wantIds := make([]string, 0, len(words))
	for range words {
		wantIds = append(wantIds, "shoutingInComment")
	}
	rule_testing.ExpectFindings(test, result, wantIds...)
	for index, word := range words {
		diagnostic := result.Diagnostics[index]
		if covered := sourceText[diagnostic.Range.Pos():diagnostic.Range.End()]; covered != word {
			test.Fatalf("finding %d covers %q, expected the word %q", index, covered, word)
		}
		if !strings.Contains(diagnostic.Message.Description, `"`+word+`"`) {
			test.Fatalf("finding %d's message does not name %q: %s", index, word, diagnostic.Message.Description)
		}
	}
}
