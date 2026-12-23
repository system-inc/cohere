package next_configuration

import (
	"crypto/sha256"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// compilerTsconfig is a Next project's program, which holds next.config and every file it loads.
const compilerTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"module": "esnext",
		"moduleResolution": "bundler",
		"moduleDetection": "force",
		"types": [],
		"jsx": "preserve"
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// compilerJavaScriptTsconfig is compilerTsconfig holding JavaScript too, so a next.config.js is in the program.
const compilerJavaScriptTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"module": "esnext",
		"moduleResolution": "bundler",
		"moduleDetection": "force",
		"allowJs": true,
		"types": [],
		"jsx": "preserve"
	},
	"include": ["**/*.ts", "**/*.tsx", "**/*.js"]
}`

// compilerVendoredTsconfig is compilerTsconfig naming a package under node_modules, so its file is in the program
// and can be asked about.
const compilerVendoredTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"module": "esnext",
		"moduleResolution": "bundler",
		"moduleDetection": "force",
		"types": [],
		"jsx": "preserve"
	},
	"include": ["**/*.ts", "**/*.tsx", "node_modules/widget/*.tsx"]
}`

// compilerPage is the file each row asks about unless it names another: a page holding a component.
const compilerPage = "app/Page.tsx"

// compilerPageSource is compilerPage's text.
const compilerPageSource = "export default function Page() {\n    return <main>page</main>;\n}\n"

// sharedConfigurationFile is where the fixture keeps the configuration a project's next.config spreads or exports,
// as a Structure project does.
const sharedConfigurationFile = "libraries/structure/NextConfiguration.ts"

// sharedConfiguration turns the compiler on after a spread that holds another key only under a condition, the shape a
// shared configuration takes.
const sharedConfiguration = `
declare const developmentOrigins: string[] | undefined;

export const NextConfiguration = {
    ...(developmentOrigins ? { allowedDevOrigins: developmentOrigins } : {}),
    experimental: {
        agentUpgrade: false,
    },
    reactCompiler: true,
    images: {
        unoptimized: true,
    },
};
`

// spreadingConfiguration is a next.config that spreads the shared configuration and adds a key of its own.
const spreadingConfiguration = `
import { NextConfiguration as SharedNextConfiguration } from './libraries/structure/NextConfiguration';

export default {
    ...SharedNextConfiguration,
    serverExternalPackages: ['native-addon'],
} satisfies Record<string, unknown>;
`

// exportingConfiguration is a next.config that exports the shared configuration whole.
const exportingConfiguration = `
import { NextConfiguration } from './libraries/structure/NextConfiguration';

export default NextConfiguration;
`

// compilerFiles is a project holding a page, with next.config.ts at the root when configuration is not empty, and
// each of edits' files in place of the fixture's own. An edit to an empty text leaves that file out.
func compilerFiles(configuration string, edits map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json": compilerTsconfig,
		compilerPage:    compilerPageSource,
	}
	if configuration != "" {
		files["next.config.ts"] = configuration
	}
	for name, contents := range edits {
		if contents == "" {
			delete(files, name)
			continue
		}
		files[name] = contents
	}
	return files
}

// compilerProbe asks ReactCompilerFor about the file at asked, through a rule's view of the fixture program run on
// compilerPage, and reads ReactCompilerFingerprint beside it.
func compilerProbe(test *testing.T, files map[string]string, asked string) (ReactCompiler, [sha256.Size]byte) {
	test.Helper()
	var answer ReactCompiler
	var fingerprint [sha256.Size]byte
	ran := false
	probe := rule.Rule[rule.NoOptions]{
		Name:         "probe/react-compiler-configuration",
		ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			file := ruleContext.SourceFile
			if asked != compilerPage {
				file = ruleContext.Program.GetSourceFile(
					tspath.CombinePaths(rule.ProjectRoot(ruleContext.Program), asked))
				if file == nil {
					test.Fatalf("the program holds no %s to ask about", asked)
				}
			}
			answer = ReactCompilerFor(ruleContext.Program, file)
			fingerprint = ReactCompilerFingerprint(ruleContext.Program)
			ran = true
			return nil
		},
	}
	rule_testing.RunTypedFiles(test, probe, files, compilerPage)
	if !ran {
		test.Fatal("the probe never ran, so nothing was read")
	}
	return answer, fingerprint
}

