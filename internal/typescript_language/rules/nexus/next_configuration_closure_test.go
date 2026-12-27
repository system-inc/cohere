package nexus

import (
	"crypto/sha256"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// nextClosureSubject is the file each case judges, where Structure keeps the configuration its projects' next.config
// spreads.
const nextClosureSubject = "libraries/structure/NextConfiguration.ts"

// nextClosureTsconfig is a project that reaches nexus and its own root by alias, as every Structure project does, and
// whose program holds a next.config written in JavaScript as well as TypeScript.
const nextClosureTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"module": "esnext",
		"moduleResolution": "bundler",
		"moduleDetection": "force",
		"allowJs": true,
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"], "@project/*": ["./*"] }
	},
	"include": ["**/*.ts", "**/*.mts", "**/*.js", "**/*.mjs"]
}`

// nextClosureNodeGlobals declares Node's `process` as `@types/node` does, a global declared from a module, with the
// working directory and the environment variables the rules below reach.
const nextClosureNodeGlobals = `
export {};
declare global {
    var process: {
        env: { [name: string]: string | undefined };
        cwd(): string;
        chdir(directory: string): void;
        readonly stdout: { write(text: string): boolean };
    };
}
`

// nextClosureImport is the import a project's next.config makes of Structure's configuration.
const nextClosureImport = "import { NextConfiguration } from './libraries/structure/NextConfiguration';\n" +
	"export default NextConfiguration;\n"

// nextClosureRule is one of the four rules that decline a file next.config loads, with a source it reports at
// module scope, as a Next configuration writes each, and the message it reports it with. run runs the rule
// unconfigured over files, judging fileName, and fingerprint reads its program fingerprint over files, each bound
// to the rule by nextClosureRuleOf, since the rules take different options.
type nextClosureRule struct {
	name             string
	source           string
	wantId           string
	loadedOnlyNeeded bool
	run              func(test *testing.T, files map[string]string, fileName string) rule_testing.Result
	fingerprint      func(test *testing.T, files map[string]string) [sha256.Size]byte
}

// nextClosureRuleOf is subject as a nextClosureRule.
func nextClosureRuleOf[Options any](
	name string,
	subject rule.Rule[Options],
	source string,
	wantId string,
	loadedOnlyNeeded bool,
) nextClosureRule {
	return nextClosureRule{
		name:             name,
		source:           source,
		wantId:           wantId,
		loadedOnlyNeeded: loadedOnlyNeeded,
		run: func(test *testing.T, files map[string]string, fileName string) rule_testing.Result {
			test.Helper()
			return rule_testing.RunTypedFiles(test, subject, files, fileName)
		},
		fingerprint: func(test *testing.T, files map[string]string) [sha256.Size]byte {
			test.Helper()
			return nextClosureFingerprintOf(test, subject, files)
		},
	}
}

// nextClosureRules are the four rules. Only nexus/correctness-no-load-time-import-meta-path asks that no other file
// load the file too.
func nextClosureRules() []nextClosureRule {
	return []nextClosureRule{
		nextClosureRuleOf("import-no-node-builtin", ImportNoNodeBuiltin,
			"import * as NodePath from 'node:path';\nexport const NextConfiguration = { root: NodePath.join('a') };\n",
			"pathImport", false),
		nextClosureRuleOf("correctness-require-working-directory", CorrectnessRequireWorkingDirectory,
			"export const NextConfiguration = { root: process.cwd() };\n", "workingDirectory", false),
		nextClosureRuleOf("correctness-require-environment-variable", CorrectnessRequireEnvironmentVariable,
			"export const NextConfiguration = { origins: process.env.STRUCTURE_DEV_ORIGINS };\n",
			"environmentVariable", false),
		nextClosureRuleOf("correctness-no-load-time-import-meta-path", CorrectnessNoLoadTimeImportMetaPath,
			"export const NextConfiguration = { root: import.meta.dirname };\n", "loadTimeImportMetaPath", true),
	}
}

// nextClosureFiles is the fixture's program: nexus's File, Path, Process and EnvironmentVariables, so the first three
// rules judge it, Node's `process`, source at the subject, and extra, the next.config and any other file a case writes.
func nextClosureFiles(source string, extra map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":                              nextClosureTsconfig,
		"types/node-globals.d.ts":                    nextClosureNodeGlobals,
		nodeBuiltinNexusFile:                         nodeBuiltinNexusModule,
		"libraries/nexus/source/file-system/Path.ts": "export {};\n",
		workingDirectoryProcessFile:                  workingDirectoryProcessFixture,
		environmentVariableCapabilityFile:            environmentVariableCapabilityFixture,
		"source/world/World.ts":                      "export const world = 1;\n",
		nextClosureSubject:                           source,
	}
	for name, contents := range extra {
		files[name] = contents
	}
	return files
}

// Each rule declines a file next.config loads: next.config under each name Next reads, a file it loads through
// another, a re-export, and a dynamic import. The baseline first: the same file in a project with no next.config is
// reported, so the silence is next.config's.
func TestNextConfigurationClosureDeclinesWhatNextConfigurationLoads(test *testing.T) {
	test.Parallel()
	configurations := map[string]map[string]string{
		"next.config.ts":  {"next.config.ts": nextClosureImport},
		"next.config.mts": {"next.config.mts": nextClosureImport},
		"next.config.mjs": {"next.config.mjs": nextClosureImport},
		"next.config.js":  {"next.config.js": nextClosureImport},
		"through a file next.config loads": {
			"next.config.ts": "import { NextSetup } from './libraries/structure/NextSetup';\n" +
				"export default NextSetup;\n",
			"libraries/structure/NextSetup.ts": "import { NextConfiguration } from './NextConfiguration';\n" +
				"export const NextSetup = NextConfiguration;\n",
		},
		"a re-export": {
			"next.config.ts": "export { NextConfiguration as default } from './libraries/structure/NextConfiguration';\n",
		},
		"a dynamic import": {
			"next.config.ts": "export default async () =>\n" +
				"    (await import('./libraries/structure/NextConfiguration')).NextConfiguration;\n",
		},
	}
	for _, closureRule := range nextClosureRules() {
		test.Run(closureRule.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, closureRule.run(
				test, nextClosureFiles(closureRule.source, nil), nextClosureSubject,
			), closureRule.wantId)
			for name, configuration := range configurations {
				test.Run(name, func(test *testing.T) {
					test.Parallel()
					rule_testing.ExpectClean(test, closureRule.run(
						test, nextClosureFiles(closureRule.source, configuration),
						nextClosureSubject,
					))
				})
			}
		})
	}
}

// next.config itself is the closure's first file, so each rule declines it. The baseline first: the same next.config
// below the project root, which Next never reads, is reported.
func TestNextConfigurationClosureDeclinesNextConfigurationItself(test *testing.T) {
	test.Parallel()
	for _, closureRule := range nextClosureRules() {
		test.Run(closureRule.name, func(test *testing.T) {
			test.Parallel()
			nested := "source/next.config.ts"
			rule_testing.ExpectFindings(test, closureRule.run(
				test, nextClosureFiles("export const settings = 1;\n", map[string]string{nested: closureRule.source}),
				nested,
			), closureRule.wantId)
			rule_testing.ExpectClean(test, closureRule.run(
				test, nextClosureFiles("export const settings = 1;\n",
					map[string]string{"next.config.ts": closureRule.source}),
				"next.config.ts",
			))
		})
	}
}

// A file next.config doesn't load at run time is judged: one it imports for types alone, written `import type` or as
// an import type, one it names through an alias, which doesn't resolve where Next loads next.config, one a next.config
// below the project root loads, and one that imports next.config rather than being imported by it. The baseline
// first: the plain import is declined, so each report below is the case's.
func TestNextConfigurationClosureJudgesWhatNextConfigurationDoesNotLoad(test *testing.T) {
	test.Parallel()
	configurations := map[string]map[string]string{
		"an import written type": {
			"next.config.ts": "import type { NextConfiguration } from './libraries/structure/NextConfiguration';\n" +
				"export default {} satisfies typeof NextConfiguration;\n",
		},
		"an import type": {
			"next.config.ts": "export type Configuration = typeof import('./libraries/structure/NextConfiguration');\n",
		},
		"an export written type": {
			"next.config.ts": "export type { NextConfiguration } from './libraries/structure/NextConfiguration';\n",
		},
		"an alias": {
			"next.config.ts": "import { NextConfiguration } from '@project/libraries/structure/NextConfiguration';\n" +
				"export default NextConfiguration;\n",
		},
		"a next.config below the project root": {
			"source/next.config.ts": "import { NextConfiguration } from '../libraries/structure/NextConfiguration';\n" +
				"export default NextConfiguration;\n",
		},
		"a file that imports next.config": {
			"next.config.ts": "export default {};\n",
			"libraries/structure/Reader.ts": "import configuration from '../../next.config';\n" +
				"import { NextConfiguration } from './NextConfiguration';\n" +
				"export const both = [configuration, NextConfiguration];\n",
		},
	}
	for _, closureRule := range nextClosureRules() {
		test.Run(closureRule.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, closureRule.run(
				test, nextClosureFiles(closureRule.source, map[string]string{"next.config.ts": nextClosureImport}),
				nextClosureSubject,
			))
			for name, configuration := range configurations {
				test.Run(name, func(test *testing.T) {
					test.Parallel()
					rule_testing.ExpectFindings(test, closureRule.run(
						test, nextClosureFiles(closureRule.source, configuration),
						nextClosureSubject,
					), closureRule.wantId)
				})
			}
		})
	}
}

// A file next.config loads that another file loads too can be in a server bundle, where `import.meta.dirname` reads
// undefined, so nexus/correctness-no-load-time-import-meta-path judges it, whether the other file loads it by a
// relative path, by an alias, or through another file of the closure. nexus can't be reached where next.config loads it
// either way, so the other three rules still decline it. A file that imports it for types alone loads nothing.
func TestNextConfigurationClosureJudgesLoadTimePathsAnotherFileLoads(test *testing.T) {
	test.Parallel()
	setup := "libraries/structure/NextSetup.ts"
	configuration := map[string]string{
		"next.config.ts": "import { NextSetup } from './libraries/structure/NextSetup';\nexport default NextSetup;\n",
		setup:            "import { NextConfiguration } from './NextConfiguration';\nexport const NextSetup = NextConfiguration;\n",
	}
	withPage := func(page string) map[string]string {
		files := map[string]string{"app/page.ts": page}
		for name, contents := range configuration {
			files[name] = contents
		}
		return files
	}
	loadedElsewhere := map[string]map[string]string{
		"by a relative path": withPage("import { NextConfiguration } from " +
			"'../libraries/structure/NextConfiguration';\nexport const page = NextConfiguration;\n"),
		"by an alias": withPage("import { NextConfiguration } from " +
			"'@project/libraries/structure/NextConfiguration';\nexport const page = NextConfiguration;\n"),
		"through another file of the closure": withPage("import { NextSetup } from " +
			"'@project/libraries/structure/NextSetup';\nexport const page = NextSetup;\n"),
	}
	for _, closureRule := range nextClosureRules() {
		test.Run(closureRule.name, func(test *testing.T) {
			test.Parallel()
			// The baseline first: only next.config loads the file, and every rule declines it.
			rule_testing.ExpectClean(test, closureRule.run(
				test, nextClosureFiles(closureRule.source, configuration), nextClosureSubject,
			))
			rule_testing.ExpectClean(test, closureRule.run(
				test, nextClosureFiles(closureRule.source, withPage("import type { NextConfiguration } from "+
					"'../libraries/structure/NextConfiguration';\nexport type Page = typeof NextConfiguration;\n")),
				nextClosureSubject,
			))
			for name, files := range loadedElsewhere {
				test.Run(name, func(test *testing.T) {
					test.Parallel()
					result := closureRule.run(
						test, nextClosureFiles(closureRule.source, files), nextClosureSubject,
					)
					if closureRule.loadedOnlyNeeded {
						rule_testing.ExpectFindings(test, result, closureRule.wantId)
					} else {
						rule_testing.ExpectClean(test, result)
					}
				})
			}
		})
	}
}

// nextClosureFingerprintOf is a rule's program fingerprint over a fixture, read through a probe that runs the rule's
// own ProgramFingerprint with the view the walk hands it.
func nextClosureFingerprintOf[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	files map[string]string,
) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := subject
	probe.Run = func(ruleContext rule.Context, options rule.Given[Options]) rule.Listeners {
		fingerprint = subject.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFiles(test, probe, files, "source/world/World.ts")
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// next.config gaining an import turns a file each rule reported into one it declines, with the file's own bytes
// unchanged, so the closure is the cache's input: the fingerprint moves with it, and with another file loading the
// file for the rule that asks it, and holds across an edit that can't change who loads what.
func TestNextConfigurationClosureFingerprintsTheClosure(test *testing.T) {
	test.Parallel()
	for _, closureRule := range nextClosureRules() {
		test.Run(closureRule.name, func(test *testing.T) {
			test.Parallel()
			loaded := map[string]string{"next.config.ts": nextClosureImport}
			before := closureRule.fingerprint(test,
				nextClosureFiles(closureRule.source, map[string]string{"next.config.ts": "export default {};\n"}))
			after := closureRule.fingerprint(test, nextClosureFiles(closureRule.source, loaded))
			if before == after {
				test.Error("next.config gaining the import left the fingerprint unchanged, so a file's finding " +
					"would replay")
			}
			withPage := map[string]string{
				"next.config.ts": nextClosureImport,
				"app/page.ts": "import { NextConfiguration } from '../libraries/structure/NextConfiguration';\n" +
					"export const page = NextConfiguration;\n",
			}
			paged := closureRule.fingerprint(test, nextClosureFiles(closureRule.source, withPage))
			if closureRule.loadedOnlyNeeded && paged == after {
				test.Error("another file loading the file left the fingerprint unchanged, so its clean verdict " +
					"would replay")
			}
			for name, files := range map[string]map[string]string{
				"an edit to the subject": nextClosureFiles(closureRule.source+"\n", loaded),
				"an edit to next.config": nextClosureFiles(closureRule.source,
					map[string]string{"next.config.ts": nextClosureImport + "\n"}),
				"another module of the project": nextClosureFiles(closureRule.source, map[string]string{
					"next.config.ts":         nextClosureImport,
					"source/orders/Order.ts": "export const order = 1;\n",
				}),
			} {
				if closureRule.fingerprint(test, files) != after {
					test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't "+
						"change", name)
				}
			}
		})
	}
}
