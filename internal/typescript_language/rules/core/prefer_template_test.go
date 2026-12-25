package core

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// preferTemplateFile is where the fixtures pretend to live.
//
// A `.ts` name: this rule has no file gate, and nothing in its corpus is JSX.
const preferTemplateFile = "/repository/source/PreferTemplate.tsx"

// preferTemplateMillionBackslashes is the run inside invalid-69, upstream's performance row: a
// double-quoted string of a million backslashes, there because a quadratic escape scan would take
// minutes on it. Upstream builds it with `"\\".repeat(1_000_000)` rather than spelling it out,
// and so does this table, which keeps the row's bytes and costs one line instead of two megabytes
// at each of its three uses.
var preferTemplateMillionBackslashes = strings.Repeat(`\`, 1_000_000)

// preferTemplateCase is one row of upstream's corpus.
type preferTemplateCase struct {
	// name is the corpus list and index the row came from, so a failure names a case that
	// can be found in upstream's own file rather than a number local to this table.
	name string

	// source is upstream's `code`, byte for byte.
	source string

	// options is the raw JSON of upstream's options object, routed through the rule's own
	// exported decoder rather than built as a struct, so the decoder's defaults and its
	// empty-input path are under test.
	options string

	// ids are the message ids upstream produced for this input, in order.
	ids []string
}

// preferTemplateFiresCases are the rows upstream reports on.
var preferTemplateFiresCases = []preferTemplateCase{
	{
		name:    "invalid-0",
		source:  "var foo = 'hello, ' + name + '!';",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-1",
		source:  "var foo = bar + 'baz';",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-2",
		source:  "var foo = bar + `baz`;",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-3",
		source:  "var foo = +100 + 'yen';",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-4",
		source:  "var foo = 'bar' + baz;",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-5",
		source:  "var foo = '\uffe5' + (n * 1000) + '-'",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-6",
		source:  "var foo = 'aaa' + aaa; var bar = 'bbb' + bbb;",
		options: "",
		ids:     []string{"unexpectedStringConcatenation", "unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-7",
		source:  "var string = (number + 1) + 'px';",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-8",
		source:  "var foo = 'bar' + baz + 'qux';",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-9",
		source:  "var foo = '0 backslashes: ${bar}' + baz;",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-10",
		source:  "var foo = '1 backslash: \\${bar}' + baz;",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-11",
		source:  "var foo = '2 backslashes: \\\\${bar}' + baz;",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-12",
		source:  "var foo = '3 backslashes: \\\\\\${bar}' + baz;",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-13",
		source:  "var foo = bar + 'this is a backtick: `' + baz;",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-14",
		source:  "var foo = bar + 'this is a backtick preceded by a backslash: \\`' + baz;",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-15",
		source:  "var foo = bar + 'this is a backtick preceded by two backslashes: \\\\`' + baz;",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-16",
		source:  "var foo = bar + `${baz}foo`;",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-17",
		source:  "var foo = 'favorites: ' + favorites.map(f => {\n    return f.name;\n}) + ';';",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-18",
		source:  "var foo = bar + baz + 'qux';",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-19",
		source:  "var foo = 'favorites: ' +\n    favorites.map(f => {\n        return f.name;\n    }) +\n';';",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-20",
		source:  "var foo = /* a */ 'bar' /* b */ + /* c */ baz /* d */ + 'qux' /* e */ ;",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-21",
		source:  "var foo = bar + ('baz') + 'qux' + (boop);",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-22",
		source:  "foo + 'unescapes an escaped single quote in a single-quoted string: \\''",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-23",
		source:  "foo + \"unescapes an escaped double quote in a double-quoted string: \\\"\"",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-24",
		source:  "foo + 'does not unescape an escaped double quote in a single-quoted string: \\\"'",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-25",
		source:  "foo + \"does not unescape an escaped single quote in a double-quoted string: \\'\"",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-26",
		source:  "foo + 'handles unicode escapes correctly: \\x27'",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-27",
		source:  "foo + 'does not autofix octal escape sequence' + '\\033'",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-28",
		source:  "foo + 'does not autofix non-octal decimal escape sequence' + '\\8'",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-29",
		source:  "foo + '\\n other text \\033'",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-30",
		source:  "foo + '\\0\\1'",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-31",
		source:  "foo + '\\08'",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-32",
		source:  "foo + '\\\\033'",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-33",
		source:  "foo + '\\0'",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-34",
		source:  "\"default-src 'self' https://*.google.com;\"\n            + \"frame-ancestors 'none';\"\n            + \"report-to \" + foo + \";\"",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-35",
		source:  "'a' + 'b' + foo",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-36",
		source:  "'a' + 'b' + foo + 'c' + 'd'",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-37",
		source:  "'a' + 'b + c' + foo + 'd' + 'e'",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-38",
		source:  "'a' + 'b' + foo + ('c' + 'd')",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-39",
		source:  "'a' + 'b' + foo + ('a' + 'b')",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-40",
		source:  "'a' + 'b' + foo + ('c' + 'd') + ('e' + 'f')",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-41",
		source:  "foo + ('a' + 'b') + ('c' + 'd')",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-42",
		source:  "'a' + foo + ('b' + 'c') + ('d' + bar + 'e')",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-43",
		source:  "foo + ('b' + 'c') + ('d' + bar + 'e')",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-44",
		source:  "'a' + 'b' + foo + ('c' + 'd' + 'e')",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-45",
		source:  "'a' + 'b' + foo + ('c' + bar + 'd')",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-46",
		source:  "'a' + 'b' + foo + ('c' + bar + ('d' + 'e') + 'f')",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-47",
		source:  "'a' + 'b' + foo + ('c' + bar + 'e') + 'f' + test",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-48",
		source:  "'a' + foo + ('b' + bar + 'c') + ('d' + test)",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-49",
		source:  "'a' + foo + ('b' + 'c') + ('d' + bar)",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-50",
		source:  "foo + ('a' + bar + 'b') + 'c' + test",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-51",
		source:  "'a' + '`b`' + c",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-52",
		source:  "'a' + '`b` + `c`' + d",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-53",
		source:  "'a' + b + ('`c`' + '`d`')",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-54",
		source:  "'`a`' + b + ('`c`' + '`d`')",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-55",
		source:  "foo + ('`a`' + bar + '`b`') + '`c`' + test",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-56",
		source:  "'a' + ('b' + 'c') + d",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-57",
		source:  "'a' + ('`b`' + '`c`') + d",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-58",
		source:  "a + ('b' + 'c') + d",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-59",
		source:  "a + ('b' + 'c') + (d + 'e')",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-60",
		source:  "a + ('`b`' + '`c`') + d",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-61",
		source:  "a + ('`b` + `c`' + '`d`') + e",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-62",
		source:  "'a' + ('b' + 'c' + 'd') + e",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-63",
		source:  "'a' + ('b' + 'c' + 'd' + (e + 'f') + 'g' +'h' + 'i') + j",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-64",
		source:  "a + (('b' + 'c') + 'd')",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-65",
		source:  "(a + 'b') + ('c' + 'd') + e",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-66",
		source:  "var foo = \"Hello \" + \"world \" + \"another \" + test",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-67",
		source:  "'Hello ' + '\"world\" ' + test",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-68",
		source:  "\"Hello \" + \"'world' \" + test",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-69",
		source:  "\"" + preferTemplateMillionBackslashes + "\" + test",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-70",
		source:  "foo\n'bar' + baz",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-71",
		source:  "foo()\n'bar' + baz",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-72",
		source:  "foo[0]\n'bar' + baz",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-73",
		source:  "`template`\n'bar' + baz",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-74",
		source:  "'qux'\n'bar' + baz",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-75",
		source:  "foo;\n'bar' + baz",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-76",
		source:  "if (foo) {}\n'bar' + baz",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-77",
		source:  "'bar' + baz",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
	{
		name:    "invalid-78",
		source:  "foo\nconsole.log('bar' + baz)",
		options: "",
		ids:     []string{"unexpectedStringConcatenation"},
	},
}

