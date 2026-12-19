//go:build cohere_rules

package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A `tests` folder that becomes a route between two runs judges its files again (#cqzwpnc's findings key holds the
// set): the page component's console call is test material's while the folder holds no page, so the first run is
// silent on it, and once `page.ts` is added the component is product, and the warm run reports it as a cold one does,
// never replaying the silence the findings cache recorded for its unchanged bytes.
func TestATestsFolderBecomingANextRouteJudgesItsFilesAgain(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",`+
		`"module":"esnext","moduleResolution":"bundler","incremental":true,`+
		`"tsBuildInfoFile":".cache/ts/tsconfig.tsbuildinfo"},"include":["source","app"]}`)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{`+
		`"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off",`+
		`"no-debugger":"error","no-var":"error","base/consistency-no-console":"error"}}`))
	fixture.write("app/(main-layout)/tests/TestsPage.ts",
		"export function testsPage(): string {\n    console.log('shown');\n    return 'tests';\n}\n")
	fixture.commit()

	const want = "Do not call 'console.log'"
	// A run over files written this second is not recorded, so the second run records and the third replays.
	fixture.run(true, "--no-fix")
	fixture.establishHit("--no-fix")
	if silent, _ := fixture.run(true, "--no-fix"); strings.Contains(silent, want) {
		test.Fatalf("the page component in a tests folder holding no page was reported, so this proves nothing:\n%s",
			silent)
	}

	fixture.write("app/(main-layout)/tests/page.ts",
		"import { testsPage } from './TestsPage';\n\nexport default function page(): string {\n"+
			"    return testsPage();\n}\n")
	fixture.commit()
	warm, warmExit := fixture.run(true, "--no-fix")
	cold, coldExit := fixture.run(false, "--no-fix")
	if !strings.Contains(cold, want) {
		test.Fatalf("a cold run does not report the page component once the folder is a route:\n%s", cold)
	}
	if !strings.Contains(warm, want) || warmExit != coldExit {
		test.Errorf("the warm run replayed the silence recorded before the folder became a route:\n"+
			"--- warm (exit %d)\n%s\n--- cold (exit %d)\n%s", warmExit, warm, coldExit, cold)
	}
}
