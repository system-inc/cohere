//go:build cohere_rules

package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// TestACommentForWhereAnImportLeadsStays: a disable comment in use, for a rule that asks where an import leads, isn't
// taken out as unused when another fix lands in its file, by a run or by an editor's save. One that silences nothing
// still is.
func TestACommentForWhereAnImportLeadsStays(test *testing.T) {
	test.Parallel()
	const boundary = " // cohere-disable-line boundaries/dependencies -- why\n\nexport const shown = mix(blend('a'));\n"
	const beside = " // cohere-disable-line nexus/consistency-require-test-beside-subject -- why\n\n" +
		"export const shown = mix(blend('a'));\n"
	const apart = " // cohere-disable-line boundaries/dependencies -- why\n\n" +
		"export function show(tone: Tone): string {\n    return blend(tone);\n}\n"
	const spelled = " // cohere-disable-line boundaries/dependencies -- why\n\n" +
		"export function show(tone: paint): string {\n    return tint(tone);\n}\n"
	for _, row := range []struct{ name, fileName, source, fixed string }{
		{"the names sorted", "pages/Probe.ts", "import { mix, blend } from '../shelf/Paint';" + boundary,
			"import { blend, mix } from '../shelf/Paint';" + boundary},
		{"the module's name written anew", "pages/strict/Probe.ts",
			"import { blend, mix } from '../../shelf/Paint';" + boundary,
			"import { blend, mix } from '@shelf/Paint';" + boundary},
		{"both, and another rule", "pages/tests/Paint.Test.ts",
			"import { mix, blend } from '../../shelf/Paint';" + beside,
			"import { blend, mix } from '@shelf/Paint';" + beside},
		{"an import that would be made into two", "pages/Probe.ts",
			"import { blend, Tone } from '../shelf/Paint';" + apart,
			"import { blend, Tone } from '../shelf/Paint';" + apart},
		{"the same, its names sorted first", "pages/Probe.ts",
			"import { Tone, blend } from '../shelf/Paint';" + apart,
			"import { blend, Tone } from '../shelf/Paint';" + apart},
		{"the same, a name spelled as its module", "pages/Probe.ts",
			"import { paint, tint } from 'paint';" + spelled, "import { paint, tint } from 'paint';" + spelled},
		{"a comment with nothing to silence", "pages/Probe.ts", "import { mix, blend } from './Colors';" + boundary,
			"import { blend, mix } from './Colors';\n\nexport const shown = mix(blend('a'));\n"},
	} {
		const colors = "export function mix(value: string): string {\n    return value;\n}\n" +
			"export function blend(value: string): string {\n    return value;\n}\nexport type Tone = string;\n" +
			"export type paint = string;\nexport function tint(value: paint): string {\n    return value;\n}\n"
		project := func(test *testing.T) string {
			test.Helper()
			root := realPathIn(test, test.TempDir(), ".")
			writeTree(test, root, map[string]string{
				"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",` +
					`"module":"esnext","moduleResolution":"bundler","lib":["ES2022"],"types":[],` +
					`"paths":{"@shelf/*":["./shelf/*"],"paint":["./shelf/Paint.ts"]}},` +
					`"include":["pages/**/*.ts","shelf/*.ts"]}`,
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{"boundaries/dependencies":["error",{` +
					`"default":"allow","elements":[{"type":"page","pattern":"pages/**"},` +
					`{"type":"shelf","pattern":"shelf/**"}],"policies":[{"from":{"element":{"type":"page"}},` +
					`"disallow":{"to":{"element":{"type":"shelf"}}}}]}],` +
					`"@typescript-eslint/consistent-type-imports":["error",{"fixStyle":"separate-type-imports"}],` +
					`"nexus/import-require-path-alias":["error",{` +
					`"aliases":[{"directory":"shelf","alias":"@shelf"}],"strictRoots":["pages/strict"]}]}}`),
				"pages/Colors.ts": colors, "shelf/Paint.ts": colors, row.fileName: row.source,
			})
			return root
		}
		test.Run(row.name+"/fix", func(test *testing.T) {
			test.Parallel()
			root := project(test)
			output, _ := runCohereInProcess(test, root, "--fix", "--no-cache")
			if got := readForTest(test, filepath.Join(root, row.fileName)); got != row.fixed {
				test.Errorf("--fix left\n%s\nwant\n%s\n%s", got, row.fixed, output)
			}
		})
		test.Run(row.name+"/an editor's save", func(test *testing.T) {
			test.Parallel()
			saved, said, exitCode := runCohereWithStdin(test, inProcessRun{}, project(test), row.source, "--fix",
				"--stdin-filepath", row.fileName)
			if saved != row.fixed || exitCode != 0 {
				test.Errorf("exit %d, and the save is answered with\n%s\nwant\n%s\n%s", exitCode, saved, row.fixed,
					said)
			}
		})
	}
}

