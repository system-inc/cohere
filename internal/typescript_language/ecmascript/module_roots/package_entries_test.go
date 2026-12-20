package module_roots

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"
)

// packageEntriesOf writes files under a fresh project root and answers PackageEntries over every file written,
// each entry from the root, and the root.
func packageEntriesOf(test *testing.T, files map[string]string) []string {
	test.Helper()
	root := tspath.NormalizePath(test.TempDir())
	var fileNames []string
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		// A program holds the project's sources, never its package.json files.
		if filepath.Base(path) != "package.json" {
			fileNames = append(fileNames, tspath.NormalizePath(path))
		}
	}
	var fromRoot []string
	for _, entry := range PackageEntries(osvfs.FS(), root, fileNames) {
		fromRoot = append(fromRoot, entry[len(root)+1:])
	}
	return fromRoot
}

// Each way a package.json says how its package is started names its file, read from the package.json's own folder:
// `bin` as one path or by command, `main`, every path `exports` nests, a script's direct target after its
// environment words and flags in any script, `postinstall` among them, and a module a script preloads by path, on
// node's command line or in a quoted NODE_OPTIONS. A path that names no one file, a pattern, a package's name or a
// URL, is left, and so is every word after a script's target and a file a script hands another program.
func TestPackageEntriesAreTheFilesAPackageJsonStarts(test *testing.T) {
	test.Parallel()
	got := packageEntriesOf(test, map[string]string{
		"package.json": `{` +
			`"bin": { "orders": "./bin/Orders.mts", "seed": "bin/Seed.ts" },` +
			`"main": "source/Index.ts",` +
			`"exports": { ".": { "node": "./source/Server.ts", "default": ["./source/Browser.ts"] }, ` +
			`"./*": "./source/*.ts" },` +
			`"scripts": {` +
			`"start": "NODE_ENV=test node --import ./source/Preload.mts --require=./source/Register.ts ` +
			`--conditions development ./scripts/Start.mts ./source/Argument.ts",` +
			`"migrate": "pnpm build && npx tsx scripts/Migrate.ts --dry",` +
			`"postinstall": "node scripts/Link.mts && ` +
			`NODE_OPTIONS='--import ./source/Child.mts --require=./source/Hook.ts --import tsx' vitest run",` +
			`"loader": "node --import tsx --import=file:///elsewhere/Hook.mts ./scripts/Hooked.mts",` +
			`"lint": "cohere ./source/Linted.ts"` +
			`} }`,
		"tools/package.json": `{ "main": "Tool.ts", "bin": "../bin/Tool.mts" }`,
		"tools/Tool.ts":      "export {};\n",
		"source/Index.ts":    "export {};\n",
	})
	want := []string{
		"bin/Orders.mts", "bin/Seed.ts", "bin/Tool.mts", "scripts/Hooked.mts", "scripts/Link.mts",
		"scripts/Migrate.ts", "scripts/Start.mts", "source/Browser.ts", "source/Child.mts", "source/Hook.ts",
		"source/Index.ts", "source/Preload.mts", "source/Register.ts", "source/Server.ts", "tools/Tool.ts",
	}
	if !slices.Equal(got, want) {
		test.Errorf("the entries are %v, want %v", got, want)
	}
}

// A package.json in a folder no file of the project sits in or under is never read, so its paths name nothing, and
// a project with no package.json has no entries.
func TestPackageEntriesReadOnlyThePackageJsonsAboveTheProjectsFiles(test *testing.T) {
	test.Parallel()
	if got := packageEntriesOf(test, map[string]string{
		"source/Index.ts":    "export {};\n",
		"tools/package.json": `{ "main": "Tool.ts" }`,
	}); len(got) != 0 {
		test.Errorf("a package.json beside no file named %v", got)
	}
	if got := packageEntriesOf(test, map[string]string{"source/Index.ts": "export {};\n"}); len(got) != 0 {
		test.Errorf("a project with no package.json has the entries %v", got)
	}
}
