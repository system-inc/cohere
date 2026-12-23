package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	release "github.com/system-inc/cohere/internal/release/packaging"
)

// flagsGiven is a release run's flags as the library hands them to a step: each given name to its value, empty for a
// switch.
func flagsGiven(given map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, found := given[name]
		return value, found
	}
}

func TestAReleaseBuildStageReadsItsPlatformsSigningAndOutput(test *testing.T) {
	test.Parallel()

	plan, readReleasePlanError := readReleasePlan(flagsGiven(map[string]string{
		releaseFlagVersion:            "0.2.800",
		releaseFlagStage:              releaseStageBuild,
		releaseFlagOnly:               "darwin/arm64",
		releaseFlagSigningIdentity:    "Developer ID Application: System, Inc.",
		releaseFlagNotaryProfile:      "cohere-notary",
		releaseFlagSwiftScratch:       "/scratch/swift",
		releaseFlagDeferSwiftContract: "",
	}), "/module")
	if readReleasePlanError != nil {
		test.Fatalf("a build stage with its own flags was refused: %v", readReleasePlanError)
	}
	options := plan.options
	if plan.stage != releaseStageBuild || options.Version != "0.2.800" {
		test.Errorf("read stage %q and version %q", plan.stage, options.Version)
	}
	if len(options.Targets) != 1 || options.Targets[0].String() != "darwin/arm64" {
		test.Errorf("read the platforms %v, where --only named darwin/arm64", options.Targets)
	}
	// A build stage stages its platforms and stops: the sums and the dispatcher are the assemble stage's.
	if !options.PlatformsOnly || !options.DeferSwiftContract {
		test.Errorf("PlatformsOnly %v and DeferSwiftContract %v, where both were asked", options.PlatformsOnly,
			options.DeferSwiftContract)
	}
	if options.Signing.Identity != "Developer ID Application: System, Inc." ||
		options.Signing.KeychainProfile != "cohere-notary" || options.SwiftScratchDirectory != "/scratch/swift" {
		test.Errorf("read the signing %+v and the scratch %q", options.Signing, options.SwiftScratchDirectory)
	}
	if options.ModuleDirectory != "/module" || options.OutputDirectory != filepath.Join("/module", "dist") {
		test.Errorf("read the module %q and the output %q, where dist under the module is the default",
			options.ModuleDirectory, options.OutputDirectory)
	}
}

// A build on a machine that isn't a Mac is told where each file it signs with is, and where the cohere-swift a Mac
// built.
func TestAReleaseBuildStageReadsTheFilesItSignsWith(test *testing.T) {
	test.Parallel()

	plan, readReleasePlanError := readReleasePlan(flagsGiven(map[string]string{
		releaseFlagVersion:            "0.2.800",
		releaseFlagStage:              releaseStageBuild,
		releaseFlagOnly:               "darwin/arm64",
		releaseFlagSigner:             "/tools/rcodesign",
		releaseFlagCertificate:        "/secrets/certificate.p12",
		releaseFlagPassword:           "/secrets/password",
		releaseFlagNotaryKey:          "/secrets/notary.json",
		releaseFlagSwiftFrom:          "built",
		releaseFlagDeferSwiftContract: "",
	}), "/module")
	if readReleasePlanError != nil {
		test.Fatalf("a build that signs from files was refused: %v", readReleasePlanError)
	}
	want := release.Signing{Files: release.SigningFiles{
		Signer:              "/tools/rcodesign",
		Certificate:         "/secrets/certificate.p12",
		CertificatePassword: "/secrets/password",
		NotaryKey:           "/secrets/notary.json",
	}}
	if plan.options.Signing != want {
		test.Errorf("read the signing %+v, want %+v", plan.options.Signing, want)
	}
	if plan.options.SwiftDirectory != filepath.Join("/module", "built") {
		test.Errorf("takes cohere-swift from %q, where --swift-from named built", plan.options.SwiftDirectory)
	}
}

