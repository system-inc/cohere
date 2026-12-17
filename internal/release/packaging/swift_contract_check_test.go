package release

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/provenance"
)

// A platforms-only build can leave the Swift contract check out, and `steward release --stage swift-contract` runs it
// on the staged pairs afterwards. Nothing here compiles: the build is reached only as far as its refusals, and the
// staged pairs are contractPair's stand-ins, written where a Mac package's bin/ holds the real ones.

var (
	darwinArm64Target = Target{GoOperatingSystem: "darwin", GoArchitecture: "arm64"}
	darwinAmd64Target = Target{GoOperatingSystem: "darwin", GoArchitecture: "amd64"}
)

// TestADeferredSwiftContractNeedsPlatformsOnly holds the refusal of DeferSwiftContract in a build that writes the
// dispatcher, by both flags' names, before git is asked anything. With PlatformsOnly beside it the same build passes
// the refusal and goes on to ask whether it contains MinimumReleaseCommit, which the answer here refuses, so the
// build stops before it reads a compiler pin.
func TestADeferredSwiftContractNeedsPlatformsOnly(test *testing.T) {
	test.Parallel()

	answer := &givenAnswer{isContained: false}
	_, buildError := build(Options{
		ModuleDirectory:       test.TempDir(),
		OutputDirectory:       test.TempDir(),
		Version:               stampedVersion,
		DeferSwiftContract:    true,
		SwiftScratchDirectory: test.TempDir(),
	}, answer.contains)
	if buildError == nil {
		test.Fatal("a build that writes the dispatcher deferred its Swift contract check")
	}
	if !strings.Contains(buildError.Error(), "deferring the Swift contract check needs a platforms-only build") {
		test.Errorf("refused, but without saying the deferral needs a platforms-only build: %v", buildError)
	}
	if answer.askedCommit != "" {
		test.Errorf("git was asked about %s before the deferral was refused", answer.askedCommit)
	}

	answer = &givenAnswer{isContained: false}
	_, buildError = build(Options{
		ModuleDirectory:       test.TempDir(),
		OutputDirectory:       test.TempDir(),
		Version:               stampedVersion,
		PlatformsOnly:         true,
		DeferSwiftContract:    true,
		SwiftScratchDirectory: test.TempDir(),
	}, answer.contains)
	if answer.askedCommit != MinimumReleaseCommit {
		test.Fatalf("a platforms-only build deferring its check stopped before asking about %s: %v",
			provenance.ShortCommit(MinimumReleaseCommit), buildError)
	}
}

// TestABuildChecksTheSwiftContractUnlessDeferred holds the decision buildPlatformPackage makes around the check, which
// is reached here and not through the build, since the build compiles, signs and notarizes around it: every platform
// shipping cohere-swift is checked as it is staged, unless the check is deferred, and no other platform is.
func TestABuildChecksTheSwiftContractUnlessDeferred(test *testing.T) {
	test.Parallel()

	for _, target := range Targets {
		ships := ShipsSwiftBinary(target.GoOperatingSystem)
		if checks := checksSwiftContractAtBuild(Options{PlatformsOnly: true}, target); checks != ships {
			test.Errorf("%s, which ships cohere-swift %v, is checked at build %v", target, ships, checks)
		}
		if checksSwiftContractAtBuild(Options{PlatformsOnly: true, DeferSwiftContract: true}, target) {
			test.Errorf("%s is checked at build with the check deferred", target)
		}
	}
}

// givenCommit is a releaseCommitReader that answers stampedCommit and keeps the directory it was asked about, so a
// test holds the commit the check reads without starting git, and sees whether it was read at all.
type givenCommit struct {
	asked          bool
	askedDirectory string
}

func (answer *givenCommit) read(moduleDirectory string) (string, error) {
	answer.asked, answer.askedDirectory = true, moduleDirectory
	return stampedCommit, nil
}

// stageContractPair writes contractPair's stand-ins into target's staged package in output, and returns the
// directory the package is staged in.
func stageContractPair(
	test *testing.T,
	output string,
	target Target,
	cohereVersion string,
	binaryScript string,
) string {
	test.Helper()
	directory := filepath.Join(output, target.DirectoryName())
	writeContractPair(test, filepath.Join(directory, "bin"), cohereVersion, binaryScript)
	return directory
}

