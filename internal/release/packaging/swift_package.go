package release

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// MinimumSwiftBinaryMacOs is the oldest macOS a released cohere-swift may require.
//
// cohere-swift's own floor is macOS 15, set by Synchronization's Mutex, and @system_cohere_swift
// measured it. The release reads the minimum from the built binary itself and refuses anything above
// this. Otherwise a Package.swift that drifted back to a newer deployment target would ship a binary
// that will not even launch on most of the Macs people have, and nothing would say so until a user
// ran it.
const MinimumSwiftBinaryMacOs = "15.0"

// SwiftSourceTreeModifiedVariable states cohere-swift's `sourceTreeModified` to its manifest, "true" or
// "false", in place of the manifest reading git (swift_language/Package.swift).
//
// The development launcher states it, because it names cohere-swift it caches by the same answer, read
// once, so cohere-swift it serves reports the state its name holds (#50wtb2s). A release states it too, read
// by readSwiftTreeState, and an inherited value is taken out of its environment. Left to the manifest, a git
// that fails reads as clean: SwiftPM still hands it git information, with no uncommitted changes, so a
// staged cohere-swift built with an edit in a worktree whose TypeScript is a symbolic link said its tree was
// clean (#s6cgb4g).
const SwiftSourceTreeModifiedVariable = "COHERE_SWIFT_SOURCE_TREE_MODIFIED"

// SwiftPackageInputs are cohere-swift's own inputs, the paths in the module that decide its binary: its two
// manifests and its sources, never its tests. The development launcher hashes them and reads its
// `sourceTreeModified` under them, its committed build names them as `commit:path` objects, and a release
// reads the tree's state under them (swiftTreeStateArguments), so all three ask about the same files.
var SwiftPackageInputs = []string{
	"swift_language/Package.swift",
	"swift_language/Package.resolved",
	"swift_language/Sources",
}

// WorkingTreeStatusArguments are git's arguments, after `-C <repository>`, for whether a checkout has uncommitted
// changes, tracked or untracked, ignored files never counting, under pathspecs when any are given and in the whole
// repository otherwise. Whatever it prints is a change; nothing means none. One list, so the development launcher
// and a release ask the same question.
//
// Submodules are left out: most of the house's worktrees have TypeScript as a symbolic link to another checkout's,
// and git refuses that tree outright ("expected submodule path 'TypeScript' not to be a symbolic link"). No optional
// locks, so the question never takes the index lock from a member staging a commit beside it.
func WorkingTreeStatusArguments(pathspecs ...string) []string {
	arguments := []string{
		"--no-optional-locks",
		"status",
		"--porcelain=v1",
		"--untracked-files=normal",
		"--ignore-submodules=all",
	}
	if len(pathspecs) > 0 {
		arguments = append(append(arguments, "--"), pathspecs...)
	}
	return arguments
}

// WithoutVariable is environment with every entry for name taken out.
func WithoutVariable(environment []string, name string) []string {
	kept := make([]string, 0, len(environment))
	for _, variable := range environment {
		if variableName, _, _ := strings.Cut(variable, "="); variableName != name {
			kept = append(kept, variable)
		}
	}
	return kept
}

// swiftArchitecture is Swift's name for a Go architecture, which is what `swift build --arch` takes.
func swiftArchitecture(goArchitecture string) (string, error) {
	switch goArchitecture {
	case "arm64":
		return "arm64", nil
	case "amd64":
		return "x86_64", nil
	}
	return "", fmt.Errorf("no Swift architecture is known for GOARCH %s", goArchitecture)
}

