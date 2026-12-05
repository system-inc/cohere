package driver

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/packaging"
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
