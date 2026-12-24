package main

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/steward-go/source/report"
	"github.com/system-inc/steward-go/source/steward"

	release "github.com/system-inc/cohere/internal/release/packaging"
)

// A release is staged on several machines (#dypwb4p): each Mac stages its own package, since only a Mac builds
// cohere-swift, or builds that alone for a Linux machine to sign and stage (#hhxxbsy); each Linux and Windows target
// stages its own on Ubuntu; then one machine gathers them and writes `SHA256SUMS` and the dispatcher. --stage says
// which of those a run is, and every step outside it is recorded Skipped, naming the stage, never Passed. With no
// --stage a run is the whole release on one machine.
const (
	releaseStageBuild         = "build"
	releaseStageSwift         = "swift"
	releaseStageAssemble      = "assemble"
	releaseStageSwiftContract = "swift-contract"
)

// The release verb's own flags. --version and --dry-run are the library's.
const (
	releaseFlagVersion            = "version"
	releaseFlagStage              = "stage"
	releaseFlagOnly               = "only"
	releaseFlagOutput             = "output"
	releaseFlagSigningIdentity    = "signing-identity"
	releaseFlagNotaryProfile      = "notary-profile"
	releaseFlagNotaryKeychain     = "notary-keychain"
	releaseFlagSigner             = "signer"
	releaseFlagCertificate        = "signing-certificate"
	releaseFlagPassword           = "signing-password"
	releaseFlagNotaryKey          = "notary-key"
	releaseFlagSwiftScratch       = "swift-scratch"
	releaseFlagSwiftFrom          = "swift-from"
	releaseFlagDeferSwiftContract = "defer-swift-contract"
)

// The steps, by name.
const (
	releaseStepVersion       = "Version"
	releaseStepSwift         = "Swift"
	releaseStepPlatforms     = "Platforms"
	releaseStepAssemble      = "Assemble"
	releaseStepSwiftContract = "SwiftContract"
)

// releaseFlagsOfStage are the flags each stage takes beside --version, --stage and --output, so a flag given to a
// stage that doesn't read it is refused rather than accepted and ignored, which would read as honored.
var releaseFlagsOfStage = map[string][]string{
	"": {
		releaseFlagSigningIdentity,
		releaseFlagNotaryProfile,
		releaseFlagNotaryKeychain,
		releaseFlagSwiftScratch,
	},
	releaseStageBuild: {
		releaseFlagOnly,
		releaseFlagSigningIdentity,
		releaseFlagNotaryProfile,
		releaseFlagNotaryKeychain,
		releaseFlagSigner,
		releaseFlagCertificate,
		releaseFlagPassword,
		releaseFlagNotaryKey,
		releaseFlagSwiftScratch,
		releaseFlagSwiftFrom,
		releaseFlagDeferSwiftContract,
	},
	releaseStageSwift:         {releaseFlagOnly, releaseFlagSwiftScratch},
	releaseStageAssemble:      {},
	releaseStageSwiftContract: {releaseFlagOnly},
}

// releasePlan is what the Version step read from the flags, for the steps after it.
type releasePlan struct {
	stage   string
	version string
	options release.Options
}

