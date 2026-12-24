package program_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/nexus"
)

// An installed package's global is one while some file of the program imports the package, and nexus's prefix,
// initialism and suffix rules say of a type's name whether the plain one is a global's. So Other.ts taking or dropping
// that import changes what they say of Subject.ts, which imports nothing and doesn't move, and a run on the kept cache
// says what a run without one does.
func TestAnInstalledPackagesGlobalReachesKeptFindings(test *testing.T) {
	test.Parallel()

	const importing = "import 'editor';\nexport const other = 1;\n"
	const alone = "export const other = 1;\n"
	for _, subject := range []struct {
		entry rule.Entry
		// global is the name the rule would suggest, which the package gives a global too.
		global string
		source string
	}{
		{rule_testing.EntryOf(test, nexus.ConsistencyNoInterfacePrefix), "EditorTool",
			"export class IEditorTool {}\n"},
		{rule_testing.EntryOf(test, nexus.ConsistencyNoUppercaseInitialism), "JsonPanel",
			"export interface IJSONPanel { id: string }\n"},
		{rule_testing.EntryOf(test, nexus.ConsistencyRequireTypeSuffix), "EditorTool",
			"export class EditorToolImplementation {}\n"},
	} {
		for _, edit := range []struct{ name, before, after string }{
			{"the import taken out", importing, alone},
			{"the import put in", alone, importing},
		} {
			test.Run(subject.entry.Name+", "+edit.name, func(test *testing.T) {
				test.Parallel()
				root := writeProject(test, map[string]string{
					"tsconfig.json": `{ "compilerOptions": { "target": "ES2022", "lib": ["ES2022"], "strict": true, ` +
						`"noEmit": true, "module": "ESNext", "moduleResolution": "bundler", "types": [] }, ` +
						`"include": ["./*.ts"] }`,
					"Subject.ts":                       subject.source,
					"Other.ts":                         edit.before,
					"node_modules/editor/package.json": `{ "name": "editor", "types": "index.d.ts" }`,
					"node_modules/editor/index.d.ts": "export {};\ndeclare global {\n" +
						"\tinterface EditorTool { name: string }\n\tinterface JsonPanel { name: string }\n}\n",
				})
				counter := &countingRule{ran: map[string]int{}}
				rules := []rule.Entry{counter.wrap(subject.entry)}
				// said is whether the run's one finding calls the name a global's.
				said := func(result program.Result) bool {
					if len(result.Diagnostics) != 1 {
						test.Fatalf("%d findings, want the one on Subject.ts", len(result.Diagnostics))
					}
					return strings.Contains(result.Diagnostics[0].Message.Description,
						`"`+subject.global+`" is already the name of a global`)
				}

				before, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
				if isGlobal := said(before); isGlobal != (edit.before == importing) {
					test.Fatalf("with Other.ts %q it calls the name a global's: %v", edit.before, isGlobal)
				}
				counter.ran = map[string]int{}
				_, recorded, shapes = shapeWalk(test, root, rules, recorded, shapes)
				if ran := counter.snapshot(); ran["Subject.ts"] != 0 {
					test.Fatal("Subject.ts ran again with nothing edited, so no cache was kept to go stale")
				}

				other := filepath.Join(root, "Other.ts")
				if writeError := os.WriteFile(other, []byte(edit.after), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
				after, _, _ := shapeWalk(test, root, rules, recorded, shapes)
				truth := plainWalk(test, root, rules)
				if isGlobal := said(truth); isGlobal != (edit.after == importing) {
					test.Fatalf("with Other.ts %q an uncached run calls the name a global's: %v", edit.after, isGlobal)
				}
				kept, wanted := diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)
				if !slices.Equal(kept, wanted) {
					test.Errorf("the kept cache says %q, and an uncached run %q", kept, wanted)
				}
			})
		}
	}
}