// buildSwiftBinary builds cohere-swift for target into destination, and refuses a product that is not
// the executable it should be.
//
// It resolves first and then builds with automatic resolution off, so cohere-swift is built from exactly
// the dependency versions Package.resolved records, from the laid set SwiftResolvedVariable names when
// one is, with no network (SwiftResolvedArguments). It asks SwiftPM where the product went rather than
// assuming a path, because Swift 6.3 and 6.4 put it in different places.
//
// cohere-swift names version as what it is and commit as what it was built from. Swift has no `-ldflags -X`,
// so both go into ReleaseStamp.generated.swift beside ProgramVersion, which reads them only under
// COHERE_RELEASE_STAMP, and the file is removed after the build. It is gitignored, so writing it
// leaves the tree's state as it was (measured by @system_cohere_swift and here).
//
// The tree's state is asked of readTreeState here, before anything is resolved or built, and stated to every SwiftPM
// call (swiftCommand), so cohere-swift's `sourceTreeModified` is git's answer under its own inputs (a release passes
// readSwiftTreeState) and never the manifest's fallback. A git that cannot answer stops the staging in git's own
// words (judgeSwiftTreeState).
func buildSwiftBinary(
	moduleDirectory string,
	scratchRoot string,
	target Target,
	destination string,
	version string,
	commit string,
	readTreeState swiftTreeReader,
) error {
	architecture, swiftArchitectureError := swiftArchitecture(target.GoArchitecture)
	if swiftArchitectureError != nil {
		return swiftArchitectureError
	}

	packageDirectory := filepath.Join(moduleDirectory, "swift_language")
	scratchDirectory := filepath.Join(scratchRoot, architecture)
	location := swiftLocation(packageDirectory, scratchDirectory)
	// A laid resolved set, when one is named, rides on the location, so the resolve, the build and its
	// `--show-bin-path` all build offline from it alike.
	offline, swiftResolvedArgumentsError := SwiftResolvedArguments(scratchDirectory)
	if swiftResolvedArgumentsError != nil {
		return swiftResolvedArgumentsError
	}
	location = append(location, offline...)

	stamp := filepath.Join(packageDirectory, "Sources", "CohereSwift", "Command", SwiftReleaseStampFileName)
	if writeSwiftReleaseStampError := writeSwiftReleaseStamp(
		stamp,
		version,
		commit,
	); writeSwiftReleaseStampError != nil {
		return writeSwiftReleaseStampError
	}
	// Ignored: the stamp is gitignored and read only under COHERE_RELEASE_STAMP, which only a release build sets,
	// and every release writes it again before building, so one left behind changes no release.
	defer os.Remove(stamp)

	// Read with the stamp in place, so the state a release states is the tree it builds, stamp and all, and
	// check-swift-provenance.sh's clean record proves the stamp is not counted.
	modified, readTreeStateError := readTreeState(moduleDirectory)
	if readTreeStateError != nil {
		return readTreeStateError
	}

	resolve := swiftCommand(os.Environ(), modified, append([]string{"package", "resolve"}, location...)...)
	resolve.Stdout = os.Stderr
	resolve.Stderr = os.Stderr
	if runError := resolve.Run(); runError != nil {
		return fmt.Errorf("resolving cohere-swift's dependencies: %w", runError)
	}

	arguments := append(swiftBuildArguments(architecture), location...)
	build := swiftCommand(os.Environ(), modified, arguments...)
	build.Stdout = os.Stderr
	build.Stderr = os.Stderr
	if runError := build.Run(); runError != nil {
		return fmt.Errorf(
			"building cohere-swift for %s (swift %s): %w",
			target,
			strings.Join(arguments, " "),
			runError,
		)
	}

	// The same build once more, which compiles nothing new, so the scratch a release runner keeps for the next one is
	// one it can build from. Measured on the release runners (#mxz9vcb): a scratch kept right after a build that
	// compiled everything rebuilt everything when the next release restored it on another runner, release after
	// release, while one kept after a further pass in the same job restored with 5 steps to compile (probe runs
	// 47230847393 and 47234505374). Why SwiftPM's state after the first pass doesn't carry to another runner isn't
	// known; the pass costs seconds.
	settle := swiftCommand(os.Environ(), modified, arguments...)
	settle.Stdout = os.Stderr
	settle.Stderr = os.Stderr
	if runError := settle.Run(); runError != nil {
		return fmt.Errorf(
			"building cohere-swift for %s a second time, to settle its scratch (swift %s): %w",
			target,
			strings.Join(arguments, " "),
			runError,
		)
	}

	binPath, outputError := swiftCommand(os.Environ(), modified, append(arguments, "--show-bin-path")...).Output()
	if outputError != nil {
		return fmt.Errorf("asking SwiftPM where it put cohere-swift for %s: %w", target, outputError)
	}
	product := filepath.Join(strings.TrimSpace(string(binPath)), SwiftBinaryFileName)

	contents, readError := os.ReadFile(product)
	if readError != nil {
		return fmt.Errorf("swift build reported success but left no binary at %s: %w", product, readError)
	}
	if writeError := os.WriteFile(destination, contents, 0o755); writeError != nil {
		return fmt.Errorf("staging cohere-swift: %w", writeError)
	}

	if requireExecutableFormatError := requireExecutableFormat(
		destination,
		target,
	); requireExecutableFormatError != nil {
		return requireExecutableFormatError
	}
	if requireArchitectureError := requireArchitecture(destination, architecture); requireArchitectureError != nil {
		return requireArchitectureError
	}
	return requireMinimumMacOs(destination, MinimumSwiftBinaryMacOs)
}

