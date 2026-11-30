package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// cohere-dev binaries-changed: whether the binaries a release ships changed since the last release (#5dzpmgm, Kirk's
// design on #4dhh2hn), so release.yml's first job releases only when they did, and a release means one thing to a
// user, different bits. It runs on a GitHub runner in a checkout with the whole history and its tags, needs no pool
// and no Loom, and compares what each binary is built from at the checkout's `HEAD` against the newest release tag, as
// the measurement's skip is told (#107): from git alone, never by built bytes, since the Swift builds aren't byte for
// byte the same twice. On an answer it exits 0, its last line on stdout `binaries changed: <names>` or `binaries
// unchanged`, after a line on stderr saying what it compared with and why each changed. Anything it can't answer, a
// shallow checkout or a git it can't read, exits 1, and the workflow fails rather than skipping a release.

// releasedBinary is a binary a release ships and what it is built from: start, the Go command it builds from, whose
// packages in our own modules are reached through their imports and compared by what a build of each reads, its
// embedded policy and data and its profile, default.pgo, among them, with the module and workspace files that pin what
// it links from outside (buildInputsDiffer); also, paths compared whole; and pins, the toolchain it is built with as a
// file in the tree names it. A binary go doesn't build has no start.
type releasedBinary struct {
	name  string
	start string
	also  []string
	pins  []releasePin
}

// releasePin is a toolchain a release is built with, read from file at a revision by read: what names it, or empty
// where the file names none, which counts as a change, since a toolchain that can't be shown the same is not.
type releasePin struct {
	file string
	what string
	read func(contents string) string
}

// releaseGoPin is the Go a release is built with: the `Built with go1.N.P` line of the changelog's section for the
// 0.2 series, one section for the series (system_cohere's ruling on #xf57an5), which release.yml installs through
// release-go-version.sh.
var releaseGoPin = releasePin{file: "CHANGELOG.md", what: "the Go it's built with", read: changelogBuiltWith}

// releaseXcodePin is the Xcode, and so the Swift, a release builds cohere-swift with: the runner image release.yml's
// release job runs on, whose Xcode it uses.
var releaseXcodePin = releasePin{file: ".github/workflows/release.yml", what: "the Xcode it's built with",
	read: releaseJobRunner}

// releasedBinaries are the binaries a release ships, in the order the answer names them: cohere, which links
// TypeScript's shims through the workspace; the launcher, cohere-dispatch; and cohere-swift, built by SwiftPM from
// swift_language, whose Package.swift names its Swift tools and whose Package.resolved pins what it links.
var releasedBinaries = []releasedBinary{
	{name: "cohere", start: "command/cohere", also: []string{"TypeScript"}, pins: []releasePin{releaseGoPin}},
	{name: "cohere-dispatch", start: "command/cohere-dispatch", pins: []releasePin{releaseGoPin}},
	{name: "cohere-swift", also: []string{"swift_language"}, pins: []releasePin{releaseXcodePin}},
}

// changelogSeries is the heading of the 0.2 series' section: `## 0.2`, or a release's heading in it, `## 0.2.0
// (unreleased)`, as the changelog said before one section held the series.
var changelogSeries = regexp.MustCompile(`^## 0\.2([. ]|$)`)

// changelogGoVersion is the line release-go-version.sh reads the Go from.
var changelogGoVersion = regexp.MustCompile(`^Built with (go1\.[0-9]+\.[0-9]+)\b`)

// changelogBuiltWith is the Go the changelog's 0.2 section names on its `Built with go1.N.P` line, or empty when it
// names none.
func changelogBuiltWith(contents string) string {
	inside := false
	for line := range strings.SplitSeq(contents, "\n") {
		if strings.HasPrefix(line, "## ") {
			inside = changelogSeries.MatchString(line)
			continue
		}
		if !inside {
			continue
		}
		if version := changelogGoVersion.FindStringSubmatch(line); version != nil {
			return version[1]
		}
	}
	return ""
}

// releaseJobRunner is the image release.yml's release job runs on, its `runs-on`, or empty when the file has no job
// named release or the job names none, so a workflow reshaped out from under this reads as a change, never as the same.
func releaseJobRunner(contents string) string {
	inside := false
	for line := range strings.SplitSeq(contents, "\n") {
		trimmed := strings.TrimSpace(line)
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent == 4 && strings.HasSuffix(trimmed, ":") {
			inside = trimmed == "release:"
			continue
		}
		if runner, found := strings.CutPrefix(trimmed, "runs-on:"); inside && found {
			return strings.TrimSpace(runner)
		}
	}
	return ""
}

// releaseTag is a release's tag, `v0.2.<N>`, N the highest pull request number merged at its cut (#bx51gh9). A
// prerelease's, a rehearsal's with a suffix, is no release, so it is never what the binaries are compared with.
var releaseTag = regexp.MustCompile(`^v0\.2\.([0-9]+)$`)

// releaseTagFormat is the `for-each-ref` format lastReleaseTag reads: the tag's name, its object and, for an annotated
// tag, the commit it peels to.
const releaseTagFormat = "%(refname:short) %(objectname) %(*objectname)"

