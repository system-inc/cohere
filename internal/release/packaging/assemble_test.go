package release

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A release staged on several machines and assembled on one has to ship what a release staged on one machine
// ships. Nothing here compiles: the platform packages are fixtures written by a platformBuilder, the seam build
// stages through, since build itself reads git and the Go toolchain before it reaches the packages.

// assembledVersion is the version every fixture here is staged for, the one stageFixturePlatform's manifests name.
const assembledVersion = "1.0.0"

// cohereModule is the module these tests run in, which holds the licenses and schemas the dispatcher ships.
func cohereModule(test *testing.T) string {
	test.Helper()
	module, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	return module
}

// fixturePlatformBuilder stages each target with stageFixturePlatform in place of compiling it.
func fixturePlatformBuilder(test *testing.T, output string) platformBuilder {
	return func(target Target) (StagedPackage, error) {
		stageFixturePlatform(test, output, target)
		directory := filepath.Join(output, target.DirectoryName())
		return StagedPackage{
			Name:       target.PackageName(),
			Directory:  directory,
			BinaryPath: filepath.Join(directory, "bin", target.BinaryFileName()),
		}, nil
	}
}

// stagePlatformsOnly stages targets into output the way one `--platforms-only` run does.
func stagePlatformsOnly(test *testing.T, output string, targets []Target) []StagedPackage {
	test.Helper()
	packages, stagePackagesError := stagePackages(
		Options{
			ModuleDirectory: cohereModule(test),
			OutputDirectory: output,
			Version:         assembledVersion,
			Targets:         targets,
			PlatformsOnly:   true,
		},
		targets,
		fixturePlatformBuilder(test, output),
	)
	if stagePackagesError != nil {
		test.Fatal(stagePackagesError)
	}
	return packages
}

// stagedFile is one file of a staged output, as a release would pack it.
type stagedFile struct {
	mode     fs.FileMode
	contents string
}

