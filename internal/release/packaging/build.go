// Package release builds and stages cohere's published packages, and says where a binary comes from on a machine
// that has no source and no Go toolchain.
//
// `Resolve` says which file ran, and refuses to guess: a resolver that falls through to something plausible is how the
// gate this tool replaces printed green over zero files for days. `Build` is the other end of the same path: it puts a
// binary where `Resolve` will find it, stamped with what internal/release/provenance's `Current` will report.
package release

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/system-inc/cohere/internal/release/provenance"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// BuildFlags are the flags every released binary is built with.
//
// They match `dispatch.ReleaseBuildFlags` deliberately: a locally rebuilt binary and a shipped one
// should differ only in their stamps, so that a bug reproduced against one reproduces against the
// other. `-trimpath` also removes the build machine's absolute paths from the binary, which a
// published artifact should not carry.
var BuildFlags = []string{"-trimpath"}

// StripFlags remove the symbol table and `DWARF` from a released binary.
//
// Named rather than inlined so that DescribeBuild reports the flags a release actually used. A
// hand-written description drifts from the build it claims to describe, and a size label that names
// the wrong build is worse than an unlabeled size: it is confidently wrong rather than ambiguous.
var StripFlags = []string{"-s", "-w"}

// DescribeBuild names the build a released binary comes from, for any size reported about it.
//
// A size without its build is not a measurement. The same commit measures 43.1 MB stripped and
// 61.9 MB from a plain `go build`, an 18 MB spread, so two people quoting sizes from different
// builds can both be right and still disagree, which is exactly what happened here, and cost two
// messages to reconcile. The same trap has a sharper form for anyone attributing those bytes:
// `go tool nm` reports every symbol as size zero on a stripped binary, so an attribution run
// against a release build sums to zero rather than failing.
func DescribeBuild() string {
	return strings.Join(BuildFlags, " ") + " -ldflags=\"" + strings.Join(StripFlags, " ") + " ...\""
}

// Options configure a release build.
type Options struct {
	// ModuleDirectory is the root of the cohere module.
	ModuleDirectory string

	// OutputDirectory is where the staged packages are written, each in a directory named for its
	// package without the scope: the dispatcher in "cohere" and each platform in one like
	// "cohere-darwin-arm64". A scoped name would nest the dispatcher in "@system-inc/cohere" and turn
	// the publish loop's one directory per package into a directory holding a package.
	OutputDirectory string

	// Version is the published version, like "0.3.1".
	Version string

	// Targets are the platforms to build. Empty means every target.
	Targets []Target

	// PlatformsOnly stages the platform packages and stops there, writing neither `SHA256SUMS` nor the
	// dispatcher package. A release builds its platforms on several machines at once, and the sums can only be
	// taken once every platform's signed binary is in one place, which is Assemble's work.
	PlatformsOnly bool

	// DeferSwiftContract leaves requireSwiftContract out of a PlatformsOnly build, for CheckSwiftContract to run on
	// the staged pairs in a job of its own. The darwin-amd64 pair runs under Rosetta on Apple silicon, whose first
	// translation of the two binaries takes minutes on the release's slowest path. Refused without PlatformsOnly:
	// a build that stages the dispatcher stages a publishable release, and its pairs are checked before it does.
	DeferSwiftContract bool

	// Signing configures macOS codesigning. A zero value stages unsigned binaries, which is a
	// supported outcome rather than a failure: signing needs credentials a contributor may not
	// have, and an npm install does not set the quarantine attribute that Gatekeeper checks. What
	// is not supported is an unsigned release that looks signed, so the state is always reported.
	Signing Signing

	// SwiftScratchDirectory is where SwiftPM builds cohere-swift. Empty means the user cache
	// directory's cohere/release-swift-build, so a second release on one machine builds incrementally.
	// Never inside OutputDirectory: the scratch is over a gigabyte, and everything in the output is
	// packed into the artifact every proof downloads.
	SwiftScratchDirectory string

	// SwiftDirectory holds each Mac target's cohere-swift, as BuildSwift staged it on a Mac, for a build on a machine
	// that has no Swift for the Mac to take rather than make (#hhxxbsy). Empty means this build builds its own. Refused
	// beside SwiftScratchDirectory, since what is taken isn't built.
	SwiftDirectory string

	// Progress is where the notarization of each macOS binary, minutes against Apple's service, is announced
	// as it starts and ends. Nil announces nothing.
	Progress io.Writer
}

// Result reports what a release build produced.
type Result struct {
	// Packages are the staged package directories, in the order they were built.
	Packages []StagedPackage

	// Profile is the CPU profile every binary was built with, or none.
	Profile Profile
}

// StagedPackage is one built package on disk.
type StagedPackage struct {
	// Name is the npm package name.
	Name string

	// Directory is where it was staged.
	Directory string

	// BinaryPath is the executable inside it, empty for the dispatcher-only package.
	BinaryPath string

	// SizeInBytes is the binary's size, for the release summary. A binary that comes out
	// drastically smaller than its siblings is usually a build that failed into an empty file.
	SizeInBytes int64
}

// MinimumReleaseCommit is the oldest cohere commit a release may be built from.
//
// It is `e89b0b39`, where formatting options started coming only from CohereSettings.json's format
// block. A binary from before it does not know that block, and in a repository whose package.json
// no longer has a prettier key it formats silently with Prettier's defaults rather than failing:
// one printed 2-space indentation over api's GraphQL. A repository that pins a published version
// gets that version's binary and nothing newer can intervene, so the only place to stop it is here,
// before it is published.
//
// A launcher check was considered and rejected. Platform packages are pinned to the launcher's
// exact version, so a normal install never pairs a new launcher with an old binary, and an old
// published version carries an old launcher that no check written later can reach.
//
// Written out in full because an abbreviated hash is only unambiguous for the history it was
// abbreviated against. A rewrite of cohere's history gives this commit a new hash, and every release
// refuses until it names the new one, which the rewrite's commit map holds.
const MinimumReleaseCommit = "e89b0b390b492725bb99e6d16dde0775db81d489"

const minimumReleaseReason = "older binaries ignore CohereSettings.json's format block and format with Prettier's defaults"

// Build stages every platform package and the dispatcher package, or with PlatformsOnly the platform packages
// alone, for Assemble to finish once every platform is staged.
//
// It fails on the first target that does not build, rather than collecting errors and reporting at
// the end. A release missing one platform is not a release with a warning: it is a published
// version that resolves to nothing on that platform, and the dispatcher's loud failure would be
// reported as a bug against a version that looked fine everywhere else.
func Build(options Options) (Result, error) {
	return build(options, gitContainsCommit)
}