// lastReleaseTag is the newest release tag of listed, lines in releaseTagFormat, by the number its name ends in, and
// the commit it names, or empty names when none is a release's.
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

// binariesChanged names, of releasedBinaries in their order, each whose inputs differ between released, the last
// release's commit, and head, both read in repository, with the first input that differs for each.
func binariesChanged(repository string, released string, head string) ([]string, []string) {
	changed, because := []string{}, []string{}
	for _, binary := range releasedBinaries {
		differs := pinsDiffer(repository, released, head, binary.pins)
		if differs == "" && binary.start != "" {
			differs = buildInputsDiffer(repository, released, head, binary.start, binary.also, binary.name, true)
		} else if differs == "" {
			differs = pathsDiffer(repository, released, head, binary.also, binary.name)
		}
		if differs != "" {
			changed = append(changed, binary.name)
			because = append(because, binary.name+" by "+differs)
		}
	}
	return changed, because
}

// pinsDiffer says the first of pins whose toolchain differs between two revisions, from and to, in repository, as
// `<what>, <from's> to <to's>`, or is empty when each names the same one. A file or a toolchain one revision doesn't
// name is said as none, and differs.
func pinsDiffer(repository string, from string, to string, pins []releasePin) string {
	for _, pin := range pins {
		named := [2]string{}
		for index, revision := range []string{from, to} {
			// Ignored: a revision whose tree holds no such file names no toolchain, which reads as none below.
			contents, _ := gitOutput(repository, "show", revision+":"+pin.file)
			named[index] = pin.read(contents)
		}
		if named[0] == "" || named[0] != named[1] {
			return fmt.Sprintf("%s, %s to %s (%s)", pin.what, noneOr(named[0]), noneOr(named[1]), pin.file)
		}
	}
	return ""
}

// noneOr is named, or `none` when it is empty.
func noneOr(named string) string {
	if named == "" {
		return "none"
	}
	return named
}

// pathsDiffer names the first of paths whose object differs between two revisions, from and to, in repository, or is
// empty when each is the same; what names the binary in a reason the trees couldn't be read for, which counts as
// differing.
func pathsDiffer(repository string, from string, to string, paths []string, what string) string {
	froms, fromError := readTreeListing(repository, from)
	tos, toError := readTreeListing(repository, to)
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

// binariesLine is the answer release.yml's gate reads, the last line on stdout: `binaries changed: <names>`, or
// `binaries unchanged`.
func binariesLine(changed []string) string {
	if len(changed) == 0 {
		return "binaries unchanged"
	}
	return "binaries changed: " + strings.Join(changed, ", ")
}

// binariesAnswer is binaries-changed's answer for the checkout at repository: what it compared with and why each binary
// changed, for stderr, and binariesLine, for stdout; or why it can't answer. A shallow checkout can't, since it may
// hold neither the release tag nor its commit, and would call every binary changed on every merge. With no release tag
// every binary is changed, since none was released.
func binariesAnswer(repository string) (string, string, error) {
	shallow, shallowError := gitOutput(repository, "rev-parse", "--is-shallow-repository")
	if shallowError != nil {
		return "", "", shallowError
	}
	if shallow != "false" {
		return "", "", fmt.Errorf(
			"the checkout at %s is shallow, so it may hold neither the last release's tag nor its "+
				"commit: check it out with its whole history and tags (actions/checkout's fetch-depth: 0)",
			repository,
		)
	}
	head, headError := gitOutput(repository, "rev-parse", "--verify", "HEAD^{commit}")
	if headError != nil {
		return "", "", headError
	}
	listed, listError := gitOutput(repository, "for-each-ref", "--format="+releaseTagFormat, "refs/tags/v0.2.*")
	if listError != nil {
		return "", "", listError
	}
	name, commit := lastReleaseTag(listed)
	if name == "" {
		every := []string{}
		for _, binary := range releasedBinaries {
			every = append(every, binary.name)
		}
		return "binaries compared with no release: no tag v0.2.N is here, so none was released", binariesLine(every),
			nil
	}
	changed, because := binariesChanged(repository, commit, head)
	said := "none of what they are built from differs"
	if len(because) > 0 {
		said = strings.Join(because, "; ")
	}
	return fmt.Sprintf("binaries at %s compared with %s (%s): %s", shortCommit(head), name, shortCommit(commit), said),
		binariesLine(changed), nil
}

// binariesChangedVerb runs binaries-changed in the working directory's checkout, taking no arguments, and returns its
// exit code: 0 with an answer, 1 when it has none, and 2 for a command line it refuses.
func binariesChangedVerb(arguments []string) int {
	if len(arguments) > 0 {
		fmt.Fprintf(streams.Errors, "cohere-dev: binaries-changed takes no arguments, and was given %q\n", arguments)
		return 2
	}
	said, line, answerError := binariesAnswer(".")
	if answerError != nil {
		fmt.Fprintf(streams.Errors, "cohere-dev: binaries-changed can't answer: %v\n", answerError)
		return 1
	}
	fmt.Fprintf(streams.Errors, "cohere-dev: %s\n", said)
	// What was said first is delivered first, so the answer is the last line of everything printed.
	streams.Show(streams.Errors)
	fmt.Fprintln(streams.Output, line)
	return 0
}
