package main

import (
	"regexp"
	"strconv"
	"strings"
)

// Whether the binaries a release ships changed since the last release (#5dzpmgm, Kirk's design on #4dhh2hn): Zach
// starts a release job at main's new tip only when a merge's account said they did, so a release means one thing to a
// user, different bits. It is told as the measurement's skip is (#107), by comparing what each binary is built from at
// the merge against the last release's tag, read from git alone, never by comparing built bytes, since the Swift
// builds aren't byte for byte the same twice.

// releasedBinary is a binary a release ships and what it is built from: start, the Go command it builds from, whose
// packages in our own modules are reached through their imports and compared by what a build of each reads, its
// embedded policy and data and its profile, default.pgo, among them, with the module and workspace files that pin go
// and what it links from outside (buildInputsDiffer); and also, paths compared whole. A binary go doesn't build has no
// start and is told by also alone.
type releasedBinary struct {
	name  string
	start string
	also  []string
}

// releasedBinaries are the binaries a release ships, in the order the account names them: cohere, which links
// TypeScript's shims through the workspace; the launcher, cohere-dispatch; and cohere-swift, built by SwiftPM from
// swift_language, whose Package.swift names the Swift tools it builds with and whose Package.resolved pins what it
// links.
var releasedBinaries = []releasedBinary{
	{name: "cohere", start: "command/cohere", also: []string{"TypeScript"}},
	{name: "cohere-dispatch", start: "command/cohere-dispatch"},
	{name: "cohere-swift", also: []string{"swift_language"}},
}

// releaseTag is a release's tag, `v0.2.<N>`, N the highest pull request number merged at its cut (#bx51gh9). A
// prerelease's, a rehearsal's with a suffix, is no release, so it is never what the binaries are compared with.
var releaseTag = regexp.MustCompile(`^v0\.2\.([0-9]+)$`)

// releaseTagRefs is where the release tags are read from: the history Loom's runner lays for the job.
const releaseTagRefs = "refs/tags/v0.2.*"

// lastReleaseTag is the newest release tag listed, `<name> <commit>` a line as gitOutput prints `for-each-ref`'s
// releaseTagFormat, by the number its name ends in, with the commit it names, or empty names when none is a release's.
func lastReleaseTag(listed string) (string, string) {
	newestNumber, newestName, newestCommit := -1, "", ""
	for line := range strings.SplitSeq(strings.TrimSpace(listed), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		matched := releaseTag.FindStringSubmatch(fields[0])
		if matched == nil {
			continue
		}
		number, parseError := strconv.Atoi(matched[1])
		if parseError != nil || number <= newestNumber {
			continue
		}
		// An annotated tag's peeled commit, the line's third field, is the commit it names; a lightweight tag names
		// its commit as its own object.
		newestNumber, newestName, newestCommit = number, fields[0], fields[len(fields)-1]
	}
	return newestName, newestCommit
}

// releaseTagFormat is the `for-each-ref` format lastReleaseTag reads: the tag's name, its object and, for an annotated
// tag, the commit it peels to.
const releaseTagFormat = "%(refname:short) %(objectname) %(*objectname)"

// binariesChanged names, of releasedBinaries in their order, each whose inputs differ between released, the last
// release's commit, and merge, both read in repository, with the first input that differs for each, for the account.
// A binary whose inputs can't be read is changed, since only a binary shown the same is not.
func binariesChanged(repository string, released string, merge string) ([]string, []string) {
	changed, because := []string{}, []string{}
	for _, binary := range releasedBinaries {
		differs := ""
		if binary.start != "" {
			differs = buildInputsDiffer(repository, released, merge, binary.start, binary.also, binary.name, true)
		} else {
			differs = pathsDiffer(repository, released, merge, binary.also, binary.name)
		}
		if differs != "" {
			changed = append(changed, binary.name)
			because = append(because, binary.name+" by "+differs)
		}
	}
	return changed, because
}

// pathsDiffer names the first of paths whose object differs between two revisions, from and to, in worktree, or is
// empty when each is the same; what names the binary in a reason the trees couldn't be read for, which counts as
// differing.
func pathsDiffer(worktree string, from string, to string, paths []string, what string) string {
	froms, fromError := readTreeListing(worktree, from)
	tos, toError := readTreeListing(worktree, to)
	if fromError != nil || toError != nil {
		return "the tree " + what + " is built from, which could not be read"
	}
	for _, entryPath := range paths {
		if froms.object(entryPath) != tos.object(entryPath) {
			return entryPath
		}
	}
	return ""
}

// binariesLine is the account line Zach reads to start a release: `binaries changed: <names>`, or `binaries
// unchanged`.
func binariesLine(changed []string) string {
	if len(changed) == 0 {
		return "binaries unchanged"
	}
	return "binaries changed: " + strings.Join(changed, ", ")
}

// sayBinaries says, on a job that passed, whether the binaries a release ships changed since the last release tag in
// the job's history, first which tag they were compared with and why each changed, then binariesLine, which Zach reads.
// With no release tag in the history every binary is changed, since none was released, and so is each whose inputs
// can't be read there.
func (job *integrateJobRun) sayBinaries() {
	everyBinary := []string{}
	for _, binary := range releasedBinaries {
		everyBinary = append(everyBinary, binary.name)
	}
	listed, listError := job.historyGit("for-each-ref", "--format="+releaseTagFormat, releaseTagRefs)
	if listError != nil {
		job.say("binaries compared with no release: the history's tags could not be read (%v)", listError)
		job.say("%s", binariesLine(everyBinary))
		return
	}
	name, commit := lastReleaseTag(listed)
	if name == "" {
		job.say("binaries compared with no release: the job's history holds no release tag v0.2.N")
		job.say("%s", binariesLine(everyBinary))
		return
	}
	changed, because := binariesChanged(job.repository, commit, job.merge)
	said := "none of what they are built from differs"
	if len(because) > 0 {
		said = strings.Join(because, ", ")
	}
	job.say("binaries compared with %s (%s): %s", name, shortCommit(commit), said)
	job.say("%s", binariesLine(changed))
}
