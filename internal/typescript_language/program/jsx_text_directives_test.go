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
	// BUG is a debugger statement in an element's braces, LIVE and DEAD a directive in braces for its line, and NEXT one
	// for the line below.
	words := strings.NewReplacer(
		"BUG", "{call(() => { debugger; })}",
		"LIVE", "{/* eslint-disable-line test-live */}",
		"DEAD", "{/* eslint-disable-line test-quiet */}",
		"NEXT", "{/* eslint-disable-next-line test-live */}",
	)
	page := func(children string) string {
		return words.Replace("export const view = (\n    <div>\n        " + children + "\n    </div>\n);\n")
	}
	for _, fixture := range []struct {
		name, source, fixed string
		isReported          bool
	}{
		{"a line comment as text", page("<p>// eslint-disable-line test-quiet</p>\nBUG"), "", true},
		{"a line comment as text after an element", page("<b />// eslint-disable-line test-quiet\nBUG"), "", true},
		{"a block comment as text", page("<p>/* eslint-disable test-quiet */</p>\nBUG"), "", true},
		{"a comment as text beside what it names", page("BUG // eslint-disable-line test-live"), "", true},
		{"a comment as text above what it names", page("// eslint-disable-next-line test-live\nBUG"), "", true},
		{"a block comment as text above all it names", page("<p>/* eslint-disable */</p>\nBUG"), "", true},
		{"an enable as text", "/* eslint-disable test-live */\n" + page("<p>/* eslint-enable test-live */</p>\nBUG"),
			"", false},
		{"in a string of an attribute over lines", page("<p title=\"one\n// eslint-disable-line test-quiet\n\" />\nBUG"),
			"", true},

		{"in braces, alone", page("BUG LIVE"), "", false},
		{"in braces after a closing tag", page("BUG<p>one</p> LIVE"), "", false},
		{"in braces after an element with no children", page("BUG<br /> LIVE"), "", false},
		{"in braces after an apostrophe", page("BUG Don't LIVE"), "", false},
		{"in braces after a quotation mark", page("BUG 5\" LIVE"), "", false},
		{"in braces after an address", page("BUG https://adamic.dev LIVE"), "", false},
		{"in braces after a backslash in an attribute", page("BUG<p title=\"\\\" /> LIVE"), "", false},
		{"in braces on the line after an apostrophe", page("Don't\nNEXT\nBUG"), "", false},
		{"in braces on the line after a backtick", page("one ` two\nNEXT\nBUG"), "", false},
		{"in braces after the start of a block comment", page("one /* two\nNEXT\nBUG"), "", false},
		{"after the element, a backtick in its text", "export const view = <p>`</p>;\n" +
			"// eslint-disable-next-line test-live\ndebugger;\n", "", false},
		{"a dead one in braces after a closing tag", page("BUG<p>one</p> DEAD"), page("BUG<p>one</p> { }"), true},
		{"in an element inside an element's braces", page("{one && <p>Don't</p>} BUG LIVE"), "", false},
		{"in a template in an element's braces", page("{`${<p>Don't</p>}`} BUG LIVE"), "", false},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			lint := func(source string) []rule.Diagnostic {
				graph, buildError := program.Build(program.Options{
					ConfigurationFileName: "tsconfig.json", CurrentDirectory: root,
					FileSystem: program.NewMemoryFileSystem(map[string]string{
						filepath.Join(root, "tsconfig.json"): `{"compilerOptions":{"jsx":"preserve"}}`,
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