// onInfer is the answer `reactCompiler: true` gives: the plugin's defaults.
func onInfer() ReactCompiler {
	return ReactCompiler{
		State:                                 ReactCompilerOn,
		CompilationMode:                       "infer",
		PanicThreshold:                        "none",
		PreserveExistingMemoizationGuarantees: true,
	}
}

// onWith is onInfer with what an options object changes.
func onWith(change func(answer *ReactCompiler)) ReactCompiler {
	answer := onInfer()
	change(&answer)
	return answer
}

// TestReactCompilerReadsNextConfiguration: what the reader answers for each shape a next.config takes, with the
// reason naming where it read it. Every Off and Undecided row is the one the compiler could be on in, so an answer
// guessing On fails it, and every On row fails an answer reading Off.
func TestReactCompilerReadsNextConfiguration(test *testing.T) {
	test.Parallel()
	off := ReactCompiler{State: ReactCompilerOff}
	open := ReactCompiler{State: ReactCompilerUndecided}
	cases := []struct {
		name       string
		files      map[string]string
		asked      string
		want       ReactCompiler
		wantReason string
	}{
		{"true", compilerFiles("export default { reactCompiler: true };\n", nil), "", onInfer(), "next.config.ts:1"},
		{"false", compilerFiles("export default { reactCompiler: false };\n", nil), "", off,
			"reactCompiler is false at next.config.ts:1"},
		{
			"absent", compilerFiles("export default { images: { unoptimized: true } };\n", nil), "", off,
			"next.config.ts sets no reactCompiler, so Next leaves the React Compiler off unless " +
				"`__NEXT_ENABLE_REACT_COMPILER`",
		},
		{"no next.config at all", compilerFiles("", nil), "", off, "the project has no next.config"},
		{
			"the object form in infer mode",
			compilerFiles("export default { reactCompiler: { compilationMode: 'infer' } };\n", nil), "",
			onInfer(), "an options object at next.config.ts:1",
		},
		{
			"the object form in annotation mode",
			compilerFiles("export default { reactCompiler: { compilationMode: 'annotation' } };\n", nil), "",
			onWith(func(answer *ReactCompiler) { answer.CompilationMode = "annotation" }), "",
		},
		{
			"the object form in all mode",
			compilerFiles("export default { reactCompiler: { compilationMode: 'all' } };\n", nil), "",
			onWith(func(answer *ReactCompiler) { answer.CompilationMode = "all" }), "",
		},
		{
			"the object form with every key it models",
			compilerFiles(`
const mode = 'annotation';
export default {
    reactCompiler: {
        compilationMode: mode,
        panicThreshold: 'critical_errors',
        sources: ['app/'],
        environment: { enablePreserveExistingMemoizationGuarantees: false, unread: 1 },
    },
};
`, nil), "",
			onWith(func(answer *ReactCompiler) {
				answer.CompilationMode = "annotation"
				answer.PanicThreshold = "critical_errors"
				answer.Sources = []string{"app/"}
				answer.PreserveExistingMemoizationGuarantees = false
			}), "",
		},
		{
			"an empty object, the plugin's defaults",
			compilerFiles("export default { reactCompiler: {} };\n", nil), "", onInfer(), "",
		},
		{
			"an option the reader doesn't model",
			compilerFiles("export default {\n"+
				"    reactCompiler: { gating: { source: 'flags', importSpecifierName: 'on' } },\n"+
				"};\n", nil), "",
			open, "reactCompiler names gating at next.config.ts:2",
		},
		{
			"sources as a function",
			compilerFiles("export default { reactCompiler: { sources: (name: string) => true } };\n", nil), "",
			open, "reactCompiler's sources is computed at next.config.ts:1",
		},
		{
			"experimental.reactCompiler over reactCompiler",
			compilerFiles("export default { reactCompiler: false, experimental: { reactCompiler: true } };\n", nil), "",
			onInfer(), "",
		},
		{
			"experimental without reactCompiler",
			compilerFiles("export default { reactCompiler: true, experimental: { agentUpgrade: false } };\n", nil), "",
			onInfer(), "",
		},
		{
			"a spread from an imported module",
			compilerFiles(spreadingConfiguration, map[string]string{sharedConfigurationFile: sharedConfiguration}), "",
			onInfer(), "reactCompiler is true at libraries/structure/NextConfiguration.ts:8",
		},
		{
			"an imported configuration exported whole",
			compilerFiles(exportingConfiguration, map[string]string{sharedConfigurationFile: sharedConfiguration}), "",
			onInfer(), "reactCompiler is true at libraries/structure/NextConfiguration.ts:8",
		},
		{
			"a key after the spread over the spread's",
			compilerFiles(strings.Replace(spreadingConfiguration, "serverExternalPackages",
				"reactCompiler: false,\n    serverExternalPackages", 1),
				map[string]string{sharedConfigurationFile: sharedConfiguration}), "",
			off, "",
		},
		{
			"a const exported as default",
			compilerFiles("const settings = { reactCompiler: true } as const;\nexport { settings as default };\n", nil),
			"", onInfer(), "",
		},
		{
			"a key before a spread the reader can't read",
			compilerFiles("declare function made(): object;\n"+
				"export default { reactCompiler: true, ...made() };\n", nil),
			"", open, "the spread at next.config.ts:2 can't be read",
		},
		// The spread could hold experimental.reactCompiler, which Next moves over the key after it.
		{
			"a key after a spread the reader can't read",
			compilerFiles("declare function made(): object;\n"+
				"export default { ...made(), reactCompiler: true };\n", nil),
			"", open, "the spread at next.config.ts:2 can't be read",
		},
		{
			"a key and experimental after a spread the reader can't read",
			compilerFiles("declare function made(): object;\n"+
				"export default { ...made(), experimental: {}, reactCompiler: true };\n", nil),
			"", onInfer(), "reactCompiler is true at next.config.ts:2",
		},
		{
			"a spread holding the key under a condition",
			compilerFiles("declare const on: boolean;\nexport default { ...(on ? { reactCompiler: true } : {}) };\n",
				nil), "",
			open, "holds reactCompiler only under a condition",
		},
		{
			"a computed value",
			compilerFiles("declare const flag: string | undefined;\nexport default { reactCompiler: flag === 'on' };\n",
				nil), "",
			open, "reactCompiler is computed at next.config.ts:2",
		},
		{
			"a declared value",
			compilerFiles("declare const flag: boolean;\nexport default { reactCompiler: flag };\n", nil), "",
			open, "flag has no value at next.config.ts:1",
		},
		{
			"a let binding",
			compilerFiles("let settings = { reactCompiler: true };\nexport default settings;\n", nil), "",
			open, "settings is a let or var at next.config.ts:1",
		},
		{
			"a binding changed after it is made",
			compilerFiles("const settings = { reactCompiler: true };\nsettings.reactCompiler = false;\n"+
				"export default settings;\n", nil), "",
			open, "is changed or handed to a call at next.config.ts:2",
		},
		{
			"a binding changed through a cast",
			compilerFiles("const settings = { reactCompiler: true };\n"+
				"(settings as { reactCompiler: unknown }).reactCompiler = 'off';\nexport default settings;\n", nil), "",
			open, "is changed or handed to a call at next.config.ts:2",
		},
		{
			"a member of a binding changed through a cast of the member",
			compilerFiles("const settings = { reactCompiler: true };\n(settings.reactCompiler as unknown) = 'off';\n"+
				"export default settings;\n", nil), "",
			open, "is changed or handed to a call at next.config.ts:2",
		},
		{
			"a binding handed to a call",
			compilerFiles("const settings = { reactCompiler: true };\nObject.assign(settings, {});\n"+
				"export default settings;\n", nil), "",
			open, "is changed or handed to a call at next.config.ts:2",
		},
		{
			"a configuration made by a call",
			compilerFiles("declare function wrap<Value>(value: Value): Value;\n"+
				"export default wrap({ reactCompiler: true });\n", nil), "",
			open, "default export is made by a call, and wrap is a function with no body at next.config.ts:1",
		},
		{
			"a configuration made by a method",
			compilerFiles("declare const maker: { make(): object };\nexport default maker.make();\n", nil), "",
			open, "next.config's default export is computed at next.config.ts:2",
		},
		{
			"an import that resolves to no file",
			compilerFiles("// @ts-ignore\nimport { NextConfiguration } from './missing';\n"+
				"export default NextConfiguration;\n", nil), "",
			open, `"./missing" at next.config.ts:2 resolves to no file`,
		},
		{
			"a CommonJS next.config.js",
			map[string]string{
				"tsconfig.json":  compilerJavaScriptTsconfig,
				compilerPage:     compilerPageSource,
				"next.config.js": "module.exports = { reactCompiler: true };\n",
			}, "", onInfer(), "next.config.js:1",
		},
		{
			"a next.config the program doesn't hold",
			map[string]string{
				"tsconfig.json":  compilerTsconfig,
				compilerPage:     compilerPageSource,
				"next.config.js": "module.exports = { reactCompiler: true };\n",
			}, "", open, "next.config.js is outside the program",
		},
		{
			"a file under node_modules",
			map[string]string{
				"tsconfig.json":                  compilerVendoredTsconfig,
				compilerPage:                     compilerPageSource,
				"next.config.ts":                 "export default { reactCompiler: true };\n",
				"node_modules/widget/Widget.tsx": "export function Widget() {\n    return <div />;\n}\n",
			}, "node_modules/widget/Widget.tsx", off, "Next compiles no file under node_modules",
		},
		{
			"a file outside the sources",
			compilerFiles("export default { reactCompiler: { sources: ['components/'] } };\n", nil), "",
			off, "outside the sources reactCompiler names",
		},
		{
			"a file importing server-only",
			compilerFiles("export default { reactCompiler: true };\n", map[string]string{
				compilerPage: "// @ts-ignore\nimport 'server-only';\n" + compilerPageSource,
			}), "",
			off, "imports `server-only`",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			asked := testCase.asked
			if asked == "" {
				asked = compilerPage
			}
			got, _ := compilerProbe(test, testCase.files, asked)
			if got.State != testCase.want.State || got.CompilationMode != testCase.want.CompilationMode ||
				got.PanicThreshold != testCase.want.PanicThreshold ||
				!slices.Equal(got.Sources, testCase.want.Sources) ||
				got.PreserveExistingMemoizationGuarantees != testCase.want.PreserveExistingMemoizationGuarantees {
				test.Errorf("read %v, want %v", got, testCase.want)
			}
			if !strings.Contains(got.Reason, testCase.wantReason) {
				test.Errorf("the reason %q does not say %q", got.Reason, testCase.wantReason)
			}
			if got.State != ReactCompilerOn && got.Reason == "" {
				test.Errorf("read %s with no reason, so a rule could not name it", got.State)
			}
		})
	}
}