// build is Build with whether the release contains MinimumReleaseCommit asked through contains, which a
// release answers with git and a test answers itself.
func build(options Options, contains containsCommit) (Result, error) {
	if options.Version == "" {
		// A release with no version stamps "dev" into the binary, and a binary that says "dev"
		// cannot be traced back to what shipped. That is precisely the thing --version exists for.
		return Result{}, fmt.Errorf("a release needs a version")
	}

	if requireReleaseVersionError := RequireReleaseVersion(options.Version); requireReleaseVersionError != nil {
		return Result{}, requireReleaseVersionError
	}

	if options.DeferSwiftContract && !options.PlatformsOnly {
		// Before anything is read or built, so a test reaches it through build with no repository at all.
		return Result{}, fmt.Errorf("deferring the Swift contract check needs a platforms-only build: a build that " +
			"writes the dispatcher stages a whole release, so it checks every cohere and cohere-swift pair it stages")
	}

	if options.SwiftDirectory != "" && options.SwiftScratchDirectory != "" {
		return Result{}, fmt.Errorf("a cohere-swift taken from %s isn't built, so there is nothing to build in %s",
			options.SwiftDirectory, options.SwiftScratchDirectory)
	}
	if requireOneSigningRoadError := requireOneSigningRoad(options.Signing); requireOneSigningRoadError != nil {
		return Result{}, requireOneSigningRoadError
	}

	scratch, swiftScratchDirectoryError := swiftScratchDirectory(options)
	if swiftScratchDirectoryError != nil {
		return Result{}, swiftScratchDirectoryError
	}
	options.SwiftScratchDirectory = scratch

	// Asked before the compiler pin is read, though neither depends on the other, so a test reaches this
	// refusal through build with an answer of its own and no repository at all. A test that drives
	// requireAncestor directly passes with the call deleted from here.
	if requireAncestorError := requireAncestor(
		contains,
		options.ModuleDirectory,
		MinimumReleaseCommit,
		minimumReleaseReason,
	); requireAncestorError != nil {
		return Result{}, requireAncestorError
	}

	pin, readCompilerPinError := readCompilerPin(options.ModuleDirectory)
	if readCompilerPinError != nil {
		return Result{}, readCompilerPinError
	}

	targets := options.Targets
	if len(targets) == 0 {
		targets = Targets
	}

	goToolchain, readGoToolchainError := readGoToolchain(options.ModuleDirectory)
	if readGoToolchainError != nil {
		return Result{}, readGoToolchainError
	}

	profile, readProfileError := ReadProfile(options.ModuleDirectory)
	if readProfileError != nil {
		return Result{}, readProfileError
	}

	linkerFlags := releaseLinkerFlags(options.Version, pin, goToolchain, profile)

	packages, stagePackagesError := stagePackages(options, targets, func(target Target) (StagedPackage, error) {
		return buildPlatformPackage(options, target, linkerFlags, profile)
	})
	if stagePackagesError != nil {
		return Result{}, stagePackagesError
	}
	return Result{Packages: packages, Profile: profile}, nil
}

// BuildSwift builds cohere-swift alone for each of options.Targets, stamped with options.Version and the commit the
// module's `HEAD` names, into the places in options.OutputDirectory its package holds it. It is the part of a Mac
// package only a Mac can build, for a Build elsewhere to take as its SwiftDirectory, and it signs nothing.
func BuildSwift(options Options) (Result, error) {
	if requireSwiftBuildError := requireSwiftBuild(options); requireSwiftBuildError != nil {
		return Result{}, requireSwiftBuildError
	}
	scratch, swiftScratchDirectoryError := swiftScratchDirectory(options)
	if swiftScratchDirectoryError != nil {
		return Result{}, swiftScratchDirectoryError
	}
	commit, readReleaseCommitError := readReleaseCommit(options.ModuleDirectory)
	if readReleaseCommitError != nil {
		return Result{}, readReleaseCommitError
	}

	packages := []StagedPackage{}
	for _, target := range options.Targets {
		swiftBinaryPath := swiftBinaryPathIn(options.OutputDirectory, target)
		if createDirectoryError := os.MkdirAll(filepath.Dir(swiftBinaryPath), 0o755); createDirectoryError != nil {
			return Result{}, fmt.Errorf("creating the directory for cohere-swift: %w", createDirectoryError)
		}
		if buildSwiftBinaryError := buildSwiftBinary(
			options.ModuleDirectory,
			scratch,
			target,
			swiftBinaryPath,
			options.Version,
			commit,
			readSwiftTreeState,
		); buildSwiftBinaryError != nil {
			return Result{}, buildSwiftBinaryError
		}
		information, statError := os.Stat(swiftBinaryPath)
		if statError != nil {
			return Result{}, fmt.Errorf("reading the size of the cohere-swift just staged: %w", statError)
		}
		packages = append(packages, StagedPackage{
			Name:        target.PackageName(),
			Directory:   filepath.Join(options.OutputDirectory, target.DirectoryName()),
			BinaryPath:  swiftBinaryPath,
			SizeInBytes: information.Size(),
		})
	}
	return Result{Packages: packages}, nil
}

// requireSwiftBuild refuses options BuildSwift can't honor, before it reads or builds anything: no release version, no
// platform named, one that ships no cohere-swift, or signing, which is done where the whole package is staged.
func requireSwiftBuild(options Options) error {
	if requireReleaseVersionError := RequireReleaseVersion(options.Version); requireReleaseVersionError != nil {
		return requireReleaseVersionError
	}
	if options.Signing != (Signing{}) || options.SwiftDirectory != "" || options.PlatformsOnly ||
		options.DeferSwiftContract {
		return fmt.Errorf("building cohere-swift alone signs, takes and defers nothing, so it takes neither Signing, " +
			"SwiftDirectory, PlatformsOnly nor DeferSwiftContract")
	}
	if len(options.Targets) == 0 {
		return fmt.Errorf("name the macOS platforms to build cohere-swift for, with --only")
	}
	for _, target := range options.Targets {
		if !ShipsSwiftBinary(target.GoOperatingSystem) {
			return fmt.Errorf("%s ships no %s, so there is none to build for it", target, SwiftBinaryFileName)
		}
	}
	return nil
}

// platformBuilder stages one target's platform package, which a release does by compiling, signing and
// notarizing it, and a test does by writing a fixture.
type platformBuilder func(target Target) (StagedPackage, error)

// stagePackages stages each target's platform package with buildPlatform and then, unless the options ask for
// the platforms only, the sums and the dispatcher over them.
//
// Apart from build so a test reaches the platforms-only decision with a buildPlatform of its own, since build
// reads git and the Go toolchain before it gets here, and a test that drove only Assemble would pass with the
// decision deleted.
func stagePackages(options Options, targets []Target, buildPlatform platformBuilder) ([]StagedPackage, error) {
	packages := []StagedPackage{}
	packageDirectoryNames := []string{}
	for _, target := range targets {
		staged, buildPlatformError := buildPlatform(target)
		if buildPlatformError != nil {
			return nil, fmt.Errorf("building %s: %w", target, buildPlatformError)
		}
		packages = append(packages, staged)
		packageDirectoryNames = append(packageDirectoryNames, target.DirectoryName())
	}

	if options.PlatformsOnly {
		// Sums over this machine's platforms alone would be a `SHA256SUMS` the dispatcher could ship, listing
		// some of the binaries it pins and refusing to run the rest. They are taken by Assemble, over all of them.
		return packages, nil
	}

	dispatcher, writeChecksumsAndDispatcherError := writeChecksumsAndDispatcher(options, packageDirectoryNames)
	if writeChecksumsAndDispatcherError != nil {
		return nil, writeChecksumsAndDispatcherError
	}
	return append(packages, dispatcher), nil
}

