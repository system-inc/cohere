package typescript

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A use inside a declaration that is itself `@deprecated` goes away with it, so it is not reported
// (#6ay6vrt, by system_cohere_lint's ruling on #2sa23cv). typescript-eslint 8.74 reports each of these,
// measured on the first: `/** @deprecated use newest */ function alsoOld() { return older(); }` gives
// "4:44 `older` is deprecated. use newer". Each silent row has a reporting twin, the same use in an
// untagged declaration or beside the tagged one, so the silence is the enclosing tag's. Each row names
// the text of every finding, in order.
func TestNoDeprecatedLeavesAUseInsideADeprecatedDeclaration(test *testing.T) {
	test.Parallel()

	const older = "/** @deprecated use newer */\nexport function older(): number { return 1; }\n"
	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{
			"control, a use in an untagged function",
			older + "export function current(): number { return older(); }\n",
			[]string{"older"},
		},
		{
			"a deprecated function calling another, the reproduction",
			older + "/** @deprecated use newest */\nexport function alsoOld(): number { return older(); }\n",
			nil,
		},
		{
			"a method of a deprecated class",
			older + "/** @deprecated */\nexport class Legacy {\n    read(): number { return older(); }\n}\n",
			nil,
		},
		{
			"control, a method of an untagged class",
			older + "export class Current {\n    read(): number { return older(); }\n}\n",
			[]string{"older"},
		},
		{
			"a deprecated method of an untagged class",
			older + "export class Current {\n    /** @deprecated */\n    read(): number { return older(); }\n" +
				"    write(): number { return older(); }\n}\n",
			[]string{"older"},
		},
		{
			"a deprecated variable's initializer",
			older + "/** @deprecated */\nexport const legacyValue = older();\n",
			nil,
		},
		{
			"control, a use beside the deprecated declaration",
			older + "/** @deprecated */\nexport function alsoOld(): void {}\nexport const value = older();\n",
			[]string{"older"},
		},
		{
			"a deprecated type alias using a deprecated type",
			"/** @deprecated */\nexport interface OldShape { a: number }\n" +
				"/** @deprecated */\nexport type OlderShape = OldShape[];\nexport type CurrentShape = OldShape;\n",
			[]string{"OldShape"},
		},
		{
			"a doc comment that names the tag mid-sentence is no tag",
			older + "/** Keeps working while older is marked @deprecated. */\n" +
				"export function current(): number { return older(); }\n",
			[]string{"older"},
		},
		{
			"a comment that only mentions the tag is no tag",
			older + "/* @deprecated is the tag this file avoids */\n" +
				"export function current(): number { return older(); }\n",
			[]string{"older"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, NoDeprecated, "/repository/source/Subject.ts", testCase.source)
			var got []string
			for _, diagnostic := range result.Diagnostics {
				got = append(got, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
			}
			if strings.Join(got, ",") != strings.Join(testCase.want, ",") {
				test.Fatalf("reported %v, want %v", got, testCase.want)
			}
		})
	}
}
