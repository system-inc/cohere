package program_test

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// keysOf builds the project and returns one file's type fingerprint and shape fingerprint.
func keysOf(test *testing.T, root string, name string) ([sha256.Size]byte, [sha256.Size]byte) {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatalf("build: %v", buildError)
	}
	shapes, _ := graph.Signatures(context.Background(), program.RecordedRealSignatures(graph))
	for _, sourceFile := range graph.ProjectFiles() {
		if filepath.Base(sourceFile.FileName().AsString()) == name {
			path := sourceFile.PathKey()
			return graph.TypeFingerprints()[path], graph.SignatureFingerprints(shapes)[path]
		}
	}
	test.Fatalf("%s is not a project file", name)
	return [sha256.Size]byte{}, [sha256.Size]byte{}
}

// A file the compiler found searching node_modules is a library's to a rule (rule.MergesWithLibrary), and
// whether it was can change with every path and text in the global component unmoved: an installed file a
// project module names by a relative path is the program's own, and stops being so when that module names
// its package instead. So the answer is folded into the global component, and a file that reads none of it,
// a.ts here, still sees its type key move.
//
// loader.ts reaches the installed file both ways. It is a module that says no `declare global`, so it is in
// neither a.ts's closure nor the global component, and its own text moving cannot be what moves a.ts's key.
func TestHowTheCompilerFoundAnInstalledFileMovesTheTypeKeys(test *testing.T) {
	test.Parallel()

	installed := "node_modules/@types/extra/index.d.ts"
	byPackageLoader := "/// <reference types=\"extra\" />\nexport {};\n"
	// One root for both programs, as the walk keys one tree, so every anchored path is the same in each. Its
	// real path, since the compiler holds a file it found searching node_modules under its real path: from a
	// symlinked temporary root, as macOS gives, the installed file's path would differ between the two
	// programs and move the key on its own.
	written := writeProject(test, map[string]string{
		"tsconfig.json": `{ "compilerOptions": { "target": "ES2022", "strict": true, "noEmit": true, ` +
			`"types": [] }, "include": ["./*.ts"] }`,
		"a.ts":      "export const used = 1;\n",
		"loader.ts": byPackageLoader,
		installed:   "declare const extra: number;\n",
	})
	root, realPathError := filepath.EvalSymlinks(written)
	if realPathError != nil {
		test.Fatal(realPathError)
	}
	typeKeyAndFound := func(loader string) ([sha256.Size]byte, bool) {
		if writeError := os.WriteFile(filepath.Join(root, "loader.ts"), []byte(loader), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
			CurrentDirectory:      root,
		})
		if buildError != nil {
			test.Fatalf("build: %v", buildError)
		}
		// By the end of its name, which reads the same whichever way the compiler spells the root.
		found, held := false, false
		for _, sourceFile := range graph.SourceFiles() {
			if strings.HasSuffix(sourceFile.FileName().AsString(), "/"+installed) {
				found, held = graph.Program.IsSourceFileFromExternalLibrary(sourceFile), true
			}
		}
		if !held {
			test.Fatalf("%s is not in the program built for %q", installed, loader)
		}
		for _, sourceFile := range graph.ProjectFiles() {
			if filepath.Base(sourceFile.FileName().AsString()) == "a.ts" {
				return graph.TypeFingerprints()[sourceFile.PathKey()], found
			}
		}
		test.Fatal("a.ts is not a project file")
		return [sha256.Size]byte{}, false
	}

	byPackage, foundByPackage := typeKeyAndFound(byPackageLoader)
	byPath, foundByPath := typeKeyAndFound("/// <reference path=\"./" + installed + "\" />\nexport {};\n")
	// Both programs must hold the difference this test is about, or its verdict proves nothing.
	if !foundByPackage || foundByPath {
		test.Fatalf("the compiler found the installed file searching node_modules: by package %v, by path %v; "+
			"want true and false", foundByPackage, foundByPath)
	}
	if byPackage == byPath {
		test.Error("a.ts's type key did not move when the installed file went from found searching node_modules " +
			"to named by a relative path, though a rule reads which (rule.MergesWithLibrary)")
	}
}