// TestReactCompilerFingerprintFollowsWhatItRead: the fingerprint is the files the reader opened, so an edit to
// next.config or to the configuration it spreads moves it, and so does a file appearing where an import resolved to
// none, while an edit to a page or to a module the reader never opened holds it.
func TestReactCompilerFingerprintFollowsWhatItRead(test *testing.T) {
	test.Parallel()
	spreading := func(edits map[string]string) map[string]string {
		files := compilerFiles(spreadingConfiguration, map[string]string{
			sharedConfigurationFile: sharedConfiguration,
			"app/Other.ts":          "export const other = 1;\n",
		})
		for name, contents := range edits {
			files[name] = contents
		}
		return files
	}
	_, plain := compilerProbe(test, spreading(nil), compilerPage)

	moved := map[string]map[string]string{
		"an edit to the configuration next.config spreads": spreading(map[string]string{
			sharedConfigurationFile: strings.Replace(sharedConfiguration, "reactCompiler: true",
				"reactCompiler: false", 1),
		}),
		"an edit to next.config": spreading(map[string]string{
			"next.config.ts": spreadingConfiguration + "export const later = 1;\n",
		}),
	}
	for name, files := range moved {
		if _, fingerprint := compilerProbe(test, files, compilerPage); fingerprint == plain {
			test.Errorf("%s left the fingerprint unchanged, so a file's verdict would replay", name)
		}
	}
	held := map[string]map[string]string{
		"an edit to the page": spreading(map[string]string{
			compilerPage: compilerPageSource + "export const kept = 1;\n",
		}),
		"an edit to a module the reader skipped": spreading(map[string]string{
			"app/Other.ts": "export const other = 2;\n",
		}),
	}
	for name, files := range held {
		if _, fingerprint := compilerProbe(test, files, compilerPage); fingerprint != plain {
			test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't change", name)
		}
	}

	missing := "// @ts-ignore\nimport { NextConfiguration } from './settings/Shared';\n" +
		"export default NextConfiguration;\n"
	_, unresolved := compilerProbe(test, compilerFiles(missing, nil), compilerPage)
	_, resolved := compilerProbe(test, compilerFiles(missing, map[string]string{
		"settings/Shared.ts": "export const NextConfiguration = { reactCompiler: true };\n",
	}), compilerPage)
	if unresolved == resolved {
		test.Error("a file appearing where next.config's import resolved to none left the fingerprint unchanged")
	}
}

