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

// A test file is a `.test` name before each TypeScript or JavaScript script extension, or Adamic's
// `.test.a`, and nothing that only resembles one: a `.spec` name, a name that holds `.test.` in its
// middle, a `test` directory, a declaration file and a `.test` name before a non-script extension are
// not. Each extension in the table has a row each way.
func TestATestFileIsADotTestScriptName(test *testing.T) {
	test.Parallel()
	for name, want := range map[string]bool{
		"/repo/Dog.test.ts":           true,
		"/repo/Dog.test.tsx":          true,
		"/repo/Dog.test.js":           true,
		"/repo/Dog.test.jsx":          true,
		"/repo/Dog.test.mts":          true,
		"/repo/Dog.test.cts":          true,
		"/repo/Dog.test.a":            true,
		"Tests/announce.test.ts":      true,
		"/repo/Dog.ts":                false,
		"/repo/Dog.tsx":               false,
		"/repo/Dog.js":                false,
		"/repo/Dog.jsx":               false,
		"/repo/Dog.mts":               false,
		"/repo/Dog.cts":               false,
		"/repo/Dog.a":                 false,
		"/repo/Dog.spec.ts":           false,
		"/repo/Dog.spec.tsx":          false,
		"/repo/Dog.test.helpers.ts":   false,
		"/repo/Dog.test.helpers.tsx":  false,
		"/repo/test/Dog.ts":           false,
		"/repo/Dog.test.d.ts":         false,
		"/repo/DogTest.ts":            false,
		"/repo/Dog.test.ts.snapshot":  false,
		"/repo/Dog.test.json":         false,
		"/repo/Dog.test.css":          false,
		"/repo/Dog.test.mjs.snapshot": false,
	} {
		if got := source_name.IsTestFile(name); got != want {
			test.Errorf("IsTestFile(%q) = %t, want %t", name, got, want)
		}
	}
}

// A nexus file is one under a folder named `libraries/nexus`, at a project's root or vendored inside another library,
// and a nexus adapter is one of those whose stem, its name up to the first dot, ends in `Adapter` after a capability.
// The near misses each way: an adapter name outside nexus, a folder that only resembles nexus's, a stem that holds
// `Adapter` without ending in it, and `Adapter` alone.
func TestANexusAdapterIsACapabilityAdapterUnderNexus(test *testing.T) {
	test.Parallel()
	for name, want := range map[string]struct{ nexus, adapter bool }{
		"/repo/libraries/nexus/source/log/LogConsoleAdapter.ts":             {true, true},
		"/repo/libraries/base/libraries/nexus/source/ClockNativeAdapter.ts": {true, true},
		"/repo/libraries/nexus/source/ClockNativeAdapter.test.ts":           {true, true},
		"/repo/libraries/nexus/source/log/LogConsoleAdapter.a":              {true, true},
		"C:\\repo\\libraries\\nexus\\source\\ClockNativeAdapter.ts":         {true, true},
		"/repo/libraries/nexus/source/log/Log.ts":                           {true, false},
		"/repo/libraries/nexus/source/log/Adapter.ts":                       {true, false},
		"/repo/libraries/nexus/source/log/LogAdapterSupport.ts":             {true, false},
		"/repo/source/log/LogConsoleAdapter.ts":                             {false, false},
		"/repo/libraries/nexus-project/source/LogConsoleAdapter.ts":         {false, false},
		"/repo/nexus/source/LogConsoleAdapter.ts":                           {false, false},
	} {
		if got := source_name.IsNexusFile(name); got != want.nexus {
			test.Errorf("IsNexusFile(%q) = %t, want %t", name, got, want.nexus)
		}
		if got := source_name.IsNexusAdapterFile(name); got != want.adapter {
			test.Errorf("IsNexusAdapterFile(%q) = %t, want %t", name, got, want.adapter)
		}
	}
}
