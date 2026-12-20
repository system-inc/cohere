package graphql

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/doc"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// Each snippet goes through this printer and through the embedded Prettier fork, and the two outputs must
// be equal. Snippets are written unformatted, so the oracle rewrites each one and an identity printer
// cannot pass; contains spells out what the case is about, so a printer and an oracle that both lost it
// cannot agree their way past it. Every case runs under every option set in formatOptionSets.
//
// The cases were cut (#zs1tjbq) from 15 to the 11 that catch mutants planted in the parser and the printer, 61 in
// the package, every one run against every case under every option set. The list keeps the smallest cover, one case
// for each mutant the golden caught, and its first case, and after the cut every mutant fails exactly the tests it
// failed before. A case added here needs its answers in the golden, which can never be recorded again.

type formatCase struct {
	name     string
	source   string
	contains []string
}

var formatCases = []formatCase{
	{
		name: "operations: named, anonymous, shorthand, every operation type",
		source: "query   Named($id:ID!,$first:Int=10 @deprecated){user(id:$id){id}}\n" +
			"query ($a:Int){a}\nquery{b}\n{c}\nmutation   M{d}\nsubscription S @live{e}\n" +
			"mutation($b:[String!]!=[\"x\"]){f}\n",
		contains: []string{
			"query Named($id: ID!, $first: Int = 10 @deprecated) {",
			"query ($a: Int) {",
			"query {",
			"\n{\n",
			"subscription S @live {",
		},
	},
	{
		name:   "fields: aliases, arguments, directives, nested selections, fragments",
		source: "query{alias:field(a:1,b:\"two\",c:THREE,d:null,e:true,f:false,g:1.5e3,h:$v,i:[1,2],j:{k:1,l:{m:2}})@include(if:$x)@skip(if:false){...Spread @defer ...on Type{x} ... @include(if:true){y} ...{z}}}\n",
		contains: []string{
			"alias: field(",
			"@include(if: $x) @skip(if: false) {",
			"...Spread @defer",
			"... on Type {",
			"... @include(if: true) {",
			"... {",
		},
	},
	{
		name:     "strings: escapes, unicode, and every block string shape",
		source:   "query{a(s:\"quote\\\" backslash\\\\ newline\\n tab\\t unicode\\u00e9 slash\\/\",t:\"\"\"   one line   \"\"\",u:\"\"\"\n\n\"\"\",v:\"\"\"\n    first\n      indented\n    has \\\"\"\" triple\n\"\"\",w:\"\")}\n",
		contains: []string{`\"`, `\\`, `\n`, "one line\n", "u: \"\"\"\n", `\"""`},
	},
	{
		name: "schema: schema, scalar, type, input, interface, enum, union, directive, and every extension",
		source: "\"schema description\" schema @a{query:Query mutation:Mutation subscription:Subscription}\n" +
			"extend schema @b\nextend schema{query:Q}\nscalar   Date @specifiedBy(url:\"https://example.com\")\n" +
			"extend scalar Date @c\n" +
			"type Query implements A&B @key(fields:\"id\"){\"field description\" field(\"argument description\" " +
			"a:Int=1 @d,b:[String!]!):String! @deprecated(reason:\"no\") other:Int}\n" +
			"extend type Query implements C{added:Int}\nextend type Query @e\ntype Empty\n" +
			"input In{a:Int=1 b:In2! @f}\nextend input In{c:String}\ninterface I implements J{a:Int}\n" +
			"extend interface I @g{b:Int}\n" +
			"enum E{\"value description\" A @h B}\nextend enum E{C}\nenum Bare\nunion U=|A|B\nextend union U=C\n" +
			"union Lone\n" +
			"\"\"\"directive description\"\"\" directive @dir(a:Int=1,b:String) repeatable on " +
			"FIELD|FRAGMENT_SPREAD|INLINE_FRAGMENT\n" +
			"directive @plain on QUERY\nextend directive @dir @i\n",
		contains: []string{
			"schema @a {",
			"extend schema @b\n",
			"type Query implements A & B @key(",
			"\"argument description\" a: Int = 1 @d",
			"type Empty\n",
			"union U = A | B",
			"repeatable on FIELD | FRAGMENT_SPREAD | INLINE_FRAGMENT",
			"extend directive @dir @i",
		},
	},
	{
		name:   "fragment arguments on definitions and spreads",
		source: "fragment F($a:Int=1,$b:String @deprecated) on T @dir{f(a:$a)}\nquery{...F(a:2,b:\"x\") @skip(if:false)}\n",
		contains: []string{
			"fragment F($a: Int = 1, $b: String @deprecated) on T @dir {",
			"...F(a: 2, b: \"x\") @skip(if: false)",
		},
	},
	{
		name:     "blank lines between definitions and members are kept, runs collapse to one",
		source:   "type A{a:Int\n\n\n\nb:Int\nc:Int}\n\n\n\ntype B{a:Int}\nquery{a\n\nb}\nenum E{A\n\nB}\n",
		contains: []string{"a: Int\n\n", "b: Int\n", "}\n\ntype B"},
	},
	{
		name: "comments: own line, end of line, between arguments, trailing spaces, end of file",
		source: "# leading the file   \n# ends in JavaScript-only whitespace\u00a0\f\ufeff\n\n# before a definition\n" +
			"type T { # after the brace\n  # own line before a field\n  a: Int # end of line\n" +
			"  b(\n  # before an argument\n  x: Int # after an argument\n  ): Int\n}\nquery { a # after a selection\n  # between selections\n  b }\n# end of file\n",
		contains: []string{
			"# leading the file\n",
			"# ends in JavaScript-only whitespace\n",
			"# end of line",
			"# end of file",
		},
	},
	{
		name: "comments: in variable definitions, object fields, list values, before a closing brace",
		source: "query Q(\n# before a variable\n$a:Int # after a variable\n$b:Int) @dir # after a directive\n{a(o:{\n" +
			"# before a field\nx:1 # after a field\ny:[1, # in a list\n2]})\n" +
			"# before the closing brace\n}\nenum E { A # after a value\n# own line before the end\n}\nunion U = # after the equals\nA | B\n",
		contains: []string{
			"# before a variable",
			"# after a field",
			"# before the closing brace",
			"# after the equals",
		},
	},
	{
		name:     "comments dangling in an empty list and an empty object",
		source:   "query{a(l:[ # dangling in a list\n],o:{ # dangling in an object\n})}\n",
		contains: []string{"# dangling in a list", "# dangling in an object"},
	},
	{
		name: "interfaces with ampersands and unions with pipes that break",
		source: "type Implementing implements FirstInterface&SecondInterface&ThirdInterface&FourthInterface&" +
			"FifthInterface&SixthInterface{a:Int}\n" +
			"union LongUnion=FirstMemberType|SecondMemberType|ThirdMemberType|FourthMemberType|FifthMemberType|" +
			"SixthMemberType|Seventh\n" +
			"\"described\" union DescribedUnion @dir=FirstMemberType|SecondMemberType|ThirdMemberType|FourthMemberType|FifthMemberType|Sixth\n",
		contains: []string{"FirstInterface &", "| FirstMemberType"},
	},
	{
		name:     "prettier-ignore is an ordinary comment, and a definition and a field after it are formatted",
		source:   "# prettier-ignore\ntype   Kept{a:Int}\ntype Formatted{\n  # prettier-ignore\n  kept  (a:Int)  :  Int\n  b:Int}\nquery{a   b}\n# prettier-ignore\u00a0\ufeff\nscalar   AlsoKept\n",
		contains: []string{"# prettier-ignore\ntype Kept {", "kept(a: Int): Int", "scalar AlsoKept"},
	},
}