// writeChecksumsAndDispatcher writes `SHA256SUMS` over the named platform packages and stages the dispatcher
// package holding it. It is the one path build and Assemble both take, so a release staged on one machine and
// one assembled from several write the same bytes.
func writeChecksumsAndDispatcher(options Options, packageDirectoryNames []string) (StagedPackage, error) {
	// After every platform package is signed, so the sums describe the bytes that ship. One rendering is
	// written twice, into the dispatcher and beside the packages for the GitHub release, so the copy a
	// reader downloads and the copy the launcher checks cannot disagree.
	checksums, checksumsError := Checksums(options.OutputDirectory, packageDirectoryNames)
	if checksumsError != nil {
		return StagedPackage{}, checksumsError
	}
	if writeError := os.WriteFile(
		filepath.Join(options.OutputDirectory, ChecksumsFileName),
		checksums,
		0o644,
	); writeError != nil {
		return StagedPackage{}, fmt.Errorf("writing %s: %w", ChecksumsFileName, writeError)
	}

	dispatcher, buildDispatcherPackageError := buildDispatcherPackage(options, checksums)
	if buildDispatcherPackageError != nil {
		return StagedPackage{}, fmt.Errorf("building the dispatcher package: %w", buildDispatcherPackageError)
	}
	return dispatcher, nil
}

// Assemble writes `SHA256SUMS` and the dispatcher package over platform packages already staged in the output,
// each by a Build with PlatformsOnly on a machine that could build it, and copied into one directory.
//
// It compiles nothing and reads no git, so it runs on any machine holding the module: the module is read only
// for the licenses and the configuration type the dispatcher ships.
//
// Every one of Targets has to be staged, since the dispatcher pins each platform package exactly and the launcher
// runs only a binary `SHA256SUMS` lists. An assembly missing one would publish a version that installs and then
// refuses to run on that platform, so any that is missing is refused by name before anything is written.
func Assemble(options Options) (Result, error) {
	if options.Version == "" {
		return Result{}, fmt.Errorf("a release needs a version")
	}
	if requireReleaseVersionError := RequireReleaseVersion(options.Version); requireReleaseVersionError != nil {
		return Result{}, requireReleaseVersionError
	}
	if len(options.Targets) != 0 || options.PlatformsOnly {
		// Either one would be a choice Assemble cannot honor, and a field accepted and ignored reads as honored.
		return Result{}, fmt.Errorf("an assembly is of every platform and writes the dispatcher, so it takes " +
			"neither Targets nor PlatformsOnly")
	}

	packages, requireStagedPlatformsError := requireStagedPlatforms(options.OutputDirectory, options.Version)
	if requireStagedPlatformsError != nil {
		return Result{}, requireStagedPlatformsError
	}

	packageDirectoryNames := make([]string, len(Targets))
	for index, target := range Targets {
		packageDirectoryNames[index] = target.DirectoryName()
	}
	dispatcher, writeChecksumsAndDispatcherError := writeChecksumsAndDispatcher(options, packageDirectoryNames)
	if writeChecksumsAndDispatcherError != nil {
		return Result{}, writeChecksumsAndDispatcherError
	}
	return Result{Packages: append(packages, dispatcher)}, nil
}

// requireStagedPlatforms confirms every one of Targets is staged in outputDirectory for version, and returns them.
//
// A staged package is its directory, its executables in bin/ as regular files, cohere-swift too where the
// platform ships it, and the manifest build writes for this version. The manifest is compared whole, so a
// package staged for another version, which the dispatcher would pin and npm would never find, is refused here
// rather than at install. Every missing piece is named at once, so a run that lost two platforms says both.
func requireStagedPlatforms(outputDirectory string, version string) ([]StagedPackage, error) {
	packages := []StagedPackage{}
	problems := []string{}
	for _, target := range Targets {
		directory := filepath.Join(outputDirectory, target.DirectoryName())
		if _, statError := os.Stat(directory); statError != nil {
			problems = append(problems, fmt.Sprintf("%s is not staged at %s", target, directory))
			continue
		}

		binaryPath := filepath.Join(directory, "bin", target.BinaryFileName())
		executables := []string{binaryPath}
		if ShipsSwiftBinary(target.GoOperatingSystem) {
			executables = append(executables, filepath.Join(directory, "bin", SwiftBinaryFileName))
		}
		size := int64(0)
		for _, executable := range executables {
			information, statError := os.Lstat(executable)
			if statError != nil || !information.Mode().IsRegular() {
				problems = append(problems, fmt.Sprintf("%s has no executable at %s", target, executable))
				continue
			}
			if executable == binaryPath {
				size = information.Size()
			}
		}

		manifestPath := filepath.Join(directory, "package.json")
		manifest, platformManifestError := PlatformManifest(target, version)
		if platformManifestError != nil {
			return nil, platformManifestError
		}
		staged, readError := os.ReadFile(manifestPath)
		if readError != nil {
			problems = append(problems, fmt.Sprintf("%s has no manifest at %s", target, manifestPath))
		} else if !bytes.Equal(staged, manifest) {
			problems = append(problems, fmt.Sprintf("%s has a manifest for another build at %s", target, manifestPath))
		}

		packages = append(packages, StagedPackage{
			Name:        target.PackageName(),
			Directory:   directory,
			BinaryPath:  binaryPath,
			SizeInBytes: size,
		})
	}

	if len(problems) != 0 {
		return nil, fmt.Errorf(
			"the dispatcher pins every platform at %s, and these are not staged for it, so nothing was assembled:\n  %s",
			version,
			strings.Join(problems, "\n  "),
		)
	}
	return packages, nil
}

// releaseVersionPattern is a semantic version: three numbers with no leading zeros, and an
// optional pre-release such as `-rc.1`. Build metadata (`+...`) is refused, because npm ignores it
// when comparing versions, so two releases differing only there would collide.
var releaseVersionPattern = regexp.MustCompile(
	`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`,
)

// RequireReleaseVersion refuses a version that is not semver, or that is below 0.1.0.
//
// cohere's versions start at 0.1.0, by Kirk's ruling of 2026-11-03, which replaced the 1.0.0 of #ed2dp27:
// a 0.x says the configuration and the rule sets are still settling, and semver gives 0.x its own
// contract for that (`CONTRIBUTING.md`, "Versioning and the changelog"). A 0.0.x would read as a toy, so it
// stays refused. The version is typed by hand into the release workflow, so the floor is enforced here
// rather than left to an example someone has to remember, and npm cannot take a published version back.
func RequireReleaseVersion(version string) error {
	match := releaseVersionPattern.FindStringSubmatch(version)
	if match == nil {
		return fmt.Errorf("%q is not a semantic version like 0.1.0 or 0.1.0-rc.1, so it cannot be published", version)
	}
	if match[1] == "0" && match[2] == "0" {
		return fmt.Errorf("%q is below 0.1.0, and cohere's versions start at 0.1.0", version)
	}
	return nil
}

