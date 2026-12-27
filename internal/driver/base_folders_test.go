//go:build cohere_rules

package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// package.json's base.workersFolder decides which imports base/boundary-no-module-worker-import judges, so it is an
// input of the run cache (#eevvm2e): an edit naming another workers folder judges the files again, and the warm run
// reports what the cold one does. Both ways a config is read are held: zero config, read after the build, and a config
// naming its sets, read ahead of the build (lintConfigurationAhead), whose options are made again once the folders
// are read.
func TestABaseWorkersFolderEditedJudgesAgain(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name      string
		extends   string
		readAhead bool
	}{
		{name: "zero config"},
		{name: "a config read ahead of the build", extends: `"extends":["cohere:react"],`, readAhead: true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			fixture.write("tsconfig.json", `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",`+
				`"module":"esnext","moduleResolution":"bundler","incremental":true,`+
				`"tsBuildInfoFile":".cache/ts/tsconfig.tsbuildinfo",`+
				`"paths":{"@base/*":["./libraries/base/*"],"@project/*":["./*"]}},`+
				`"include":["source","libraries","examples"]}`)
			fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{`+row.extends+`"rules":{`+
				`"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off",`+
				`"no-debugger":"error","no-var":"error","base/boundary-no-module-worker-import":"error"}}`))
			if row.readAhead {
				fixture.requireConfigurationReadAhead()
			}
			fixture.write("libraries/base/source/foundation/base/BaseWorkerRuntime.ts",
				"export class BaseWorkerRuntime {}\n")
			fixture.write("examples/shop/ShopWorker.ts", "export class ShopWorker {}\n")
			fixture.write("source/modules/shop/ShopModule.ts",
				"import { ShopWorker } from '@project/examples/shop/ShopWorker';\n"+
					"export const worker = new ShopWorker();\n")
			fixture.write("package.json", `{"name":"fixture","private":true,"type":"module",`+
				`"base":{"workersFolder":"./workers"}}`)
			fixture.commit()

			// A run over files written this second is not recorded, so the second run records and the third replays.
			fixture.run(true, "--no-fix")
			fixture.establishHit("--no-fix")

			fixture.write("package.json", `{"name":"fixture","private":true,"type":"module",`+
				`"base":{"workersFolder":"./examples"}}`)
			warm, warmExit := fixture.run(true, "--no-fix")
			cold, coldExit := fixture.run(false, "--no-fix")
			if isRunCacheReplay(warm) {
				test.Fatalf("a run after package.json named another workers folder replayed the run before it:\n%s",
					warm)
			}
			want := "This module imports examples/shop/ShopWorker.ts, in the workers folder (examples)."
			if !strings.Contains(cold, want) || !strings.Contains(warm, want) || warmExit != coldExit {
				test.Errorf("want %q said by both runs, with one exit:\n--- warm (exit %d)\n%s\n--- cold (exit %d)\n%s",
					want, warmExit, warm, coldExit, cold)
			}
		})
	}
}