// A name ReactCompilerFor matches against a file's absolute name reads where the project sits when it can take any
// character of the path the project sits under: an absolute source, a relative one that begins inside that path, or
// `node_modules` above it. One that matches only inside the project reads nothing of it (#5esed6j).
func TestANameOverlapsThePathOnlyWhereItCanTakePartOfIt(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		prefix   string
		name     string
		overlaps bool
	}{
		{"/srv/work/project/", "widgets/", false},
		{"/srv/work/project/", "node_modules", false},
		{"/srv/work/project/", "/srv/work/project/widgets", true},
		{"/srv/work/project/", "/opt/elsewhere", true},
		{"/srv/work/project/", "project/widgets", true},
		{"/srv/work/project/", "work", true},
		{"/srv/node_modules/project/", "node_modules", true},
	} {
		if overlaps := nameOverlaps(row.prefix, row.name); overlaps != row.overlaps {
			test.Errorf("nameOverlaps(%q, %q) = %t, want %t", row.prefix, row.name, overlaps, row.overlaps)
		}
	}
}

// ReactCompilerLocation is the root exactly when a name ReactCompilerFor matches can take part of a path the findings
// key leaves out: the root's own path, or, with a file above the root in the build, the path of the directory holding
// both. The project sits at work/project under the fixture's directory (#5esed6j).
func TestReactCompilerLocationIsTheRootOnlyWhereTheAnswersReadIt(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name          string
		configuration string
		// above is a file above the root the tsconfig includes, when not empty.
		above    string
		wantRoot bool
	}{
		{"the plugin's defaults", "export default { reactCompiler: true };\n", "", false},
		{"a relative source", "export default { reactCompiler: { sources: ['app/'] } };\n", "", false},
		{"the root folder's name", "export default { reactCompiler: { sources: ['project/app'] } };\n", "", true},
		{"an absolute source", "export default { reactCompiler: { sources: ['/opt/elsewhere'] } };\n", "", true},
		{"the compiler off", "export default { reactCompiler: false };\n", "", false},
		{
			"the folder above, with no file there",
			"export default { reactCompiler: { sources: ['work/shared'] } };\n", "", false,
		},
		{
			"the folder above, with a file there",
			"export default { reactCompiler: { sources: ['work/shared'] } };\n", "../shared/helper.ts", true,
		},
		{
			// The root folder's own name, with a file above the root, sits between the folder above and the root,
			// which no findings key holds.
			"the root folder's name, with a file above",
			"export default { reactCompiler: { sources: ['project/app'] } };\n", "../shared/helper.ts", true,
		},
	} {
		files := compilerFiles(row.configuration, nil)
		if row.above != "" {
			files[row.above] = "export const helper = 1;\n"
			files["tsconfig.json"] = strings.Replace(compilerTsconfig, `"include": [`,
				`"include": ["`+row.above+`", `, 1)
		}
		var location string
		var root string
		probe := rule.Rule[rule.NoOptions]{
			Name:         "probe/react-compiler-location",
			ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				location = ReactCompilerLocation(ruleContext.Program)
				root = rule.ProjectRoot(ruleContext.Program)
				return nil
			},
		}
		rule_testing.RunTypedFilesUnderFolder(test, probe, "work/project", files, compilerPage,
			rule.Given[rule.NoOptions]{})
		if root == "" {
			test.Fatalf("%s: the probe never ran", row.name)
		}
		if (location == root) != row.wantRoot || (location != "" && location != root) {
			test.Errorf("%s: location %q with root %q, want the root %t", row.name, location, root, row.wantRoot)
		}
	}
}

