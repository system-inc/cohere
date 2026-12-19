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

// The key fact names the set's paths sorted, each closed apart, and names the set even when it is empty, so an empty
// set and a key that left the set out never read alike.
func TestTheTestsRoutesKeyFactIsSortedAndAlwaysPresent(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		routes source_name.TestsRoutes
		want   string
	}{
		{nil, "tests-routes="},
		{source_name.TestsRoutes{}, "tests-routes="},
		{source_name.TestsRoutes{"/b/tests": true, "/a/tests": true}, "tests-routes=/a/tests\x00/b/tests\x00"},
	} {
		if got := row.routes.KeyFact(); got != row.want {
			test.Errorf("KeyFact() of %v = %q, want %q", row.routes, got, row.want)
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