// releaseCommand is `steward release`: cohere's own steps over internal/release/packaging, since the library's
// declared release would ship a different launcher and package (#dypwb4p, system_steward's ruling on #38xq1ba).
func releaseCommand() *steward.Command {
	plan := &releasePlan{}
	return &steward.Command{
		Flags: []steward.Flag{
			{Name: releaseFlagStage, TakesValue: true, Help: "swift, build, assemble or swift-contract: the part " +
				"of a release staged on several machines this run is; with none, the whole release here"},
			{Name: releaseFlagOnly, TakesValue: true, Help: "the platforms, comma separated, as os/arch: which " +
				"packages a build stages, whose cohere-swift swift builds, or which Mac pairs swift-contract checks"},
			{Name: releaseFlagOutput, TakesValue: true, Help: "where the packages are staged; dist when not given"},
			{Name: releaseFlagSigningIdentity, TakesValue: true, Help: "the macOS codesigning identity; unsigned " +
				"when not given"},
			{Name: releaseFlagNotaryProfile, TakesValue: true, Help: "the notarytool keychain profile; not " +
				"notarized when not given"},
			{Name: releaseFlagNotaryKeychain, TakesValue: true, Help: "the keychain file holding the notary " +
				"profile; the user's own keychains when not given"},
			{Name: releaseFlagSigner, TakesValue: true, Help: "rcodesign, which signs and notarizes the macOS " +
				"binaries on a machine that isn't a Mac, from the three files below"},
			{Name: releaseFlagCertificate, TakesValue: true, Help: "the .p12 file rcodesign signs with"},
			{Name: releaseFlagPassword, TakesValue: true, Help: "the file holding that certificate's password"},
			{Name: releaseFlagNotaryKey, TakesValue: true, Help: "the JSON file holding the notary key; not " +
				"notarized when not given"},
			{Name: releaseFlagSwiftFrom, TakesValue: true, Help: "the output of a swift stage, whose cohere-swift a " +
				"build stages rather than building one"},
			{Name: releaseFlagSwiftScratch, TakesValue: true, Help: "where SwiftPM builds cohere-swift; the user " +
				"cache directory when not given, never inside the output"},
			{Name: releaseFlagDeferSwiftContract, Help: "a build stages its Mac packages without checking each " +
				"cohere and cohere-swift pair, for a swift-contract run to check before anything publishes"},
		},
		Steps: []steward.Step{
			{
				Name:        releaseStepVersion,
				Phase:       report.PhasePreflight,
				Description: "the version is a release's, and the stage and flags make a run",
				Run: func(stepContext *steward.Context) error {
					read, problem := readReleasePlan(stepContext.Flag, stepContext.WorkingDirectory)
					if problem != nil {
						return steward.Refuse(problem.Error())
					}
					*plan = read
					plan.options.Progress = stepContext.StandardOutput
					return nil
				},
			},
			{
				Name:        releaseStepSwift,
				Phase:       report.PhaseBuild,
				Description: "builds cohere-swift alone, for a build on another machine to stage",
				Run: func(stepContext *steward.Context) error {
					if skip := releaseStepSkip(plan.stage, releaseStepSwift); skip != "" {
						return steward.Skip(skip)
					}
					result, buildSwiftError := release.BuildSwift(swiftBuildOptions(*plan))
					if buildSwiftError != nil {
						return buildSwiftError
					}
					return writeSwiftSummary(stepContext.StandardOutput, result)
				},
			},
			{
				Name:        releaseStepPlatforms,
				Phase:       report.PhaseBuild,
				Description: "stages each platform's package: built, and on a Mac signed and notarized",
				Run: func(stepContext *steward.Context) error {
					if skip := releaseStepSkip(plan.stage, releaseStepPlatforms); skip != "" {
						return steward.Skip(skip)
					}
					result, buildError := release.Build(plan.options)
					if buildError != nil {
						return buildError
					}
					return writeStagedSummary(stepContext.StandardOutput, result, plan.options)
				},
			},
			{
				Name:        releaseStepAssemble,
				Phase:       report.PhasePackage,
				Description: "writes SHA256SUMS and the dispatcher over every staged platform package",
				Run: func(stepContext *steward.Context) error {
					if skip := releaseStepSkip(plan.stage, releaseStepAssemble); skip != "" {
						return steward.Skip(skip)
					}
					result, assembleError := release.Assemble(release.Options{
						ModuleDirectory: plan.options.ModuleDirectory,
						OutputDirectory: plan.options.OutputDirectory,
						Version:         plan.version,
					})
					if assembleError != nil {
						return assembleError
					}
					return writeAssembledSummary(stepContext.StandardOutput, result)
				},
			},
			{
				Name:        releaseStepSwiftContract,
				Phase:       report.PhasePackage,
				Description: "runs each named Mac package's cohere and cohere-swift as staged, held to one contract",
				Run: func(stepContext *steward.Context) error {
					if skip := releaseStepSkip(plan.stage, releaseStepSwiftContract); skip != "" {
						return steward.Skip(skip)
					}
					checkSwiftContractError := release.CheckSwiftContract(swiftContractOptions(*plan))
					if checkSwiftContractError != nil {
						return checkSwiftContractError
					}
					_, printError := fmt.Fprintf(stepContext.StandardOutput, "every pair speaks its contract: %s\n",
						describeReleaseTargets(plan.options.Targets))
					return printError
				},
			},
		},
	}
}

