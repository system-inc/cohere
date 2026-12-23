//go:build cohere_rules

package driver

import (
	"strings"
	"testing"
)

// importNameCacheStep is a change to what is around an import, and why the import gets no fix after it: a part of its
// finding's message, empty for one that gets its fix.
type importNameCacheStep struct {
	change string
	make   func(fixture *runCacheFixture)
	want   string
}

// requireImportNameVerdicts makes each change in turn to a project whose one finding of ruleName is on record, and
// holds the warm run after it to a cold one and to the reason the step wants. reasons is every reason the rule gives.
func requireImportNameVerdicts(
	fixture *runCacheFixture,
	ruleName string,
	reasons []string,
	steps []importNameCacheStep,
) {
	fixture.test.Helper()
	reasonOf := func(output string) string {
		for _, reason := range reasons {
			if strings.Contains(output, reason) {
				return reason
			}
		}
		return ""
	}
	for _, step := range steps {
		step.make(fixture)
		warm, warmExit := fixture.run(true, "--no-fix", "--json")
		cold, coldExit := fixture.run(false, "--no-fix", "--json")
		if ruleSettingsCacheFindings(warm) != ruleSettingsCacheFindings(cold) || warmExit != coldExit ||
			reasonOf(warm) != reasonOf(cold) {
			fixture.test.Errorf("after %s the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s\n"+
				"--- cold\n%s", step.change, warmExit, coldExit, warm, cold)
		}
		if !strings.Contains(warm, `"rule":"`+ruleName+`"`) || reasonOf(warm) != step.want {
			fixture.test.Errorf("after %s the import is reported with the reason %q, want %q:\n%s", step.change,
				reasonOf(warm), step.want, warm)
		}
		ruleSettingsCacheRecord(fixture)
	}
}

// nexus/import-require-node-namespace writes `node:` over a built-in's bare name only where the name is Node's own and
// the prefixed one is declared too. The name's file and Node's types are read by no import of this file, so a warm run
// after either comes or goes has to find it out and say what a cold one says.
func TestAnInstallMovesTheFixThatWritesNodesPrefix(test *testing.T) {
	test.Parallel()
	const ruleName = "nexus/import-require-node-namespace"
	const another = "may not be Node's own module"
	const missing = "so update `@types/node` before"
	const nodeTypes = "node_modules/@types/node/index.d.ts"
	const declared = "declare module 'buffer' {\n    export const Buffer: string;\n}\n"
	const prefixed = "declare module 'node:buffer' {\n    export * from 'buffer';\n}\n"
	const packaged = "node_modules/buffer/index.d.ts"
	configurationWithTypes := func(paths string) string {
		return strings.Replace(settingsKeyTypeScript(`"paths":{`+paths+`},`, settingsKeySource),
			`"types":[]`, `"types":["node"]`, 1)
	}

	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", settingsKeyRule(ruleName, `{"everyNodeImport":true}`, ""))
	fixture.write("tsconfig.json", configurationWithTypes(""))
	fixture.write("shims/buffer.ts", "export const Buffer = 'own';\n")
	fixture.write(nodeTypes, declared+prefixed)
	fixture.write("source/Bytes.ts",
		"import * as NodeBuffer from 'buffer';\nexport const bytes: string = NodeBuffer.Buffer;\n")
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	writing := func(name string, contents string) func(fixture *runCacheFixture) {
		return func(fixture *runCacheFixture) { fixture.write(name, contents) }
	}
	requireImportNameVerdicts(fixture, ruleName, []string{another, missing}, []importNameCacheStep{
		{"recording with Node's types", func(*runCacheFixture) {
			// Nothing has changed yet.
		}, ""},
		{"installing a buffer package", writing(packaged, "export declare const Buffer: string;\n"), another},
		{"removing it", func(fixture *runCacheFixture) { fixture.remove(packaged) }, ""},
		{"going back to types with no node: name", writing(nodeTypes, declared), missing},
		{"declaring the node: name", writing(nodeTypes, declared+prefixed), ""},
		{"mapping the name to a file", writing("tsconfig.json",
			configurationWithTypes(`"buffer":["./shims/buffer.ts"]`)), another},
		{"mapping it no more", writing("tsconfig.json", configurationWithTypes("")), ""},
	})
}