// containsCommit answers whether the history at moduleDirectory's `HEAD` contains commit: true or false
// when it can tell, and an error saying why when it cannot.
type containsCommit func(moduleDirectory string, commit string) (bool, error)

// requireAncestor refuses a release built from a commit that does not contain minimum, and one where
// contains cannot tell whether it does: a check that cannot tell is not a check that passed.
func requireAncestor(contains containsCommit, moduleDirectory string, minimum string, reason string) error {
	isContained, containsError := contains(moduleDirectory, minimum)
	if containsError != nil {
		return fmt.Errorf(
			"git cannot tell whether this release contains %s, so it is refused rather than assumed: %w\nA shallow clone is the usual cause; fetch full history and release again",
			provenance.ShortCommit(minimum), containsError,
		)
	}
	if !isContained {
		return fmt.Errorf(
			"this release would be built from a commit that does not contain %s, and %s. Release from a checkout that includes it",
			provenance.ShortCommit(minimum), reason,
		)
	}
	return nil
}

// gitContainsCommit asks git whether `HEAD` contains commit, and judges what it answered with judgeAncestry.
func gitContainsCommit(moduleDirectory string, commit string) (bool, error) {
	command := exec.Command("git", ancestryArguments(moduleDirectory, commit)...)
	output, outputError := command.CombinedOutput()
	return judgeAncestry(outputError, output)
}

// ancestryArguments are git's arguments for asking whether the checkout at moduleDirectory has commit in the
// history of its `HEAD`, which gitContainsCommit runs. A test holds the exact list, since no test starts git.
func ancestryArguments(moduleDirectory string, commit string) []string {
	return []string{"-C", moduleDirectory, "merge-base", "--is-ancestor", commit, "HEAD"}
}

// judgeAncestry reads `git merge-base --is-ancestor`'s answer: the error its run returned and what it printed.
//
// git answers with three exit codes, and only one of them is a pass. 0 means the commit is in the history.
// 1 means it is not. Anything else means git could not decide, and the usual cause is a shallow clone where
// the commit was never fetched; that is an error, carrying what git printed. A git that could not be run at
// all told nothing, so it is the same error.
func judgeAncestry(outputError error, output []byte) (bool, error) {
	if outputError == nil {
		return true, nil
	}
	var exitError *exec.ExitError
	if errors.As(outputError, &exitError) && exitError.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("%w\n%s", outputError, strings.TrimSpace(string(output)))
}

// buildPlatformPackage cross-compiles one target and writes its package around the binary.
func buildPlatformPackage(
	options Options,
	target Target,
	linkerFlags string,
	profile Profile,
) (StagedPackage, error) {
	directory := filepath.Join(options.OutputDirectory, target.DirectoryName())
	binaryPath := filepath.Join(directory, "bin", target.BinaryFileName())

	if createDirectoryError := os.MkdirAll(filepath.Dir(binaryPath), 0o755); createDirectoryError != nil {
		return StagedPackage{}, fmt.Errorf("creating the package directory: %w", createDirectoryError)
	}

	size := int64(0)
	buildGo := func() error {
		if compileError := compile(
			options.ModuleDirectory,
			target,
			linkerFlags,
			profile,
			binaryPath,
		); compileError != nil {
			return compileError
		}
		var cohereBinaryError error
		size, cohereBinaryError = cohereBinary(binaryPath, target)
		return cohereBinaryError
	}

	// cohere-swift, beside cohere in the same bin/, on the platforms that ship it. A released cohere
	// looks for it there and nowhere else, so a package missing it is a broken package, not a smaller
	// one: the build fails rather than staging without it.
	executables := []string{binaryPath}
	swiftBinaryPath := filepath.Join(directory, "bin", SwiftBinaryFileName)
	binaryCommit := ""
	if !ShipsSwiftBinary(target.GoOperatingSystem) {
		if buildGoError := buildGo(); buildGoError != nil {
			return StagedPackage{}, buildGoError
		}
	} else {
		var readReleaseCommitError error
		binaryCommit, readReleaseCommitError = readReleaseCommit(options.ModuleDirectory)
		if readReleaseCommitError != nil {
			return StagedPackage{}, readReleaseCommitError
		}
		buildSwift := func() error {
			if options.SwiftDirectory != "" {
				return takeSwiftBinary(options.SwiftDirectory, target, swiftBinaryPath)
			}
			return buildSwiftBinary(
				options.ModuleDirectory,
				options.SwiftScratchDirectory,
				target,
				swiftBinaryPath,
				options.Version,
				binaryCommit,
				readSwiftTreeState,
			)
		}
		if buildAtOnceError := buildAtOnce(buildGo, buildSwift); buildAtOnceError != nil {
			return StagedPackage{}, buildAtOnceError
		}
		executables = append(executables, swiftBinaryPath)
	}

	// Signed before the manifest is written, so a signing failure leaves an obviously incomplete
	// package rather than one that looks finished. Only macOS is signed: Linux and Windows have no
	// equivalent gate on an npm-installed binary.
	if target.IsMacOs() && options.Signing.IsConfigured() {
		for _, executable := range executables {
			if signError := Sign(executable, options.Signing); signError != nil {
				return StagedPackage{}, signError
			}
		}
	}

	// Each signed executable goes to Apple and must come back Accepted, before anything checks or packs
	// it, so a binary the notary service refused never reaches a package.
	if target.IsMacOs() && options.Signing.CanNotarize() {
		for _, executable := range executables {
			if notarizeError := Notarize(executable, options.Signing, options.Progress); notarizeError != nil {
				return StagedPackage{}, notarizeError
			}
		}
	}

	// After signing, so the pair checked is the pair that ships.
	if checksSwiftContractAtBuild(options, target) {
		if requireStagedSwiftContractError := requireStagedSwiftContract(
			directory,
			target,
			options.Version,
			binaryCommit,
		); requireStagedSwiftContractError != nil {
			return StagedPackage{}, requireStagedSwiftContractError
		}
	}

	manifest, platformManifestError := PlatformManifest(target, options.Version)
	if platformManifestError != nil {
		return StagedPackage{}, platformManifestError
	}
	if writeError := os.WriteFile(filepath.Join(directory, "package.json"), manifest, 0o644); writeError != nil {
		return StagedPackage{}, fmt.Errorf("writing the package manifest: %w", writeError)
	}

	// Beside bin/, not in it, so the checksums stay a list of executables.
	if stageLicensesError := stageLicenses(options.ModuleDirectory, directory); stageLicensesError != nil {
		return StagedPackage{}, stageLicensesError
	}

	return StagedPackage{
		Name:        target.PackageName(),
		Directory:   directory,
		BinaryPath:  binaryPath,
		SizeInBytes: size,
	}, nil
}