// swiftContractOptions are what the SwiftContract step hands the check: the staged pairs named by --only, with nothing
// staged or deferred, since the check refuses a field it can't honor rather than ignore it.
func swiftContractOptions(plan releasePlan) release.Options {
	return release.Options{
		ModuleDirectory: plan.options.ModuleDirectory,
		OutputDirectory: plan.options.OutputDirectory,
		Version:         plan.version,
		Targets:         plan.options.Targets,
	}
}

// swiftBuildOptions are what the Swift step hands the build: where to put each named platform's cohere-swift, with no
// field of a package's it would refuse.
func swiftBuildOptions(plan releasePlan) release.Options {
	return release.Options{
		ModuleDirectory:       plan.options.ModuleDirectory,
		OutputDirectory:       plan.options.OutputDirectory,
		Version:               plan.version,
		Targets:               plan.options.Targets,
		SwiftScratchDirectory: plan.options.SwiftScratchDirectory,
	}
}

// releaseStepSkip is why step doesn't run in a run of stage, empty when it runs.
//
// The whole release on one machine stages every platform and then assembles, the same two halves the machines run
// apart (assemble_test.go holds that split equals whole), and checks each Mac pair as it is staged, so its
// swift-contract step has nothing left to check.
func releaseStepSkip(stage string, step string) string {
	runs := map[string][]string{
		"":                        {releaseStepPlatforms, releaseStepAssemble},
		releaseStageSwift:         {releaseStepSwift},
		releaseStageBuild:         {releaseStepPlatforms},
		releaseStageAssemble:      {releaseStepAssemble},
		releaseStageSwiftContract: {releaseStepSwiftContract},
	}
	for _, running := range runs[stage] {
		if running == step {
			return ""
		}
	}
	if stage == "" && step == releaseStepSwift {
		return "the whole release builds cohere-swift with each Mac package"
	}
	if stage == "" {
		return "the whole release checks each Mac pair as it is staged"
	}
	return fmt.Sprintf("this run's stage is %s", stage)
}

// runRelease is `steward release`, the whole of its path: a Project holding release alone and the process's own
// environment and streams, so nothing else of steward runs before a release builds or reaches what it builds with.
// Every file it reads is counted by binaries-changed (releaseVerbFile), and release_entry_test.go holds main to handing
// it the command line before it sets anything.
func runRelease(arguments []string) int {
	return steward.Run(steward.Project{Name: "cohere", Release: releaseCommand()}, arguments, steward.FromProcess())
}