// swiftLocation is where and how each SwiftPM call of a release build reads cohere-swift's package, its resolve, its
// build and its `--show-bin-path` alike, all but a laid resolved set's flags, which buildSwiftBinary adds after it. A
// test holds the exact list, since no test builds cohere-swift.
//
// `--manifest-cache none`: the manifest evaluated now, never a cached evaluation. Left to git, the manifest reads
// `Context.gitInformation.hasUncommittedChanges` into cohere-swift's provenance, and SwiftPM's shared
// manifest cache answers from an earlier evaluation of the same commit. Measured: a tracked file
// edited after a clean build still built a binary that said its tree was clean, and with the
// cache off the same build said modified. A release now states the answer (swiftCommand), which the cache keys on
// (measured 2026-11-12), and the flag is kept so no evaluation of the manifest is ever an old one.
func swiftLocation(packageDirectory string, scratchDirectory string) []string {
	return []string{
		"--package-path",
		packageDirectory,
		"--scratch-path",
		scratchDirectory,
		"--manifest-cache",
		"none",
	}
}

// swiftBuildArguments are what `swift build` is given to build cohere-swift for architecture, Swift's name for it,
// before the location (swiftLocation): a release build of the one product, from exactly the versions the resolve
// fetched, with the release stamp compiled in.
func swiftBuildArguments(architecture string) []string {
	return []string{"build", "-c", "release", "--arch", architecture, "--product", SwiftBinaryFileName,
		"--disable-automatic-resolution", "-Xswiftc", "-DCOHERE_RELEASE_STAMP"}
}

// swiftCommand is one SwiftPM call of a release build, unstarted: swift with arguments, in environment with the tree's
// state stated as modified and any statement environment inherited taken out. Every call states the same answer, so
// each evaluation of the manifest reads it and none reaches the manifest's git fallback. A test reads the command
// it returns, since no test builds cohere-swift.
func swiftCommand(environment []string, modified bool, arguments ...string) *exec.Cmd {
	command := exec.Command("swift", arguments...)
	command.Env = append(
		WithoutVariable(environment, SwiftSourceTreeModifiedVariable),
		SwiftSourceTreeModifiedVariable+"="+strconv.FormatBool(modified),
	)
	return command
}

// swiftTreeReader answers whether cohere-swift's own inputs in the checkout at moduleDirectory differ from its
// commit, or an error saying why it cannot tell, which a release answers with git (readSwiftTreeState) and a test
// answers itself.
type swiftTreeReader func(moduleDirectory string) (bool, error)

