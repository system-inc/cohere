package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestCorrectnessNoLoadTimeImportMetaPathFires pins each shape that reads a path while the module
// loads, with the exact text reported, so a finding on the wrong node fails rather than passing on its
// id alone.
func TestCorrectnessNoLoadTimeImportMetaPathFires(test *testing.T) {
	test.Parallel()

	cases := map[string]struct {
		source  string
		reports []string
	}{
		// The shape that took the dev server down (ahra 36b7fe07).
		"a module-scope join": {
			"import * as NodePath from 'node:path';\nconst directory = NodePath.join(import.meta.dirname, 'manifests');\n",
			[]string{"import.meta.dirname"},
		},
		"an exported constant": {
			"import * as NodePath from 'node:path';\nexport const Generated = NodePath.join(import.meta.dirname, 'a.ts');\n",
			[]string{"import.meta.dirname"},
		},
		// Undefined at load and thrown later, wherever it is joined.
		"a bare read into a constant": {"const directory = import.meta.dirname;\n", []string{"import.meta.dirname"}},
		"filename into a constant": {
			"export const file = import.meta.filename;\n",
			[]string{"import.meta.filename"},
		},
		"a top-level call's argument": {"console.log(import.meta.dirname);\n", []string{"import.meta.dirname"}},
		"a top-level statement":       {"if (import.meta.dirname) { run(); }\n", []string{"import.meta.dirname"}},
		"an element access": {
			"const directory = import.meta['dirname'];\n",
			[]string{"import.meta['dirname']"},
		},
		"parenthesized meta": {
			"const directory = (import.meta).dirname;\n",
			[]string{"(import.meta).dirname"},
		},
		"a function invoked on the spot": {
			"const directory = (() => import.meta.dirname)();\n",
			[]string{"import.meta.dirname"},
		},
		"a function expression invoked on the spot": {
			"const directory = (function() { return import.meta.dirname; })();\n",
			[]string{"import.meta.dirname"},
		},
		"a static field": {"class Paths { static root = import.meta.dirname; }\n", []string{"import.meta.dirname"}},
		"a static block": {
			"class Paths { static { register(import.meta.dirname); } }\n",
			[]string{"import.meta.dirname"},
		},
		"a computed method name, evaluated when the class is defined": {
			"class Paths { [import.meta.filename]() {} }\n",
			[]string{"import.meta.filename"},
		},
		"a decorator on a method's parameter, run when the class is defined": {
			"class Paths { method(@inject(import.meta.dirname) value: string) {} }\n",
			[]string{"import.meta.dirname"},
		},
		"a namespace body": {
			"namespace Paths { export const root = import.meta.dirname; }\n",
			[]string{"import.meta.dirname"},
		},
		// The guard's exemption is filename against process.argv; dirname there is an ordinary read.
		"dirname compared with process.argv": {
			"if (process.argv[1] === import.meta.dirname) { main(); }\n",
			[]string{"import.meta.dirname"},
		},
		"filename compared with something else": {
			"if (import.meta.filename === entry) { main(); }\n",
			[]string{"import.meta.filename"},
		},
		"two reads in one statement": {
			"const both = [import.meta.dirname, import.meta.filename];\n",
			[]string{"import.meta.dirname", "import.meta.filename"},
		},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, CorrectnessNoLoadTimeImportMetaPath, "probe.ts", testCase.source)
			wantIds := make([]string, len(testCase.reports))
			for index := range wantIds {
				wantIds[index] = "loadTimeImportMetaPath"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
			for index, diagnostic := range result.Diagnostics {
				reported := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]
				if reported != testCase.reports[index] {
					test.Errorf("finding %d reported %q, want %q", index, reported, testCase.reports[index])
				}
			}
		})
	}
}

func TestCorrectnessNoLoadTimeImportMetaPathStaysSilent(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		// The repair: resolved when called (ahra 36b7fe07, f43214af).
		"a function body": "import * as NodePath from 'node:path';\n" +
			"export function suiteManifestDirectory(): string {\n    return NodePath.join(import.meta.dirname, 'manifests');\n}\n",
		"an arrow body":           "const directory = () => import.meta.dirname;\n",
		"a function expression":   "const directory = function() { return import.meta.dirname; };\n",
		"a method":                "class Paths { root() { return import.meta.dirname; } }\n",
		"an object method":        "const paths = { root() { return import.meta.dirname; } };\n",
		"a getter":                "class Paths { get root() { return import.meta.dirname; } }\n",
		"a constructor":           "class Paths { root: string; constructor() { this.root = import.meta.dirname; } }\n",
		"an instance field":       "class Paths { root = import.meta.dirname; }\n",
		"a parameter default":     "function root(directory = import.meta.dirname) { return directory; }\n",
		"a callback passed along": "process.on('exit', () => console.log(import.meta.dirname));\n",
		// A function that is called later is deferred even when its call is at module scope: the body
		// runs at load, but that is the call's business, which the rule cannot follow.
		"a declared function called at load": "function root() { return import.meta.dirname; }\nroot();\n",
		// The main-module guard: false in a bundle, which is what it should be there.
		"the main-module guard": "import * as NodePath from 'node:path';\n" +
			"if (process.argv[1] && NodePath.resolve(process.argv[1]) === import.meta.filename) {\n    main();\n}\n",
		"the guard, plain":            "if (process.argv[1] === import.meta.filename) { main(); }\n",
		"the guard, reversed":         "if (import.meta.filename !== process.argv[1]) { help(); }\n",
		"the guard, loose equality":   "if (process.argv[1] == import.meta.filename) { main(); }\n",
		"the guard, through realpath": "if (realpathSync(process.argv[1]) === import.meta.filename) { main(); }\n",
		"url, which a bundle keeps":   "const here = new URL('.', import.meta.url);\n",
		"another meta property":       "const environment = import.meta.env;\n",
		"new.target is not import":    "function Paths() { return new.target; }\n",
		"the name on another object":  "const directory = paths.dirname;\n",
		"the words in a string":       "const message = 'import.meta.dirname at module scope';\n",
	}
	for name, source := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, CorrectnessNoLoadTimeImportMetaPath, "probe.ts", source)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestCorrectnessNoLoadTimeImportMetaPathLeavesATestFile pins that a test file, `test_material.IsTestFile`'s `.test`