// readReleasePlan reads the run from its flags, through flag, and refuses one that can't make a release, saying why,
// before anything builds. directory is the module the release is built from.
func readReleasePlan(flag func(string) (string, bool), directory string) (releasePlan, error) {
	version, _ := flag(releaseFlagVersion)
	if version == "" {
		// Refused rather than defaulted: a release stamped "dev" is a published artifact that can't say what it is.
		return releasePlan{}, fmt.Errorf("--version is needed: a release that can't name itself is not a release")
	}
	if requireReleaseVersionError := release.RequireReleaseVersion(version); requireReleaseVersionError != nil {
		return releasePlan{}, requireReleaseVersionError
	}

	if _, dryRun := flag("dry-run"); dryRun {
		// The library takes --dry-run on every release to skip its Publish phase, and cohere's release publishes
		// nothing yet, so a dry run would sign and notarize as a real one does. Refused rather than ignored.
		return releasePlan{}, fmt.Errorf("--dry-run skips publishing, and cohere's release publishes nothing yet, " +
			"so it would run whole; it is refused rather than ignored")
	}

	stage, _ := flag(releaseFlagStage)
	allowed, known := releaseFlagsOfStage[stage]
	if !known {
		return releasePlan{}, fmt.Errorf("--stage %q is no stage; a stage is %s, %s, %s or %s, or none for the "+
			"whole release", stage, releaseStageSwift, releaseStageBuild, releaseStageAssemble,
			releaseStageSwiftContract)
	}
	for _, name := range []string{
		releaseFlagOnly,
		releaseFlagSigningIdentity,
		releaseFlagNotaryProfile,
		releaseFlagNotaryKeychain,
		releaseFlagSigner,
		releaseFlagCertificate,
		releaseFlagPassword,
		releaseFlagNotaryKey,
		releaseFlagSwiftScratch,
		releaseFlagSwiftFrom,
		releaseFlagDeferSwiftContract,
	} {
		if _, given := flag(name); given && !slices.Contains(allowed, name) {
			return releasePlan{}, fmt.Errorf("--%s isn't read by %s, so it is refused rather than ignored",
				name, describeReleaseStage(stage))
		}
	}

	only, onlyGiven := flag(releaseFlagOnly)
	targets, selectReleaseTargetsError := selectReleaseTargets(only)
	if selectReleaseTargetsError != nil {
		return releasePlan{}, selectReleaseTargetsError
	}
	if stage == releaseStageSwiftContract || stage == releaseStageSwift {
		// A check of no platforms would read as a pass, and a build of none as a build.
		if !onlyGiven {
			return releasePlan{}, fmt.Errorf("%s needs --only, the Mac packages it is about", stage)
		}
		for _, target := range targets {
			if !release.ShipsSwiftBinary(target.GoOperatingSystem) {
				return releasePlan{}, fmt.Errorf("%s ships no cohere-swift, so %s has none of it to read or build",
					target, stage)
			}
		}
	}

	output, outputGiven := flag(releaseFlagOutput)
	if !outputGiven {
		output = "dist"
	}
	if !filepath.IsAbs(output) {
		output = filepath.Join(directory, output)
	}
	swiftFrom, swiftFromGiven := flag(releaseFlagSwiftFrom)
	if swiftFromGiven && !filepath.IsAbs(swiftFrom) {
		swiftFrom = filepath.Join(directory, swiftFrom)
	}
	signer, _ := flag(releaseFlagSigner)
	certificate, _ := flag(releaseFlagCertificate)
	password, _ := flag(releaseFlagPassword)
	notaryKey, _ := flag(releaseFlagNotaryKey)
	identity, _ := flag(releaseFlagSigningIdentity)
	profile, _ := flag(releaseFlagNotaryProfile)
	keychain, _ := flag(releaseFlagNotaryKeychain)
	scratch, _ := flag(releaseFlagSwiftScratch)
	_, deferred := flag(releaseFlagDeferSwiftContract)

	return releasePlan{
		stage:   stage,
		version: version,
		options: release.Options{
			ModuleDirectory:    directory,
			OutputDirectory:    output,
			Version:            version,
			Targets:            targets,
			PlatformsOnly:      true,
			DeferSwiftContract: deferred,
			Signing: release.Signing{
				Identity:        identity,
				KeychainProfile: profile,
				NotaryKeychain:  keychain,
				Files: release.SigningFiles{
					Signer:              signer,
					Certificate:         certificate,
					CertificatePassword: password,
					NotaryKey:           notaryKey,
				},
			},
			SwiftScratchDirectory: scratch,
			SwiftDirectory:        swiftFrom,
		},
	}, nil
}

// describeReleaseStage names a stage in a sentence.
func describeReleaseStage(stage string) string {
	if stage == "" {
		return "the whole release"
	}
	return "--stage " + stage
}

