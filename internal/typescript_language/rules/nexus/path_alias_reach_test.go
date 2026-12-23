package nexus

import (
	"crypto/sha256"
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// pathAliasSubject is the file each row's import is judged in, deep enough to climb to the project's root.
const pathAliasSubject = "app/features/orders/Thing.ts"

// pathAliasProject is a project with files to import, whose tsconfig holds the compiler options given. Each file
// exports a value whose type names the file, so an import moved to another one is a type error.
func pathAliasProject(options string, others map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"module": "ESNext", "moduleResolution": "bundler", "noEmit": true, "types": [], ` + options + ` }, ` +
			`"include": ["**/*.ts"] }`,
		"app/index.ts":     "export const App = 'app';\n",
		"shared/Helper.ts": "export const Helper = 'shared';\n",
	}
	maps.Copy(files, others)
	return files
}

// pathAliasSays is a part of how a message ends for each place an alias leads.
var pathAliasSays = map[pathAliasReach]string{
	pathAliasElsewhere: "so map it there before",
	pathAliasRootDirs:  "`rootDirs` can lead a relative import to another folder",
	pathAliasDeclared:  "answers before any file does",
	pathAliasUnread:    "which can't be read here",
}

// expectPathAliasReach holds a run's one finding to where its alias leads: its message ends as reach says and no other
// way, and a note says why there is no fix, once, or not at all where there is one.
func expectPathAliasReach(test *testing.T, result rule_testing.Result, id string, reach pathAliasReach) {
	test.Helper()
	rule_testing.ExpectFindings(test, result, id)
	for ending, says := range pathAliasSays {
		if strings.Contains(result.Diagnostics[0].Message.Description, says) != (ending == reach) {
			test.Errorf("the message of an alias that is %s reads %q", reach, result.Diagnostics[0].Message.Description)
		}
	}
	if reach == pathAliasFound {
		if len(result.Notes) != 0 {
			test.Errorf("a fix that is offered is noted as withheld: %v", result.Notes)
		}
		return
	}
	rule_testing.ExpectNoRewrite(test, result.Diagnostics)
	if note := "no fix: " + pathAliasWithheld[reach]; result.Notes[note] != 1 {
		test.Errorf("want the note %q once, got %v", note, result.Notes)
	}
}

// A relative import is written by its alias only where the alias leads to the very file the import did, and is reported
// either way.
func TestImportRequirePathAliasFixesOnlyToTheSameFile(test *testing.T) {
	test.Parallel()
	helper := "import { Helper } from '../../../shared/Helper';\nexport const taken: 'shared' = Helper;\n"
	aliased := strings.Replace(helper, "../../../shared", "@project/shared", 1)
	app := "import { App } from '../../../app';\nexport const taken: 'app' = App;\n"
	appAliased := strings.Replace(app, "../../../app", "@app", 1)
	const root = `"@project/*": ["./*"]`
	other := map[string]string{
		"other/Helper.ts":        "export const Helper = 'other';\n",
		"other/shared/Helper.ts": "export const Helper = 'other';\n",
	}
	for _, row := range []struct {
		name      string
		written   []PathAlias
		options   string
		others    map[string]string
		source    string
		rewritten string
		reach     pathAliasReach
		breaks    string
	}{
		{"an alias the tsconfig has", nil, `"paths": { ` + root + ` }`, nil, helper, aliased, pathAliasFound, ""},
		{"a written alias the tsconfig has", []PathAlias{{Directory: ".", Alias: "@project"}},
			`"paths": { ` + root + ` }`, nil, helper, aliased, pathAliasFound, ""},
		{"a longer pattern that leads to the same file", nil,
			`"paths": { ` + root + `, "@project/shared/*": ["./shared/*"] }`, nil, helper, aliased, pathAliasFound, ""},
		{"an alias's own root that an exact name maps", nil, `"paths": { "@app/*": ["./app/*"], "@app": ["./app"] }`,
			nil, app, appAliased, pathAliasFound, ""},
		{"a file TypeScript doesn't resolve", nil, `"paths": { ` + root + ` }`,
			map[string]string{"shared/Site.css": "a {}\n", "names.d.ts": "declare module '*.css';\n"},
			"import '../../../shared/Site.css';\nexport const taken = 1;\n",
			"import '@project/shared/Site.css';\nexport const taken = 1;\n", pathAliasFound, ""},
		{"an import()", nil, `"paths": { ` + root + ` }`, nil,
			"export const later = () => import('../../../shared/Helper');\n",
			"export const later = () => import('@project/shared/Helper');\n", pathAliasFound, ""},

		{"a written alias no tsconfig has", []PathAlias{{Directory: ".", Alias: "@project"}}, `"paths": {}`, nil,
			helper, aliased, pathAliasElsewhere, "TS2307"},
		{"an alias's own root", nil, `"paths": { "@app/*": ["./app/*"] }`, nil, app, appAliased, pathAliasElsewhere,
			"TS2307"},
		{"a longer pattern that leads to another file", nil,
			`"paths": { ` + root + `, "@project/shared/*": ["./other/*"] }`, other, helper, aliased, pathAliasElsewhere,
			"TS2322"},
		{"a longer pattern that leads nowhere", nil, `"paths": { ` + root + `, "@project/shared/*": ["./gone/*"] }`,
			nil, helper, aliased, pathAliasElsewhere, "TS2307"},
		{"an exact name that leads to another file", nil,
			`"paths": { ` + root + `, "@project/shared/Helper": ["./other/Helper"] }`, other, helper, aliased,
			pathAliasElsewhere, "TS2322"},

		// Of two patterns with one prefix, the first written is the one the compiler takes.
		{"a second pattern of the same prefix", nil,
			`"paths": { ` + root + `, "@project/*/Helper": ["./other/*/Helper"] }`, other, helper, aliased,
			pathAliasFound, ""},
		{"a first pattern of the same prefix", nil,
			`"paths": { "@project/*/Helper": ["./other/*/Helper"], ` + root + ` }`, other, helper, aliased,
			pathAliasElsewhere, "TS2322"},

		// Of a pattern's targets, the first that has the file is the one the compiler takes.
		{"the first of two targets", []PathAlias{{Directory: ".", Alias: "@project"}},
			`"paths": { "@project/*": ["./*", "./other/*"] }`, other, helper, aliased, pathAliasFound, ""},
		{"the second of two targets", []PathAlias{{Directory: ".", Alias: "@project"}},
			`"paths": { "@project/*": ["./other/*", "./*"] }`, other, helper, aliased, pathAliasElsewhere, "TS2322"},

		{"a file found through rootDirs", nil, `"rootDirs": [".", "./generated"], "paths": { ` + root + ` }`,
			map[string]string{"generated/made/Made.ts": "export const Made = 'made';\n"},
			"import { Made } from '../../../made/Made';\nexport const taken: 'made' = Made;\n",
			"import { Made } from '@project/made/Made';\nexport const taken: 'made' = Made;\n", pathAliasRootDirs,
			"TS2307"},
		{"a module declared by the alias's name", nil, `"paths": { ` + root + ` }`,
			map[string]string{"names.d.ts": "declare module '@project/shared/Helper' {\n" +
				"    export const Helper: 'declared';\n}\n"},
			helper, aliased, pathAliasDeclared, "TS2322"},

		// These two work, and lose their fix: the target is read as written, and no import names a file with `.ts`.
		{"an exact name whose target has its extension", nil,
			`"paths": { ` + root + `, "@project/shared/Helper": ["./shared/Helper.ts"] }`, nil, helper, aliased,
			pathAliasElsewhere, ""},
		{"an alias's own root mapped to its index file", nil,
			`"paths": { "@app/*": ["./app/*"], "@app": ["./app/index.ts"] }`, nil, app, appAliased, pathAliasElsewhere,
			""},
	} {
		for id, strictRoots := range map[string][]string{"useAlias": nil, "useAliasInStrictRoot": {"app/features"}} {
			test.Run(row.name+", "+id, func(test *testing.T) {
				test.Parallel()
				files := pathAliasProject(row.options, row.others)
				files[pathAliasSubject] = row.source
				expectRewriteWouldBreak(test, files, pathAliasSubject, row.rewritten, row.breaks)
				result := rule_testing.RunTypedFilesWithOptionsFor(
					test, ImportRequirePathAlias, files, pathAliasSubject,
					func(directory string) ImportRequirePathAliasOptions {
						return ImportRequirePathAliasOptions{
							RepositoryRoot:           directory,
							Aliases:                  row.written,
							AliasesFromTsconfigPaths: row.written == nil,
							StrictRoots:              strictRoots,
						}
					})
				expectPathAliasReach(test, result, id, row.reach)
				if row.reach == pathAliasFound {
					rule_testing.ExpectFixedSource(test, result, row.rewritten)
				}
			})
		}
	}
}

// With no program there are no `paths` to ask, so an import a written alias covers is reported with no fix.
func TestImportRequirePathAliasFixesNothingWithoutAProgram(test *testing.T) {
	test.Parallel()
	expectPathAliasReach(test, rule_testing.RunWithOptions(test, ImportRequirePathAlias, aliasImporter,
		"import { Thing } from '../../foundation/Thing';\nexport const taken = Thing;\n", pathAliasOptions),
		"useAlias", pathAliasUnread)
}

// The program fingerprint holds each module declared by a name the tsconfig's `paths` match, so declaring one judges
// the imports again. One of any other name can't move a verdict, and moves nothing.
func TestImportRequirePathAliasFingerprintsTheNamesPathsMatch(test *testing.T) {
	test.Parallel()
	fingerprintOf := func(declared string) [sha256.Size]byte {
		files := pathAliasProject(`"paths": { "@project/*": ["./*"] }`, map[string]string{
			"names.d.ts":     declared,
			pathAliasSubject: "import { Helper } from '../../../shared/Helper';\nexport const taken = Helper;\n",
		})
		return programFingerprintGiven(test, ImportRequirePathAlias, files, pathAliasSubject,
			rule.Configured(ImportRequirePathAliasOptions{
				RepositoryRoot:           "/repository",
				AliasesFromTsconfigPaths: true,
			}))
	}
	none := fingerprintOf("declare const nothing: string;\n")
	helper := fingerprintOf("declare module '@project/shared/Helper';\n")
	if helper == none {
		test.Error("declaring a module by an alias's name left the fingerprint as it was")
	}
	if fingerprintOf("declare module '@project/shared/Other';\n") == helper {
		test.Error("two names the paths match have one fingerprint")
	}
	if fingerprintOf("declare module 'elsewhere';\ndeclare module '*.css';\n") != none {
		test.Error("a name the paths don't match moved the fingerprint")
	}
}
