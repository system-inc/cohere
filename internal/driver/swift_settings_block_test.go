//go:build unix

// Every project here is checked through a stand-in cohere-swift, a /bin/sh script, so the file builds on
// Unix, as projects_test.go does (#tejf9bc).

package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// The `swift` block in Cohere.ts is cohere-swift's, and one settings file configures every
// child: the TypeScript loader leaves the block to that cohere-swift and refuses one no Swift run reads.

const swiftOnlySettings = "{ \"swift\": { \"rules\": { \"cohere-swift/file-length\": [\"error\", { \"max\": 1 }] } } }\n"

// loggingSwiftBinary is a clean stand-in cohere-swift that appends each command line it is given to the file it
// returns.
func loggingSwiftBinary(test *testing.T) (string, string) {
	test.Helper()
	log := filepath.Join(test.TempDir(), "arguments")
	return fakeSwiftBinary(
		test,
		"echo \"$@\" >> '"+log+"'\ncat "+filepath.Join(contractDirectory(test), "Clean.jsonl"),
	), log
}

func readLog(test *testing.T, log string) string {
	test.Helper()
	contents, readError := os.ReadFile(log)
	if readError != nil && !os.IsNotExist(readError) {
		test.Fatal(readError)
	}
	return string(contents)
}

// The reproduction: a Swift package whose settings hold only a swift block was refused before anything ran,
// because discovery's read of the root's ignorePatterns went through a loader that knew no "swift". It runs,
// and the child is handed the package.
func TestASwiftPackageWhoseSettingsHoldOnlyASwiftBlockRuns(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	swiftBinary, log := loggingSwiftBinary(test)
	root := newRepository(test, map[string]string{
		"Package.swift":         discoveryPackage,
		"Sources/Toy/Toy.swift": "let toy = 1\n",
		// Formatted, since this run formats the settings file too and cohere-swift refuses --no-format.
		"Cohere.ts": "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
			"export default {\n    swift: { rules: { 'cohere-swift/file-length': ['error', { max: 1 }] } },\n" +
			"} satisfies CohereConfigurationInterface;\n",
	})
	output, exitCode := runWithSwiftBinary(test, binary, swiftBinary, root, "--no-fix")
	if exitCode != 0 || strings.Contains(output, "does not implement") {
		test.Fatalf("a package whose settings hold only a swift block did not run (exit %d):\n%s", exitCode, output)
	}
	if arguments := readLog(
		test,
		log,
	); !strings.Contains(arguments, "--root ") || !strings.Contains(arguments, filepath.Base(root)) {
		test.Fatalf("the child was not handed the package; it was given:\n%s\noutput:\n%s", arguments, output)
	}
}

// A directory holding a tsconfig and a Package.swift that share one settings file is two projects, and the
// file's swift block stops neither: the TypeScript run loads it, and the Swift run is handed the directory.
func TestATypeScriptProgramAndASwiftPackageShareOneSettingsFile(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	swiftBinary, log := loggingSwiftBinary(test)
	root := mixedRepository(test, ".")
	writeTree(test, root, map[string]string{
		// As the formatter prints it, since the run formats the settings file and counts what would change.
		"Cohere.ts": "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
			"export default {\n    rules: {},\n    swift: { rules: { 'cohere-swift/file-length': 'error' } },\n" +
			"} satisfies CohereConfigurationInterface;\n",
	})
	output, exitCode := runWithSwiftBinary(test, binary, swiftBinary, root, "--no-fix")
	if exitCode != 0 ||
		!strings.Contains(output, "== . (TypeScript) ==") ||
		!strings.Contains(output, "== . (Swift) ==") {
		test.Fatalf(
			"a shared settings file with a swift block did not let both languages run (exit %d):\n%s",
			exitCode,
			output,
		)
	}
	if !strings.Contains(readLog(test, log), "--root ") {
		test.Fatalf("the child was not handed the package:\n%s", output)
	}
}

