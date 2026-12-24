package structure

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// unimportedStructureTsconfig is a project that maps Structure and lists its own source alone, so Structure's files are
// in the program only when the source imports them.
const unimportedStructureTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022", "DOM"],
		"module": "ESNext",
		"moduleResolution": "bundler",
		"moduleDetection": "force",
		"jsx": "preserve",
		"types": [],
		"noEmit": true,
		"paths": { "@structure/*": ["./libraries/structure/*"] }
	},
	"include": ["source/**/*.ts", "source/**/*.tsx"]
}`

// unimportedStructure is a fixture whose project has Structure on disk with modules, by the names a file imports them
// as, and imports none of them, with source at subject.
func unimportedStructure(subject string, source string, modules ...string) map[string]string {
	files := map[string]string{"tsconfig.json": unimportedStructureTsconfig, subject: source}
	for _, module := range modules {
		files["libraries/structure/"+strings.TrimPrefix(module, "@structure/")+".tsx"] = "export {};\n"
	}
	return files
}

// runWithStructure runs a rule on source at fileName, in a project that can import every module of Structure this
// package's rules send a file to, and imports none yet.
func runWithStructure(
	test *testing.T,
	subject rule.Rule[rule.NoOptions],
	fileName string,
	source string,
) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFiles(test, subject, unimportedStructure(fileName, source, linkModule,
		horizontalRuleModule, localStorageServiceModule), fileName)
}

// A rule that sends a file to one of Structure's modules is quiet in a project that can't import that module, whichever
// others it can, and reports before anything imports it in one that can.
func TestAComponentRuleIsQuietWithoutItsModule(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		subject rule.Rule[rule.NoOptions]
		source  string
		module  string
		others  []string
		want    string
	}{
		"an anchor": {ReactElementNoAnchor, "export const page = <a href=\"/about\">About</a>;\n", linkModule,
			[]string{horizontalRuleModule, localStorageServiceModule}, "noAnchorElement"},
		// Longer than the rule's other rows: the documentation shows a rule's shortest clean row, and this source is
		// clean only for what the project lacks, which a reader of the page can't see.
		"a horizontal rule": {ReactElementNoHorizontalRule,
			"export const page = <section><p>Starters</p><hr /><p>Desserts</p></section>;\n", horizontalRuleModule,
			[]string{linkModule, localStorageServiceModule}, "noHrElement"},
		"local storage": {StorageNoDirectLocalStorage, "export const kept = localStorage.getItem('kept');\n",
			localStorageServiceModule, []string{linkModule, horizontalRuleModule}, "directLocalStorage"},
		"the window's local storage": {StorageNoDirectLocalStorage, "export const kept = window.localStorage;\n",
			localStorageServiceModule, []string{linkModule, horizontalRuleModule}, "windowLocalStorage"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			const subject = "source/Page.tsx"
			run := func(modules ...string) rule_testing.Result {
				return rule_testing.RunTypedFiles(test, row.subject,
					unimportedStructure(subject, row.source, modules...), subject)
			}
			rule_testing.ExpectFindings(test, run(row.module), row.want)
			rule_testing.ExpectClean(test, run(row.others...))
			rule_testing.ExpectClean(test, run())
		})
	}
}
