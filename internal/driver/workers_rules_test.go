//go:build cohere_rules

package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A worker's main that loads a translations file is reported once a wrangler config names that main, and the same
// files with no wrangler config are no worker's and report nothing, since which files run on a worker is the configs'
// fact and never a folder's.
func TestAWorkerLoadingTranslationsIsReportedOnlyWhereAWranglerConfigurationNamesIt(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name       string
		wrangler   bool
		wantReport bool
	}{
		{name: "a wrangler config names the main", wrangler: true, wantReport: true},
		{name: "no wrangler config", wrangler: false, wantReport: false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{`+
				`"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off",`+
				`"nexus/boundary-no-worker-translations-import":"error"}}`))
			fixture.write("source/orders/translations/en.ts", "export const orderTitle = 'Orders';\n")
			fixture.write("source/worker/WorkerMain.ts",
				"import { orderTitle } from '../orders/translations/en';\nexport const worker = orderTitle;\n")
			if row.wrangler {
				fixture.write("source/worker/wrangler.toml", workerConfiguration("[]"))
			}
			fixture.commit()
			output, _ := fixture.run(false, "--no-fix")
			want := "This import loads source/orders/translations/en.ts, a translations file, and this file runs on " +
				"workerd from source/worker/WorkerMain.ts (source/worker/wrangler.toml)"
			if strings.Contains(output, want) != row.wantReport {
				test.Errorf("%s, the run reported %q %v, want %v:\n%s", row.name, want, strings.Contains(output, want),
					row.wantReport, output)
			}
		})
	}
}