// readSwiftTreeState asks git whether cohere-swift's own inputs in the checkout at moduleDirectory differ from its
// commit, and judges what git answered with judgeSwiftTreeState.
//
// Measured on 2026-11-29, in a cohere-dev worktree whose TypeScript is a symbolic link: git answers this question
// there, clean and modified alike, where a plain `git status --porcelain` of the whole tree, the kind of question
// the manifest's fallback rests on, exits 128 refusing the link.
func readSwiftTreeState(moduleDirectory string) (bool, error) {
	command := exec.Command("git", swiftTreeStateArguments(moduleDirectory)...)
	var standardError bytes.Buffer
	command.Stderr = &standardError
	standardOutput, outputError := command.Output()
	return judgeSwiftTreeState(outputError, standardOutput, standardError.Bytes())
}

// swiftTreeStateArguments are git's arguments for whether cohere-swift's own inputs, SwiftPackageInputs, have
// uncommitted changes in the checkout at moduleDirectory, which readSwiftTreeState runs: the question the development
// launcher asks of the same paths (WorkingTreeStatusArguments). A test holds the exact list, since no test starts
// git.
func swiftTreeStateArguments(moduleDirectory string) []string {
	return append([]string{"-C", moduleDirectory}, WorkingTreeStatusArguments(SwiftPackageInputs...)...)
}

// judgeSwiftTreeState reads git's answer to swiftTreeStateArguments: the error its run returned, what it printed on
// standard output, and what it printed on standard error.
//
// A git that answered printed one line per change, so anything printed means modified and nothing means clean. A
// git that failed, or never ran, told nothing about the tree, so it is an error carrying git's own words, never a
// clean tree: that is the answer the manifest's fallback gives, and what this exists to replace.
func judgeSwiftTreeState(outputError error, standardOutput []byte, standardError []byte) (bool, error) {
	if outputError != nil {
		return false, fmt.Errorf(
			"git cannot say whether cohere-swift's sources differ from the commit this release builds, so it is not staged rather than stamped clean: %w\n%s",
			outputError,
			strings.TrimSpace(string(standardError)),
		)
	}
	return strings.TrimSpace(string(standardOutput)) != "", nil
}

// writeSwiftReleaseStamp writes the release stamp cohere-swift's ProgramVersion reads under COHERE_RELEASE_STAMP:
// the version being released and the commit it is built from.
//
// Both go in as Swift string literals unescaped, which holds because neither can carry a quote or a backslash:
// the version passed requireReleaseVersion's semantic version pattern and the commit is 40 hex digits
// (readReleaseCommit). ProgramVersion reads both names from the one file, so a stamp missing either does not
// compile under the define, and a release cannot ship a cohere-swift that names a version it was not given.
func writeSwiftReleaseStamp(path string, version string, commit string) error {
	source := "#if COHERE_RELEASE_STAMP\n    enum ReleaseStamp {\n" +
		"        static let version = \"" + version + "\"\n" +
		"        static let commit = \"" + commit + "\"\n" +
		"    }\n#endif\n"
	if writeError := os.WriteFile(path, []byte(source), 0o644); writeError != nil {
		return fmt.Errorf("writing cohere-swift's release stamp: %w", writeError)
	}
	return nil
}

