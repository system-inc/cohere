package provenance

import (
	"runtime/debug"
	"testing"
)

// TestAHostsBuildNamesCoheresOwnModule holds what a program that embeds cohere reports: the commit its cohere module's
// pseudo-version names and that module's sum, never the host's own revision, and nothing of the sort for a build whose
// main module is cohere's.
func TestAHostsBuildNamesCoheresOwnModule(test *testing.T) {
	test.Parallel()
	host := &debug.BuildInfo{
		Main: debug.Module{Path: "github.com/system-inc/adamic"},
		Deps: []*debug.Module{
			{Path: "example.com/other", Version: "v1.0.0"},
			{Path: coherePath, Version: "v0.0.0-20261130120000-0123456789ab+dirty", Sum: "h1:abc="},
		},
	}
	module, isEmbedded := embeddedModuleOf(host)
	if !isEmbedded || module.Commit != "0123456789ab" || !module.Modified || module.Sum != "h1:abc=" {
		test.Fatalf("a host's cohere read as %+v (embedded %v)", module, isEmbedded)
	}
	if got, want := module.line(), coherePath+" v0.0.0-20261130120000-0123456789ab+dirty h1:abc="; got != want {
		test.Errorf("module line = %q, want %q", got, want)
	}

	replaced := &debug.BuildInfo{
		Main: debug.Module{Path: "github.com/system-inc/adamic"},
		Deps: []*debug.Module{{Path: coherePath, Version: "v0.1.0", Replace: &debug.Module{Path: "../cohere"}}},
	}
	if module, isEmbedded := embeddedModuleOf(replaced); !isEmbedded || module.Commit != "" || module.Version != "" {
		test.Errorf("a directory-replaced cohere read as %+v (embedded %v), want no version or commit",
			module, isEmbedded)
	}

	own := &debug.BuildInfo{
		Main: debug.Module{Path: coherePath},
		Deps: []*debug.Module{{Path: coherePath, Version: "v9.9.9"}},
	}
	if _, isEmbedded := embeddedModuleOf(own); isEmbedded {
		test.Error("a build whose main module is cohere's read as embedded")
	}
	if _, isEmbedded := embeddedModuleOf(nil); isEmbedded {
		test.Error("a missing build info read as embedded")
	}
}