// preferTemplateSilentCases are the rows upstream is clean on.
var preferTemplateSilentCases = []preferTemplateCase{
	{
		name:    "valid-0",
		source:  "'use strict';",
		options: "",
	},
	{
		name:    "valid-1",
		source:  "var foo = 'foo' + '\\0';",
		options: "",
	},
	{
		name:    "valid-2",
		source:  "var foo = 'bar';",
		options: "",
	},
	{
		name:    "valid-3",
		source:  "var foo = 'bar' + 'baz';",
		options: "",
	},
	{
		name:    "valid-4",
		source:  "var foo = foo + +'100';",
		options: "",
	},
	{
		name:    "valid-5",
		source:  "var foo = `bar`;",
		options: "",
	},
	{
		name:    "valid-6",
		source:  "var foo = `hello, ${name}!`;",
		options: "",
	},
	{
		name:    "valid-7",
		source:  "var foo = `foo` + `bar` + \"hoge\";",
		options: "",
	},
	{
		name:    "valid-8",
		source:  "var foo = `foo` +\n    `bar` +\n    \"hoge\";",
		options: "",
	},
}

// decodedPreferTemplate routes a row's raw JSON through the rule's own exported decoder.
// prefer-template has no option surface (upstream's schema is []), so there is no decoder to
// route through and the harness is handed no options, which is what the config layer passes for a
// bare "error".
func decodedPreferTemplate(test *testing.T, raw string) rule.Given[rule.NoOptions] {
	test.Helper()
	if raw != "" {
		test.Fatalf("prefer-template takes no options, got %q", raw)
	}
	return rule.Given[rule.NoOptions]{}
}

