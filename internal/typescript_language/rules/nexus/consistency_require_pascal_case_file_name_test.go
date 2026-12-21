package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// pascalCaseFileNameReasoning is the sentence both of the rule's messages end on, the `reasoning` phrase of its message
// file, written out here so a rendered text is compared whole.
const pascalCaseFileNameReasoning = "A TypeScript file is named in PascalCase for what it holds, as " +
	"`ThemeVariants.ts` is, so its name reads as the thing it holds on every import line and every path, and " +
	"nobody guesses which of `astArena.ts`, `ast-arena.ts` and `AstArena.ts` a file uses."

// pascalCaseFileNameSegmentReasoning is the sentence the role-segment messages end on, the `segmentReasoning` phrase.
const pascalCaseFileNameSegmentReasoning = "A file name's role segments are spelled as their kind, PascalCase, as " +
	"`Order.Test.ts` and `ApiWorkerSchema.Generated.ts` are, so the name and the code say one idea one way."

// pascalCaseFileNameAtProject is the rule's options as a run rooted at `/project` decodes them.
var pascalCaseFileNameAtProject = ProjectRootOptions{ProjectRoot: "/project"}

// Each flagged file is reported once, at its start, naming the PascalCase spelling it asks for, its dotted suffixes
// kept.
func TestConsistencyRequirePascalCaseFileNameFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		fileName    string
		reported    string
		replacement string
	}{
		{"/project/adamic/astArena.ts", "astArena.ts", "AstArena.ts"},
		{"/project/source/my-file.ts", "my-file.ts", "MyFile.ts"},
		{"/project/source/my_file.ts", "my_file.ts", "MyFile.ts"},
		{"/project/source/rule.ts", "rule.ts", "Rule.ts"},
		{"/project/source/boardView.tsx", "boardView.tsx", "BoardView.tsx"},
		{"/project/source/node-launcher.mts", "node-launcher.mts", "NodeLauncher.mts"},
		{"/project/source/legacy_loader.cts", "legacy_loader.cts", "LegacyLoader.cts"},
		// The spelling offered spells the role segments too, so it is a name the rule passes.
		{"/project/source/astArena.node.test.ts", "astArena.node.test.ts", "AstArena.Node.Test.ts"},
		{"/project/source/astArena.Test.ts", "astArena.Test.ts", "AstArena.Test.ts"},
		// A lowercase `generated` is no generated marker, so the stem is judged too.
		{"/project/source/graphQlSchema.generated.ts", "graphQlSchema.generated.ts", "GraphQlSchema.Generated.ts"},
		// An Adamic file is TypeScript, read as the `.ts` it stands for.
		{"/project/source/astArena.a", "astArena.a", "AstArena.a"},
		{"/project/workers/apple/cert/AppleRootCA-G2.ts", "AppleRootCA-G2.ts", "AppleRootCAG2.ts"},
		// A hook-shaped name whose file exports no function of that name.
		{"/project/source/useWindowSize.ts", "useWindowSize.ts", "UseWindowSize.ts"},
		// A declaration file no tool writes, the vendored ones among them.
		{"/project/source/global.d.ts", "global.d.ts", "Global.d.ts"},
		{"/project/wasm/photon/core/photon_loader.d.ts", "photon_loader.d.ts", "PhotonLoader.d.ts"},
		// An index file, which no tool the census found requires.
		{"/project/modules/data/index.ts", "index.ts", "Index.ts"},
		{"/project/source/translations/index.ts", "index.ts", "Index.ts"},
		// A word in a translations folder that is no locale's tag.
		{"/project/source/translations/api.ts", "api.ts", "Api.ts"},
		{"/project/source/translations/fs.ts", "fs.ts", "Fs.ts"},
		{"/project/source/translations/locales.ts", "locales.ts", "Locales.ts"},
		// A listed brand whose rest is not PascalCase keeps the brand in the spelling it asks for.
		{"/project/modules/apple/imessage/iMessage_bridge.ts", "iMessage_bridge.ts", "iMessageBridge.ts"},
		// A name Next.js reads at the project's root is the project's own anywhere else.
		{"/project/source/server/middleware.ts", "middleware.ts", "Middleware.ts"},
		{"/project/source/network/proxy.ts", "proxy.ts", "Proxy.ts"},
		{"/project/src/client/instrumentation-client.ts", "instrumentation-client.ts", "InstrumentationClient.ts"},
		// A locale's tag outside a translations folder is the project's own name.
		{"/project/source/en.ts", "en.ts", "En.ts"},
		// The configuration marker is a tool's only as the last part before the extension.
		{"/project/vitest.config.base.ts", "vitest.config.base.ts", "Vitest.Config.Base.ts"},
	}
	for _, testCase := range cases {
		test.Run(testCase.fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyRequirePascalCaseFileName,
				testCase.fileName,
				"export const Value = 1;\n",
				pascalCaseFileNameAtProject,
			)
			rule_testing.ExpectFindings(test, result, "fileNotPascalCase")
			want := `File name "` + testCase.reported + `" is not PascalCase. Use "` + testCase.replacement +
				`" instead. ` + pascalCaseFileNameReasoning
			if got := result.Diagnostics[0].Message.Description; got != want {
				test.Errorf("message = %q, want %q", got, want)
			}
			if position := result.Diagnostics[0].Range; position.Pos() != 0 || position.End() != 0 {
				test.Errorf("finding at %d to %d, want zero width at the file's start", position.Pos(), position.End())
			}
		})
	}
}

