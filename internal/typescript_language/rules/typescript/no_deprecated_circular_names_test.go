package typescript

import (
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A name can stand for itself. In a function whose last brace isn't typed yet, the list of exports below it is part of
// its body, where `export { Table }` declares the very name it exports. Two files can also each export a name from the
// other. The rule follows such a name once round and stops, since an editor asks it about a file on every save, however
// far the file is written.
func TestNoDeprecatedEndsOnANameThatStandsForItself(test *testing.T) {
	test.Parallel()

	const older = "/** @deprecated use newer */\nfunction older(): number { return 1; }\n"
	cases := []struct {
		name  string
		files map[string]string
		want  int
	}{
		{
			"a function with its last brace missing",
			map[string]string{
				"/repository/source/Subject.ts": "function table() {\n    return 1;\nexport { table };\n",
			},
			0,
		},
		{
			"a component with its last brace missing",
			map[string]string{
				"/repository/source/Subject.ts": "const Greeting = (name: string) => {\n    return name;\n;\n" +
					"export { Greeting };\n",
			},
			0,
		},
		{
			"the same, and a use of what is deprecated is still reported",
			map[string]string{
				"/repository/source/Subject.ts": older + "function table() {\n    return older();\nexport { table };\n",
			},
			1,
		},
		{
			"two files that each export a name from the other",
			map[string]string{
				"/repository/source/Subject.ts": "import { shared } from './First';\nexport const held = shared;\n",
				"/repository/source/First.ts":   "export { shared } from './Second';\n",
				"/repository/source/Second.ts":  "export { shared } from './First';\n",
			},
			0,
		},
		{
			"control, the last brace typed",
			map[string]string{
				"/repository/source/Subject.ts": older +
					"function table() {\n    return older();\n}\nexport { table };\n",
			},
			1,
		},
	}
	for _, each := range cases {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			ended := make(chan int, 1)
			go func() {
				// Closed with nothing sent where the harness itself gave up, which has said why by then.
				defer close(ended)
				result := rule_testing.RunTypedFiles(test, NoDeprecated, each.files, "/repository/source/Subject.ts")
				ended <- len(result.Diagnostics)
			}()
			select {
			case found, isJudged := <-ended:
				if isJudged && found != each.want {
					test.Errorf("found %d uses of what is deprecated, want %d", found, each.want)
				}
			case <-time.After(time.Minute):
				test.Fatal("the rule still follows a name after a minute")
			}
		})
	}
}