// checksSwiftContractAtBuild reports whether buildPlatformPackage checks target's staged pair itself: on every
// platform that ships cohere-swift, unless the options defer the check to CheckSwiftContract. Apart from
// buildPlatformPackage so a test holds the decision, since the build compiles, signs and notarizes around it.
func checksSwiftContractAtBuild(options Options, target Target) bool {
	return ShipsSwiftBinary(target.GoOperatingSystem) && !options.DeferSwiftContract
}

// buildAtOnce runs a platform's Go build and its Swift build at the same time, and returns once both have
// ended, with each one's error.
//
// They share nothing: Go writes cohere and Swift writes cohere-swift, each from its own cache. On a release's
// Mac they ran one after the other, Go's 91 s and then Swift's 168 s (0.2.688, darwin-arm64), and Swift's is
// mostly one whole-module compile that keeps a single core busy, so at once the staging takes about the longer
// of the two. Both are waited for even when one fails, so neither is left writing into a package the release
// has already given up on, and a run that breaks both says so about both.
func buildAtOnce(buildGo func() error, buildSwift func() error) error {
	swiftError := make(chan error, 1)
	go func() {
		swiftError <- buildSwift()
	}()
	goError := buildGo()
	return errors.Join(goError, <-swiftError)
}

// buildDispatcherPackage writes the package consumers actually install.
//
// Nothing is compiled here, which is the point. The dispatcher is one package every machine
// installs regardless of platform, so it cannot be a Go binary without becoming a seventh platform
// package and defeating the single-install premise. It is a Node script instead (Node is present
// by construction in an npm install), and it resolves the platform package through the package
// manager rather than by guessing at directory layouts.
//
// It takes no compiler pin and no toolchain for that reason: there is nothing here to stamp them
// into, and threading them in would imply this package carries provenance that it does not. What it
// does carry is the platform binaries' checksums, which the launcher checks before it runs one. The
// dispatcher pins every platform package exactly, so the sums for this version describe the only
// binaries it will ever be installed beside.
func buildDispatcherPackage(options Options, checksums []byte) (StagedPackage, error) {
	if len(checksums) == 0 {
		// The launcher refuses to run any binary its checksums do not list, so this package would
		// install and then run nothing anywhere.
		return StagedPackage{}, fmt.Errorf("the dispatcher package needs the platform binaries' checksums")
	}

	directory := filepath.Join(options.OutputDirectory, UnscopedDispatcherPackageName)
	if createDirectoryError := os.MkdirAll(filepath.Join(directory, "bin"), 0o755); createDirectoryError != nil {
		return StagedPackage{}, fmt.Errorf("creating the dispatcher package directory: %w", createDirectoryError)
	}

	manifest, dispatcherManifestError := DispatcherManifest(options.Version)
	if dispatcherManifestError != nil {
		return StagedPackage{}, dispatcherManifestError
	}
	if writeError := os.WriteFile(filepath.Join(directory, "package.json"), manifest, 0o644); writeError != nil {
		return StagedPackage{}, fmt.Errorf("writing the dispatcher manifest: %w", writeError)
	}

	launcher := DispatcherLauncher()
	launcherPath := filepath.Join(directory, "bin", FullCommandName)
	if writeError := os.WriteFile(launcherPath, []byte(launcher), 0o755); writeError != nil {
		return StagedPackage{}, fmt.Errorf("writing the dispatcher launcher: %w", writeError)
	}
	// WriteFile's mode is masked by umask, so the executable bit is set explicitly. A launcher that
	// ships without it fails at exec with a permission error on every machine that installs it.
	if changeModeError := os.Chmod(launcherPath, 0o755); changeModeError != nil {
		return StagedPackage{}, fmt.Errorf("making the dispatcher launcher executable: %w", changeModeError)
	}

	if stageShippedPoliciesError := stageShippedPolicies(
		options.ModuleDirectory,
		directory,
	); stageShippedPoliciesError != nil {
		return StagedPackage{}, stageShippedPoliciesError
	}

	if stageTypesError := stageCohereConfigurationTypes(options.ModuleDirectory, directory); stageTypesError != nil {
		return StagedPackage{}, stageTypesError
	}

	if stageLicensesError := stageLicenses(options.ModuleDirectory, directory); stageLicensesError != nil {
		return StagedPackage{}, stageLicensesError
	}

	if writeError := os.WriteFile(filepath.Join(directory, ChecksumsFileName), checksums, 0o644); writeError != nil {
		return StagedPackage{}, fmt.Errorf("writing the dispatcher's %s: %w", ChecksumsFileName, writeError)
	}

	return StagedPackage{Name: DispatcherPackageName, Directory: directory}, nil
}

// swiftScratchDirectory resolves where SwiftPM builds cohere-swift, and refuses a directory inside the
// output, which the release packs and uploads whole: 1.3 GB of scratch beside 200 MB of packages, measured
// on a full staging when the scratch was `<output>/.swift-build`.
func swiftScratchDirectory(options Options) (string, error) {
	scratch := options.SwiftScratchDirectory
	if scratch == "" {
		cache, userCacheDirectoryError := os.UserCacheDir()
		if userCacheDirectoryError != nil {
			return "", fmt.Errorf("finding a cache directory for cohere-swift's build: %w", userCacheDirectoryError)
		}
		scratch = filepath.Join(cache, "cohere", "release-swift-build")
	}
	scratch, absolutePathError := filepath.Abs(scratch)
	if absolutePathError != nil {
		return "", absolutePathError
	}
	output, absolutePathError := filepath.Abs(options.OutputDirectory)
	if absolutePathError != nil {
		return "", absolutePathError
	}
	if relative, relativePathError := filepath.Rel(
		output,
		scratch,
	); relativePathError == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf(
			"cohere-swift's build directory %s is inside the output %s, which is packed and uploaded whole",
			scratch,
			output,
		)
	}
	return scratch, nil
}

// SchemaDirectoryName is where the generated settings files sit in the module: the configuration's declaration file
// is copied from here to the dispatcher package's root, and nothing else under it ships.
const SchemaDirectoryName = "schema"

// CohereConfigurationSubpath is the subpath a project's Cohere.ts imports its type from:
// `import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration'`.
const CohereConfigurationSubpath = "CohereConfiguration"

// CohereConfigurationTypesFileName is the declaration file behind that subpath. It is generated by
// internal/settings/schema and committed, and the dispatcher ships it at its root, where
// every module resolution finds it: node10 and classic read `<package>/CohereConfiguration.d.ts` straight
// from the path, and node16, nodenext and bundler through the manifest's `exports` entry for the subpath.
const CohereConfigurationTypesFileName = CohereConfigurationSubpath + ".d.ts"