// requireSwiftContract refuses a package whose cohere and cohere-swift would refuse each other.
//
// Each side refuses a version it does not speak, so a mismatched pair fails on its first Swift run,
// which on a released package is a user's first Swift run. The contract is read from the staged cohere's
// `--version` rather than from a constant here, because a copy of the number is a third version that can
// disagree with both binaries while agreeing with the test that checks it. cohere-swift is asked with the
// same `--contract` flag the front door passes, and its record is checked too, because the contract
// counts the flag and the record as two independent ways for the versions to disagree.
//
// Both binaries are run, so the darwin-amd64 package is checked under Rosetta on Apple silicon. A host
// that cannot run one fails here by name rather than skipping the check.
//
// The record is judged by judgeSwiftProvenance, which also holds its version and commit to the release's.
func requireSwiftContract(coherePath string, swiftBinaryPath string, version string, commit string) error {
	var cohereError bytes.Buffer
	versionCommand := exec.Command(coherePath, "--version")
	versionCommand.Stderr = &cohereError
	versionOutput, outputError := versionCommand.Output()
	if outputError != nil {
		return fmt.Errorf(
			"running the staged %s --version to read its Swift contract: %w: %s",
			coherePath,
			outputError,
			strings.TrimSpace(cohereError.String()),
		)
	}

	contract := ""
	for _, line := range strings.Split(string(versionOutput), "\n") {
		if after, found := strings.CutPrefix(strings.TrimSpace(line), "swift contract:"); found {
			contract = strings.TrimSpace(after)
		}
	}
	expected, parseError := strconv.Atoi(contract)
	if parseError != nil {
		return fmt.Errorf(
			"the staged %s names no Swift contract in --version (it printed %q), so whether %s speaks it cannot be checked",
			coherePath,
			strings.TrimSpace(string(versionOutput)),
			SwiftBinaryFileName,
		)
	}

	var binaryError bytes.Buffer
	binaryCommand := exec.Command(swiftBinaryPath, "--contract", contract, "--version")
	binaryCommand.Stderr = &binaryError
	binaryOutput, outputError := binaryCommand.Output()
	if outputError != nil {
		return fmt.Errorf("the staged %s refused contract %d, which the cohere beside it speaks: %w: %s",
			swiftBinaryPath, expected, outputError, strings.TrimSpace(binaryError.String()))
	}
	return judgeSwiftProvenance(swiftBinaryPath, binaryOutput, expected, version, commit)
}

// judgeSwiftProvenance refuses what the staged cohere-swift at swiftBinaryPath answered to `--version` unless
// its first line is a provenance record naming contract, version and commit, the ones the cohere beside it speaks
// and the release stamped.
//
// The version and the commit are the stamp's, so a binary built without it, which says `dev` for both, is never
// staged, and neither is one naming a version other than the one being released, as 0.2.0 was once staged
// with a cohere-swift that said 0.1.0 (#7d9tnyh). Both are read from the record the contract check already
// asked for, so holding them starts no other process.
func judgeSwiftProvenance(
	swiftBinaryPath string,
	binaryOutput []byte,
	expected int,
	version string,
	commit string,
) error {
	firstLine, _, _ := strings.Cut(strings.TrimSpace(string(binaryOutput)), "\n")
	var record struct {
		Kind     string `json:"kind"`
		Contract *int   `json:"contract"`
		Version  string `json:"version"`
		Commit   string `json:"commit"`
	}
	if decodeError := json.Unmarshal(
		[]byte(firstLine),
		&record,
	); decodeError != nil || record.Kind != "provenance" || record.Contract == nil {
		return fmt.Errorf(
			"the staged %s answered --version with %q, not a provenance record naming its contract",
			swiftBinaryPath,
			firstLine,
		)
	}
	if *record.Contract != expected {
		return fmt.Errorf(
			"the staged %s speaks contract %d, and the cohere beside it speaks contract %d",
			swiftBinaryPath,
			*record.Contract,
			expected,
		)
	}
	if record.Version != version {
		return fmt.Errorf(
			"the staged %s says it is version %q, and this release is version %s",
			swiftBinaryPath,
			record.Version,
			version,
		)
	}
	if record.Commit != commit {
		return fmt.Errorf(
			"the staged %s says it was built from %q, and this release builds commit %s",
			swiftBinaryPath,
			record.Commit,
			commit,
		)
	}
	return nil
}