// readStagedTree reads every file under output, by its slash-separated path within it.
func readStagedTree(test *testing.T, output string) map[string]stagedFile {
	test.Helper()
	files := map[string]stagedFile{}
	walkError := filepath.WalkDir(output, func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil || entry.IsDir() {
			return walkError
		}
		information, informationError := entry.Info()
		if informationError != nil {
			return informationError
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		relative, relativePathError := filepath.Rel(output, path)
		if relativePathError != nil {
			return relativePathError
		}
		files[filepath.ToSlash(relative)] = stagedFile{mode: information.Mode(), contents: string(contents)}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return files
}

// TestAssemblyWritesWhatTheWholeBuildWrites stages the same fixtures twice: once through the one-machine path,
// and once as the release workflow splits it, darwin-arm64 and darwin-x64 on a machine each and Linux and Windows
// on a third, then assembled. Every file of the two outputs is held equal, mode and bytes, and that has to include
// both copies of `SHA256SUMS` and the dispatcher, or two outputs missing them would agree.
func TestAssemblyWritesWhatTheWholeBuildWrites(test *testing.T) {
	test.Parallel()

	whole := test.TempDir()
	if _, stagePackagesError := stagePackages(
		Options{ModuleDirectory: cohereModule(test), OutputDirectory: whole, Version: assembledVersion},
		Targets,
		fixturePlatformBuilder(test, whole),
	); stagePackagesError != nil {
		test.Fatal(stagePackagesError)
	}

	split := test.TempDir()
	stagePlatformsOnly(test, split, Targets[0:1])
	stagePlatformsOnly(test, split, Targets[1:2])
	stagePlatformsOnly(test, split, Targets[2:])
	assembled, assembleError := Assemble(
		Options{ModuleDirectory: cohereModule(test), OutputDirectory: split, Version: assembledVersion},
	)
	if assembleError != nil {
		test.Fatal(assembleError)
	}
	if len(assembled.Packages) != len(Targets)+1 ||
		assembled.Packages[len(assembled.Packages)-1].Name != DispatcherPackageName {
		test.Errorf("the assembly reports %d packages, wanted every platform and then the dispatcher: %+v",
			len(assembled.Packages), assembled.Packages)
	}

	wholeFiles, splitFiles := readStagedTree(test, whole), readStagedTree(test, split)
	dispatcherChecksums := UnscopedDispatcherPackageName + "/" + ChecksumsFileName
	for _, required := range []string{
		ChecksumsFileName,
		dispatcherChecksums,
		UnscopedDispatcherPackageName + "/package.json",
	} {
		if _, isStaged := wholeFiles[required]; !isStaged {
			test.Fatalf("the whole build wrote no %s, so the outputs agreeing would prove nothing", required)
		}
	}
	if wholeFiles[ChecksumsFileName] != wholeFiles[dispatcherChecksums] {
		test.Errorf("the whole build's two copies of %s differ", ChecksumsFileName)
	}

	paths := []string{}
	for path := range wholeFiles {
		paths = append(paths, path)
	}
	for path := range splitFiles {
		if _, inWhole := wholeFiles[path]; !inWhole {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)
	for _, path := range paths {
		wholeFile, inWhole := wholeFiles[path]
		splitFile, inSplit := splitFiles[path]
		switch {
		case !inSplit:
			test.Errorf("the whole build wrote %s and the assembly did not", path)
		case !inWhole:
			test.Errorf("the assembly wrote %s and the whole build did not", path)
		case wholeFile.mode != splitFile.mode:
			test.Errorf("%s is %v from the whole build and %v from the assembly", path, wholeFile.mode, splitFile.mode)
		case wholeFile.contents != splitFile.contents:
			test.Errorf("%s differs between the whole build and the assembly:\n%s\nagainst\n%s",
				path, wholeFile.contents, splitFile.contents)
		}
	}
}

// TestPlatformsOnlyStopsBeforeTheSums holds the stop: a platforms-only run stages every package it was asked
// for and writes no `SHA256SUMS` and no dispatcher, which a sum over one machine's platforms would be wrong in.
// Held at stagePackages, the function build stages through, since build compiles before it gets there.
func TestPlatformsOnlyStopsBeforeTheSums(test *testing.T) {
	test.Parallel()

	output := test.TempDir()
	packages := stagePlatformsOnly(test, output, Targets)

	if len(packages) != len(Targets) {
		test.Errorf("staged %d packages, wanted the %d platforms alone: %+v", len(packages), len(Targets), packages)
	}
	for _, staged := range packages {
		if staged.Name == DispatcherPackageName {
			test.Errorf("a platforms-only run staged the dispatcher at %s", staged.Directory)
		}
	}
	for _, unwritten := range []string{ChecksumsFileName, UnscopedDispatcherPackageName} {
		if _, statError := os.Lstat(filepath.Join(output, unwritten)); statError == nil {
			test.Errorf("a platforms-only run wrote %s", unwritten)
		}
	}
	for _, target := range Targets {
		if _, statError := os.Stat(filepath.Join(output, target.DirectoryName(), "package.json")); statError != nil {
			test.Errorf("a platforms-only run did not stage %s: %v", target, statError)
		}
	}
}

// TestAssemblyRefusesAnIncompleteStaging removes one piece of a complete staging per case, and each one has to be
// refused by name, as not staged, with nothing written. The name is the directory or file that is missing.
func TestAssemblyRefusesAnIncompleteStaging(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name string

		// damage takes one piece away from a complete staging in output and returns the path the refusal names.
		damage func(test *testing.T, output string) string
	}{
		{
			"a platform never staged",
			func(test *testing.T, output string) string {
				linuxArm64 := Target{GoOperatingSystem: "linux", GoArchitecture: "arm64"}
				directory := filepath.Join(output, linuxArm64.DirectoryName())
				removeStagedPackage(test, directory)
				return directory
			},
		},
		{
			"a platform without its binary",
			func(test *testing.T, output string) string {
				windowsAmd64 := Target{GoOperatingSystem: "windows", GoArchitecture: "amd64"}
				binary := filepath.Join(output, windowsAmd64.DirectoryName(), "bin", windowsAmd64.BinaryFileName())
				removeFile(test, binary)
				return binary
			},
		},
		{
			"a macOS platform without cohere-swift",
			func(test *testing.T, output string) string {
				darwinAmd64 := Target{GoOperatingSystem: "darwin", GoArchitecture: "amd64"}
				swiftBinary := filepath.Join(output, darwinAmd64.DirectoryName(), "bin", SwiftBinaryFileName)
				removeFile(test, swiftBinary)
				return swiftBinary
			},
		},
		{
			"a platform staged for another version",
			func(test *testing.T, output string) string {
				darwinArm64 := Target{GoOperatingSystem: "darwin", GoArchitecture: "arm64"}
				manifestPath := filepath.Join(output, darwinArm64.DirectoryName(), "package.json")
				manifest, platformManifestError := PlatformManifest(darwinArm64, "1.0.1")
				if platformManifestError != nil {
					test.Fatal(platformManifestError)
				}
				writeFile(test, manifestPath, string(manifest))
				return manifestPath
			},
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			output := test.TempDir()
			stagePlatformsOnly(test, output, Targets)
			named := testCase.damage(test, output)
			before := readStagedTree(test, output)

			_, assembleError := Assemble(
				Options{ModuleDirectory: cohereModule(test), OutputDirectory: output, Version: assembledVersion},
			)
			if assembleError == nil {
				test.Fatal("an incomplete staging was assembled")
			}
			if !strings.Contains(assembleError.Error(), "not staged") ||
				!strings.Contains(assembleError.Error(), named) {
				test.Errorf("refused, but not as an incomplete staging naming %s: %v", named, assembleError)
			}
			after := readStagedTree(test, output)
			for path := range after {
				if _, wasThere := before[path]; !wasThere {
					test.Errorf("the refused assembly wrote %s", path)
				}
			}
		})
	}
}

// TestAssemblyTakesNoChoiceOfPlatforms holds the refusal of Targets and PlatformsOnly, either of which Assemble
// would otherwise ignore while appearing to honor it.
func TestAssemblyTakesNoChoiceOfPlatforms(test *testing.T) {
	test.Parallel()

	for _, options := range []Options{
		{OutputDirectory: test.TempDir(), Version: assembledVersion, Targets: Targets[0:1]},
		{OutputDirectory: test.TempDir(), Version: assembledVersion, PlatformsOnly: true},
	} {
		if _, assembleError := Assemble(options); assembleError == nil {
			test.Errorf("Assemble accepted %+v", options)
		}
	}
}

// removeStagedPackage deletes a fixture platform package, by each file stageFixturePlatform wrote.
func removeStagedPackage(test *testing.T, directory string) {
	test.Helper()
	entries, readDirectoryError := os.ReadDir(filepath.Join(directory, "bin"))
	if readDirectoryError != nil {
		test.Fatal(readDirectoryError)
	}
	for _, entry := range entries {
		removeFile(test, filepath.Join(directory, "bin", entry.Name()))
	}
	for _, path := range []string{
		filepath.Join(directory, "bin"),
		filepath.Join(directory, "package.json"),
		directory,
	} {
		removeFile(test, path)
	}
}

func removeFile(test *testing.T, path string) {
	test.Helper()
	if removeError := os.Remove(path); removeError != nil {
		test.Fatal(removeError)
	}
}