// The Swift step's options are ones the build can honor: on a platform with no cohere-swift it refuses for that, never
// for a field of a package's, which would fail every release's swift stage.
func TestTheSwiftStageReachesTheBuild(test *testing.T) {
	test.Parallel()

	plan, readReleasePlanError := readReleasePlan(flagsGiven(map[string]string{
		releaseFlagVersion:      "0.2.800",
		releaseFlagStage:        releaseStageSwift,
		releaseFlagOnly:         "darwin/amd64",
		releaseFlagSwiftScratch: "/scratch/swift",
	}), "/module")
	if readReleasePlanError != nil {
		test.Fatalf("a swift stage was refused: %v", readReleasePlanError)
	}
	options := swiftBuildOptions(plan)
	if options.SwiftScratchDirectory != "/scratch/swift" || len(options.Targets) != 1 ||
		options.Targets[0].String() != "darwin/amd64" {
		test.Errorf("builds %v in %q", options.Targets, options.SwiftScratchDirectory)
	}
	options.Targets = []release.Target{{GoOperatingSystem: "linux", GoArchitecture: "amd64"}}
	_, buildSwiftError := release.BuildSwift(options)
	if buildSwiftError == nil || !strings.Contains(buildSwiftError.Error(), "ships no cohere-swift") {
		test.Errorf("the build refused for something other than the platform: %v", buildSwiftError)
	}
}

func TestAWholeReleaseStagesEveryPlatformAndChecksEachMacPair(test *testing.T) {
	test.Parallel()

	plan, readReleasePlanError := readReleasePlan(flagsGiven(map[string]string{
		releaseFlagVersion: "0.2.800",
		releaseFlagOutput:  "/elsewhere",
	}), "/module")
	if readReleasePlanError != nil {
		test.Fatalf("a whole release was refused: %v", readReleasePlanError)
	}
	// No targets means every one of release.Targets, and the Mac pairs are checked as they are staged.
	if plan.options.Targets != nil || plan.options.DeferSwiftContract {
		test.Errorf("read the platforms %v and DeferSwiftContract %v", plan.options.Targets,
			plan.options.DeferSwiftContract)
	}
	if plan.options.OutputDirectory != "/elsewhere" {
		test.Errorf("read the output %q, where --output named /elsewhere", plan.options.OutputDirectory)
	}
}

func TestAReleaseRunThatCantMakeAReleaseIsRefusedSayingWhy(test *testing.T) {
	test.Parallel()

	for _, refused := range []struct {
		name  string
		given map[string]string
		says  string
	}{
		{"no version", map[string]string{}, "--version is needed"},
		{"a version below 0.1.0", map[string]string{releaseFlagVersion: "0.0.9"}, "below 0.1.0"},
		{"a stage that isn't one", map[string]string{releaseFlagVersion: "0.2.800", releaseFlagStage: "publish"},
			`--stage "publish" is no stage`},
		{"a platform that isn't shipped", map[string]string{releaseFlagVersion: "0.2.800",
			releaseFlagStage: releaseStageBuild, releaseFlagOnly: "plan9/amd64"}, "is not a shipped platform"},
		{"--only beside the whole release", map[string]string{releaseFlagVersion: "0.2.800",
			releaseFlagOnly: "linux/amd64"}, "--only isn't read by the whole release"},
		{"signing beside assemble", map[string]string{releaseFlagVersion: "0.2.800",
			releaseFlagStage: releaseStageAssemble, releaseFlagSigningIdentity: "x"},
			"--signing-identity isn't read by --stage assemble"},
		{"deferring the contract beside the whole release", map[string]string{releaseFlagVersion: "0.2.800",
			releaseFlagDeferSwiftContract: ""}, "--defer-swift-contract isn't read by the whole release"},
		{"swift-contract with no platforms", map[string]string{releaseFlagVersion: "0.2.800",
			releaseFlagStage: releaseStageSwiftContract}, "swift-contract needs --only"},
		{"swift with no platforms", map[string]string{releaseFlagVersion: "0.2.800",
			releaseFlagStage: releaseStageSwift}, "swift needs --only"},
		{"swift of a platform with no cohere-swift", map[string]string{releaseFlagVersion: "0.2.800",
			releaseFlagStage: releaseStageSwift, releaseFlagOnly: "linux/amd64"}, "linux/amd64 ships no cohere-swift"},
		{"signing beside swift", map[string]string{releaseFlagVersion: "0.2.800", releaseFlagStage: releaseStageSwift,
			releaseFlagSigner: "x"}, "--signer isn't read by --stage swift"},
		{"taking a cohere-swift beside the whole release", map[string]string{releaseFlagVersion: "0.2.800",
			releaseFlagSwiftFrom: "x"}, "--swift-from isn't read by the whole release"},
		{"swift-contract of a platform with no cohere-swift", map[string]string{releaseFlagVersion: "0.2.800",
			releaseFlagStage: releaseStageSwiftContract, releaseFlagOnly: "windows/amd64"},
			"windows/amd64 ships no cohere-swift"},
	} {
		_, readReleasePlanError := readReleasePlan(flagsGiven(refused.given), "/module")
		if readReleasePlanError == nil {
			test.Errorf("%s was not refused", refused.name)
			continue
		}
		if !strings.Contains(readReleasePlanError.Error(), refused.says) {
			test.Errorf("%s was refused saying %q, which doesn't say %q", refused.name, readReleasePlanError,
				refused.says)
		}
	}
}

