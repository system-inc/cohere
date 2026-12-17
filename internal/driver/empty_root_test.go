package driver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A root with no file of its language and a root whose files nothing read are told apart in the summary. The first is
// a TypeScript config whose include matches nothing, which the compiler refuses with TS18003: it reads as a project
// with no file, a warning and a pass. The second is a Swift root where cohere-swift does not ship: it fails, and its
// gaps name the reason and how many Swift files went unchecked, so it never reads as empty.

// summaryOfRun is the summary line a `--json` run printed, decoded.
func summaryOfRun(test *testing.T, output string) summaryJson {
	test.Helper()
	var summary summaryJson
	if decodeError := json.Unmarshal([]byte(summaryJsonOf(test, output)), &summary); decodeError != nil {
		test.Fatalf("the summary line does not decode: %v\n%s", decodeError, output)
	}
	return summary
}

func TestAnEmptyRootReadsAsEmptyAndABlindRootReadsAsBlind(test *testing.T) {
	test.Parallel()
	test.Run("a tsconfig whose include matches nothing", func(test *testing.T) {
		test.Parallel()
		root := test.TempDir()
		writeTree(test, root, map[string]string{
			"tsconfig.json": `{"compilerOptions": {"strict": true}, "include": ["src"]}`,
			"src/.keep":     "",
		})

		output, exitCode := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache", "--json")
		summary := summaryOfRun(test, output)
		if summary.Verdict != "pass" || exitCode != 0 {
			test.Errorf("an empty root has verdict %q and exit %d, as a project with no file does not:\n%s",
				summary.Verdict, exitCode, output)
		}
		if !summary.Gaps.NothingToCheck || summary.Gaps.SourceFiles != 0 || len(summary.Gaps.PhasesNotRun) != 0 {
			test.Errorf("an empty root does not read as nothing to check: %+v", summary.Gaps)
		}
		if summary.Error != "" || summary.FilesInScope != 0 {
			test.Errorf("an empty root carries error %q over %d files in scope", summary.Error, summary.FilesInScope)
		}

		human, humanCode := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache")
		if humanCode != 0 || !strings.Contains(lastLine(human), noFilesToCheckMarker) {
			test.Errorf("the footer of an empty root, exit %d, lacks %q:\n%s", humanCode, noFilesToCheckMarker, human)
		}
	})

	// TS18003 beside another error is the config's fault, and fails as it did.
	test.Run("a tsconfig that matches nothing and extends a missing file", func(test *testing.T) {
		test.Parallel()
		root := test.TempDir()
		writeTree(test, root, map[string]string{
			"tsconfig.json": `{"extends": "./missing.json", "include": ["src"]}`,
			"src/.keep":     "",
		})

		output, exitCode := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache", "--json")
		summary := summaryOfRun(test, output)
		if summary.Verdict != "fail" || exitCode == 0 || summary.Gaps.NothingToCheck || summary.Error == "" {
			test.Errorf("TS18003 beside another error did not fail: verdict %q, exit %d, gaps %+v, error %q",
				summary.Verdict, exitCode, summary.Gaps, summary.Error)
		}
	})
}

const swiftToyManifest = "// swift-tools-version:6.0\nimport PackageDescription\nlet package = Package(name: \"Toy\")\n"

// Not parallel: it sets the package-level swiftBinaryPlatform, to run as a platform cohere-swift does not ship for.
func TestASwiftRootWhereCohereSwiftDoesNotShipNamesItsUncheckedFiles(test *testing.T) {
	original := swiftBinaryPlatform
	test.Cleanup(func() { swiftBinaryPlatform = original })
	swiftBinaryPlatform = release.Target{GoOperatingSystem: "linux", GoArchitecture: "amd64"}
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"Package.swift":          swiftToyManifest,
		"Sources/Toy/Toy.swift":  "let toy = 1\n",
		"Sources/Toy/More.swift": "let more = 2\n",
	})

	output, exitCode := runInProcess(test, root, []string{"COHERE_SWIFT_BINARY="},
		"--no-fix", "--no-cache", "--json")
	summary := summaryOfRun(test, output)
	// Discovery's census counts every .swift file nothing ignores, the manifest among them: two sources and
	// Package.swift.
	want := &engineUnavailableGap{
		Reason: "Swift is not available on this platform (linux/amd64): cohere-swift ships only for macOS",
		Files:  3,
	}
	if summary.Gaps.EngineUnavailable == nil || *summary.Gaps.EngineUnavailable != *want {
		test.Errorf("the gap is %+v, want %+v:\n%s", summary.Gaps.EngineUnavailable, want, output)
	}
	if summary.Verdict != "fail" || exitCode == 0 || summary.Gaps.NothingToCheck {
		test.Errorf("a blind root has verdict %q, exit %d, nothingToCheck %v", summary.Verdict, exitCode,
			summary.Gaps.NothingToCheck)
	}

	marker := uncheckedMarkers(runSummary{Gaps: runGaps{EngineUnavailable: want}})
	wantMarker := "⚠ 3 Swift files not checked: " + want.Reason
	if len(marker) != 1 || marker[0] != wantMarker {
		test.Errorf("the footer's markers are %q, want %q", marker, wantMarker)
	}
}

