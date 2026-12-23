//go:build cohere_rules

package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

const (
	typedFirstReader = "import { whole } from './Whole';\nimport { PartInterface, part } from './Parts';\n\n" +
		"export const size = (each: PartInterface) => each.size + part.size + whole;\n"
	typedFirstFixed = "import { part, type PartInterface } from './Parts';"
)

// typedFirstFiles is a project whose import section two rules want: the organizer all of it, to add its heading and
// sort it, and consistent-type-imports, which needs the type checker, the second import, to mark a type. The
// organizer's edit starts first, so by position alone it would take the bytes.
var typedFirstFiles = map[string]string{
	"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
		`"moduleResolution":"bundler","types":[]},"include":["source"]}`,
	"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{` +
		`"structure/consistency-require-organized-imports":"error",` +
		`"@typescript-eslint/consistent-type-imports":["error",{"fixStyle":"inline-type-imports"}]}}`),
	"package.json":     `{"name":"fixture","private":true,"type":"module"}`,
	".gitignore":       ".cache/\nnode_modules/\n",
	"source/Parts.ts":  "export interface PartInterface {\n    size: number;\n}\nexport const part = { size: 1 };\n",
	"source/Whole.ts":  "export const whole = 2;\n",
	"source/Reader.ts": typedFirstReader,
}

// A rule that needs the type checker and one that doesn't want the same bytes, and one `--fix` lands both: the typed
// repair on the first pass, the only one its rule is asked on, and the other's on the next (#etfvdq9).
func TestOneFixLandsATypedRepairAndTheOneAroundIt(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	for name, contents := range typedFirstFiles {
		path := filepath.Join(root, name)
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}

	output, exitCode := runCohereInProcess(test, root, "--fix")

	written, readError := os.ReadFile(filepath.Join(root, "source/Reader.ts"))
	if readError != nil {
		test.Fatal(readError)
	}
	for _, want := range []string{typedFirstFixed, "// Dependencies - Local\n"} {
		if !strings.Contains(string(written), want) {
			test.Errorf("one --fix didn't write %q:\n%s", want, written)
		}
	}
	if exitCode != 0 {
		test.Errorf("exit %d, want 0:\n%s", exitCode, output)
	}
	if again, againCode := runCohereInProcess(test, root, "--no-fix"); againCode != 0 {
		test.Errorf("the next check wants more, exit %d:\n%s", againCode, again)
	}
}
