package settings

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// cohere:system-inc/base reports a module-scope import.meta path in every module, as cohere:next does, and leaves it
// to a test file, which Node or the test runner runs directly and never bundles (#ay7a8vx). A test file is a `.test`
// name before a script extension, so a name that only resembles one still runs the rule. Read from the real embedded
// set, so the set file itself is what is pinned, both ways.
func TestBaseLeavesImportMetaPathsToTests(test *testing.T) {
	test.Parallel()
	directory := writeConfigs(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "cohere:system-inc/base"}`),
	})
	loaded, loadError := Load(filepath.Join(directory, "Cohere.ts"))
	if loadError != nil {
		test.Fatal(loadError)
	}
	const name = "nexus/correctness-no-load-time-import-meta-path"
	for _, file := range []string{
		"source/modules/video/VideoService.ts",
		"libraries/base/libraries/nexus/source/time/TimeMath.ts",
		"libraries/base/libraries/nexus/source/system/StandardStreams.test.helpers.ts",
		"workers/api/index.ts",
	} {
		if !loaded.Resolve(filepath.Join(directory, file)).Enabled(name) {
			test.Errorf("%s: %s should run in an ordinary module", file, name)
		}
	}
	for _, file := range []string{
		"libraries/base/libraries/nexus/source/time/TimeMath.test.ts",
		"libraries/base/libraries/nexus/source/time/clock/ClockNativeAdapter.test.ts",
		"workers/api/Worker.test.tsx",
		"command-line/Command.test.mts",
		"source/Dog.test.a",
	} {
		if loaded.Resolve(filepath.Join(directory, file)).Enabled(name) {
			test.Errorf("%s: %s should be off, since Node or the test runner runs the file directly", file, name)
		}
	}
}
