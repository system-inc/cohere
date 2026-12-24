package tailwind

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// surfacesOf is the compiled surfaces a rule reads from its decoded options, as its Run reads them.
func surfacesOf(test *testing.T, decoded tailwindOptions) *ClassLiteralSurfaces {
	test.Helper()
	return decoded.ClassLiteralSurfaces()
}

// TestClassLiteralSurfacesAreKeyedByTheMergedSettings pins that every decoder compiles its rule's
// surfaces, and that the compiled surfaces belong to the settings' value rather than to whoever asked:
// twelve rules, written in settings or in their own options, share one entry when they read the same
// surfaces, and never share one when they do not.
func TestClassLiteralSurfacesAreKeyedByTheMergedSettings(test *testing.T) {
	test.Parallel()
	handBuilt := ClassLiteralSurfacesFor(
		TailwindClassLiteralOptions{Attributes: []LegacySelector{{Name: "tw"}}}.ClassLiteralSettings(),
	)
	if handBuilt == DefaultClassLiteralSurfaces() {
		test.Fatal("settings reading the tw attribute share the defaults' surfaces")
	}

	for ruleName, decode := range tailwindDecoders(test) {
		for _, testCase := range []struct {
			name string
			raw  string
			base rule.OptionsBase
			want *ClassLiteralSurfaces
		}{
			{"a bare severity", "", rule.OptionsBase{ConfigurationDirectory: "/repo"}, DefaultClassLiteralSurfaces()},
			{"its own options", `{"attributes":["tw"]}`, rule.OptionsBase{ConfigurationDirectory: "/repo"}, handBuilt},
			{"settings", "", settingsBase(`{"attributes":["tw"]}`), handBuilt},
			{"options over settings", `{"attributes":["tw"]}`, settingsBase(`{"attributes":["other"]}`), handBuilt},
		} {
			var raw []byte
			if testCase.raw != "" {
				raw = []byte(testCase.raw)
			}
			decoded, decodeError := decode(raw, testCase.base)
			if decodeError != nil {
				test.Fatalf("%s, %s: %v", ruleName, testCase.name, decodeError)
			}
			if surfaces := surfacesOf(test, decoded); surfaces != testCase.want {
				test.Errorf("%s, %s: decoded to surfaces of their own rather than the ones their settings "+
					"share, so each selection compiles and memoizes apart", ruleName, testCase.name)
			}
		}
	}
}

// Not parallel: testing.AllocsPerRun refuses to run in a parallel test, because other tests'
// allocations would be counted as this one's.
//
// TestClassLiteralSurfacesAreReadWithoutAllocating pins that a rule asking for its surfaces on every
// file reads what its decoder compiled, configured or not. Building them on every ask cost a cold run of a large
// project 41 MB in 456K objects (#y2nj5ex).
func TestClassLiteralSurfacesAreReadWithoutAllocating(test *testing.T) {
	decoded, decodeTailwindOptionsError := decodeTailwindOptionsAt[NoDuplicateClassesOptions]()(
		[]byte(`{"attributes":["tw"]}`),
		settingsBase(`{"callees":["merge"]}`),
	)
	if decodeTailwindOptionsError != nil {
		test.Fatal(decodeTailwindOptionsError)
	}
	// Handed and read as the rule's Run is handed and reads them.
	options := rule.Configured(decoded)
	allocations := testing.AllocsPerRun(100, func() {
		surfaces := DefaultClassLiteralSurfaces()
		if configured, isConfigured := options.Read(); isConfigured {
			surfaces = configured.ClassLiteralSurfaces()
		}
		_ = surfaces
	})
	if allocations != 0 {
		test.Errorf("reading a rule's class literal surfaces allocated %.0f times per file, want 0", allocations)
	}
}