// a.ts exports nothing derived from v, so its own shape cannot move with v's type and only its view through
// b.ts can move its keys.
//
// When a re-export starts resolving somewhere else, the keys of the files that import the re-exporter move,
// though no byte of either file changed: what a.ts's types see through b.ts's `export *` is whatever it
// resolves to now (#9bjjk4a, a question from @system_cohere_lint before the React compiler rules key on
// shapes).
//
// Two ways a resolution moves. Into another project file, where the import edge itself moves. And between
// two installed declaration files that both stay in the program, where no project edge exists and no file
// enters or leaves the global component: a package.json's "types" changing is enough.
func TestAReExportResolvingElsewhereMovesItsImportersKeys(test *testing.T) {
	test.Parallel()
	test.Run("into another project file", func(test *testing.T) {
		test.Parallel()
		root := writeProject(test, map[string]string{
			"tsconfig.json": minimalConfiguration,
			"a.ts":          "import { v } from \"./b\";\nconst negated = -v;\nexport const used = typeof negated === \"number\";\n",
			"b.ts":          "export * from \"./c\";\n",
			"c.ts":          "export const v = 1;\n",
		})
		types, shapes := keysOf(test, root, "a.ts")
		// The same text at a new place: ./c now resolves to c/index.ts, and only where it lives changed.
		if removeError := os.Remove(filepath.Join(root, "c.ts")); removeError != nil {
			test.Fatal(removeError)
		}
		if createDirectoryError := os.MkdirAll(filepath.Join(root, "c"), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(
			filepath.Join(root, "c", "index.ts"),
			[]byte("export const v = 1;\n"),
			0o644,
		); writeError != nil {
			test.Fatal(writeError)
		}
		movedTypes, movedShapes := keysOf(test, root, "a.ts")
		if movedTypes == types || movedShapes == shapes {
			test.Errorf(
				"a.ts's keys did not move when b.ts's re-export resolved to another file (type moved %v, shape moved %v)",
				movedTypes != types,
				movedShapes != shapes,
			)
		}
	})

	test.Run("between two installed files", func(test *testing.T) {
		test.Parallel()
		root := writeProject(test, map[string]string{
			"tsconfig.json": minimalConfiguration,
			"a.ts":          "import { v } from \"./b\";\nconst negated = -v;\nexport const used = typeof negated === \"number\";\n",
			"b.ts":          "export * from \"pkg\";\n",
			// Both declarations stay in the program whichever one "types" names, so neither entering nor
			// leaving it can be what moves the key.
			"keep.ts":                       "import \"pkg/one\";\nimport \"pkg/two\";\nexport {};\n",
			"node_modules/pkg/package.json": "{\"name\": \"pkg\", \"types\": \"one.d.ts\"}\n",
			"node_modules/pkg/one.d.ts":     "export declare const v: number;\n",
			"node_modules/pkg/two.d.ts":     "export declare const v: string;\n",
		})
		types, shapes := keysOf(test, root, "a.ts")
		if writeError := os.WriteFile(filepath.Join(root, "node_modules/pkg/package.json"),
			[]byte("{\"name\": \"pkg\", \"types\": \"two.d.ts\"}\n"), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		movedTypes, movedShapes := keysOf(test, root, "a.ts")
		if movedTypes == types || movedShapes == shapes {
			test.Errorf(
				"a.ts's keys did not move when b.ts's re-export resolved to another installed file, though v changed "+
					"from number to string (type moved %v, shape moved %v)",
				movedTypes != types,
				movedShapes != shapes,
			)
		}
	})
}

// A file's type fingerprint tells a root inside a folder named node_modules from one outside it, and nothing else of
// where the root is (#cqzwpnc). The compiler calls every import under such a root an installed package's, and rules
// read that through the file's own resolution, while the fingerprint names each target from the root: without the
// flag in it, a copy moved into such a folder would replay verdicts that read the other answer.
func TestATypeFingerprintTellsARootInsideNodeModules(test *testing.T) {
	test.Parallel()
	write := func(root string) {
		test.Helper()
		for name, contents := range map[string]string{
			"tsconfig.json": minimalConfiguration,
			"a.ts":          "import { b } from './b';\nexport const a = b;\n",
			"b.ts":          "export const b = 1;\n",
		} {
			path := filepath.Join(root, name)
			if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}
	}
	plain := filepath.Join(test.TempDir(), "plain", "project")
	elsewhere := filepath.Join(test.TempDir(), "elsewhere", "deeper", "project")
	inside := filepath.Join(test.TempDir(), "node_modules", "project")
	for _, root := range []string{plain, elsewhere, inside} {
		write(root)
	}
	plainKey, _ := keysOf(test, plain, "a.ts")
	elsewhereKey, _ := keysOf(test, elsewhere, "a.ts")
	insideKey, _ := keysOf(test, inside, "a.ts")
	if plainKey != elsewhereKey {
		test.Error("a.ts fingerprints differently at two roots outside any node_modules folder, so a copy never " +
			"replays")
	}
	if plainKey == insideKey {
		test.Error("a.ts fingerprints alike outside and inside a node_modules folder, where its import reads as " +
			"installed")
	}
}