// name before a script extension or Adamic's `.test.a`, is silent with no set turning the rule off: Node or the test
// runner runs it directly and no bundle includes it (#6vmna5w). The reporting rows come first, the same line in a
// source file and in names that only resemble a test, so the silent rows measure the exemption rather than a rule
// that went quiet everywhere.
func TestCorrectnessNoLoadTimeImportMetaPathLeavesATestFile(test *testing.T) {
	test.Parallel()

	const source = "import * as NodePath from 'node:path';\n" +
		"const fixtures = NodePath.join(import.meta.dirname, 'fixtures');\n"
	reporting := []string{
		"/repository/source/RunSuites.ts",
		"/repository/source/Page.tsx",
		"/repository/source/Dog.a",
		"/repository/source/RunSuites.test.helpers.ts",
		"/repository/source/RunSuites.spec.ts",
		"/repository/source/test/RunSuites.ts",
	}
	for _, fileName := range reporting {
		test.Run("reports in "+fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, CorrectnessNoLoadTimeImportMetaPath, fileName, source)
			rule_testing.ExpectFindings(test, result, "loadTimeImportMetaPath")
		})
	}

	silent := []string{
		"/repository/source/RunSuites.Test.ts",
		"/repository/source/Page.Test.tsx",
		"/repository/source/Dog.Test.a",
		"/repository/command-line/Command.Test.mts",
	}
	for _, fileName := range silent {
		test.Run("silent in "+fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, CorrectnessNoLoadTimeImportMetaPath, fileName, source)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestCorrectnessNoLoadTimeImportMetaPathReportsImportMetaReadWhole holds the bare-object backstop (#0ewm51j) both
// ways: `import.meta` handed on whole at load is the object jiti leaves as a data: module and Turbopack leaves without
// dirname or filename, while `import.meta.url` read as a member and made a path is the file's own URL in both, and a
// read in a function's body runs when called.
func TestCorrectnessNoLoadTimeImportMetaPathReportsImportMetaReadWhole(test *testing.T) {
	test.Parallel()

	reported := map[string]struct {
		source string
		on     string
	}{
		"passed to a function": {
			"import { Path } from './Path';\nexport const fixtures = Path.besideModule(import.meta, 'x');\n",
			"import.meta",
		},
		"stored":                {"const meta = import.meta;\n", "import.meta"},
		"stored in parentheses": {"const meta = (import.meta);\n", "import.meta"},
		"spread":                {"register({ ...import.meta });\n", "import.meta"},
		"returned from a function invoked on the spot": {
			"const meta = (function() { return import.meta; })();\n",
			"import.meta",
		},
	}
	for name, testCase := range reported {
		test.Run("reports "+name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, CorrectnessNoLoadTimeImportMetaPath, "probe.ts", testCase.source)
			rule_testing.ExpectFindings(test, result, "loadTimeImportMetaValue")
			diagnostic := result.Diagnostics[0]
			if got := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]; got != testCase.on {
				test.Errorf("finding reported %q, want %q", got, testCase.on)
			}
		})
	}

	silent := map[string]string{
		"a member read made a path": "import { fileURLToPath } from 'node:url';\n" +
			"export const here = fileURLToPath(import.meta.url);\n",
		"a URL made a path": "export const channel = new URL('x', import.meta.url).pathname;\n",
		"passed inside a function's body": "import { Path } from './Path';\n" +
			"export function fixtures(): string { return Path.besideModule(import.meta, 'x'); }\n",
		"a type's typeof": "type Meta = typeof import.meta;\nexport const empty: Meta | undefined = undefined;\n",
		"another member":  "export const resolved = import.meta.resolve('x');\n",
	}
	for name, source := range silent {
		test.Run("silent for "+name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, CorrectnessNoLoadTimeImportMetaPath, "probe.ts", source)
			rule_testing.ExpectClean(test, result)
		})
	}

	// The test-file exemption holds for it as for dirname: a test file is run by Node, never bundled.
	rule_testing.ExpectClean(test, rule_testing.Run(test, CorrectnessNoLoadTimeImportMetaPath,
		"/repository/source/Fixtures.Test.ts", "const meta = import.meta;\n"))
}