// Not parallel: it sets the package-level swiftBinaryPlatform, as the test above does.
func TestABlindSwiftRootSaysHowManyFilesUnderTestdataItDidNotCount(test *testing.T) {
	original := swiftBinaryPlatform
	test.Cleanup(func() { swiftBinaryPlatform = original })
	swiftBinaryPlatform = release.Target{GoOperatingSystem: "linux", GoArchitecture: "amd64"}
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"Package.swift":                  swiftToyManifest,
		"Sources/Toy/Toy.swift":          "let toy = 1\n",
		"testdata/One.swift":             "let one = 1\n",
		"Sources/Toy/testdata/Two.swift": "let two = 2\n",
		"Sources/Toy/testdata/notes.txt": "not swift\n",
		// A vendored copy's fixtures the root's ignorePatterns call not its own, as adamic's cohere/** is: counted
		// in neither number.
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"ignorePatterns": ["vendored/**"], "rules": {}}`,
		),
		"vendored/Kit/testdata/Three.swift": "let three = 3\n",
		// A repository of its own, as adamic's cohere submodule is: stepped past, never a count that fails.
		"Library/.git":                "gitdir: elsewhere\n",
		"Library/testdata/Four.swift": "let four = 4\n",
	})

	// Run as discovery runs the Swift project's child, since the settings file makes the root a format project too.
	output, exitCode := runInProcess(test, root,
		[]string{"COHERE_SWIFT_BINARY=", projectKindVariable + "=" + string(projectKindSwiftPackage)},
		"--directory", ".", "--no-fix", "--no-cache", "--json")
	summary := summaryOfRun(test, output)
	// The census counts the manifest and the one source, and never enters testdata, which the walk counts apart,
	// leaving out what the ignorePatterns leave out.
	want := &engineUnavailableGap{
		Reason:        "Swift is not available on this platform (linux/amd64): cohere-swift ships only for macOS",
		Files:         2,
		UnderTestdata: 2,
	}
	if summary.Gaps.EngineUnavailable == nil || *summary.Gaps.EngineUnavailable != *want {
		test.Errorf("the gap is %+v, want %+v (exit %d):\n%s", summary.Gaps.EngineUnavailable, want, exitCode, output)
	}

	marker := uncheckedMarkers(runSummary{Gaps: runGaps{EngineUnavailable: want}})
	wantMarker := "⚠ 2 Swift files not checked: " + want.Reason + " (2 more under testdata, not counted)"
	if len(marker) != 1 || marker[0] != wantMarker {
		test.Errorf("the footer's markers are %q, want %q", marker, wantMarker)
	}
}

// A tsconfig naming a file that is not there fails in tsc's words, TS6053, and is a failed run rather than an
// empty one: the file was never there to disappear.
func TestATsconfigNamingAMissingFileFailsAsAConfigError(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": `{"compilerOptions": {"strict": true}, "files": ["main.ts"]}`,
		"main.a":        "x\n",
	})

	output, exitCode := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache", "--json")
	summary := summaryOfRun(test, output)
	if summary.Verdict != "fail" || exitCode == 0 || summary.Gaps.NothingToCheck {
		test.Errorf("verdict %q, exit %d, nothingToCheck %v", summary.Verdict, exitCode, summary.Gaps.NothingToCheck)
	}
	for _, want := range []string{"main.ts", "which is not there", "TS6053"} {
		if !strings.Contains(summary.Error, want) {
			test.Errorf("the error lacks %q: %q", want, summary.Error)
		}
	}
	if strings.Contains(summary.Error, "disappeared") {
		test.Errorf("the error reads as a race: %q", summary.Error)
	}
}

// An empty project passes only when the census finds no TypeScript or JavaScript file the config could have meant:
// TS18003 says the config's include, files and exclude matched nothing, never that nothing is there.
func TestAnEmptyProjectPassesOnlyWhereNoFileOfItsLanguageIsLeftOut(test *testing.T) {
	test.Parallel()
	quiet := []string{"--no-fix", "--no-format", "--no-cache", "--json"}
	for _, testCase := range []struct {
		name  string
		files map[string]string
		paths []string
		// leftOut is the count the error names, zero for a run that passes.
		leftOut string
	}{
		{name: "an include with a typo beside a source file",
			files:   map[string]string{"tsconfig.json": `{"include": ["scr"]}`, "src/a.ts": "export const a = 1;\n"},
			leftOut: "1 TypeScript file is"},
		{name: "an exclude that takes every file",
			files: map[string]string{"tsconfig.json": `{"include": ["src"], "exclude": ["src"]}`,
				"src/a.ts": "export const a = 1;\n", "src/b.js": "export const b = 1;\n"},
			leftOut: "2 TypeScript files are"},
		{name: "a js file with allowJs off",
			files:   map[string]string{"tsconfig.json": `{"include": ["lib"]}`, "src/a.js": "export const a = 1;\n"},
			leftOut: "1 TypeScript file is"},
		{name: "an Adamic source no sourceExtensions names",
			files: map[string]string{
				"tsconfig.json": `{"include": ["lib"]}`, "src/geometry.a": "export const area = 1;\n",
			},
			leftOut: "1 TypeScript file is"},
		{name: "a static library beside an empty include",
			files: map[string]string{
				"tsconfig.json": `{"include": ["lib"]}`, "lib/libfoo.a": "!<arch>\nrest of the archive",
			}},
		// A file only a Types entry matches is type-checked by design, so the config leaving it out counts.
		{name: "a file only a Types ignore entry matches",
			files: map[string]string{
				"tsconfig.json": `{"include": ["scr"]}`, "vendor/Client.ts": "export const client = 1;\n",
				"Cohere.ts": settings_fixture.CohereTypeScript(vendorTypesSettings),
			},
			// The settings file is cohere's data, never a source the config left out, so it is not counted.
			leftOut: "1 TypeScript file is"},
		// A file an entry leaves wholly unchecked is set aside, and so is the settings file beside it: a project
		// holding only those is empty.
		{name: "a file a plain ignore entry matches",
			files: map[string]string{
				"tsconfig.json": `{"include": ["scr"]}`, "legacy/Old.ts": "export const old = 1;\n",
				"Cohere.ts": settings_fixture.CohereTypeScript(legacyIgnoredSettings),
			}},
		// Outside every repository, where there is no boundary to refuse against, a file named Cohere.ts below the
		// root is a source file like any other, so the config leaving it out counts. Inside one it is a plain folder's
		// settings file, refused by name (TestAPlainFoldersSettingsFileIsRefusedByName, #r1wsj43).
		{name: "a Cohere.ts below the root, outside every repository",
			files: map[string]string{
				"tsconfig.json": `{"include": ["scr"]}`, "src/Cohere.ts": "export const cohere = 1;\n",
			},
			leftOut: "1 TypeScript file is"},
		{name: "no file at all", files: map[string]string{"tsconfig.json": `{"include": ["src"]}`, "src/.keep": ""}},
		{name: "files nothing counts",
			files: map[string]string{"tsconfig.json": `{"include": ["src"]}`, ".gitignore": "dist/\n",
				"node_modules/x/index.ts": "export const x = 1;\n", "dist/a.js": "export const a = 1;\n"}},
		// The Square's pin: a narrowed run under an empty root fails rather than passing as nothing to check.
		{name: "a path named under an empty root", files: map[string]string{"tsconfig.json": `{"include": ["src"]}`,
			"src/.keep": ""}, paths: []string{"src"}, leftOut: "Nothing to check"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, testCase.files)
			output, exitCode := runInProcess(test, root, nil, append(slices.Clone(quiet), testCase.paths...)...)
			summary := summaryOfRun(test, output)
			if testCase.leftOut == "" {
				if summary.Verdict != "pass" || exitCode != 0 || !summary.Gaps.NothingToCheck {
					test.Errorf("verdict %q, exit %d, nothingToCheck %v:\n%s", summary.Verdict, exitCode,
						summary.Gaps.NothingToCheck, output)
				}
				return
			}
			if summary.Verdict != "fail" || exitCode == 0 || summary.Gaps.NothingToCheck ||
				!strings.Contains(summary.Error, testCase.leftOut) {
				test.Errorf("want a failure naming %q, got verdict %q, exit %d, nothingToCheck %v, error %q",
					testCase.leftOut, summary.Verdict, exitCode, summary.Gaps.NothingToCheck, summary.Error)
			}
		})
	}
}

// The census leaves out the files a nested program's tsconfig owns, which that program checks.
func TestTheEmptyProjectCensusLeavesOutNestedPrograms(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json":       `{"include": ["src"]}`,
		"inner/tsconfig.json": `{"include": ["*.ts"]}`,
		"inner/a.ts":          "export const a = 1;\n",
		"inner/deep/b.ts":     "export const b = 1;\n",
		"loose/c.ts":          "export const c = 1;\n",
	})
	found, discoverProjectsError := discoverProjects(root, nil)
	if discoverProjectsError != nil {
		test.Fatal(discoverProjectsError)
	}
	if owned := found.typeScriptFilesOwnedByRoot(); owned != 1 {
		test.Errorf("the root owns %d files, want the one in loose/", owned)
	}
}

// An empty project that passed never replays green once a file of its language appears: the second run reads the
// census again and fails with the count, whatever the first recorded.
func TestAnEmptyProjectDoesNotReplayOnceAFileAppears(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{"tsconfig.json": `{"include": ["scr"]}`, "src/.keep": ""})
	arguments := []string{"--no-fix", "--no-format", "--json"}

	first, firstCode := runInProcess(test, root, nil, arguments...)
	if summary := summaryOfRun(test, first); summary.Verdict != "pass" || firstCode != 0 {
		test.Fatalf("the empty root did not pass, verdict %q, exit %d:\n%s", summary.Verdict, firstCode, first)
	}

	// The control: with nothing changed the same run replays, so the recording is in play.
	again, againCode := runInProcess(test, root, nil, arguments...)
	if summary := summaryOfRun(test, again); !summary.Cache.Replayed || againCode != 0 {
		test.Fatalf("an unchanged empty root did not replay, replayed %v, exit %d:\n%s",
			summary.Cache.Replayed, againCode, again)
	}

	writeTree(test, root, map[string]string{"src/a.ts": "export const a = 1;\n"})
	second, secondCode := runInProcess(test, root, nil, arguments...)
	summary := summaryOfRun(test, second)
	if summary.Verdict != "fail" || secondCode == 0 || summary.Cache.Replayed ||
		!strings.Contains(summary.Error, "1 TypeScript file is") {
		test.Errorf("after a file appeared: verdict %q, exit %d, replayed %v, error %q:\n%s",
			summary.Verdict, secondCode, summary.Cache.Replayed, summary.Error, second)
	}
}

// A root whose own tsconfig matches nothing passes as empty beside a nested program, which is its own project. Run
// as a discovered child is, by its kind, so the root's check meets the nested program in its census.
func TestAnEmptyRootBesideANestedProgramPassesAsEmpty(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json":              `{"include": ["scr"]}`,
		"packages/app/tsconfig.json": `{"include": ["*.ts"]}`,
		"packages/app/a.ts":          "export const a = 1;\n",
	})

	childKind := []string{projectKindVariable + "=" + string(projectKindTypeScriptProgram)}
	output, exitCode := runInProcess(test, root, childKind,
		"--directory", ".", "--no-fix", "--no-format", "--no-cache", "--json")
	summary := summaryOfRun(test, output)
	if summary.Verdict != "pass" || exitCode != 0 || !summary.Gaps.NothingToCheck {
		test.Errorf("verdict %q, exit %d, nothingToCheck %v:\n%s", summary.Verdict, exitCode,
			summary.Gaps.NothingToCheck, output)
	}
}

// A count that can't be taken never takes the gap with it: the gap still says the root went unread, and names why its
// counts are not whole (#k4qd3fx). A directory the walk can't read stands in for whatever stops a count on a real tree.
// Not parallel: it sets the package-level swiftBinaryPlatform, as the tests above do.
func TestABlindSwiftRootKeepsItsGapWhenACountFails(test *testing.T) {
	if os.Geteuid() == 0 {
		test.Skip("root reads a directory whatever its mode, so no count fails here")
	}
	original := swiftBinaryPlatform
	test.Cleanup(func() { swiftBinaryPlatform = original })
	swiftBinaryPlatform = release.Target{GoOperatingSystem: "linux", GoArchitecture: "amd64"}
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"Package.swift":          swiftToyManifest,
		"Sources/Toy/Toy.swift":  "let toy = 1\n",
		"Closed/testdata/a.json": "{}\n",
	})
	closed := filepath.Join(root, "Closed")
	if changeModeError := os.Chmod(closed, 0o000); changeModeError != nil {
		test.Fatal(changeModeError)
	}
	// Opened again so the test's temporary directory can be removed; a failure says why that removal will fail.
	test.Cleanup(func() {
		if changeModeError := os.Chmod(closed, 0o755); changeModeError != nil {
			test.Error(changeModeError)
		}
	})

	// Run as discovery runs the Swift project's child, so the run reaches the refusal before any census of its own.
	output, exitCode := runInProcess(test, root,
		[]string{"COHERE_SWIFT_BINARY=", projectKindVariable + "=" + string(projectKindSwiftPackage)},
		"--directory", ".", "--no-fix", "--no-cache", "--json")
	summary := summaryOfRun(test, output)
	gap := summary.Gaps.EngineUnavailable
	if exitCode == 0 || gap == nil || gap.Reason == "" || gap.CountError == "" {
		test.Errorf("a failed count dropped or blanked the gap: %+v (exit %d):\n%s", gap, exitCode, output)
	}
}
