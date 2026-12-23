package module_roots

import (
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// A computed `import()` roots its directory wherever a file writes it. Only a file the parser marked as holding an
// `import()` is walked for one, so each place and spelling the language lets one be written is here, and a file whose
// only imports are static, or of a type, roots nothing.
func TestBuildRootsTheDirectoryOfAComputedImportWhereverItIsWritten(test *testing.T) {
	test.Parallel()
	const imported = "import(`./translations/${code}`)"
	rooted := []string{"/translations/"}
	for name, row := range map[string]struct {
		text string
		want []string
	}{
		"a statement of its own":       {imported + ";", rooted},
		"awaited in a function":        {"async function load() { return await " + imported + "; }", rooted},
		"a member's value":             {"const loaders = { load: (code: string) => " + imported + " };", rooted},
		"a class member":               {"class Loader { words = " + imported + "; }", rooted},
		"called upon":                  {imported + ".then((words) => words);", rooted},
		"an attribute":                 {"const page = <Page load={() => " + imported + "} />;", rooted},
		"in a template":                {"const text = `${" + imported + "}`;", rooted},
		"a default export":             {"export default " + imported + ";", rooted},
		"spaced and commented":         {"const words = import /* why */\n(`./translations/${code}`);", rooted},
		"after an import of a type":    {"type Words = import('./Words').Words;\n" + imported + ";", rooted},
		"a specifier written whole":    {"const words = import('./translations/en');", nil},
		"static imports and their use": {"import { words } from './translations/en';\nwords();", nil},
		"an import of a type":          {"type Words = import('./translations/en').Words;", nil},
	} {
		file := parser.ParseSourceFile(ast.SourceFileParseOptions{
			FileName: tspath.RootedFilePath("/repo/source/Load.tsx"),
		}, row.text, core.ScriptKindTSX)
		if got := Build("/repo", []*ast.SourceFile{file}).dynamicImportDirectories; !slices.Equal(got, row.want) {
			test.Errorf("%s: rooted %q, want %q", name, got, row.want)
		}
	}
}