func TestPreferTemplateFires(test *testing.T) {
	test.Parallel()
	for _, testCase := range preferTemplateFiresCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, PreferTemplate, preferTemplateFile, testCase.source,
				decodedPreferTemplate(test, testCase.options))
			rule_testing.ExpectFindings(test, result, testCase.ids...)
		})
	}
}

func TestPreferTemplateStaysSilent(test *testing.T) {
	test.Parallel()
	for _, testCase := range preferTemplateSilentCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, PreferTemplate, preferTemplateFile, testCase.source,
				decodedPreferTemplate(test, testCase.options))
			rule_testing.ExpectClean(test, result)
		})
	}
}

// preferTemplateFixCase is one of upstream's `output` fixtures.
//
// `output` is the specification for the repair. This rule's repair is string surgery rather
// than a token swap -- escaping `${` and backticks by backslash parity, unescaping the
// original quote, carrying comments into curlies -- so a fixer that reports in the right
// place and writes the wrong bytes is indistinguishable at the message-id layer from a
// correct one. These 74 cases are the only thing that can tell them apart.
type preferTemplateFixCase struct {
	name   string
	source string
	wanted string
}

var preferTemplateRepairCases = []preferTemplateFixCase{
	{
		name:   "invalid-0",
		source: "var foo = 'hello, ' + name + '!';",
		wanted: "var foo = `hello, ${  name  }!`;",
	},
	{
		name:   "invalid-1",
		source: "var foo = bar + 'baz';",
		wanted: "var foo = `${bar  }baz`;",
	},
	{
		name:   "invalid-2",
		source: "var foo = bar + `baz`;",
		wanted: "var foo = `${bar  }baz`;",
	},
	{
		name:   "invalid-3",
		source: "var foo = +100 + 'yen';",
		wanted: "var foo = `${+100  }yen`;",
	},
	{
		name:   "invalid-4",
		source: "var foo = 'bar' + baz;",
		wanted: "var foo = `bar${  baz}`;",
	},
	{
		name:   "invalid-5",
		source: "var foo = '\uffe5' + (n * 1000) + '-'",
		wanted: "var foo = `\uffe5${  n * 1000  }-`",
	},
	{
		name:   "invalid-6",
		source: "var foo = 'aaa' + aaa; var bar = 'bbb' + bbb;",
		wanted: "var foo = `aaa${  aaa}`; var bar = `bbb${  bbb}`;",
	},
	{
		name:   "invalid-7",
		source: "var string = (number + 1) + 'px';",
		wanted: "var string = `${number + 1  }px`;",
	},
	{
		name:   "invalid-8",
		source: "var foo = 'bar' + baz + 'qux';",
		wanted: "var foo = `bar${  baz  }qux`;",
	},
	{
		name:   "invalid-9",
		source: "var foo = '0 backslashes: ${bar}' + baz;",
		wanted: "var foo = `0 backslashes: \\${bar}${  baz}`;",
	},
	{
		name:   "invalid-10",
		source: "var foo = '1 backslash: \\${bar}' + baz;",
		wanted: "var foo = `1 backslash: \\${bar}${  baz}`;",
	},
	{
		name:   "invalid-11",
		source: "var foo = '2 backslashes: \\\\${bar}' + baz;",
		wanted: "var foo = `2 backslashes: \\\\\\${bar}${  baz}`;",
	},
	{
		name:   "invalid-12",
		source: "var foo = '3 backslashes: \\\\\\${bar}' + baz;",
		wanted: "var foo = `3 backslashes: \\\\\\${bar}${  baz}`;",
	},
	{
		name:   "invalid-13",
		source: "var foo = bar + 'this is a backtick: `' + baz;",
		wanted: "var foo = `${bar  }this is a backtick: \\`${  baz}`;",
	},
	{
		name:   "invalid-14",
		source: "var foo = bar + 'this is a backtick preceded by a backslash: \\`' + baz;",
		wanted: "var foo = `${bar  }this is a backtick preceded by a backslash: \\`${  baz}`;",
	},
	{
		name:   "invalid-15",
		source: "var foo = bar + 'this is a backtick preceded by two backslashes: \\\\`' + baz;",
		wanted: "var foo = `${bar  }this is a backtick preceded by two backslashes: \\\\\\`${  baz}`;",
	},
	{
		name:   "invalid-16",
		source: "var foo = bar + `${baz}foo`;",
		wanted: "var foo = `${bar  }${baz}foo`;",
	},
	{
		name:   "invalid-17",
		source: "var foo = 'favorites: ' + favorites.map(f => {\n    return f.name;\n}) + ';';",
		wanted: "var foo = `favorites: ${  favorites.map(f => {\n    return f.name;\n})  };`;",
	},
	{
		name:   "invalid-18",
		source: "var foo = bar + baz + 'qux';",
		wanted: "var foo = `${bar + baz  }qux`;",
	},
	{
		name:   "invalid-19",
		source: "var foo = 'favorites: ' +\n    favorites.map(f => {\n        return f.name;\n    }) +\n';';",
		wanted: "var foo = `favorites: ${ \n    favorites.map(f => {\n        return f.name;\n    }) \n};`;",
	},
	{
		name:   "invalid-20",
		source: "var foo = /* a */ 'bar' /* b */ + /* c */ baz /* d */ + 'qux' /* e */ ;",
		wanted: "var foo = /* a */ `bar${ /* b */  /* c */ baz /* d */  }qux` /* e */ ;",
	},
	{
		name:   "invalid-21",
		source: "var foo = bar + ('baz') + 'qux' + (boop);",
		wanted: "var foo = `${bar  }baz` + `qux${  boop}`;",
	},
	{
		name:   "invalid-22",
		source: "foo + 'unescapes an escaped single quote in a single-quoted string: \\''",
		wanted: "`${foo  }unescapes an escaped single quote in a single-quoted string: '`",
	},
	{
		name:   "invalid-23",
		source: "foo + \"unescapes an escaped double quote in a double-quoted string: \\\"\"",
		wanted: "`${foo  }unescapes an escaped double quote in a double-quoted string: \"`",
	},
	{
		name:   "invalid-24",
		source: "foo + 'does not unescape an escaped double quote in a single-quoted string: \\\"'",
		wanted: "`${foo  }does not unescape an escaped double quote in a single-quoted string: \\\"`",
	},
	{
		name:   "invalid-25",
		source: "foo + \"does not unescape an escaped single quote in a double-quoted string: \\'\"",
		wanted: "`${foo  }does not unescape an escaped single quote in a double-quoted string: \\'`",
	},
	{
		name:   "invalid-26",
		source: "foo + 'handles unicode escapes correctly: \\x27'",
		wanted: "`${foo  }handles unicode escapes correctly: \\x27`",
	},
	{
		name:   "invalid-32",
		source: "foo + '\\\\033'",
		wanted: "`${foo  }\\\\033`",
	},
	{
		name:   "invalid-33",
		source: "foo + '\\0'",
		wanted: "`${foo  }\\0`",
	},
	{
		name:   "invalid-34",
		source: "\"default-src 'self' https://*.google.com;\"\n            + \"frame-ancestors 'none';\"\n            + \"report-to \" + foo + \";\"",
		wanted: "`default-src 'self' https://*.google.com;`\n            + `frame-ancestors 'none';`\n            + `report-to ${  foo  };`",
	},
	{
		name:   "invalid-35",
		source: "'a' + 'b' + foo",
		wanted: "`a` + `b${  foo}`",
	},
	{
		name:   "invalid-36",
		source: "'a' + 'b' + foo + 'c' + 'd'",
		wanted: "`a` + `b${  foo  }c` + `d`",
	},
	{
		name:   "invalid-37",
		source: "'a' + 'b + c' + foo + 'd' + 'e'",
		wanted: "`a` + `b + c${  foo  }d` + `e`",
	},
	{
		name:   "invalid-38",
		source: "'a' + 'b' + foo + ('c' + 'd')",
		wanted: "`a` + `b${  foo  }c` + `d`",
	},
	{
		name:   "invalid-39",
		source: "'a' + 'b' + foo + ('a' + 'b')",
		wanted: "`a` + `b${  foo  }a` + `b`",
	},
	{
		name:   "invalid-40",
		source: "'a' + 'b' + foo + ('c' + 'd') + ('e' + 'f')",
		wanted: "`a` + `b${  foo  }c` + `d` + `e` + `f`",
	},
	{
		name:   "invalid-41",
		source: "foo + ('a' + 'b') + ('c' + 'd')",
		wanted: "`${foo  }a` + `b` + `c` + `d`",
	},
	{
		name:   "invalid-42",
		source: "'a' + foo + ('b' + 'c') + ('d' + bar + 'e')",
		wanted: "`a${  foo  }b` + `c` + `d${  bar  }e`",
	},
	{
		name:   "invalid-43",
		source: "foo + ('b' + 'c') + ('d' + bar + 'e')",
		wanted: "`${foo  }b` + `c` + `d${  bar  }e`",
	},
	{
		name:   "invalid-44",
		source: "'a' + 'b' + foo + ('c' + 'd' + 'e')",
		wanted: "`a` + `b${  foo  }c` + `d` + `e`",
	},
	{
		name:   "invalid-45",
		source: "'a' + 'b' + foo + ('c' + bar + 'd')",
		wanted: "`a` + `b${  foo  }c${  bar  }d`",
	},
	{
		name:   "invalid-46",
		source: "'a' + 'b' + foo + ('c' + bar + ('d' + 'e') + 'f')",
		wanted: "`a` + `b${  foo  }c${  bar  }d` + `e` + `f`",
	},
	{
		name:   "invalid-47",
		source: "'a' + 'b' + foo + ('c' + bar + 'e') + 'f' + test",
		wanted: "`a` + `b${  foo  }c${  bar  }e` + `f${  test}`",
	},
	{
		name:   "invalid-48",
		source: "'a' + foo + ('b' + bar + 'c') + ('d' + test)",
		wanted: "`a${  foo  }b${  bar  }c` + `d${  test}`",
	},
	{
		name:   "invalid-49",
		source: "'a' + foo + ('b' + 'c') + ('d' + bar)",
		wanted: "`a${  foo  }b` + `c` + `d${  bar}`",
	},
	{
		name:   "invalid-50",
		source: "foo + ('a' + bar + 'b') + 'c' + test",
		wanted: "`${foo  }a${  bar  }b` + `c${  test}`",
	},
	{
		name:   "invalid-51",
		source: "'a' + '`b`' + c",
		wanted: "`a` + `\\`b\\`${  c}`",
	},
	{
		name:   "invalid-52",
		source: "'a' + '`b` + `c`' + d",
		wanted: "`a` + `\\`b\\` + \\`c\\`${  d}`",
	},
	{
		name:   "invalid-53",
		source: "'a' + b + ('`c`' + '`d`')",
		wanted: "`a${  b  }\\`c\\`` + `\\`d\\``",
	},
	{
		name:   "invalid-54",
		source: "'`a`' + b + ('`c`' + '`d`')",
		wanted: "`\\`a\\`${  b  }\\`c\\`` + `\\`d\\``",
	},
	{
		name:   "invalid-55",
		source: "foo + ('`a`' + bar + '`b`') + '`c`' + test",
		wanted: "`${foo  }\\`a\\`${  bar  }\\`b\\`` + `\\`c\\`${  test}`",
	},
	{
		name:   "invalid-56",
		source: "'a' + ('b' + 'c') + d",
		wanted: "`a` + `b` + `c${  d}`",
	},
	{
		name:   "invalid-57",
		source: "'a' + ('`b`' + '`c`') + d",
		wanted: "`a` + `\\`b\\`` + `\\`c\\`${  d}`",
	},
	{
		name:   "invalid-58",
		source: "a + ('b' + 'c') + d",
		wanted: "`${a  }b` + `c${  d}`",
	},
	{
		name:   "invalid-59",
		source: "a + ('b' + 'c') + (d + 'e')",
		wanted: "`${a  }b` + `c${  d  }e`",
	},
	{
		name:   "invalid-60",
		source: "a + ('`b`' + '`c`') + d",
		wanted: "`${a  }\\`b\\`` + `\\`c\\`${  d}`",
	},
	{
		name:   "invalid-61",
		source: "a + ('`b` + `c`' + '`d`') + e",
		wanted: "`${a  }\\`b\\` + \\`c\\`` + `\\`d\\`${  e}`",
	},
	{
		name:   "invalid-62",
		source: "'a' + ('b' + 'c' + 'd') + e",
		wanted: "`a` + `b` + `c` + `d${  e}`",
	},
	{
		name:   "invalid-63",
		source: "'a' + ('b' + 'c' + 'd' + (e + 'f') + 'g' +'h' + 'i') + j",
		wanted: "`a` + `b` + `c` + `d${  e  }fg` +`h` + `i${  j}`",
	},
	{
		name:   "invalid-64",
		source: "a + (('b' + 'c') + 'd')",
		wanted: "`${a  }b` + `c` + `d`",
	},
	{
		name:   "invalid-65",
		source: "(a + 'b') + ('c' + 'd') + e",
		wanted: "`${a  }b` + `c` + `d${  e}`",
	},
	{
		name:   "invalid-66",
		source: "var foo = \"Hello \" + \"world \" + \"another \" + test",
		wanted: "var foo = `Hello ` + `world ` + `another ${  test}`",
	},
	{
		name:   "invalid-67",
		source: "'Hello ' + '\"world\" ' + test",
		wanted: "`Hello ` + `\"world\" ${  test}`",
	},
	{
		name:   "invalid-68",
		source: "\"Hello \" + \"'world' \" + test",
		wanted: "`Hello ` + `'world' ${  test}`",
	},
	{
		name:   "invalid-69",
		source: "\"" + preferTemplateMillionBackslashes + "\" + test",
		wanted: "`" + preferTemplateMillionBackslashes + "${  test}`",
	},
	{
		name:   "invalid-70",
		source: "foo\n'bar' + baz",
		wanted: "foo\n;`bar${  baz}`",
	},
	{
		name:   "invalid-71",
		source: "foo()\n'bar' + baz",
		wanted: "foo()\n;`bar${  baz}`",
	},
	{
		name:   "invalid-72",
		source: "foo[0]\n'bar' + baz",
		wanted: "foo[0]\n;`bar${  baz}`",
	},
	{
		name:   "invalid-73",
		source: "`template`\n'bar' + baz",
		wanted: "`template`\n;`bar${  baz}`",
	},
	{
		name:   "invalid-74",
		source: "'qux'\n'bar' + baz",
		wanted: "'qux'\n;`bar${  baz}`",
	},
	{
		name:   "invalid-75",
		source: "foo;\n'bar' + baz",
		wanted: "foo;\n`bar${  baz}`",
	},
	{
		name:   "invalid-76",
		source: "if (foo) {}\n'bar' + baz",
		wanted: "if (foo) {}\n`bar${  baz}`",
	},
	{
		name:   "invalid-77",
		source: "'bar' + baz",
		wanted: "`bar${  baz}`",
	},
	{
		name:   "invalid-78",
		source: "foo\nconsole.log('bar' + baz)",
		wanted: "foo\nconsole.log(`bar${  baz}`)",
	},
}