// selectReleaseTargets parses --only, every shipped platform when it is empty.
//
// An unrecognized platform is refused rather than skipped. Building nothing and reporting success is the defect this
// package exists to prevent: a run that did nothing must never look like a run that had nothing to do.
func selectReleaseTargets(only string) ([]release.Target, error) {
	if strings.TrimSpace(only) == "" {
		return nil, nil
	}
	targets := []release.Target{}
	for _, requested := range strings.Split(only, ",") {
		requested = strings.TrimSpace(requested)
		if requested == "" {
			continue
		}
		found := false
		for _, target := range release.Targets {
			if target.String() == requested {
				targets = append(targets, target)
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("%q is not a shipped platform; the shipped platforms are %s", requested,
				describeReleaseTargets(release.Targets))
		}
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("--only matched no platforms")
	}
	return targets, nil
}

// describeReleaseTargets lists platforms the way --only writes them, every shipped one when targets is empty.
func describeReleaseTargets(targets []release.Target) string {
	described := targets
	if len(described) == 0 {
		described = release.Targets
	}
	names := make([]string, len(described))
	for index, target := range described {
		names[index] = target.String()
	}
	return strings.Join(names, ", ")
}

// writeStagedSummary says what a build staged, with sizes.
//
// The sizes print because they are the cheapest check that the binaries are real: six binaries within a megabyte of
// each other is a matrix that worked, and one a fraction of its siblings is a build that failed into something that
// still packages. Each size says which build made it, since a stripped release binary and a plain `go build` of the
// same commit differ by about 18 MB (43.1 against 61.9).
func writeStagedSummary(destination io.Writer, result release.Result, options release.Options) error {
	summary := &strings.Builder{}
	writePackageSizes(summary, result.Packages)
	fmt.Fprintf(summary, "sizes are stripped release builds: %s\n", release.DescribeBuild())
	// Said either way, since a release without the profile is a slower binary that looks the same (#r6sqd2c).
	fmt.Fprintf(summary, "%s.\n", result.Profile.Describe())
	fmt.Fprintf(summary, "staged %s, with no %s and no dispatcher until they are assembled.\n",
		describeReleaseTargets(options.Targets), release.ChecksumsFileName)
	fmt.Fprintln(summary, release.DescribeSigningState(options.Signing))
	if options.DeferSwiftContract {
		// Said here because nothing else would: a deferred check that is never run publishes an unchecked pair.
		fmt.Fprintln(summary, "the Mac packages' Swift contract is not checked: run `steward release --stage "+
			"swift-contract` on them before anything publishes.")
	}
	_, printError := io.WriteString(destination, summary.String())
	return printError
}

// writeSwiftSummary says which cohere-swift binaries a swift stage built, with their sizes, and that they are unsigned.
func writeSwiftSummary(destination io.Writer, result release.Result) error {
	summary := &strings.Builder{}
	writePackageSizes(summary, result.Packages)
	fmt.Fprintf(summary, "built %s alone, unsigned: `steward release --stage build --swift-from` signs and "+
		"stages it.\n", release.SwiftBinaryFileName)
	_, printError := io.WriteString(destination, summary.String())
	return printError
}

// writeAssembledSummary says what an assembly found and wrote, with the sizes writeStagedSummary gives and for the
// same reason. The signing state and the profile aren't repeated, since the runs that staged the platforms said them.
func writeAssembledSummary(destination io.Writer, result release.Result) error {
	summary := &strings.Builder{}
	writePackageSizes(summary, result.Packages)
	fmt.Fprintf(summary, "assembled %d platform packages, %s and the dispatcher.\n", len(release.Targets),
		release.ChecksumsFileName)
	_, printError := io.WriteString(destination, summary.String())
	return printError
}

// writePackageSizes lists each staged package with its binary's size, or its directory alone when it holds none.
func writePackageSizes(summary *strings.Builder, packages []release.StagedPackage) {
	for _, staged := range packages {
		if staged.SizeInBytes == 0 {
			fmt.Fprintf(summary, "  %-32s %s\n", staged.Name, staged.Directory)
			continue
		}
		fmt.Fprintf(summary, "  %-32s %6.1f MB  %s\n", staged.Name, float64(staged.SizeInBytes)/(1<<20),
			staged.Directory)
	}
}
