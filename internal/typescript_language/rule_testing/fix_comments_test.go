package rule_testing

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/system-inc/cohere/internal/typescript_language/comment_guard"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A repair is judged by the comments of the source it writes, so one whose words stand in a string, a template or
// another comment there is left out, and one written back elsewhere or with other spacing is not.
func TestARepairIsJudgedByTheCommentsItWrites(test *testing.T) {
	test.Parallel()

	for _, row := range []struct {
		name, source, old, new string
		want                   []string
	}{
		{"deleted before a semicolon", "debugger /* why */;\n", "debugger /* why */;", "", []string{"/* why */"}},
		{"deleted inside a call", "use(/* why */ 1);\n", "/* why */ ", "", []string{"/* why */"}},
		{"written back elsewhere", "use(/* why */ 1);\n", "use(/* why */ 1)", "/* why */ use(1)", nil},
		{"written back with other spacing", "/* a\n    b */ use(1);\n", "/* a\n    b */", "/* a\n  b */", nil},
		{"written into a string", "use(/* why */ 1);\n", "/* why */ 1", "'/* why */ 1'", []string{"/* why */"}},
		{"written into a template", "use(/* why */ 1);\n", "/* why */ 1", "`/* why */ 1`", []string{"/* why */"}},
		{"written into a template's code", "use(/* why */ 1);\n", "/* why */ 1", "`${/* why */ 1}`", nil},
		{"one of two equal ones", "use(/* a */ 1, /* a */ 2);\n", "/* a */ 1, /* a */ 2", "/* a */ 1, 2",
			[]string{"/* a */"}},
		{"a line comment that swallows code", "use(1, // why\n 2);\n", "1, // why\n 2);", "1 // why, 2);\n);",
			[]string{"// why"}},
		{"beside the change", "/* why */ use(1);\n", "1", "2", nil},
		{"text of a string that looks like one", "use('/* why */');\n", "'/* why */'", "1", nil},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			start := strings.Index(row.source, row.old)
			if start < 0 {
				test.Fatalf("%q isn't in the source", row.old)
			}
			sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
				FileName: "/repository/source/Thing.ts",
				PathKey:  "/repository/source/Thing.ts",
			}, row.source, core.ScriptKindTS)
			leftOut, rewritten, isJudged := commentsLeftOut(sourceFile, []rule.Fix{
				{Range: core.NewTextRange(start, start+len(row.old)), Text: row.new},
			})
			if !isJudged {
				test.Fatal("the repair wasn't judged")
			}
			var got []string
			for _, comment := range leftOut {
				got = append(got, comment.Text)
			}
			if !slices.Equal(got, row.want) {
				test.Errorf("left out %q, want %q, in %q", got, row.want, rewritten)
			}
		})
	}
}

// A finding the guard judged wrongly is said so, whichever way it was wrong, and one judged right is not.
func TestAWrongVerdictOfTheGuardIsSaid(test *testing.T) {
	test.Parallel()

	const why = "/* why */"
	const how = "/* how */"
	for _, row := range []struct {
		name          string
		deleted, said []string
		want          bool
	}{
		{"nothing deleted, nothing said", nil, nil, true},
		{"deleted and said", []string{why}, []string{why}, true},
		{"deleted and not said", []string{why}, nil, false},
		{"said and not deleted", nil, []string{why}, false},
		{"another one said", []string{why}, []string{how}, false},
		{"one deleted, said twice", []string{why}, []string{why, why}, false},
		{"two deleted, one said", []string{why, how}, []string{why}, true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			if got := isJudgedRight(row.deleted, row.said); got != row.want {
				test.Errorf("judged right: %t, want %t", got, row.want)
			}
		})
	}
}

// The guard reads the text a fix writes, so a comment written into a string looks kept to it. The harness parses that
// text, and says the guard let a comment go.
func TestACommentWrittenIntoAStringIsCaughtByAParse(test *testing.T) {
	test.Parallel()

	const source = "use(/* why */ 1);\n"
	const old = "/* why */ 1"
	start := strings.Index(source, old)
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: "/repository/source/Thing.ts",
		PathKey:  "/repository/source/Thing.ts",
	}, source, core.ScriptKindTS)
	for _, row := range []struct {
		name, written string
		isCaught      bool
	}{
		{"a string", "'/* why */ 1'", true},
		{"a template", "`/* why */ 1`", true},
		{"code", "/* why */ 2", false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			reported := rule.Diagnostic{
				Message: rule.Message{Id: "planted"},
				Fixes:   []rule.Fix{rule.ReplaceRange(core.NewTextRange(start, start+len(old)), row.written)},
			}
			guard := comment_guard.For(sourceFile, nil)
			judged := guard.Judge(reported)
			if len(judged.WouldDelete) > 0 {
				test.Fatalf("the guard held it for %q, so there is nothing for the parse to catch", judged.WouldDelete)
			}
			if said := guardDisagreement(sourceFile, reported, judged); (said != "") != row.isCaught {
				test.Errorf("the harness said %q", said)
			}
		})
	}
}

// The harness says so of a suggestion the guard offers though it hides code behind a `//` comment, and of one it
// doesn't offer though it hides none.
func TestASuggestionTheGuardMisjudgedIsSaid(test *testing.T) {
	test.Parallel()

	const source = "if (!a) // why\n    a = b;\n"
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: "/repository/source/Thing.ts",
		PathKey:  "/repository/source/Thing.ts",
	}, source, core.ScriptKindTS)
	for _, row := range []struct {
		name, written string
		hidesCode     bool
	}{
		{"it hides the code", "// why a ??= b;", true},
		{"it deletes the comment", "a ??= b;", false},
		{"it keeps the comment on its line", "// why\na ??= b;", false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			statement := strings.TrimSuffix(source, "\n")
			writing := func(written string) rule.Suggestion {
				whole := core.NewTextRange(0, len(statement))
				return rule.Suggestion{
					Message: rule.Message{Id: "planted"},
					Fixes:   []rule.Fix{rule.ReplaceRange(whole, written)},
				}
			}
			reported := rule.Diagnostic{Suggestions: []rule.Suggestion{writing(row.written), writing(statement)}}
			guard := comment_guard.For(sourceFile, nil)
			if said := guardDisagreement(sourceFile, reported, guard.Judge(reported)); said != "" {
				test.Errorf("the harness says of the guard's own verdict %q", said)
			}
			// The verdict turned around: offered where it hides code, and left out where it hides none.
			wrong := rule.Diagnostic{Suggestions: reported.Suggestions}
			if !row.hidesCode {
				wrong.Suggestions = reported.Suggestions[1:]
			}
			if guardDisagreement(sourceFile, reported, wrong) == "" {
				test.Error("the harness says nothing of the wrong verdict")
			}
		})
	}
}