func TestEachStageRunsItsOwnStepsAndSkipsTheRestNamingTheStage(test *testing.T) {
	test.Parallel()

	steps := []string{releaseStepSwift, releaseStepPlatforms, releaseStepAssemble, releaseStepSwiftContract}
	for stage, runs := range map[string][]string{
		"":                        {releaseStepPlatforms, releaseStepAssemble},
		releaseStageSwift:         {releaseStepSwift},
		releaseStageBuild:         {releaseStepPlatforms},
		releaseStageAssemble:      {releaseStepAssemble},
		releaseStageSwiftContract: {releaseStepSwiftContract},
	} {
		for _, step := range steps {
			skip := releaseStepSkip(stage, step)
			switch {
			case slices.Contains(runs, step) && skip != "":
				test.Errorf("%s skips %s, saying %q, where it runs it", describeReleaseStage(stage), step, skip)
			case !slices.Contains(runs, step) && skip == "":
				test.Errorf("%s runs %s, which isn't its step", describeReleaseStage(stage), step)
			case !slices.Contains(runs, step) && stage != "" && !strings.Contains(skip, stage):
				test.Errorf("%s skips %s saying %q, which doesn't name the stage", describeReleaseStage(stage), step,
					skip)
			}
		}
	}
}

// Every stage is one releaseStepSkip knows and readReleasePlan takes, so a stage added to one and not the other can't
// read every step as skipped and pass having staged nothing.
func TestEveryStageTheFlagsTakeRunsAStep(test *testing.T) {
	test.Parallel()

	for stage := range releaseFlagsOfStage {
		ran := 0
		for _, step := range []string{
			releaseStepSwift,
			releaseStepPlatforms,
			releaseStepAssemble,
			releaseStepSwiftContract,
		} {
			if releaseStepSkip(stage, step) == "" {
				ran++
			}
		}
		if ran == 0 {
			test.Errorf("%s runs no step, so it would stage nothing", describeReleaseStage(stage))
		}
	}
	if len(release.Targets) == 0 {
		test.Fatalf("no shipped platforms")
	}
}

// The SwiftContract step's options reach the check itself: on an output with nothing staged it refuses for want of
// the pairs, never for a field of the build's it can't honor, which would fail every release's swift-contract stage.
func TestTheSwiftContractStageReachesTheCheck(test *testing.T) {
	test.Parallel()

	plan, readReleasePlanError := readReleasePlan(flagsGiven(map[string]string{
		releaseFlagVersion: "0.2.800",
		releaseFlagStage:   releaseStageSwiftContract,
		releaseFlagOnly:    "darwin/amd64",
		releaseFlagOutput:  test.TempDir(),
	}), "/module")
	if readReleasePlanError != nil {
		test.Fatalf("a swift-contract stage was refused: %v", readReleasePlanError)
	}
	checkError := release.CheckSwiftContract(swiftContractOptions(plan))
	if checkError == nil {
		test.Fatal("the check passed with nothing staged")
	}
	if !strings.Contains(checkError.Error(), "has no staged executable") {
		test.Errorf("the check refused before reaching the pairs: %v", checkError)
	}
}

func TestADryRunIsRefusedWhileTheReleasePublishesNothing(test *testing.T) {
	test.Parallel()

	_, readReleasePlanError := readReleasePlan(flagsGiven(map[string]string{
		releaseFlagVersion: "0.2.800",
		"dry-run":          "",
	}), "/module")
	if readReleasePlanError == nil || !strings.Contains(readReleasePlanError.Error(), "--dry-run") {
		test.Errorf("a dry run was not refused naming --dry-run: %v", readReleasePlanError)
	}
}