// preferTemplateDeclineCases are the rows upstream reports on and deliberately does not repair.
//
// All five carry an octal or non-octal decimal escape. Those mean something different inside a
// template literal than inside a quoted string, so converting one changes what the program
// produces rather than how it is spelled. Reproducing the decline is part of the port.
var preferTemplateDeclineCases = []preferTemplateFixCase{
	{
		name:   "invalid-27",
		source: "foo + 'does not autofix octal escape sequence' + '\\033'",
	},
	{
		name:   "invalid-28",
		source: "foo + 'does not autofix non-octal decimal escape sequence' + '\\8'",
	},
	{
		name:   "invalid-29",
		source: "foo + '\\n other text \\033'",
	},
	{
		name:   "invalid-30",
		source: "foo + '\\0\\1'",
	},
	{
		name:   "invalid-31",
		source: "foo + '\\08'",
	},
}

func TestPreferTemplateRepairsWhatUpstreamRepairs(test *testing.T) {
	test.Parallel()
	for _, testCase := range preferTemplateRepairCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, PreferTemplate, preferTemplateFile,
				testCase.source, decodedPreferTemplate(test, ""))
			rule_testing.ExpectFixedSource(test, result, testCase.wanted)
		})
	}
}

func TestPreferTemplateDeclinesTheRepairsUpstreamDeclines(test *testing.T) {
	test.Parallel()
	for _, testCase := range preferTemplateDeclineCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, PreferTemplate, preferTemplateFile,
				testCase.source, decodedPreferTemplate(test, ""))
			if len(result.Diagnostics) == 0 {
				test.Fatalf("expected a finding; a decline withholds the FIX, not the report")
			}
			for _, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) != 0 {
					test.Errorf("proposed %d fix(es); upstream declines this case", len(diagnostic.Fixes))
				}
			}
		})
	}
}

// A comment in front of a template on the right is written once, where the text around the `+` goes.
func TestPreferTemplateWritesACommentOnce(test *testing.T) {
	test.Parallel()
	for source, want := range map[string]string{
		"var foo = bar + /* why */ `baz`;":       "var foo = `${bar  /* why */ }baz`;",
		"var foo = bar + // why\n `baz`;":        "var foo = `${bar  // why\n }baz`;",
		"var foo = bar + /* why */ `${baz}foo`;": "var foo = `${bar  /* why */ }${baz}foo`;",
		"var foo = bar + // why\n `${baz}foo`;":  "var foo = `${bar  // why\n }${baz}foo`;",
	} {
		result := rule_testing.RunGiven(test, PreferTemplate, preferTemplateFile, source,
			decodedPreferTemplate(test, ""))
		rule_testing.ExpectFixedSource(test, result, want)
	}
}
