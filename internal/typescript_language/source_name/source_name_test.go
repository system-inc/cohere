package source_name_test

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// An Adamic name reads as the same name ending in .ts, and every other name as itself: a directory, a name
// that is only the extension, and names that merely contain ".a" are not Adamic.
func TestAnAdamicNameIsTreatedAsTypeScript(test *testing.T) {
	test.Parallel()
	for name, want := range map[string]string{
		"/repo/Dog.a":         "/repo/Dog.ts",
		"Dog.test.a":          "Dog.test.ts",
		"/repo/geometry.a":    "/repo/geometry.ts",
		"/repo/Dog.ts":        "/repo/Dog.ts",
		"/repo/Dog.tsx":       "/repo/Dog.tsx",
		"/repo/data.archive":  "/repo/data.archive",
		"/repo/a":             "/repo/a",
		".a":                  ".a",
		"/repo/.a":            "/repo/.a",
		"/repo/Dog.d.ts":      "/repo/Dog.d.ts",
		"/repo/lib/libfoo.ab": "/repo/lib/libfoo.ab",
	} {
		if got := source_name.TreatedAs(name); got != want {
			test.Errorf("TreatedAs(%q) = %q, want %q", name, got, want)
		}
		if got := source_name.IsAdamic(name); got != (want != name) {
			test.Errorf("IsAdamic(%q) = %t", name, got)
		}
	}
}

// A test file is a `.Test` name before each TypeScript or JavaScript script extension, or Adamic's
// `.Test.a` (#jgqqgmw), and nothing that only resembles one: a lowercase `.test` name, a `.spec` name,
// a name that holds the marker in its middle, a `test` directory, a declaration file, a `.Test` name
// before a non-script extension, and any other spelling of the marker are not. Each extension in the
// table has a row each way.
func TestATestFileIsADotTestScriptName(test *testing.T) {
	test.Parallel()
	for name, want := range map[string]bool{
		"/repo/Dog.test.ts":                false,
		"/repo/Dog.test.tsx":               false,
		"/repo/Dog.test.js":                false,
		"/repo/Dog.test.jsx":               false,
		"/repo/Dog.test.mts":               false,
		"/repo/Dog.test.cts":               false,
		"/repo/Dog.test.a":                 false,
		"Tests/announce.test.ts":           false,
		"/repo/Dog.Test.ts":                true,
		"/repo/Dog.Test.tsx":               true,
		"/repo/Dog.Test.js":                true,
		"/repo/Dog.Test.jsx":               true,
		"/repo/Dog.Test.mts":               true,
		"/repo/Dog.Test.cts":               true,
		"/repo/Dog.Test.a":                 true,
		"/repo/Order.Integration.Test.ts":  true,
		"/repo/Dialog.WebBrowser.Test.tsx": true,
		"/repo/Order.TestHelpers.ts":       false,
		"/repo/Order.Test.Helpers.ts":      false,
		"/repo/Order.Test.d.ts":            false,
		"/repo/Order.Test.json":            false,
		"/repo/Order.TEST.ts":              false,
		"/repo/Order.tEst.ts":              false,
		"/repo/Order.Spec.ts":              false,
		"/repo/Dog.ts":                     false,
		"/repo/Dog.tsx":                    false,
		"/repo/Dog.js":                     false,
		"/repo/Dog.jsx":                    false,
		"/repo/Dog.mts":                    false,
		"/repo/Dog.cts":                    false,
		"/repo/Dog.a":                      false,
		"/repo/Dog.spec.ts":                false,
		"/repo/Dog.spec.tsx":               false,
		"/repo/Dog.test.helpers.ts":        false,
		"/repo/Dog.test.helpers.tsx":       false,
		"/repo/test/Dog.ts":                false,
		"/repo/Dog.test.d.ts":              false,
		"/repo/DogTest.ts":                 false,
		"/repo/Dog.test.ts.snapshot":       false,
		"/repo/Dog.test.json":              false,
		"/repo/Dog.test.css":               false,
		"/repo/Dog.test.mjs.snapshot":      false,
	} {
		if got := source_name.IsTestFile(name); got != want {
			test.Errorf("IsTestFile(%q) = %t, want %t", name, got, want)
		}
	}
}