// formatOptionSets are the options every case runs under: the standard format (printWidth 120, tabWidth 4),
// printWidth 80 with Prettier's tabWidth 2, bracketSpacing false, and tabs.
func formatOptionSets() map[string]format_options.Options {
	narrow := format_testing.StandardForPrinterTests()
	narrow.PrintWidth = 80
	narrow.TabWidth = 2
	noBracketSpacing := format_testing.StandardForPrinterTests()
	noBracketSpacing.BracketSpacing = false
	tabs := format_testing.StandardForPrinterTests()
	tabs.UseTabs = true
	return map[string]format_options.Options{
		"defaults":             format_testing.StandardForPrinterTests(),
		"printWidth 80":        narrow,
		"bracketSpacing false": noBracketSpacing,
		"useTabs":              tabs,
	}
}

// formatCasesKeptByTheFork are the cases whose fork answer keeps a node as written after a prettier-ignore, which
// cohere reads as an ordinary comment and so formats (#ft27ahs): each is compared with the fork's answer with the
// nodes named here put as ours formats them under each option set (oracle_testing.Answer.WithKeptNodesFormatted),
// and everything else must match it byte for byte.
var formatCasesKeptByTheFork = map[string]func(options format_options.Options) []oracle_testing.KeptNode{
	"prettier-ignore is an ordinary comment, and a definition and a field after it are formatted": func(
		options format_options.Options,
	) []oracle_testing.KeptNode {
		return []oracle_testing.KeptNode{
			{
				Kept:      "type   Kept{a:Int}",
				Formatted: "type Kept {\n" + oracle_testing.Indentation(options) + "a: Int\n}",
			},
			{Kept: "kept  (a:Int)  :  Int", Formatted: "kept(a: Int): Int"},
			{Kept: "scalar   AlsoKept", Formatted: "scalar AlsoKept"},
		}
	},
}