// A name that opens on no letter has no PascalCase spelling to offer, so the finding names the shape instead of a
// name it would report again.
func TestConsistencyRequirePascalCaseFileNameFiresWithoutASpelling(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunWithOptions(
		test,
		ConsistencyRequirePascalCaseFileName,
		"/project/migrations/2026-05-24-create-tables.ts",
		"export const Value = 1;\n",
		pascalCaseFileNameAtProject,
	)
	rule_testing.ExpectFindings(test, result, "fileNotPascalCaseUnspelled")
	want := `File name "2026-05-24-create-tables.ts" is not PascalCase, and its name opens ` +
		"on no letter to capitalize. Name it for what it holds, a capital first and then letters and digits. " +
		pascalCaseFileNameReasoning
	if got := result.Diagnostics[0].Message.Description; got != want {
		test.Errorf("message = %q, want %q", got, want)
	}
}

// PascalCase stems, a brand's spelling, and every name a framework or a tool chooses pass, as do the files the
// file-name rules leave alone. The baseline first: the same run on a camelCase stem reports, so a clean case below is
// clean for its own shape, not because the options or the harness judge nothing.
func TestConsistencyRequirePascalCaseFileNameStaysSilent(test *testing.T) {
	test.Parallel()

	baseline := rule_testing.RunWithOptions(
		test,
		ConsistencyRequirePascalCaseFileName,
		"/project/source/astArena.ts",
		"export const Value = 1;\n",
		pascalCaseFileNameAtProject,
	)
	rule_testing.ExpectFindings(test, baseline, "fileNotPascalCase")

	cases := []string{
		"/project/source/Board.ts",
		"/project/source/ThemeVariants.tsx",
		"/project/source/Sha256Hash.mts",
		"/project/source/LegacyLoader.cts",
		"/project/source/AstArena.a",
		// Role segments spelled as their kind after a PascalCase stem, and a declaration file's `d`.
		"/project/source/Board.Node.Test.ts",
		"/project/source/Board.Stories.tsx",
		"/project/source/Dialog.WebBrowser.Test.tsx",
		// A segment opening on a brand policy/Brands.json lists, spelled as listed, as a stem may.
		"/project/source/Conversation.iMessage.Test.ts",
		"/project/source/Conversation.iMessageThread.Test.ts",
		"/project/source/Dog.Test.a",
		"/project/source/Environment.d.ts",
		"/project/source/Environment.d.mts",
		"/project/source/Environment.d.cts",
		// A brand opens the name as its owner spells it, Kirk's to confirm.
		"/project/modules/apple/imessage/iMessageBridge.ts",
		"/project/modules/apple/imessage/iMessageWherePlace.ts",
		"/project/modules/apple/imessage/iMessage.ts",
		// A timestamped migration with a PascalCase rest, Kirk's to confirm.
		"/project/modules/os/migrations/2026-05-24-22-42-56-CreateKingdomSchemaTables.ts",
		// Next.js route and convention files, and the file it writes.
		"/project/app/(main-layout)/[id]/page.tsx",
		"/project/app/layout.tsx",
		"/project/app/api/health/route.ts",
		"/project/app/not-found.tsx",
		"/project/app/global-error.tsx",
		"/project/next-env.d.ts",
		// Next.js project entries at the root or in src.
		"/project/middleware.ts",
		"/project/proxy.ts",
		"/project/instrumentation.ts",
		"/project/instrumentation-client.ts",
		"/project/src/middleware.ts",
		"/project/src/proxy.ts",
		"/project/src/instrumentation-client.ts",
		// A tool's configuration files.
		"/project/next.config.ts",
		"/project/open-next.config.ts",
		"/project/vitest.node.config.ts",
		"/project/vitest.runtime.default.config.ts",
		// Locale tables, named for the locale's tag.
		"/project/source/translations/en.ts",
		"/project/source/translations/zh-TW.ts",
		"/project/app/_translations/pt-BR.ts",
		"/project/source/modules/email-templates/translations/account/ckb.ts",
		"/project/source/translations/tl.ts",
		// No TypeScript.
		"/project/scripts/build-thing.js",
		"/project/scripts/build-thing.mjs",
		"/project/eslint.cjs",
		// A generated file's stem is its generator's, and its segments are spelled.
		"/project/source/graphQlSchema.Generated.ts",
		// Under a folder whose files are someone else's, or outside the project.
		"/project/node_modules/library/index.ts",
		"/project/vendor/library/helpers.ts",
		"/project/source/testdata/astArena.ts",
		"/elsewhere/astArena.ts",
	}
	for _, fileName := range cases {
		test.Run(fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyRequirePascalCaseFileName,
				fileName,
				"export const Value = 1;\n",
				pascalCaseFileNameAtProject,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// A PascalCase stem whose role segments are not PascalCase is told the whole name spelled, each segment as its kind
// (#jgqqgmw): the lowercase `test`, `generated` and runtime segments, a hyphenated one, an author's own, and a
// `.Generated.` file's, whose stem is not judged. A segment opening on no letter has no spelling to offer, so the
// finding names it.
func TestConsistencyRequirePascalCaseFileNameSpellsRoleSegments(test *testing.T) {
	test.Parallel()

	cases := []struct {
		fileName    string
		reported    string
		replacement string
	}{
		{"/project/source/Order.test.ts", "Order.test.ts", "Order.Test.ts"},
		{"/project/source/Order.integration.test.ts", "Order.integration.test.ts", "Order.Integration.Test.ts"},
		{"/project/source/Run.node.test.ts", "Run.node.test.ts", "Run.Node.Test.ts"},
		{"/project/source/Dialog.web-browser.test.tsx", "Dialog.web-browser.test.tsx", "Dialog.WebBrowser.Test.tsx"},
		{
			"/project/source/Calendar.web-browser.scenes.tsx",
			"Calendar.web-browser.scenes.tsx",
			"Calendar.WebBrowser.Scenes.tsx",
		},
		{
			"/project/source/VideoService.validateOperation.test.ts",
			"VideoService.validateOperation.test.ts",
			"VideoService.ValidateOperation.Test.ts",
		},
		{"/project/source/Order.Test.helpers.ts", "Order.Test.helpers.ts", "Order.Test.Helpers.ts"},
		{"/project/source/Dog.test.a", "Dog.test.a", "Dog.Test.a"},
		{"/project/source/Board.stories.tsx", "Board.stories.tsx", "Board.Stories.tsx"},
		// A segment opening on a listed brand keeps the brand as listed, and only a rest that is not PascalCase is
		// spelled.
		{
			"/project/source/Conversation.iMessagethread.Test.ts",
			"Conversation.iMessagethread.Test.ts",
			"Conversation.iMessageThread.Test.ts",
		},
		// A declaration file's `d` is the compiler's, and a segment before it is still judged.
		{"/project/source/Environment.node.d.ts", "Environment.node.d.ts", "Environment.Node.d.ts"},
		// A lowercase `generated` is no generated marker, so the file is judged whole and asked for `Generated`.
		{
			"/project/source/ApiWorkerSchema.generated.ts",
			"ApiWorkerSchema.generated.ts",
			"ApiWorkerSchema.Generated.ts",
		},
		{"/project/source/Schema.generated.node.ts", "Schema.generated.node.ts", "Schema.Generated.Node.ts"},
		// A generated file is judged for its segments alone: its stem stays as its generator wrote it.
		{
			"/project/source/graphQlSchema.Generated.node.ts",
			"graphQlSchema.Generated.node.ts",
			"graphQlSchema.Generated.Node.ts",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyRequirePascalCaseFileName,
				testCase.fileName,
				"export const Value = 1;\n",
				pascalCaseFileNameAtProject,
			)
			rule_testing.ExpectFindings(test, result, "roleSegmentNotPascalCase")
			want := `File name "` + testCase.reported + `" has a role segment that is not PascalCase. Use "` +
				testCase.replacement + `" instead. ` + pascalCaseFileNameSegmentReasoning
			if got := result.Diagnostics[0].Message.Description; got != want {
				test.Errorf("message = %q, want %q", got, want)
			}
		})
	}

	unspelled := rule_testing.RunWithOptions(
		test,
		ConsistencyRequirePascalCaseFileName,
		"/project/source/Chart.3d.ts",
		"export const Value = 1;\n",
		pascalCaseFileNameAtProject,
	)
	rule_testing.ExpectFindings(test, unspelled, "roleSegmentNotPascalCaseUnspelled")
	want := `File name "Chart.3d.ts" has a role segment, "3d", that is not PascalCase and opens on no letter to ` +
		"capitalize. Spell each dotted part after the name as its kind, a capital first and then letters and digits. " +
		pascalCaseFileNameSegmentReasoning
	if got := unspelled.Diagnostics[0].Message.Description; got != want {
		test.Errorf("message = %q, want %q", got, want)
	}
}

// A hook's file whose stem the rule leaves alone, since it exports the hook it is named for, still has its role
// segments judged.
func TestConsistencyRequirePascalCaseFileNameJudgesAHooksSegments(test *testing.T) {
	test.Parallel()

	source := "export function useWindowSize(): number { return 1; }\n"
	lowercase := rule_testing.RunWithOptions(
		test,
		ConsistencyRequirePascalCaseFileName,
		"/project/source/useWindowSize.test.ts",
		source,
		pascalCaseFileNameAtProject,
	)
	rule_testing.ExpectFindings(test, lowercase, "roleSegmentNotPascalCase")
	spelled := rule_testing.RunWithOptions(
		test,
		ConsistencyRequirePascalCaseFileName,
		"/project/source/useWindowSize.Test.ts",
		source,
		pascalCaseFileNameAtProject,
	)
	rule_testing.ExpectClean(test, spelled)
}

// A stem whose last word is `Implementation` is told the name its class takes, the stem without the word, its dotted
// suffixes kept (#ftpcgxt). It is judged apart from the casing, so a stem wrong both ways reports both, and the word
// anywhere but last, or alone, passes.
func TestConsistencyRequirePascalCaseFileNameRefusesAnImplementationStem(test *testing.T) {
	test.Parallel()

	cases := []struct {
		fileName    string
		wantIds     []string
		replacement string
	}{
		{"/project/source/StoreImplementation.ts", []string{"implementationFileName"}, "Store.ts"},
		{"/project/source/StoreImplementation.Test.ts", []string{"implementationFileName"}, "Store.Test.ts"},
		{"/project/source/OrmDatabaseImplementation.tsx", []string{"implementationFileName"}, "OrmDatabase.tsx"},
		{
			"/project/source/store-implementation.ts",
			[]string{"implementationFileName", "fileNotPascalCase"},
			"store.ts",
		},
		{"/project/source/ImplementationNotes.ts", nil, ""},
		{"/project/source/StoreImplementationFactory.ts", nil, ""},
		{"/project/source/Implementation.ts", nil, ""},
		{"/project/source/Reimplementation.ts", nil, ""},
		{"/project/source/OrmSimpleArrayTransformer.ts", nil, ""},
		// A tool's configuration file is judged by neither check.
		{"/project/storeImplementation.config.ts", nil, ""},
	}
	for _, testCase := range cases {
		test.Run(testCase.fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyRequirePascalCaseFileName,
				testCase.fileName,
				"export class Store {}\n",
				pascalCaseFileNameAtProject,
			)
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			fileName := testCase.fileName[strings.LastIndex(testCase.fileName, "/")+1:]
			want := `File name "` + fileName + `" ends in "Implementation". Name it "` + testCase.replacement +
				`", for the class it holds: an interface carries the "Interface" suffix so that the class ` +
				`implementing it can take the plain name, and the file takes the class's.`
			if got := result.Diagnostics[0].Message.Description; got != want {
				test.Errorf("message = %q, want %q", got, want)
			}
			if position := result.Diagnostics[0].Range; position.Pos() != 0 || position.End() != 0 {
				test.Errorf("finding at %d to %d, want zero width at the file's start", position.Pos(), position.End())
			}
		})
	}
}

