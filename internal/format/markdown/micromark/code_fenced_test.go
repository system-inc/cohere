package micromark

import "testing"

// codeFencedFixtures hold no block quote, list, setext, html, definition, emphasis, strikethrough or
// math syntax: those constructs are not ported yet, so a fixture leaning on them would differ for reasons
// that are not codeFenced's. Where a fence fails and its backticks fall to a paragraph, the fixture is
// shaped so codeText could not match there either. The lazy-line branch of nonLazyContinuation is only
// reachable inside a block quote or list item, and the unlimited closing prefix only when codeIndented
// is disabled, which the fork never does.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var codeFencedFixtures = []string{
	// CommonMark examples, the ones that stay inside ported constructs.
	"```\n<\n >\n```\n",
	"foo\n```\nbar\n```\nbaz\n",

	// End of input in every state of the opening fence.
	"```js eval",
	"```js eval ",

	// Info and meta: backticks forbidden only after a backtick fence, escapes and references inside.
	"```a`b",
	"``` a b`c",
	"```a\\`b",

	// The initial prefix, removed from content up to its own width, tabs counted as columns.
	"  ```\n    a\n\ta",
	"\t```\nx",
	" ```\n\n \n```",

	// The closing fence: indentation up to three, four is content, trailing whitespace, junk after it,
	// shorter and longer sequences, the other marker, and a tab prefix.
	"```\na\n\t```",
	"```\na\n \t```",
	"```\na\n```\nafter",

	// Interrupting a paragraph, and the following constructs.
	"# h\n```\nc\n```\n# h",
	"```\nc\n```\n    code",
}

func TestCodeFencedEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, codeFencedFixtures)
}
