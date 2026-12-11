package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/schema"
)

// A project with no package installed type-checks its Cohere.ts against the declaration this binary carries, and the
// run that does so records the package's absence among its inputs: once a package is installed whose declaration
// refuses the same key, the next run reads it, never replaying the pass.
func TestCohereSettingsWithNoPackageCheckAgainstTheCarriedDeclarationUntilOneIsInstalled(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": "{\n" +
			"    \"compilerOptions\": {\n" +
			"        \"strict\": true,\n" +
			"        \"module\": \"esnext\",\n" +
			"        \"moduleResolution\": \"bundler\",\n" +
			"        \"target\": \"es2022\",\n" +
			"        \"noEmit\": true\n" +
			"    },\n" +
			"    \"include\": [\"*.ts\"]\n" +
			"}\n",
		"Cohere.ts": "import type { CohereConfigurationInterface } from '" + schema.ConfigurationModule + "';\n\n" +
			"export default { rules: { 'no-debugger': 'off' } } satisfies CohereConfigurationInterface;\n",
		"index.ts": "export const value = 1;\n",
	})
	output, code := runCohereInProcess(test, root, "--no-fix")
	if code != 0 {
		test.Fatalf("a valid Cohere.ts with no package installed fails, exit %d:\n%s", code, output)
	}
	// The same run again replays, so the cache is on here, and the run after the install misses for the install.
	if output, _ = runCohereInProcess(test, root, "--no-fix"); !strings.HasPrefix(output, "cached: ") {
		test.Fatalf("an unchanged project did not replay, so the run below cannot show the install moved the key:\n%s",
			output)
	}

	writeTree(test, root, map[string]string{
		"node_modules/@system-inc/cohere/package.json": `{"name":"@system-inc/cohere","exports":` +
			`{"./CohereConfiguration":{"types":"./CohereConfiguration.d.ts"}}}`,
		"node_modules/@system-inc/cohere/CohereConfiguration.d.ts": "export interface CohereConfigurationInterface " +
			"{ rules?: { 'only-installed'?: 'off' } }\n",
	})
	output, code = runCohereInProcess(test, root, "--no-fix")
	if code == 0 || !strings.Contains(output, "Cohere.ts") {
		test.Errorf("with a package installed whose declaration refuses the key, the run exits %d without "+
			"naming Cohere.ts, so it replayed the run that checked against the carried declaration:\n%s", code, output)
	}
}