// A React hook's file passes when it exports a function of exactly its name, Kirk's to confirm, and is reported
// otherwise: the export is read, never the name alone. The baseline first, a hook-shaped name exporting nothing of
// its name.
func TestConsistencyRequirePascalCaseFileNameReadsAHooksExport(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		fileName string
		source   string
		reported bool
	}{
		{"no export of its name", "/project/source/useWindowSize.ts", "export const Value = 1;\n", true},
		{
			"an exported function declaration",
			"/project/source/useWindowSize.ts",
			"export function useWindowSize(): number { return 1; }\n",
			false,
		},
		{
			"an exported const arrow function",
			"/project/source/useWindowSize.tsx",
			"export const useWindowSize = (): number => 1;\n",
			false,
		},
		{
			"a local function named in an export clause",
			"/project/source/useWindowSize.ts",
			"function useWindowSize(): number { return 1; }\nexport { useWindowSize };\n",
			false,
		},
		{
			"a default export",
			"/project/source/useWindowSize.ts",
			"export default function useWindowSize(): number { return 1; }\n",
			true,
		},
		{
			"an export clause that renames it",
			"/project/source/useWindowSize.ts",
			"function useWindowSize(): number { return 1; }\nexport { useWindowSize as useSize };\n",
			true,
		},
		{
			"a re-export from another module",
			"/project/source/useWindowSize.ts",
			"export { useWindowSize } from './Other';\n",
			true,
		},
		{
			"an exported const that is no function",
			"/project/source/useWindowSize.ts",
			"export const useWindowSize = 1;\n",
			true,
		},
		{
			"a function of a longer name",
			"/project/source/useWindowSize.ts",
			"export function useWindowSizeValue(): number { return 1; }\n",
			true,
		},
		{
			"an export of another hook only",
			"/project/source/useThing.ts",
			"export function useOther(): number { return 1; }\n",
			true,
		},
		{
			"the bare prefix, which names no hook",
			"/project/source/use.ts",
			"export function use(): number { return 1; }\n",
			true,
		},
		{
			"an exported function expression",
			"/project/source/useThing.ts",
			"export const useThing = function (): number { return 1; };\n",
			false,
		},
		{
			"a stem that only starts with the letters",
			"/project/source/useful.ts",
			"export function useful(): number { return 1; }\n",
			true,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyRequirePascalCaseFileName,
				testCase.fileName,
				testCase.source,
				pascalCaseFileNameAtProject,
			)
			if testCase.reported {
				rule_testing.ExpectFindings(test, result, "fileNotPascalCase")
				return
			}
			rule_testing.ExpectClean(test, result)
		})
	}
}