// stageCohereConfigurationTypes copies the configuration's declaration file to the dispatcher package's
// root. One that is missing, empty or declares no CohereConfigurationInterface stops the release: every
// consumer's Cohere.ts imports it, so without it a valid settings file fails its own project's type check.
func stageCohereConfigurationTypes(moduleDirectory string, packageDirectory string) error {
	source := filepath.Join(moduleDirectory, SchemaDirectoryName, CohereConfigurationTypesFileName)
	contents, readError := os.ReadFile(source)
	if readError != nil {
		return fmt.Errorf("reading the configuration type the dispatcher ships: %w", readError)
	}
	if !strings.Contains(string(contents), "CohereConfigurationInterface") {
		return fmt.Errorf(
			"%s declares no CohereConfigurationInterface, so every consumer's Cohere.ts would import a type "+
				"that isn't there",
			source,
		)
	}
	if writeError := os.WriteFile(
		filepath.Join(packageDirectory, CohereConfigurationTypesFileName),
		contents,
		0o644,
	); writeError != nil {
		return fmt.Errorf("staging the configuration type %s: %w", CohereConfigurationTypesFileName, writeError)
	}
	return nil
}

// PolicyDirectoryName is where the shared vocabularies sit, in the module and in the dispatcher package
// alike, so a consumer reads them as ./node_modules/@system-inc/cohere/policy/<file>.
const PolicyDirectoryName = "policy"

// ShippedPolicyFileNames are the vocabularies the dispatcher package ships beside the binary that embeds
// them, each one a consumer's own check reads from the install rather than from a copy, so `pnpm update`
// moves both at once. Shouting.json is the one list of capitals the shouting rules allow (#158ma2r).
// Abbreviations.json and KeywordTerms.json are the abbreviation vocabulary and the keyword spellings
// beside it, which ahra's ESLint twin compares its copies with at the cohere it pins (#qmjvt3a).
var ShippedPolicyFileNames = []string{"Shouting.json", "Abbreviations.json", "KeywordTerms.json"}

// stageShippedPolicies copies the shipped vocabularies into the dispatcher package. One that is missing,
// empty or not JSON stops the release, since a consumer reading it would find no list, or one that
// allows nothing, and judge every capital by it.
func stageShippedPolicies(moduleDirectory string, packageDirectory string) error {
	return stageJsonObjects(moduleDirectory, packageDirectory, shippedJsonObjects{
		directoryName: PolicyDirectoryName,
		fileNames:     ShippedPolicyFileNames,
		what:          "vocabulary",
		kind:          "JSON object",
		consequence:   "a list its consumers would read as empty",
	})
}

// shippedJsonObjects names committed JSON files the dispatcher ships as they are, and how a refusal of
// one reads.
type shippedJsonObjects struct {
	directoryName string
	fileNames     []string
	what          string
	kind          string
	consequence   string
}

// stageJsonObjects copies each named file from the module's directory to the same directory in the
// package, byte for byte, refusing one that is absent or isn't a JSON object with members.
func stageJsonObjects(moduleDirectory string, packageDirectory string, files shippedJsonObjects) error {
	if createDirectoryError := os.MkdirAll(
		filepath.Join(packageDirectory, files.directoryName),
		0o755,
	); createDirectoryError != nil {
		return fmt.Errorf("creating the dispatcher's %s directory: %w", files.directoryName, createDirectoryError)
	}
	for _, name := range files.fileNames {
		source := filepath.Join(moduleDirectory, files.directoryName, name)
		contents, readError := os.ReadFile(source)
		if readError != nil {
			return fmt.Errorf("reading the %s the dispatcher ships: %w", files.what, readError)
		}
		// Its members are left as written: what is checked is that it is an object with any at all.
		var object map[string]json.RawMessage
		if decodeError := json.Unmarshal(contents, &object); decodeError != nil {
			return fmt.Errorf(
				"%s is not a %s (%w), so the dispatcher would ship %s",
				source,
				files.kind,
				decodeError,
				files.consequence,
			)
		}
		if len(object) == 0 {
			return fmt.Errorf(
				"%s is not a %s (an empty object), so the dispatcher would ship %s",
				source,
				files.kind,
				files.consequence,
			)
		}
		if writeError := os.WriteFile(
			filepath.Join(packageDirectory, files.directoryName, name),
			contents,
			0o644,
		); writeError != nil {
			return fmt.Errorf("staging the %s %s: %w", files.what, name, writeError)
		}
	}
	return nil
}

// releaseLinkerFlags are the `-ldflags` of every binary a release builds, stamping the provenance in.
func releaseLinkerFlags(version string, pin compilerPin, goToolchain string, profile Profile) string {
	// Strip the symbol table and `DWARF`. Measured on a comparable binary: marginally faster to link
	// and 29% smaller, with nothing traded away that a released binary needs.
	stamps := append([]string{}, StripFlags...)
	stamps = append(stamps,
		"-X", provenance.StampPackage+".version="+version,
		"-X", provenance.StampPackage+".compilerCommit="+pin.Commit,
		"-X", provenance.StampPackage+".compilerUpstream="+pin.Upstream,
		"-X", provenance.StampPackage+".goToolchain="+goToolchain,
	)
	if profile.Path != "" {
		stamps = append(stamps, "-X", provenance.StampPackage+".profileDigest="+profile.Digest)
	}
	return strings.Join(stamps, " ")
}

// compile builds one target with linkerFlags and profile into binaryPath.
func compile(moduleDirectory string, target Target, linkerFlags string, profile Profile, binaryPath string) error {
	command := GoBuildCommand(moduleDirectory, target, linkerFlags, profile, binaryPath)
	command.Stderr = os.Stderr

	if runError := command.Run(); runError != nil {
		return fmt.Errorf("go build: %w", runError)
	}
	return nil
}

// ReleasePackage is the one main package a release builds, type-checks for every target and lists the notices of: the
// real cohere, with every rule linked. A test program that links stub rules (internal/testing/stub_cohere) is never
// what ships, and TestTheReleaseBuildsCommandCohereAndNothingElse holds this to the literal.
const ReleasePackage = "./command/cohere"

// GoBuildCommand is the `go build` that produces cohere for one target.
//
// It is the single definition of how a target is compiled, shared by the release and by
// TestEveryReleaseTargetCompiles (internal/release/cross_compile), so a flag or an environment variable added here for
// the release is one the test compiles with too. A test with its own copy would keep passing on the copy after
// the release had changed.
func GoBuildCommand(
	moduleDirectory string,
	target Target,
	linkerFlags string,
	profile Profile,
	binaryPath string,
) *exec.Cmd {
	arguments := append([]string{"build"}, BuildFlags...)
	arguments = append(arguments, profile.buildFlag(), "-ldflags="+linkerFlags, "-o", binaryPath, ReleasePackage)

	command := exec.Command("go", arguments...)
	command.Dir = moduleDirectory
	// An inherited GOARM64 is taken out, so only the target that names a level is built at one.
	command.Env = append(WithoutVariable(os.Environ(), "GOARM64"),
		"GOOS="+target.GoOperatingSystem,
		"GOARCH="+target.GoArchitecture,
		// Nothing here needs cgo, and disabling it is what makes the Linux binaries statically
		// linked. A dynamically linked binary would depend on the glibc of the build machine and
		// fail on any container older than it, which is a failure that only shows up in someone
		// else's CI.
		"CGO_ENABLED=0",
	)
	if level := target.GoArm64Level(); level != "" {
		command.Env = append(command.Env, "GOARM64="+level)
	}
	return command
}

