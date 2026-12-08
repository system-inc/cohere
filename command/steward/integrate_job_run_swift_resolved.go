package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	release "github.com/system-inc/cohere/internal/release/packaging"
)

// swiftResolvedFile is the file of a tree whose bytes name the installed resolved set its Swift package builds from.
const swiftResolvedFile = "swift_language/Package.resolved"

// nameSwiftResolved finds the installed resolved set of cohere-swift's packages for what the job judges, the directory
// under integrateJobSwiftResolvedRoot named by the sha256 of its swiftResolvedFile, and names it in
// release.SwiftResolvedVariable for every child the job starts after: the measurement, the tests' script and the
// checks, cohere on the tree among them. Each SwiftPM build of theirs then builds offline from it
// (release.SwiftResolvedArguments), which is how Swift is checked in a sandbox with no network. The bytes hashed are
// the blob, the ones the copy checks out, every text file LF in git and in the tree alike (.gitattributes). A tree with
// no such file has no Swift package to build, and names none. A set that isn't installed is refused naming the sha: the
// install is Machines' to make (#je1r32a), which is the road's to fix and never a red of what the job judges.
func (job *integrateJobRun) nameSwiftResolved() int {
	judged := map[bool]string{false: "merge", true: "commit"}[job.options.Fill]
	sha, readError := swiftResolvedSha(job.repository, job.merge)
	if readError != nil {
		fmt.Fprintf(job.errorStream, "steward: reading the %s's %s: %v\n", judged, swiftResolvedFile, readError)
		return 1
	}
	if sha == "" {
		return 0
	}
	set, refusal := installedSwiftSet(sha, judged)
	if refusal != "" {
		fmt.Fprintf(job.errorStream, "steward: %s\n", refusal)
		return 1
	}
	if setError := os.Setenv(release.SwiftResolvedVariable, set); setError != nil {
		fmt.Fprintf(
			job.errorStream,
			"steward: naming the installed set %s in %s for the integrate job's children: %v\n",
			set,
			release.SwiftResolvedVariable,
			setError,
		)
		return 1
	}
	fmt.Fprintf(job.errorStream, "steward: verify builds cohere-swift from the installed set %s\n", set)
	return 0
}

// swiftResolvedSha is the sha256 of commit's swiftResolvedFile in repository, the blob's own bytes, or empty when the
// commit has none, and so no Swift package to build.
func swiftResolvedSha(repository string, commit string) (string, error) {
	// Ignored: a tree with no swiftResolvedFile has no Swift package to build, and the read below says why it failed if
	// one is there.
	if blob, _ := gitOutput(repository, "rev-parse", "--verify", "--quiet", commit+":"+swiftResolvedFile); blob == "" {
		return "", nil
	}
	// Read whole, never through gitOutput, which trims what it reads, so the hash is of the file's own bytes.
	reading := exec.Command("git", "cat-file", "blob", commit+":"+swiftResolvedFile)
	reading.Dir = repository
	var readingErrors bytes.Buffer
	reading.Stderr = &readingErrors
	contents, readError := reading.Output()
	if readError != nil {
		return "", fmt.Errorf("%w: %s", readError, strings.TrimSpace(readingErrors.String()))
	}
	digest := sha256.Sum256(contents)
	return hex.EncodeToString(digest[:]), nil
}

// installedSwiftSet is the installed set of cohere-swift's packages for sha under integrateJobSwiftResolvedRoot, or,
// when none is installed there, the refusal naming it, judged naming what the job judges.
func installedSwiftSet(sha string, judged string) (string, string) {
	set := filepath.Join(settingOr(integrateJobSwiftResolvedVariable, integrateJobSwiftResolvedRoot), sha)
	if information, statError := os.Stat(filepath.Join(set, "scratch", "checkouts")); statError != nil ||
		!information.IsDir() {
		return "", fmt.Sprintf("no resolved set of cohere-swift's packages is installed at %s for the %s's %s, "+
			"sha256 %s, so its Swift can't be built offline here: Machines' install owes it (#je1r32a), which is "+
			"the road's to fix and never a red of this %s", set, judged, swiftResolvedFile, sha, judged)
	}
	return set, ""
}