// requireStagedSwiftContract runs requireSwiftContract on target's pair as staged in its package directory, cohere
// and cohere-swift in its bin/. It is the one path to the check, taken by buildPlatformPackage as it stages the
// pair and by CheckSwiftContract after a build that deferred it, so both check the same two files.
func requireStagedSwiftContract(directory string, target Target, version string, commit string) error {
	return requireSwiftContract(
		filepath.Join(directory, "bin", target.BinaryFileName()),
		filepath.Join(directory, "bin", SwiftBinaryFileName),
		version,
		commit,
	)
}

// CheckSwiftContract runs the contract check a build with DeferSwiftContract left out, on the pair of each of
// options.Targets staged in options.OutputDirectory, for options.Version and the commit the module's `HEAD` names.
//
// It compiles nothing. The commit is read as buildPlatformPackage reads the one it stamps (readReleaseCommit), so
// run in a checkout of the commit the release builds, it holds cohere-swift to the commit it was stamped with.
//
// Every target has to be named and has to ship cohere-swift, since a check of nothing would read as a check that
// passed. Each named pair has to be staged, cohere and cohere-swift as regular files, and every one that is not is
// refused by name before any binary runs.
func CheckSwiftContract(options Options) error {
	return checkSwiftContract(options, readReleaseCommit)
}

// releaseCommitReader is the full commit the checkout at moduleDirectory builds, which a release reads with git
// (readReleaseCommit) and a test answers itself.
type releaseCommitReader func(moduleDirectory string) (string, error)

// checkSwiftContract is CheckSwiftContract with the commit read through readCommit.
func checkSwiftContract(options Options, readCommit releaseCommitReader) error {
	if requireReleaseVersionError := requireReleaseVersion(options.Version); requireReleaseVersionError != nil {
		return requireReleaseVersionError
	}
	if options.PlatformsOnly || options.DeferSwiftContract {
		// Either one would be a choice the check cannot honor, and a field accepted and ignored reads as honored.
		return fmt.Errorf("a Swift contract check stages nothing and defers nothing, so it takes neither " +
			"PlatformsOnly nor DeferSwiftContract")
	}
	if len(options.Targets) == 0 {
		return fmt.Errorf("name the macOS platforms whose staged pairs to check, with --only")
	}

	problems := []string{}
	for _, target := range options.Targets {
		if !ShipsSwiftBinary(target.GoOperatingSystem) {
			problems = append(problems, fmt.Sprintf("%s ships no %s, so it has no Swift contract to check",
				target, SwiftBinaryFileName))
			continue
		}
		directory := filepath.Join(options.OutputDirectory, target.DirectoryName())
		for _, executable := range []string{target.BinaryFileName(), SwiftBinaryFileName} {
			path := filepath.Join(directory, "bin", executable)
			information, statError := os.Lstat(path)
			if statError != nil || !information.Mode().IsRegular() {
				problems = append(problems, fmt.Sprintf("%s has no staged executable at %s", target, path))
			}
		}
	}
	if len(problems) != 0 {
		return fmt.Errorf("these are not pairs to check, so none was checked:\n  %s", strings.Join(problems, "\n  "))
	}

	commit, readCommitError := readCommit(options.ModuleDirectory)
	if readCommitError != nil {
		return readCommitError
	}
	for _, target := range options.Targets {
		if requireStagedSwiftContractError := requireStagedSwiftContract(
			filepath.Join(options.OutputDirectory, target.DirectoryName()),
			target,
			options.Version,
			commit,
		); requireStagedSwiftContractError != nil {
			return fmt.Errorf("checking %s: %w", target, requireStagedSwiftContractError)
		}
	}
	return nil
}

// readReleaseCommit is the full commit the release builds from, which cohere-swift is stamped with.
func readReleaseCommit(moduleDirectory string) (string, error) {
	output, outputError := exec.Command("git", "-C", moduleDirectory, "rev-parse", "HEAD").Output()
	if outputError != nil {
		return "", fmt.Errorf("reading the commit this release builds from: %w", outputError)
	}
	commit := strings.TrimSpace(string(output))
	if len(commit) != 40 || strings.Trim(commit, "0123456789abcdef") != "" {
		return "", fmt.Errorf("the commit this release builds from came back as %q, not a 40-hex commit", commit)
	}
	return commit, nil
}