// TestALaterPassFollowsImportsAsTheWalkDoes: the other rules that ask where an import leads say of a text a fix has
// written what they said of the file, so a comment in use for one stays, and a file one is content with gains nothing.
func TestALaterPassFollowsImportsAsTheWalkDoes(test *testing.T) {
	test.Parallel()
	const unsorted = "import { mix, blend } from "
	const sorted = "import { blend, mix } from "
	const shown = "\n\nexport const shown = mix(blend('a'));\n"
	const marker = "import { sameAsEnglish } from '@nexus/source/localization/SameAsEnglish';" + shown +
		"\nexport default {\n    Least: sameAsEnglish('Minimum'), // cohere-disable-line " +
		"nexus/localization-no-untranslated-value -- why\n};\n"
	const material = "'../fixtures/Colors'; // cohere-disable-line " +
		"nexus/consistency-require-test-material-in-tests-folder -- why" + shown
	const enter = "import '@nexus/source/environment/EnterCloudflareWorkerEnvironment';\n"
	// dead is a comment that silences nothing. Taking it out moves the lines below by more than any of them is long.
	dead := "// cohere-disable-next-line no-debugger -- " + strings.Repeat("this was needed once, ", 12) + "\n"
	for _, row := range []struct{ name, fileName, source, fixed string }{
		{"a value said to be English's", "source/translations/fr.ts", unsorted + "'../fixtures/Colors';\n" + marker,
			sorted + "'../fixtures/Colors';\n" + marker},
		{"a test's material", "source/tests/Run.Test.ts", unsorted + material, sorted + material},
		{"a test's material, its line moved", "source/tests/Run.Test.ts", dead + unsorted + material,
			sorted + material},
		{"a worker's main that enters first", "source/worker/WorkerMain.ts",
			enter + unsorted + "'../fixtures/Colors';" + shown, enter + sorted + "'../fixtures/Colors';" + shown},
	} {
		project := func(test *testing.T) string {
			test.Helper()
			root := realPathIn(test, test.TempDir(), ".")
			files := map[string]string{
				"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",` +
					`"module":"esnext","moduleResolution":"bundler","lib":["ES2022"],"types":[],` +
					`"paths":{"@nexus/*":["./libraries/nexus/*"]}},"include":["source/**/*.ts","libraries/**/*.ts"]}`,
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{` +
					`"nexus/localization-no-untranslated-value":"error",` +
					`"nexus/consistency-require-test-material-in-tests-folder":"error",` +
					`"nexus/correctness-require-environment-entered-first":"error"}}`),
				"source/fixtures/Colors.ts": "export function mix(value: string): string {\n    return value;\n}\n" +
					"export function blend(value: string): string {\n    return value;\n}\n",
				"source/Run.ts":               "export const run = 1;\n",
				"source/worker/wrangler.toml": workerConfiguration("[]"),
				"libraries/nexus/source/environment/EnterCloudflareWorkerEnvironment.ts": "export {};\n",
				"libraries/nexus/source/localization/SameAsEnglish.ts": "export function sameAsEnglish(value: string)" +
					": string {\n    return value;\n}\n",
				row.fileName: row.source,
			}
			if strings.Contains(row.fileName, "translations") {
				files["source/translations/en.ts"] = "export default { Least: 'Least' };\n"
			}
			writeTree(test, root, files)
			return root
		}
		test.Run(row.name+"/fix", func(test *testing.T) {
			test.Parallel()
			root := project(test)
			output, _ := runCohereInProcess(test, root, "--fix", "--no-cache")
			if got := readForTest(test, filepath.Join(root, row.fileName)); got != row.fixed {
				test.Errorf("--fix left\n%s\nwant\n%s\n%s", got, row.fixed, output)
			}
		})
		test.Run(row.name+"/an editor's save", func(test *testing.T) {
			test.Parallel()
			saved, said, exitCode := runCohereWithStdin(test, inProcessRun{}, project(test), row.source, "--fix",
				"--stdin-filepath", row.fileName)
			if saved != row.fixed || exitCode != 0 {
				test.Errorf("exit %d, and the save is answered with\n%s\nwant\n%s\n%s", exitCode, saved, row.fixed,
					said)
			}
		})
	}
}