// With the plugin's default sources ReactCompilerFor refuses every file whose absolute name holds `node_modules`, so a
// root under a folder named `node_modules-old` reads where it sits: a copy anywhere else reads its files On.
func TestReactCompilerLocationIsTheRootUnderAFolderNamedForNodeModules(test *testing.T) {
	test.Parallel()
	var location string
	var root string
	probe := rule.Rule[rule.NoOptions]{
		Name:         "probe/react-compiler-location",
		ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			location = ReactCompilerLocation(ruleContext.Program)
			root = rule.ProjectRoot(ruleContext.Program)
			return nil
		},
	}
	rule_testing.RunTypedFilesUnderFolder(test, probe, "node_modules-old/project",
		compilerFiles("export default { reactCompiler: true };\n", nil), compilerPage, rule.Given[rule.NoOptions]{})
	if root == "" || location != root {
		test.Errorf("location %q with root %q, want the root", location, root)
	}
}

// A directory holds a file as the file system compares paths: on one that ignores case, a root spelled in other
// letters than the file's name still holds it, so the location stays at the root rather than climbing to `/`.
func TestDirectoryHoldingComparesAsTheFileSystemDoes(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		directory     string
		fileName      string
		caseSensitive bool
		want          string
	}{
		{"/srv/Work/project", "/srv/Work/project/app/Page.tsx", true, "/srv/Work/project"},
		{"/srv/Work/project", "/srv/work/project/app/Page.tsx", false, "/srv/Work/project"},
		{"/srv/Work/project", "/srv/work/project/app/Page.tsx", true, "/srv"},
		{"/srv/work/project", "/srv/work/shared/helper.ts", true, "/srv/work"},
	} {
		if got := directoryHolding(row.directory, row.fileName, row.caseSensitive); got != row.want {
			test.Errorf("directoryHolding(%q, %q, %t) = %q, want %q", row.directory, row.fileName, row.caseSensitive,
				got, row.want)
		}
	}
}

// On a file system that ignores case, a name overlapping a directory's path in other letters overlaps it.
func TestNamesOverlapAsTheFileSystemCompares(test *testing.T) {
	test.Parallel()
	directories := []string{"/srv/Work/Project"}
	if namesOverlap(directories, []string{"project/app"}, true) {
		test.Error("on a case-sensitive file system, project/app overlaps /srv/Work/Project")
	}
	if !namesOverlap(directories, []string{"project/app"}, false) {
		test.Error("on a file system that ignores case, project/app doesn't overlap /srv/Work/Project")
	}
	if namesOverlap(directories, []string{"app/"}, false) {
		test.Error("app/ overlaps /srv/Work/Project")
	}
}