// A nexus file is one under a folder named `libraries/nexus`, at a project's root or vendored inside another library.
// The near misses: a file outside nexus, and folders that only resemble nexus's.
func TestANexusFileIsUnderNexus(test *testing.T) {
	test.Parallel()
	for name, want := range map[string]bool{
		"/repo/libraries/nexus/source/log/LogConsoleAdapter.ts":             true,
		"/repo/libraries/base/libraries/nexus/source/ClockNativeAdapter.ts": true,
		"/repo/libraries/nexus/source/ClockNativeAdapter.test.ts":           true,
		"/repo/libraries/nexus/source/log/LogConsoleAdapter.a":              true,
		"C:\\repo\\libraries\\nexus\\source\\ClockNativeAdapter.ts":         true,
		"/repo/libraries/nexus/source/log/Log.ts":                           true,
		"/repo/source/log/LogConsoleAdapter.ts":                             false,
		"/repo/libraries/nexus-project/source/LogConsoleAdapter.ts":         false,
		"/repo/nexus/source/LogConsoleAdapter.ts":                           false,
	} {
		if got := source_name.IsNexusFile(name); got != want {
			test.Errorf("IsNexusFile(%q) = %t, want %t", name, got, want)
		}
	}
}

// A test names its subject by the words before its marker, most specific first, and a file is a test only as
// IsTestFile reads one: a `.spec` name, a name holding `.test.` in its middle, and a `.test` name before an extension
// IsTestFile does not take are no tests, so they name no subject.
func TestTestFileStemsReadTheNameBeforeTheMarker(test *testing.T) {
	test.Parallel()

	cases := map[string][]string{
		"/p/Run.test.ts":                nil,
		"/p/Run.Test.ts":                {"Run"},
		"/p/Run.node.test.ts":           nil,
		"/p/Run.Node.Test.ts":           {"Run.Node", "Run"},
		"/p/page.test.tsx":              nil,
		"/p/page.Test.tsx":              {"page"},
		"/p/a.b.Integration.Test.js":    {"a.b.Integration", "a.b", "a"},
		"/p/Dog.test.a":                 nil,
		"/p/Order.Test.ts":              {"Order"},
		"/p/Dialog.WebBrowser.Test.tsx": {"Dialog.WebBrowser", "Dialog"},
		"/p/Dog.Test.a":                 {"Dog"},
		"/p/Order.TestHelpers.ts":       nil,
		"/p/.Test.ts":                   nil,
		"/p/Run.spec.tsx":               nil,
		"/p/Run.spec.ts":                nil,
		"/p/Run.test.helpers.ts":        nil,
		"/p/Run.test.mjs":               nil,
		"/p/test.ts":                    nil,
		"/p/Run.ts":                     nil,
		"/p/Run.test.json":              nil,
		"/p/.test.ts":                   nil,
		"/p/Run.test-d.ts":              nil,
	}
	for fileName, want := range cases {
		got, isTest := source_name.TestFileStems(fileName)
		if isTest != (want != nil) || len(got) != len(want) {
			test.Errorf("TestFileStems(%s) = %v, %v, want %v", fileName, got, isTest, want)
			continue
		}
		for index := range want {
			if got[index] != want[index] {
				test.Errorf("TestFileStems(%s) = %v, want %v", fileName, got, want)
			}
		}
	}
}

// A subject's stem is its name without its last extension, the stem its test names.
func TestSubjectFileStemDropsTheLastExtension(test *testing.T) {
	test.Parallel()
	for fileName, want := range map[string]string{
		"/p/Run.ts":                    "Run",
		"/p/Run.node.ts":               "Run.node",
		"C:\\p\\ClockNativeAdapter.ts": "ClockNativeAdapter",
		"/p/Makefile":                  "Makefile",
		"/p/.hidden":                   ".hidden",
	} {
		if got := source_name.SubjectFileStem(fileName); got != want {
			test.Errorf("SubjectFileStem(%q) = %q, want %q", fileName, got, want)
		}
	}
}
