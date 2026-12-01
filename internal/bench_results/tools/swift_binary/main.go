// Command swift_binary prints the path of cohere-swift the launcher runs beside a cohere binary built
// from a commit, building it first when the launcher's cache has none, so the quiet bench can pin both
// binaries of one build (#ywx8zgd):
//
//	swift_binary <cohere checkout> <commit> <contract>
//
// cohere is the one dispatch.ResolveSwiftBinary names for that checkout, commit, Swift contract and the
// installed toolchain: the same file a cohere binary built from that commit resolves on its own, since that is
// how it resolves it. The checkout is given rather than found, because the bench runs from inside a copy of a
// project that may itself be a cohere checkout, which would be found first. The commit is the full one: the
// launcher keys cohere on it.
//
// It exits 1 when no cohere-swift could be resolved, so the bench stops rather than measuring a build it cannot name.
package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/system-inc/cohere/internal/release/dispatch"
)

func main() {
	if len(os.Args) != 4 {
		// Ignored: the exit code below says the run failed even when standard error cannot.
		fmt.Fprintln(os.Stderr, "usage: swift_binary <cohere checkout> <commit> <contract>")
		os.Exit(2)
	}
	contract, contractError := strconv.Atoi(os.Args[3])
	if contractError != nil {
		// Ignored: the exit code below says the run failed even when standard error cannot.
		fmt.Fprintf(os.Stderr, "swift_binary: the contract %q is not a number\n", os.Args[3])
		os.Exit(2)
	}
	versionOutput, swiftVersionOutputError := dispatch.SwiftVersionOutput(dispatch.Run{})
	if swiftVersionOutputError != nil {
		// Ignored: the exit code below says the run failed even when standard error cannot.
		fmt.Fprintf(os.Stderr, "swift_binary: %v\n", swiftVersionOutputError)
		os.Exit(1)
	}
	binaryPath, _, resolveSwiftBinaryError := dispatch.ResolveSwiftBinary(
		dispatch.Run{Progress: dispatch.Report},
		dispatch.DefaultPaths(os.Args[1]),
		os.Args[2],
		contract,
		versionOutput,
	)
	if resolveSwiftBinaryError != nil {
		// Ignored: the exit code below says the run failed even when standard error cannot.
		fmt.Fprintf(os.Stderr, "swift_binary: %v\n", resolveSwiftBinaryError)
		os.Exit(1)
	}
	if _, printError := fmt.Println(binaryPath); printError != nil {
		// Ignored: the exit code below says the path never arrived even when standard error cannot.
		fmt.Fprintf(os.Stderr, "swift_binary: printing the path: %v\n", printError)
		os.Exit(1)
	}
}
