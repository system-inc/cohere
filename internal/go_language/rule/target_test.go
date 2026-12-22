package rule

import (
	"go/build"
	"strings"
	"testing"
)

// PlatformOf is the platform the checker handed the pass, whatever the process's own, and go/build's default context's
// where it handed none.
func TestPlatformOfIsTheBuildsOwn(test *testing.T) {
	test.Parallel()
	pass := plantedPass()
	if platform := PlatformOf(pass); platform.OperatingSystem != build.Default.GOOS ||
		platform.Architecture != build.Default.GOARCH {
		test.Errorf("a pass handed no platform is of %v, want the process's own", platform)
	}
	handed := Platform{OperatingSystem: "plan9", Architecture: "mips"}
	pass.ResultOf[Target] = handed
	if platform := PlatformOf(pass); platform != handed {
		test.Errorf("a pass handed %v is of %v", handed, platform)
	}
	pass.Analyzer = Target
	_, runError := Target.Run(pass)
	if runError == nil || !strings.Contains(runError.Error(), "never an analyzer to run") {
		test.Errorf("running the key said %v, want its refusal", runError)
	}
}
