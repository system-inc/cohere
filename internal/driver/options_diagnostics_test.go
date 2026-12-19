package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A tsconfig that does not parse, or whose extends cannot be read, still refuses the build: the options
// cohere would check against are not the ones written, which is not something to report beside a run.
func TestAConfigThatDoesNotParseStillRefusesTheBuild(test *testing.T) {
	test.Parallel()
	for _, shape := range []struct {
		name     string
		tsconfig string
	}{
		{"a JSON syntax error", `{"compilerOptions":{"strict":true,,},"include":["**/*.ts"]}`},
		{"an extends that is not there", `{"extends":"./missing.json","include":["**/*.ts"]}`},
	} {
		test.Run(shape.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, map[string]string{
				"tsconfig.json": shape.tsconfig,
				"Cohere.ts":     settings_fixture.CohereTypeScript(`{"rules":{"no-debugger":"error"}}`),
				"index.ts":      "export const value = 1;\n",
			})
			output, code := runCohereInProcess(test, root, "--no-fix", "--no-format")
			if code == 0 || !strings.Contains(output, "Building the type graph") {
				test.Fatalf("a tsconfig that does not parse built a graph (exit %d):\n%s", code, output)
			}
		})
	}
}