// requireArchitecture refuses a binary that is not built for exactly architecture.
//
// The Go binary gets its architecture from `GOARCH` and cannot be wrong without failing to build.
// cohere-swift gets its from a separate `--arch` flag, so a package could carry a binary for the other
// Mac, and on Apple silicon Rosetta would hide it.
func requireArchitecture(path string, architecture string) error {
	output, outputError := exec.Command("lipo", "-archs", path).Output()
	if outputError != nil {
		return fmt.Errorf("reading the architectures of %s: %w", path, outputError)
	}
	return judgeArchitecture(string(output), path, architecture)
}

// judgeArchitecture refuses the binary at path unless lipoOutput, what `lipo -archs` printed for it, names
// exactly architecture. A universal binary names two and is refused too.
func judgeArchitecture(lipoOutput string, path string, architecture string) error {
	if found := strings.TrimSpace(lipoOutput); found != architecture {
		return fmt.Errorf("%s is built for %q, and its package is for %s", path, found, architecture)
	}
	return nil
}

// requireMinimumMacOs refuses a binary whose minimum macOS, as recorded in the binary, is newer than
// allowed.
//
// It reads `minos` from the load commands with vtool, which is what the loader enforces, rather than
// trusting Package.swift to say what it built.
func requireMinimumMacOs(path string, allowed string) error {
	output, outputError := exec.Command("vtool", "-show-build", path).Output()
	if outputError != nil {
		return fmt.Errorf("reading the minimum macOS of %s: %w", path, outputError)
	}
	return judgeMinimumMacOs(string(output), path, allowed)
}

// judgeMinimumMacOs refuses the binary at path when vtoolOutput, what `vtool -show-build` printed for it, records
// a minimum macOS newer than allowed, or records none.
func judgeMinimumMacOs(vtoolOutput string, path string, allowed string) error {
	minimum := ""
	for _, line := range strings.Split(vtoolOutput, "\n") {
		if fields := strings.Fields(line); len(fields) == 2 && fields[0] == "minos" {
			minimum = fields[1]
		}
	}
	if minimum == "" {
		return fmt.Errorf(
			"%s records no minimum macOS, so whether it launches on macOS %s cannot be known",
			path,
			allowed,
		)
	}

	newer, macOsVersionIsNewerError := macOsVersionIsNewer(minimum, allowed)
	if macOsVersionIsNewerError != nil {
		return macOsVersionIsNewerError
	}
	if newer {
		return fmt.Errorf(
			"%s requires macOS %s, and a released binary must launch on macOS %s; lower the deployment target in swift_language/Package.swift",
			path,
			minimum,
			allowed,
		)
	}
	return nil
}

// macOsVersionIsNewer reports whether version is newer than than, comparing major then minor.
func macOsVersionIsNewer(version string, than string) (bool, error) {
	// A missing minor reads as 0, so "15" and "15.0" compare equal; a patch is ignored.
	parse := func(text string) ([2]int, error) {
		var parts [2]int
		fields := strings.Split(text, ".")
		for index := 0; index < len(fields) && index < 2; index++ {
			number, parseError := strconv.Atoi(fields[index])
			if parseError != nil {
				return parts, fmt.Errorf("%q is not a macOS version", text)
			}
			parts[index] = number
		}
		return parts, nil
	}

	left, parseError := parse(version)
	if parseError != nil {
		return false, parseError
	}
	right, parseError := parse(than)
	if parseError != nil {
		return false, parseError
	}
	if left[0] != right[0] {
		return left[0] > right[0], nil
	}
	return left[1] > right[1], nil
}