// A swift block no Swift run reads is refused by name: beside only a tsconfig, on discovery's read from the
// root and on the TypeScript run's own when a directory is named and nothing is discovered; and in a base the
// package's file extends, which the child never follows, though the package beside it is a Swift one.
func TestASwiftBlockNoSwiftRunReadsIsRefusedByName(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	swiftBinary, log := loggingSwiftBinary(test)

	typeScriptOnly := newRepository(test, map[string]string{
		"tsconfig.json": incrementalFixtureConfiguration + "\n",
		"Cohere.ts":     settings_fixture.CohereTypeScript("{ \"rules\": {}, \"swift\": { \"rules\": {} } }\n"),
		"index.ts":      "export const value = 1;\n",
		".gitignore":    "tsconfig.tsbuildinfo\n",
	})
	for _, arguments := range [][]string{{"--no-fix"}, {"--no-fix", "--directory", typeScriptOnly}} {
		output, exitCode := runWithSwiftBinary(test, binary, swiftBinary, typeScriptOnly, arguments...)
		if exitCode == 0 ||
			!strings.Contains(output, `Cohere.ts declares "swift"`) ||
			!strings.Contains(output, "holds no Swift project") {
			test.Errorf(
				"a swift block beside only a tsconfig was not refused by name, run with %v (exit %d):\n%s",
				arguments,
				exitCode,
				output,
			)
		}
	}

	inBase := newRepository(test, map[string]string{
		"Package.swift":         discoveryPackage,
		"Sources/Toy/Toy.swift": "let toy = 1\n",
		"Base.json":             swiftOnlySettings,
		"Cohere.ts":             settings_fixture.CohereTypeScript("{ \"extends\": \"./Base.json\" }\n"),
	})
	output, exitCode := runWithSwiftBinary(test, binary, swiftBinary, inBase, "--no-fix")
	if exitCode == 0 || !strings.Contains(output, `Base.json declares "swift", and it is extended by`) {
		test.Errorf("a swift block in an extended base was not refused by name (exit %d):\n%s", exitCode, output)
	}
	if arguments := readLog(test, log); arguments != "" {
		test.Errorf("the child ran on a refused settings file:\n%s", arguments)
	}
}

// A settings file the command line names is read wherever it sits, so its swift block is not refused for sitting
// beside no Swift project: every project's run is handed its settings, the Swift one too, as the file's source and
// its settings read by the driver (swiftSettingsArguments).
func TestANamedSettingsFileAwayFromTheSwiftProjectIsNotRefused(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	swiftBinary, log := loggingSwiftBinary(test)
	root := mixedRepository(test, "apple/Toy")
	writeTree(test, filepath.Join(root, "settings"), map[string]string{
		"Shared.json": "{ \"rules\": {}, \"swift\": { \"rules\": { \"cohere-swift/file-length\": \"error\" } } }\n",
	})
	output, exitCode := runWithSwiftBinary(
		test,
		binary,
		swiftBinary,
		root,
		"--no-fix",
		"--lint-configuration",
		filepath.Join(root, "settings", "Shared.json"),
	)
	if exitCode != 0 || !strings.Contains(output, "apple/Toy (Swift): green") {
		test.Fatalf("a named settings file with a swift block was refused (exit %d):\n%s", exitCode, output)
	}
	if arguments := readLog(
		test,
		log,
	); !strings.Contains(arguments, "--settings-source "+filepath.Join(root, "settings", "Shared.json")) ||
		!strings.Contains(arguments, "--settings-json ") {
		test.Fatalf("the child was not handed the named file's settings; it was given:\n%s", arguments)
	}
}

// A swift block at the repository's root governs a package below it (#r1wsj43): each file is judged by the Cohere.ts
// at its repository's root, so the package's run is handed the root's file, and the block has a reader.
func TestARootsSwiftBlockIsHandedToAPackageBelowIt(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	swiftBinary, log := loggingSwiftBinary(test)
	packageBelow := newRepository(
		test,
		map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(swiftOnlySettings)},
	)
	writeTree(
		test,
		filepath.Join(packageBelow, "apple", "Toy"),
		map[string]string{"Package.swift": discoveryPackage, "Sources/Toy/Toy.swift": "let toy = 1\n"},
	)
	// The root's own files are formatted by a project of their own, which may fail, so only the refusal is asked.
	output, _ := runWithSwiftBinary(test, binary, swiftBinary, packageBelow, "--no-fix")
	resolved, resolveError := filepath.EvalSymlinks(packageBelow)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	want := "--settings-source " + filepath.Join(resolved, "Cohere.ts")
	if strings.Contains(output, `declares "swift"`) || !strings.Contains(readLog(test, log), want) {
		test.Errorf("want no refusal and the child handed %q:\n%s\n--- the child's arguments\n%s", want, output,
			readLog(test, log))
	}
}
