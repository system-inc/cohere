package rule

import (
	"fmt"
	"go/build"

	"golang.org/x/tools/go/analysis"
)

// Platform is the target of the build a pass is of, as go env spells it.
type Platform struct {
	OperatingSystem string
	Architecture    string
}

// Target keys, in a pass's ResultOf, the Platform of the build the pass is of, which cohere-go's checker hands every
// pass when its checker.Options.Target is this key and its Options.Platform is set. One process checks every build of a
// run, so go/build's default context, the process's own platform, is the host's build's and no other's: asmdecl and
// framepointer judge an extra build's assembly by the wrong architecture's rules when they read it there.
//
// It is a key and never runs, as Dependents is: no analyzer requires it, so it is in no graph. One that required it
// would fail on every package, naming it.
var Target = &analysis.Analyzer{
	Name: "target",
	Doc:  "keys the platform of the build a pass is of, which the checker hands every pass, and never runs",
	Run: func(pass *analysis.Pass) (any, error) {
		return nil, fmt.Errorf("an analyzer on %s requires %s, which is the key of the platform the checker hands "+
			"every pass, never an analyzer to run", pass.Pkg.Path(), pass.Analyzer.Name)
	},
}

// PlatformOf is the platform of the build pass is of, or go/build's default context's where none was handed: a run of
// one build, whose platform that context is, as the parity harness sets it for the vet pass and its port alike.
func PlatformOf(pass *analysis.Pass) Platform {
	if platform, isHanded := pass.ResultOf[Target].(Platform); isHanded {
		return platform
	}
	return Platform{OperatingSystem: build.Default.GOOS, Architecture: build.Default.GOARCH}
}