// TestCheckSwiftContractChecksTheStagedPairs is the positive half: both Mac pairs staged speaking one contract, with
// cohere-swift stamped with the version given and the commit the module names, pass. Without it, a check that
// refused every staging would pass the controls below.
func TestCheckSwiftContractChecksTheStagedPairs(test *testing.T) {
	test.Parallel()

	output := test.TempDir()
	for _, target := range []Target{darwinArm64Target, darwinAmd64Target} {
		stageContractPair(test, output, target, "cohere 0.2.0\n  swift contract: 3", speaksContract("3"))
	}
	commit := &givenCommit{}
	if checkSwiftContractError := checkSwiftContract(Options{
		ModuleDirectory: "the module",
		OutputDirectory: output,
		Version:         stampedVersion,
		Targets:         []Target{darwinArm64Target, darwinAmd64Target},
	}, commit.read); checkSwiftContractError != nil {
		test.Fatalf("two staged pairs speaking one contract were refused: %v", checkSwiftContractError)
	}
	if commit.askedDirectory != "the module" {
		test.Errorf("the commit was read from %q, not from the module the check was given", commit.askedDirectory)
	}
}

// TestCheckSwiftContractRefusesAPairThatDisagrees stages darwin-x64's cohere speaking contract 4 beside a cohere-swift
// speaking 3, and the check has to fail naming the platform and the cohere-swift that refused.
func TestCheckSwiftContractRefusesAPairThatDisagrees(test *testing.T) {
	test.Parallel()

	output := test.TempDir()
	directory := stageContractPair(test, output, darwinAmd64Target, "cohere 0.2.0\n  swift contract: 4",
		speaksContract("3"))
	checkSwiftContractError := checkSwiftContract(Options{
		OutputDirectory: output,
		Version:         stampedVersion,
		Targets:         []Target{darwinAmd64Target},
	}, (&givenCommit{}).read)
	if checkSwiftContractError == nil {
		test.Fatal("a staged pair that refuses its contract passed")
	}
	swiftBinaryPath := filepath.Join(directory, "bin", SwiftBinaryFileName)
	for _, says := range []string{"checking darwin/amd64", swiftBinaryPath, "refused contract 4"} {
		if !strings.Contains(checkSwiftContractError.Error(), says) {
			test.Errorf("refused, but without saying %q: %v", says, checkSwiftContractError)
		}
	}
}

// TestCheckSwiftContractRefusesWhatIsNotAPair takes a complete darwin-x64 staging and makes one thing about the check
// wrong per case, and each has to be refused saying what, before the commit is read and so before any binary runs.
func TestCheckSwiftContractRefusesWhatIsNotAPair(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name string

		// spoil changes options or the staging in its directory, and returns what the refusal has to say.
		spoil func(test *testing.T, options *Options, directory string) string
	}{
		{
			"cohere is not staged",
			func(test *testing.T, options *Options, directory string) string {
				path := filepath.Join(directory, "bin", darwinAmd64Target.BinaryFileName())
				removeFile(test, path)
				return "darwin/amd64 has no staged executable at " + path
			},
		},
		{
			"cohere-swift is not staged",
			func(test *testing.T, options *Options, directory string) string {
				path := filepath.Join(directory, "bin", SwiftBinaryFileName)
				removeFile(test, path)
				return "darwin/amd64 has no staged executable at " + path
			},
		},
		{
			"a platform that ships no cohere-swift is named",
			func(test *testing.T, options *Options, directory string) string {
				options.Targets = append(options.Targets, Target{GoOperatingSystem: "linux", GoArchitecture: "amd64"})
				return "linux/amd64 ships no cohere-swift"
			},
		},
		{
			"no platform is named",
			func(test *testing.T, options *Options, directory string) string {
				options.Targets = nil
				return "name the macOS platforms"
			},
		},
		{
			"the check is asked to defer itself",
			func(test *testing.T, options *Options, directory string) string {
				options.DeferSwiftContract = true
				return "neither PlatformsOnly nor DeferSwiftContract"
			},
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			output := test.TempDir()
			directory := stageContractPair(test, output, darwinAmd64Target, "cohere 0.2.0\n  swift contract: 3",
				speaksContract("3"))
			options := Options{
				ModuleDirectory: "the module",
				OutputDirectory: output,
				Version:         stampedVersion,
				Targets:         []Target{darwinAmd64Target},
			}
			says := testCase.spoil(test, &options, directory)

			commit := &givenCommit{}
			checkSwiftContractError := checkSwiftContract(options, commit.read)
			if checkSwiftContractError == nil {
				test.Fatal("the check passed")
			}
			if !strings.Contains(checkSwiftContractError.Error(), says) {
				test.Errorf("refused, but without saying %q: %v", says, checkSwiftContractError)
			}
			if commit.asked {
				test.Errorf("the commit was read, so the pairs could run, before the refusal: %v",
					checkSwiftContractError)
			}
		})
	}
}
