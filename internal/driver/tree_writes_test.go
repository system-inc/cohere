package driver

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// compositeFixtureConfiguration asks tsc to build: composite implies incremental, declaration emits .d.ts, and
// without noEmit tsc writes JavaScript too, all beside the config, with the build info under its outDir.
const compositeFixtureConfiguration = `{
    "compilerOptions": {
        "target": "ES2022",
        "module": "esnext",
        "moduleResolution": "bundler",
        "strict": true,
        "composite": true,
        "declaration": true,
        "rootDir": ".",
        "outDir": "../out/project"
    },
    "include": ["*.ts"]
}
`

// treeOutsideCohereCache is every file under directory by its path from there, with its bytes, less cohere's own
// cache directory: the one place a run may write, which ignores itself whole (cache_directory.Make).
func treeOutsideCohereCache(test *testing.T, directory string, cacheDirectory string) map[string]string {
	test.Helper()
	contents := map[string]string{}
	walkError := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, entryError error) error {
		if entryError != nil {
			return entryError
		}
		if entry.IsDir() {
			if path == cacheDirectory {
				return filepath.SkipDir
			}
			return nil
		}
		text, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		relative, relativeError := filepath.Rel(directory, path)
		if relativeError != nil {
			return relativeError
		}
		contents[filepath.ToSlash(relative)] = string(text)
		return nil
	})
	if walkError != nil {
		test.Fatalf("walking %s: %v", directory, walkError)
	}
	return contents
}

// A checker never writes build output into the tree it judges. A composite tsconfig without noEmit made a plain run
// write main.js, main.d.ts and tsconfig.tsbuildinfo into the project, and into ../out beside it, since the type
// check's build-info write went through the compiler's whole emit. Every run leaves the tree, the folder above the
// project included, byte for byte as it was outside cohere's cache directory, and the build info a writing run keeps
// is in that cache directory, so the session ran and the silence is not a type check that never started.
func TestARunWritesNoBuildOutputIntoTheTree(test *testing.T) {
	test.Parallel()
	for _, arguments := range [][]string{{"--no-fix"}, {}} {
		name := strings.Join(arguments, " ")
		if name == "" {
			name = "a plain run"
		}
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			parent := test.TempDir()
			root := filepath.Join(parent, "project")
			writeTree(test, root, map[string]string{
				"tsconfig.json": compositeFixtureConfiguration,
				"Cohere.ts": "import type { CohereConfigurationInterface } from " +
					"'@system-inc/cohere/CohereConfiguration';\n\n" +
					"export default { rules: {} } satisfies CohereConfigurationInterface;\n",
				"main.ts": "export const answer = 42;\n",
			})
			cacheDirectory := filepath.Join(root, ".cache", "cohere")
			before := treeOutsideCohereCache(test, parent, cacheDirectory)

			output, code := runCohereInProcess(test, root, arguments...)
			if code != 0 {
				test.Fatalf("exit %d:\n%s", code, output)
			}

			after := treeOutsideCohereCache(test, parent, cacheDirectory)
			for path := range after {
				if _, existed := before[path]; !existed {
					test.Errorf("the run wrote %s into the tree it judged:\n%s", path, output)
				}
			}
			for path, text := range before {
				if after[path] != text {
					test.Errorf("the run changed or removed %s:\n%s", path, output)
				}
			}
			kept := typesBuildInfos(test, root)
			wantKept := 1
			if len(arguments) > 0 {
				wantKept = 0
			}
			if len(kept) != wantKept {
				test.Errorf("the run kept %d build infos in its cache directory, want %d: %v", len(kept), wantKept,
					kept)
			}
		})
	}
}

// A build info is kept under the binary that checked: the compiler's own version check compares a constant every
// build of cohere shares, so a new cohere that read the old one's build info would take its checker's verdicts for
// every file whose text has not moved. Two runs keyed on two binaries, as an upgrade is, each keep a build info of
// their own, so the second reads nothing the first wrote and checks cold.
func TestARunUnderAnotherBinaryKeepsABuildInformationOfItsOwn(test *testing.T) {
	test.Parallel()
	root := fixtureProject(test)
	binaries := test.TempDir()
	for index, name := range []string{"cohere-before", "cohere-after"} {
		binary := filepath.Join(binaries, name)
		if writeError := os.WriteFile(binary, []byte(strings.Repeat("a binary ", index+1)), 0o755); writeError != nil {
			test.Fatal(writeError)
		}
		output, code := runInProcessAs(test, inProcessRun{executable: binary}, root, nil, "--types")
		if code != 0 {
			test.Fatalf("the run as %s exited %d:\n%s", name, code, output)
		}
		if kept := typesBuildInfos(test, root); len(kept) != index+1 {
			test.Fatalf("after the run as %s the cache folder keeps %d build infos, want %d, one a binary: %v", name,
				len(kept), index+1, kept)
		}
	}
}