// cohereBinary confirms the build produced an executable for the platform it claims, returning its
// size.
//
// Three questions, because the first two answer something narrower than the name suggests. Go
// reports success by exit code, but the artifact is the file. A file that exists says nothing about
// whether it holds a program. And a program says nothing about which machine it runs on.
//
// The third check is the one with a reachable failure behind it: a staging bug that wrote one
// target's binary into another's package would pass existence and size perfectly, publish cleanly,
// install cleanly, and fail at exec with a format error on a user's machine, reported as a broken
// install rather than as the packaging mistake it is. Magic bytes separate all three families we
// ship, so the check costs four bytes of read.
func cohereBinary(path string, target Target) (int64, error) {
	information, statError := os.Stat(path)
	if statError != nil {
		return 0, fmt.Errorf("go build reported success but produced no binary at %s: %w", path, statError)
	}

	// A real cohere binary statically links the whole TypeScript compiler and is over ten megabytes.
	// Anything near zero is a build that failed into an empty file, which packages perfectly and
	// installs perfectly and does nothing.
	const implausiblySmall = 1 << 20
	if information.Size() < implausiblySmall {
		return 0, fmt.Errorf(
			"the binary at %s is %d bytes, which is far too small to be a real build",
			path,
			information.Size(),
		)
	}

	if requireExecutableFormatError := requireExecutableFormat(path, target); requireExecutableFormatError != nil {
		return 0, requireExecutableFormatError
	}

	return information.Size(), nil
}

// executableMagic is the leading byte sequence of each executable format we ship.
//
// Keyed by `GOOS` because that is what decides the format: both darwin targets are Mach-O and both
// windows targets are PE, so the architecture is carried inside the file rather than in its first
// bytes. That means this catches a binary built for the wrong operating system and not one built
// for the wrong architecture of the right system, which is a real limit and is stated in the test
// rather than implied away here.
var executableMagic = map[string][]byte{
	// Mach-O 64-bit, little-endian. Go emits this for both darwin targets.
	"darwin": {0xcf, 0xfa, 0xed, 0xfe},
	// `ELF`.
	"linux": {0x7f, 'E', 'L', 'F'},
	// PE, which still begins with the DOS stub's "MZ".
	"windows": {'M', 'Z'},
}

// requireExecutableFormat reports whether a file is an executable of the format its target expects.
//
// An unknown operating system passes rather than failing, because this is a guard against a
// mis-staged binary and not a gate on which platforms may exist. A new target added to `Targets`
// without a magic entry should not block a release; `TestEveryTargetHasAKnownExecutableFormat`
// catches the omission at test time, which is where it belongs.
func requireExecutableFormat(path string, target Target) error {
	magic, known := executableMagic[target.GoOperatingSystem]
	if !known {
		return nil
	}

	file, openError := os.Open(path)
	if openError != nil {
		return fmt.Errorf("reading the binary at %s: %w", path, openError)
	}
	defer file.Close() // Ignored: the binary was only read, so a failed close loses nothing.

	header := make([]byte, len(magic))
	if _, readFullError := io.ReadFull(file, header); readFullError != nil {
		return fmt.Errorf("reading the header of %s: %w", path, readFullError)
	}

	if !bytes.Equal(header, magic) {
		// The observation and the likely cause are stated as separate claims, because they are: the
		// bytes are measured and the cause is a guess. A message that asserts one explanation sends
		// a reader hunting that bug, and several things produce these bytes: another target's
		// build staged here, a truncated write that kept the path, a file that was never a program.
		// Naming the most likely one while marking it a guess costs nothing and misdirects nobody.
		return fmt.Errorf(
			"the binary at %s begins with %x, and a %s executable begins with %x.\nMost often this is another target's build staged into this package, but a truncated write or a non-executable file at that path produce it too",
			path, header, target.GoOperatingSystem, magic,
		)
	}
	return nil
}

// compilerPin is which commit of which repository the vendored compiler is pinned to.
type compilerPin struct {
	// Commit is the gitlink `HEAD` records for the submodule, which the submodule's checkout was
	// required to match.
	Commit string

	// Upstream is the repository that commit lives in, as "owner/name".
	Upstream string
}

// readCompilerPin reads the pinned commit of the vendored compiler and the repository it came from,
// both from the commit being released rather than from the checkout around it.
//
// Both halves are read rather than written down here, because the upstream has already moved: the
// compiler was vendored from `microsoft/typescript-go` until that repository was archived, then from
// `microsoft/TypeScript`, then from the fork `kirkouimet/TypeScript`, and is now System, Inc.'s fork
// `system-inc/TypeScript`. A hardcoded label survives a migration like that while quietly becoming
// false, and a commit reported against the wrong repository is worse than no commit at all: it resolves
// to nothing and gives a reader no hint why.
//
// The commit is the gitlink, and the submodule's checkout has to agree with it. The build compiles
// whatever the checkout holds, so a checkout moved without a commit would ship a compiler that no
// cohere commit names, and the release could not be rebuilt from history. `--version` would name it
// accurately and still point at nothing. Commits are compared and trees are not: the compiler patches
// change files in the checkout without moving its `HEAD`, so a tree comparison would refuse every
// patched release, which is every correct one.
func readCompilerPin(moduleDirectory string) (compilerPin, error) {
	// Where `HEAD` holds the compiler, from its own `.gitmodules`, so the gitlink and the checkout are read at the
	// path the commit being released names.
	path, pathAtError := typescript_submodule.PathAt(moduleDirectory, "HEAD")
	if pathAtError != nil {
		return compilerPin{}, fmt.Errorf("reading where HEAD holds the compiler: %w", pathAtError)
	}
	recorded, pinnedCompilerCommitError := pinnedCompilerCommitAt(moduleDirectory, "HEAD", path)
	if pinnedCompilerCommitError != nil {
		return compilerPin{}, pinnedCompilerCommitError
	}

	checkedOut, checkedOutCompilerCommitError := checkedOutCompilerCommit(moduleDirectory, path)
	if checkedOutCompilerCommitError != nil {
		return compilerPin{}, checkedOutCompilerCommitError
	}

	if checkedOut != recorded {
		return compilerPin{}, fmt.Errorf(
			"the compiler at %s is checked out at %s, and the commit being released pins %s.\nA release built this way ships a compiler no cohere commit names. Commit the new pin, or run `git submodule update %s` to return to the recorded one",
			path, checkedOut, recorded, path,
		)
	}

	return compilerPin{Commit: recorded, Upstream: readCompilerUpstream(moduleDirectory)}, nil
}

