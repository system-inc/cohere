package program_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The text of a JSX element is words on a page, never a comment, whatever it holds, and a directive in braces beside it
// is one whatever the text around it holds. Each source has one `debugger`, silenced or reported.
func TestJsxTextHoldsNoDirective(test *testing.T) {
	test.Parallel()
	// `$bug` is a debugger statement in an element's braces, `$live` and `$dead` a directive in braces for its own
	// line, and `$next` one for the line below.
	words := strings.NewReplacer(
		"$bug", "{call(() => { debugger; })}",
		"$live", "{/* eslint-disable-line test-live */}",
		"$dead", "{/* eslint-disable-line test-quiet */}",
		"$next", "{/* eslint-disable-next-line test-live */}",
	)
	page := func(children string) string {
		return words.Replace("export const view = (\n    <div>\n        " + children + "\n    </div>\n);\n")
	}
	for _, fixture := range []struct {
		name, source, fixed string
		isReported          bool
	}{
		{"a line comment as text", page("<p>\n// eslint-disable-line test-quiet\n</p>\n$bug"), "", true},
		{"a line comment as text after an element", page("<b />// eslint-disable-line test-quiet\n$bug"), "", true},
		{"a block comment as text", page("<p>/* eslint-disable test-quiet */</p>\n$bug"), "", true},
		{"a comment as text beside what it names", page("$bug // eslint-disable-line test-live"), "", true},
		{"a comment as text above what it names", page("// eslint-disable-next-line test-live\n$bug"), "", true},
		{"a block comment as text above all it names", page("<p>/* eslint-disable */</p>\n$bug"), "", true},
		{"an enable as text", "/* eslint-disable test-live */\n" + page("<p>/* eslint-enable test-live */</p>\n$bug"),
			"", false},
		{"in a string of an attribute over lines",
			page("<p title=\"one\n// eslint-disable-line test-quiet\n\" />\n$bug"), "", true},

		{"in braces, alone", page("$bug $live"), "", false},
		{"in braces after a closing tag", page("$bug<p>one</p> $live"), "", false},
		{"in braces after an element with no children", page("$bug<br /> $live"), "", false},
		{"in braces after an apostrophe", page("$bug Don't $live"), "", false},
		{"in braces after a quotation mark", page("$bug 5\" $live"), "", false},
		{"in braces after an address", page("$bug https://adamic.dev $live"), "", false},
		{"in braces after a backslash in an attribute", page("$bug<p title=\"\\\" /> $live"), "", false},
		{"in braces on the line after an apostrophe", page("Don't\n$next\n$bug"), "", false},
		{"in braces on the line after a backtick", page("one ` two\n$next\n$bug"), "", false},
		{"in braces after the start of a block comment", page("one /* two\n$next\n$bug"), "", false},
		{"after the element, a backtick in its text", "export const view = <p>`</p>;\n" +
			"// eslint-disable-next-line test-live\ndebugger;\n", "", false},
		{"a dead one in braces after a closing tag", page("$bug<p>one</p> $dead"), page("$bug<p>one</p> { }"), true},
		{"in an element inside an element's braces", page("{one && <p>Don't</p>} $bug $live"), "", false},
		{"in a template in an element's braces", page("{`${<p>Don't</p>}`} $bug $live"), "", false},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			lint := func(source string) []rule.Diagnostic {
				graph, buildError := program.Build(program.Options{
					ConfigurationFileName: "tsconfig.json", CurrentDirectory: root,
					FileSystem: program.NewMemoryFileSystem(map[string]string{
						filepath.Join(root, "tsconfig.json"): `{"compilerOptions":{"lib":["ES2022"],"jsx":"preserve"}}`,
						filepath.Join(root, "View.tsx"):      source,
					}),
				})
				if buildError != nil {
					test.Fatal(buildError)
				}
				return walkDeadDirectiveFixture(test, graph, rule_testing.EntriesOf(test, deadDirectiveRules()...)).
					Diagnostics
			}
			isReported := false
			for _, finding := range lint(fixture.source) {
				isReported = isReported || finding.RuleName == "test-live"
			}
			if isReported != fixture.isReported {
				test.Errorf("the debugger statement is reported: %t, want %t", isReported, fixture.isReported)
			}
			fixed, fixTextError := edit.FixText(filepath.Join(root, "View.tsx"), fixture.source,
				func(_, text string) ([]edit.Proposal, error) { return edit.ProposalsFrom(lint(text)), nil }, 0)
			if fixTextError != nil {
				test.Fatal(fixTextError)
			}
			want := fixture.fixed
			if want == "" {
				want = fixture.source
			}
			if fixed.Text != want {
				test.Errorf("fixed text\n got %q\nwant %q", fixed.Text, want)
			}
		})
	}
}
