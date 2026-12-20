package release

import (
	"testing"
)

// A release ships the real cohere and nothing else. The cohere on stub rules (internal/testing/stub_cohere) reports no
// rule's finding, so a package that built it, or a build that listed another main beside command/cohere, would publish
// a cohere that passes every file. Every target's build command names ./command/cohere as its one package, after the
// output path, and the constant the cross-compile check and the notices read is that same package, held here to the
// literal so a change of it is a change of this test.
func TestTheReleaseBuildsCommandCohereAndNothingElse(test *testing.T) {
	test.Parallel()
	const shipped = "./command/cohere"
	if ReleasePackage != shipped {
		test.Errorf("the release's package is %q, and a release ships %q", ReleasePackage, shipped)
	}
	for _, target := range Targets {
		arguments := GoBuildCommand(test.TempDir(), target, "-s -w", Profile{}, "cohere").Args
		// go build [flags] -o binary package: the package is the last argument and the only one after the output path.
		if len(arguments) < 3 || arguments[len(arguments)-3] != "-o" || arguments[len(arguments)-2] != "cohere" ||
			arguments[len(arguments)-1] != shipped {
			test.Errorf("%s: the build command is %q, want it to end in -o <binary> %s", target, arguments, shipped)
		}
	}
}