// PinnedCompilerCommit reads the vendored compiler's commit from a commit's tree, at the path that commit's own
// `.gitmodules` holds it (typescript_submodule.PathAt). Exported because the launcher builds from a commit too, and
// two readers of one gitlink would drift.
//
// The gitlink recorded in the commit is the pin. The submodule's own `HEAD` is what the working tree
// has checked out, and it differs exactly when someone has moved it without committing.
func PinnedCompilerCommit(moduleDirectory string, commit string) (string, error) {
	path, pathAtError := typescript_submodule.PathAt(moduleDirectory, commit)
	if pathAtError != nil {
		return "", fmt.Errorf("reading where %s holds the compiler: %w", provenance.ShortCommit(commit), pathAtError)
	}
	return pinnedCompilerCommitAt(moduleDirectory, commit, path)
}

// pinnedCompilerCommitAt reads the gitlink commit's tree records at path, the compiler's.
func pinnedCompilerCommitAt(moduleDirectory string, commit string, path string) (string, error) {
	command := exec.Command("git", "-C", moduleDirectory, "ls-tree", commit, path)
	var standardError bytes.Buffer
	command.Stderr = &standardError
	output, outputError := command.Output()
	if outputError != nil {
		return "", fmt.Errorf(
			"reading the compiler pin from %s: %w: %s",
			provenance.ShortCommit(commit),
			outputError,
			strings.TrimSpace(standardError.String()),
		)
	}
	// "160000 commit <sha>\t<path>" for a submodule. Anything else means the commit does not pin
	// a compiler at all, and building would pick one up from somewhere unnamed.
	fields := strings.Fields(string(output))
	if len(fields) < 3 || fields[0] != "160000" || fields[1] != "commit" {
		return "", fmt.Errorf(
			"commit %s does not pin the vendored compiler as a submodule at %s (ls-tree printed %q)",
			provenance.ShortCommit(commit),
			path,
			strings.TrimSpace(string(output)),
		)
	}
	return fields[2], nil
}

// checkedOutCompilerCommit reads the commit the compiler's checkout at path is at.
//
// The checkout has to be a repository of its own first. A submodule that was never initialized is an
// empty directory, and `git -C` from an empty directory walks up and answers with cohere's own `HEAD`,
// which would be reported as a moved compiler naming a commit that is not a compiler at all.
func checkedOutCompilerCommit(moduleDirectory string, path string) (string, error) {
	submoduleDirectory := filepath.Join(moduleDirectory, filepath.FromSlash(path))

	notCheckedOut := fmt.Errorf(
		"the compiler at %s is not checked out. Run `git submodule update --init %s`",
		submoduleDirectory,
		path,
	)
	output, readError := exec.Command("git", "-C", submoduleDirectory, "rev-parse", "--show-toplevel").Output()
	if readError != nil {
		return "", notCheckedOut
	}
	topLevel, readError := filepath.EvalSymlinks(strings.TrimSpace(string(output)))
	if readError != nil {
		return "", notCheckedOut
	}
	// Absolute before resolving, because git answers with an absolute path and EvalSymlinks keeps a
	// relative one relative. Without it a module named as "." reads as never checked out.
	expected, readError := filepath.Abs(submoduleDirectory)
	if readError == nil {
		expected, readError = filepath.EvalSymlinks(expected)
	}
	if readError != nil || topLevel != expected {
		return "", notCheckedOut
	}

	output, readError = exec.Command("git", "-C", submoduleDirectory, "rev-parse", "HEAD").Output()
	if readError != nil {
		return "", fmt.Errorf("reading the checked-out compiler commit: %w", readError)
	}
	commit := strings.TrimSpace(string(output))
	if commit == "" {
		return "", fmt.Errorf("the checked-out compiler commit came back empty")
	}
	return commit, nil
}

// readCompilerUpstream names the compiler's repository from the `.gitmodules` `HEAD` commits.
//
// The committed file and not the submodule's `origin` remote, which is local configuration no commit
// records. The pin moved to the fork in a commit, and a checkout cloned before that still has an
// origin pointing at Microsoft until someone runs `git submodule sync` by hand, so reading the remote
// stamps a repository beside a commit that repository does not contain.
//
// A file that does not say degrades to "unknown" rather than failing the release. The commit is the
// fact a bug report needs most, and it was already read from the commit and checked above.
func readCompilerUpstream(moduleDirectory string) string {
	output, outputError := exec.Command("git", "-C", moduleDirectory, "show", "HEAD:.gitmodules").Output()
	if outputError != nil {
		return "unknown"
	}
	return CompilerUpstreamFromGitmodules(string(output))
}

// CompilerUpstreamFromGitmodules names the compiler's repository, as "owner/name", from the contents of
// a `.gitmodules`, or "unknown" when it does not say. Exported because the launcher reads the same file
// from a snapshot, and two parsers of one file would drift.
//
// The compiler's entry is the one typescript_submodule.In finds, by its url, whatever it is named and
// wherever its path is, so a commit that moved the compiler still names its repository.
func CompilerUpstreamFromGitmodules(contents string) string {
	submodule, inError := typescript_submodule.In(contents)
	if inError != nil {
		return "unknown"
	}
	return NormalizeUpstream(submodule.Url)
}

// NormalizeUpstream reduces a git remote url to "owner/name". Exported because the launcher names the
// compiler's repository from the same kind of url, read from a committed `.gitmodules`, and two parsers
// of one url would drift.
//
// The two url shapes git accepts (the ssh `git@github.com:owner/name.git` and the https
// `https://github.com/owner/name.git`) have to produce the same label, because otherwise the same
// pin reads differently depending on how the build machine happened to clone, and a reader
// comparing two reports would see a difference that is not one.
//
// It is separate from the command that reads the remote so it can be tested without a git
// repository: the parsing is where the bugs are, and it should not need a fixture clone to exercise.
func NormalizeUpstream(remoteUrl string) string {
	url := strings.TrimSpace(remoteUrl)
	if url == "" {
		return "unknown"
	}

	url = strings.TrimSuffix(url, ".git")
	if _, path, found := strings.Cut(url, ":"); found && !strings.HasPrefix(url, "http") {
		url = path
	}

	segments := strings.Split(strings.Trim(url, "/"), "/")
	if len(segments) < 2 {
		return "unknown"
	}

	// Both halves have to be non-empty, not just present. A count alone passes for
	// `https://github.com/`, whose segments are ["https:", "", "github.com", ""], and the last two
	// join to "/github.com": a label that is not a repository, printed by `--version` as though it
	// were one. A guard on position says the pieces exist; this says they mean something.
	owner, name := segments[len(segments)-2], segments[len(segments)-1]
	if owner == "" || name == "" {
		return "unknown"
	}
	return owner + "/" + name
}

// readGoToolchain reads the version of the toolchain performing the build.
func readGoToolchain(moduleDirectory string) (string, error) {
	command := exec.Command("go", "env", "GOVERSION")
	command.Dir = moduleDirectory

	output, outputError := command.Output()
	if outputError != nil {
		return "", fmt.Errorf("reading the Go toolchain version: %w", outputError)
	}

	toolchain := strings.TrimSpace(string(output))
	if toolchain == "" {
		return "", fmt.Errorf("the Go toolchain version came back empty")
	}
	return toolchain, nil
}
