package driver

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/system-inc/cohere/internal/release/dispatch"
)

// The Swift toolchain and cohere-swift are asked once per process tree, not once per process
// (#nkk91tv). A run of a repository of many Swift projects would otherwise ask `swift --version` once
// in the driver and once in every project's run, each also hashing the child's sources again, and every
// language asked for itself. So the first cohere run to need them asks, and publishes the answers in
// its own environment (cohereInvocation.environment), which every process it starts is given: project
// runs, coverage queries and children alike. The process's environment is never written, so two runs in
// one process never publish into each other's.
//
// The answers feed cache keys: the toolchain is in the child's hash and in the child's build-input snapshot.
// A value left in a shell from another toolchain would let a run replay results compiled under that one, so an
// inherited value is trusted only when this process's parent published it: swiftResolvedByVariable names the
// process that did, and only a process whose parent that is keeps the values. Every other process, a cohere run
// from a shell above all, drops them before it does anything (see trustInheritedSwiftResolution).

// swiftVersionOutputVariable carries what `swift --version` printed, unchanged. The child reads it too.
const swiftVersionOutputVariable = "COHERE_SWIFT_VERSION_OUTPUT"

// swiftExecutableVariable carries the `swift` that `xcrun --find swift` names. The child reads it too.
const swiftExecutableVariable = "COHERE_SWIFT_EXECUTABLE"

// swiftBinaryPathVariable carries the child binary the tree resolved, so a project's run neither hashes the
// child's sources nor builds it again.
const swiftBinaryPathVariable = "COHERE_SWIFT_BINARY_PATH"

// swiftBinaryCommitVariable carries the commit that cohere-swift is guaranteed to match, or nothing. See
// resolveSwiftBinary.
const swiftBinaryCommitVariable = "COHERE_SWIFT_BINARY_COMMIT"

// swiftResolvedByVariable names the process that published the values above, by its pid.
const swiftResolvedByVariable = "COHERE_SWIFT_RESOLVED_BY"

// swiftResolutionVariables are every value a process tree shares about Swift, dropped together when untrusted.
var swiftResolutionVariables = []string{
	swiftVersionOutputVariable,
	swiftExecutableVariable,
	swiftBinaryPathVariable,
	swiftBinaryCommitVariable,
	swiftResolvedByVariable,
}

// trustInheritedSwiftResolution keeps the inherited Swift values when this process's parent published them, and
// drops them from the run's environment otherwise, before anything reads them or starts a process that would be
// given them. A kept value is vouched for again in this process's name, so a process it starts trusts it too.
func trustInheritedSwiftResolution(invocation *cohereInvocation) {
	if resolvedBy := invocation.environmentValue(swiftResolvedByVariable); resolvedBy != "" &&
		resolvedBy == strconv.Itoa(invocation.parentProcess) {
		vouchForSwiftResolution(invocation)
		return
	}
	for _, name := range swiftResolutionVariables {
		invocation.unsetEnvironment(name)
	}
}

// vouchForSwiftResolution marks this process as the one whose children may trust the values.
func vouchForSwiftResolution(invocation *cohereInvocation) {
	invocation.setEnvironment(swiftResolvedByVariable, strconv.Itoa(os.Getpid()))
}

// publishSwiftResolution sets one shared value in the run's environment, for every process the run starts.
func publishSwiftResolution(invocation *cohereInvocation, name string, value string) {
	invocation.setEnvironment(name, value)
	vouchForSwiftResolution(invocation)
}

// readSwiftVersionOutput is what `swift --version` printed: inherited when a parent asked, and otherwise asked here
// and published with the `swift` xcrun names, since every language wants both. The run asks once, through
// invocation.swiftVersionOutput.
func readSwiftVersionOutput(invocation *cohereInvocation) (string, error) {
	if inherited := invocation.environmentValue(swiftVersionOutputVariable); inherited != "" {
		return inherited, nil
	}
	output, swiftVersionOutputError := dispatch.SwiftVersionOutput(
		dispatch.Run{Environment: invocation.childEnvironment()},
	)
	if swiftVersionOutputError != nil {
		return "", swiftVersionOutputError
	}
	publishSwiftResolution(invocation, swiftVersionOutputVariable, output)
	// Only published when xcrun answers with a path: a child without it asks xcrun itself, as it always did. Found on
	// the run's own `PATH`, as its children would find it.
	xcrun, lookPathError := invocation.lookPath("xcrun")
	if lookPathError != nil {
		return output, nil
	}
	findSwift := exec.Command(xcrun, "--find", "swift")
	placeChild(findSwift, invocation.childEnvironment(), invocation.workingDirectory)
	if found, findError := findSwift.Output(); findError == nil {
		if executable := strings.TrimSpace(string(found)); filepath.IsAbs(executable) {
			publishSwiftResolution(invocation, swiftExecutableVariable, executable)
		}
	}
	return output, nil
}

// resolvedSwiftBinary is resolveSwiftBinary once per process tree: the child a parent resolved
// when it published one, and otherwise resolved here and published. A child the caller named with
// COHERE_SWIFT_BINARY is never published, so each run goes on saying it runs a binary no hash vouches for.
func resolvedSwiftBinary(invocation *cohereInvocation, location projectLocation) (string, string, error) {
	if inherited := invocation.environmentValue(swiftBinaryPathVariable); inherited != "" && isRegularFile(inherited) {
		return inherited, invocation.environmentValue(swiftBinaryCommitVariable), nil
	}
	binaryPath, commit, resolveSwiftBinaryError := resolveSwiftBinary(invocation, location, invocation.provenance)
	if resolveSwiftBinaryError != nil {
		return "", "", resolveSwiftBinaryError
	}
	if invocation.environmentValue(dispatch.SwiftBinaryOverrideVariable) == "" {
		publishSwiftResolution(invocation, swiftBinaryCommitVariable, commit)
		publishSwiftResolution(invocation, swiftBinaryPathVariable, binaryPath)
	}
	return binaryPath, commit, nil
}