// A timestamped migration passes when its timestamp is the six hyphenated fields exactly and its rest is PascalCase,
// held for Kirk's confirmation at the turn-on, and is reported otherwise. The baseline first, the passing shape.
func TestConsistencyRequirePascalCaseFileNameReadsAMigrationsTimestamp(test *testing.T) {
	test.Parallel()

	cases := []struct {
		fileName string
		reported bool
	}{
		{"/project/modules/os/migrations/2026-05-24-22-42-56-CreateKingdomSchemaTables.ts", false},
		{"/project/modules/os/migrations/2026-05-24-CreateTables.ts", true},
		{"/project/modules/os/migrations/2026-05-24-22-42-56-createTables.ts", true},
		{"/project/modules/os/migrations/2026-05-24-22-42-5-CreateTables.ts", true},
		{"/project/modules/os/migrations/2026_05_24_22_42_56_CreateTables.ts", true},
		{"/project/modules/os/migrations/2026-05-24-22-42-56-.ts", true},
	}
	for _, testCase := range cases {
		test.Run(testCase.fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyRequirePascalCaseFileName,
				testCase.fileName,
				"export const Value = 1;\n",
				pascalCaseFileNameAtProject,
			)
			if !testCase.reported {
				rule_testing.ExpectClean(test, result)
				return
			}
			if len(result.Diagnostics) != 1 {
				test.Fatalf("got %d findings, want one", len(result.Diagnostics))
			}
		})
	}
}