func TestFormatMatchesTheFork(test *testing.T) {
	test.Parallel()
	// The oracle's answers, recorded (see oracle_testing), so no JavaScript runs here.
	golden := oracle_testing.Open(test, test.Name())
	for optionsName, options := range formatOptionSets() {
		oracle := golden.Formatter(options)
		for _, testCase := range formatCases {
			expected := oracle.Format("Probe.graphql", testCase.source)
			if expected.Refused() {
				test.Fatalf("%s (%s): the oracle failed: %v", testCase.name, optionsName, expected)
			}
			if expected.Is(testCase.source) {
				test.Fatalf(
					"%s (%s): the oracle left the snippet unchanged, so an identity printer would pass",
					testCase.name,
					optionsName,
				)
			}
			if keptNodes, isKept := formatCasesKeptByTheFork[testCase.name]; isKept {
				var keptError error
				if expected, keptError = expected.WithKeptNodesFormatted(keptNodes(options)); keptError != nil {
					test.Errorf("%s (%s): %v", testCase.name, optionsName, keptError)
					continue
				}
			}
			actual, formatError := Format(testCase.source, options)
			if formatError != nil {
				test.Errorf("%s (%s): %v", testCase.name, optionsName, formatError)
				continue
			}
			if !expected.Is(actual) {
				test.Errorf("%s (%s): %s", testCase.name, optionsName, expected.Against(actual))
				continue
			}
			// Ours is the fork's output now, held to what the case is about.
			for _, substring := range testCase.contains {
				if !strings.Contains(actual, substring) {
					test.Errorf(
						"%s (%s): the fork's output lacks %q:\n%s",
						testCase.name,
						optionsName,
						substring,
						actual,
					)
				}
			}
		}
	}
}

// The option sets have to change the output somewhere, or running under them proves nothing.
func TestOptionSetsChangeTheOutput(test *testing.T) {
	test.Parallel()
	defaults, formatError := Format(formatCases[1].source, format_testing.StandardForPrinterTests())
	if formatError != nil {
		test.Fatal(formatError)
	}
	for optionsName, options := range formatOptionSets() {
		if optionsName == "defaults" {
			continue
		}
		changed := false
		for _, testCase := range formatCases {
			withDefaults, defaultsError := Format(testCase.source, format_testing.StandardForPrinterTests())
			withOptions, optionsError := Format(testCase.source, options)
			if defaultsError == nil && optionsError == nil && withDefaults != withOptions {
				changed = true
				break
			}
		}
		if !changed {
			test.Errorf("%s printed every case as the defaults do", optionsName)
		}
	}
	if !strings.Contains(defaults, "{ k: 1, l: { m: 2 } }") {
		test.Errorf("bracketSpacing true lost its spaces:\n%s", defaults)
	}
}

// What graphql-js refuses, both refuse: an empty selection set, an empty argument list, and a description
// on a shorthand query.
func TestFormatRefusesWhatTheForkRefuses(test *testing.T) {
	test.Parallel()
	// The oracle's answers, recorded (see oracle_testing), so no JavaScript runs here.
	oracle := oracle_testing.Open(test, test.Name()).Formatter(format_testing.StandardForPrinterTests())
	for _, source := range []string{"query { }\n", "query { a() }\n", "\"description\" { a }\n", "type T { a: }\n"} {
		if answer := oracle.Format("Probe.graphql", source); !answer.Refused() {
			test.Fatalf("the oracle accepted %q: %v", source, answer)
		}
		if formatted, formatError := Format(source, format_testing.StandardForPrinterTests()); formatError == nil {
			test.Errorf("%q was printed instead of refused:\n%s", source, formatted)
		}
	}
}

// PrintToDoc is the same doc without its trailing hardline, which is what the TypeScript embed lays out.
func TestPrintToDocIsFormatWithoutTheTrailingHardline(test *testing.T) {
	test.Parallel()
	options := format_testing.StandardForPrinterTests()
	for _, testCase := range formatCases {
		formatted, formatError := Format(testCase.source, options)
		if formatError != nil {
			test.Fatalf("%s: %v", testCase.name, formatError)
		}
		document, printToDocError := PrintToDoc(testCase.source, options)
		if printToDocError != nil {
			test.Fatalf("%s: %v", testCase.name, printToDocError)
		}
		printed := doc.Print(
			document,
			doc.Options{PrintWidth: options.PrintWidth, TabWidth: options.TabWidth, UseTabs: options.UseTabs},
		)
		if printed != strings.TrimSuffix(formatted, "\n") {
			test.Errorf("%s:\n--- Format\n%s--- PrintToDoc\n%s", testCase.name, formatted, printed)
		}
	}
	if _, printToDocError := PrintToDoc("query { }", options); printToDocError == nil {
		test.Error("PrintToDoc printed an empty selection set instead of refusing it")
	}
}
