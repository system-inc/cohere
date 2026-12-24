package tsconfig_paths

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeFiles writes each file under root, by its slash path, making the directories it needs.
func writeFiles(test *testing.T, root string, files map[string]string) {
	test.Helper()
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// A project's `paths` written in a file its tsconfig extends, as ahra's come from Structure's
// TypeScriptConfiguration.jsonc, resolve against the directory of the file that wrote them, and the mapping names
// every file of the chain so a cache keys on each.
func TestPathsFromAnExtendedTsconfigResolveAgainstTheFileThatWroteThem(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFiles(test, root, map[string]string{
		"tsconfig.json": `{"extends": "./libraries/structure/TypeScriptConfiguration.jsonc"}`,
		"libraries/structure/TypeScriptConfiguration.jsonc": `{
			// Relative to this file, as tsc reads paths an extended file declares.
			"compilerOptions": {"paths": {"@structure/*": ["../../libraries/structure/*"],},},
		}`,
	})
	mapping, readError := Read(filepath.Join(root, "tsconfig.json"))
	if readError != nil {
		test.Fatal(readError)
	}
	resolution, matched := mapping.Resolve("@structure/source/Network")
	if !matched {
		test.Fatal("@structure/source/Network matched no pattern")
	}
	if want := filepath.Join(root, "libraries", "structure", "source", "Network"); resolution.Path != want {
		test.Errorf("resolved to %s, want %s", resolution.Path, want)
	}
	if resolution.Pattern != "@structure/*" || resolution.Target != "../../libraries/structure/*" {
		test.Errorf("the entry that led there reads %q -> %q", resolution.Pattern, resolution.Target)
	}
	wantFiles := []string{
		filepath.Join(root, "tsconfig.json"),
		filepath.Join(root, "libraries", "structure", "TypeScriptConfiguration.jsonc"),
	}
	if !slices.Equal(mapping.Files, wantFiles) {
		test.Errorf("the mapping read %v, want %v", mapping.Files, wantFiles)
	}
}

// A tsconfig that extends a package by name reads it from node_modules, as tsc does, and a `paths` the extending
// file writes replaces the package's whole.
func TestAnExtendedPackagesPathsAreReplacedByTheProjectsOwn(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFiles(test, root, map[string]string{
		"tsconfig.json": `{"extends": "shared-configuration/tsconfig.json", "compilerOptions": {"paths": {"@own/*": ["./own/*"]}}}`,
		"node_modules/shared-configuration/package.json":  `{"name": "shared-configuration"}`,
		"node_modules/shared-configuration/tsconfig.json": `{"compilerOptions": {"paths": {"@structure/*": ["./structure/*"]}}}`,
	})
	mapping, readError := Read(filepath.Join(root, "tsconfig.json"))
	if readError != nil {
		test.Fatal(readError)
	}
	if _, matched := mapping.Resolve("@structure/source/Network"); matched {
		test.Error("the package's @structure/* still matched, though the project's own paths replace them")
	}
	resolution, matched := mapping.Resolve("@own/thing.json")
	if !matched || resolution.Path != filepath.Join(root, "own", "thing.json") {
		test.Errorf("@own/thing.json resolved to %+v, %v", resolution, matched)
	}
	// Through the real path, as tsc resolves a package: the temporary directory may sit behind a symbolic link.
	realRoot, evaluateSymbolicLinksError := filepath.EvalSymlinks(root)
	if evaluateSymbolicLinksError != nil {
		test.Fatal(evaluateSymbolicLinksError)
	}
	extended := filepath.Join(realRoot, "node_modules", "shared-configuration", "tsconfig.json")
	if !slices.Contains(mapping.Files, extended) {
		test.Errorf("the extended package's tsconfig is not among the files read: %v", mapping.Files)
	}
}

// A package's package.json says which of its files a tsconfig that names the package extends, so it is among the files
// read, and editing it alone is another mapping, for a process that reads the tsconfig again too.
func TestAPackageThatNamesAnotherTsconfigIsReadAgain(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	const packageJson = "node_modules/shared-configuration/package.json"
	naming := func(tsconfig string) map[string]string {
		return map[string]string{packageJson: `{"name": "shared-configuration", "tsconfig": "` + tsconfig + `"}`}
	}
	writeFiles(test, root, naming("first.json"))
	writeFiles(test, root, map[string]string{
		"tsconfig.json": `{"extends": "shared-configuration"}`,
		"node_modules/shared-configuration/first.json":  `{"compilerOptions": {"paths": {"@own/*": ["./first/*"]}}}`,
		"node_modules/shared-configuration/second.json": `{"compilerOptions": {"paths": {"@own/*": ["./second/*"]}}}`,
	})
	for _, name := range []string{"first", "second"} {
		writeFiles(test, root, naming(name+".json"))
		mapping, readError := Read(filepath.Join(root, "tsconfig.json"))
		if readError != nil {
			test.Fatal(readError)
		}
		resolution, _ := mapping.Resolve("@own/thing")
		if resolution.Target != "./"+name+"/*" {
			test.Errorf("with the package naming %s.json, @own/thing leads to %q", name, resolution.Target)
		}
		isNamed := func(path string) bool { return strings.HasSuffix(filepath.ToSlash(path), packageJson) }
		index := slices.IndexFunc(mapping.Files, isNamed)
		if index < 0 || mapping.Digests[mapping.Files[index]] == [sha256.Size]byte{} {
			test.Errorf("the package.json is not among the files read, with what it held: %v", mapping.Files)
		}
	}
}

// The pattern module resolution picks: an exact pattern over any star, and among stars the longest prefix, and of
// its targets the first alone.
func TestResolveTakesTheResolversPatternAndItsFirstTarget(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFiles(test, root, map[string]string{
		"tsconfig.json": `{"compilerOptions": {"paths": {
			"*": ["./everything/*"],
			"@structure/*": ["./first/*", "./second/*"],
			"@structure/source/*": ["./longer/*"],
			"@nexus/source/Capability": ["./exact/Capability"],
			"@nexus/*": ["./star/*"]
		}}}`,
	})
	mapping, readError := Read(filepath.Join(root, "tsconfig.json"))
	if readError != nil {
		test.Fatal(readError)
	}
	for specifier, want := range map[string]string{
		"@structure/source/Network": filepath.Join(root, "longer", "Network"),
		"@structure/Other":          filepath.Join(root, "first", "Other"),
		"@nexus/source/Capability":  filepath.Join(root, "exact", "Capability"),
		"@stranger/source/Network":  filepath.Join(root, "everything", "@stranger", "source", "Network"),
	} {
		resolution, matched := mapping.Resolve(specifier)
		if !matched || resolution.Path != want {
			test.Errorf("%s resolved to %q (matched %v), want %q", specifier, resolution.Path, matched, want)
		}
	}
}

// No tsconfig is no mapping, and a mapping with no `paths` resolves nothing.
func TestNoTsconfigOrNoPathsResolvesNothing(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	mapping, readError := Read(filepath.Join(root, "tsconfig.json"))
	if readError != nil || mapping != nil {
		test.Fatalf("a missing tsconfig read as %+v, %v", mapping, readError)
	}
	writeFiles(test, root, map[string]string{"tsconfig.json": `{"compilerOptions": {"strict": true}}`})
	mapping, readError = Read(filepath.Join(root, "tsconfig.json"))
	if readError != nil {
		test.Fatal(readError)
	}
	if resolution, matched := mapping.Resolve("@structure/source/Network"); matched {
		test.Errorf("a tsconfig with no paths resolved %+v", resolution)
	}
}

// A file of the chain edited after a read is read again, so a process that reads a project twice never answers from
// the tsconfig as it was.
func TestAnEditedTsconfigIsReadAgain(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFiles(test, root, map[string]string{
		"tsconfig.json": `{"extends": "./base.json"}`,
		"base.json":     `{"compilerOptions": {"paths": {"@structure/*": ["./one/*"]}}}`,
	})
	path := filepath.Join(root, "tsconfig.json")
	first, readError := Read(path)
	if readError != nil {
		test.Fatal(readError)
	}
	if resolution, _ := first.Resolve("@structure/x"); resolution.Path != filepath.Join(root, "one", "x") {
		test.Fatalf("the first read resolved to %s", resolution.Path)
	}
	writeFiles(test, root, map[string]string{
		"base.json": `{"compilerOptions": {"paths": {"@structure/*": ["./two/*"]}}}`,
	})
	second, readError := Read(path)
	if readError != nil {
		test.Fatal(readError)
	}
	if resolution, _ := second.Resolve("@structure/x"); resolution.Path != filepath.Join(root, "two", "x") {
		test.Errorf("after the extended file was edited the mapping still resolved to %s", resolution.Path)
	}
}

// A path the parse looked for and found nothing at is missing, however `extends` spells it, and a file written there is
// read by the next ask. A folder beside the file that was meant isn't missing: it is there, and calling it absent would
// keep a run that asked from ever being replayed.
func TestAPathTheParseDidNotFindIsMissingUntilItIsWritten(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		extends string
		files   map[string]string
		missing []string
	}{
		"no extension":              {"./made/base", nil, []string{"made/base", "made/base.json"}},
		"found by its extension":    {"./base", map[string]string{"base.json": "{}"}, []string{"base"}},
		"a folder of the same name": {"./base", map[string]string{"base.json": "{}", "base/Kept.ts": ""}, nil},
	} {
		root := test.TempDir()
		writeFiles(test, root, row.files)
		writeFiles(test, root, map[string]string{"tsconfig.json": `{"extends": "` + row.extends + `"}`})
		mapping, readError := Read(filepath.Join(root, "tsconfig.json"))
		if readError != nil {
			test.Fatal(readError)
		}
		var want []string
		for _, path := range row.missing {
			want = append(want, filepath.Join(root, filepath.FromSlash(path)))
		}
		if !slices.Equal(mapping.Missing, want) {
			test.Errorf("%s: missing are %v, want %v", name, mapping.Missing, want)
		}
		if len(row.missing) == 0 {
			continue
		}
		writeFiles(test, root, map[string]string{
			row.missing[0]: `{"compilerOptions": {"paths": {"@nexus/*": ["./nexus/*"]}}}`,
		})
		again, readError := Read(filepath.Join(root, "tsconfig.json"))
		if readError != nil {
			test.Fatal(readError)
		}
		if _, matched := again.Resolve("@nexus/Capability"); !matched {
			test.Errorf("%s: the file written at %s isn't read", name, row.missing[0])
		}
	}
}