// With no project root, nothing is judged, as the other file-name rules judge nothing then. Run bound, so the docs
// capture never shows a camelCase file as a clean example.
func TestConsistencyRequirePascalCaseFileNameJudgesNothingWithoutARoot(test *testing.T) {
	test.Parallel()

	unconfigured := rule.Bind(ConsistencyRequirePascalCaseFileName, rule.Given[ProjectRootOptions]{})
	result := rule_testing.RunBound(test, unconfigured, "/project/source/astArena.ts", "export const Value = 1;\n")
	rule_testing.ExpectClean(test, result)
}

// A locale table's translations folder is read from the project root its options name (#cqzwpnc): under a root
// planted in a folder named translations, a locale's tag outside every translation set is still the project's own
// name and reports, and a table inside the root's set is still left, each as under a plain root.
func TestConsistencyRequirePascalCaseFileNameJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	for _, projectRoot := range []string{"/work/project", "/work/translations/project"} {
		test.Run(strings.ReplaceAll(strings.Trim(projectRoot, "/"), "/", "-"), func(test *testing.T) {
			test.Parallel()
			options := ProjectRootOptions{ProjectRoot: projectRoot}
			rule_testing.ExpectFindings(test, rule_testing.RunUnderRoot(test, ConsistencyRequirePascalCaseFileName,
				projectRoot, projectRoot+"/source/en.ts", "export const Value = 1;\n", rule.Configured(options)),
				"fileNotPascalCase")
			rule_testing.ExpectClean(test, rule_testing.RunUnderRoot(test, ConsistencyRequirePascalCaseFileName,
				projectRoot, projectRoot+"/source/translations/en.ts", "export const Value = 1;\n",
				rule.Configured(options)))
		})
	}
}
