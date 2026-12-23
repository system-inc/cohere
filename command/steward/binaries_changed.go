package main

import (
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/system-inc/cohere/internal/command_line/streams"
	release "github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// steward binaries-changed: whether the binaries a release ships changed since the last release (#5dzpmgm, Kirk's
// design on #4dhh2hn), so release.yml's first job releases only when they did, and a release means one thing to a
// user, different bits. It runs on a GitHub runner in a checkout with the whole history and its tags, needs no pool
// and no Loom, and compares what each binary is built from at the checkout's `HEAD` against the newest release tag in
// `HEAD`'s history, as the measurement's skip is told (#107): from git alone, never by built bytes, since the Swift
// builds aren't byte for byte the same twice. On an answer it exits 0, its last line on stdout `binaries changed:
// <names>` or `binaries unchanged`, after a line on stderr saying what it compared with and why each changed. An input
// it can't read at a release counts as changed, since only a binary shown the same is not. What it can't answer at all,
// a shallow checkout, a git it can't read, or a pin `HEAD` itself doesn't name, exits 1, and the workflow fails rather
// than skipping a release or cutting one on every merge.

// releasedBinary is a part a release ships, a binary or another part users install, and what it is built from: starts,
// the Go commands that build it, whose
// packages in our own modules are reached through their imports and compared by what a build of each reads, embedded
// policy and data and default.pgo among them, with the module and workspace files that pin what they link from outside
// (buildInputsDiffer); also, paths compared whole; and pins, what builds it as a file in the tree names it.
type releasedBinary struct {
	name   string
	starts []string
	also   []string
	pins   []releasePin
	// shipped is a directory whose files ship but those its ignore file, shippedIgnore inside it, leaves out, each
	// file compared on its own (shippedDiffer), so a test the package never carries changes nothing it ships.
	shipped       string
	shippedIgnore string
}

// releasePin is a part of what builds a release, read from file at a revision by read: what names it, or empty where
// the file names none, which counts as a change at a release and refuses the answer at `HEAD`.
type releasePin struct {
	file string
	what string
	read func(contents string) string
}

// releaseGoPin is the Go a release is built with: the `Built with go1.N.P` line of the changelog's section for the
// 0.2 series, one section for the series (system_cohere's ruling on #xf57an5), which release.yml installs through
// release-go-version.sh, itself compared whole.
var releaseGoPin = releasePin{file: "CHANGELOG.md", what: "the Go it's built with", read: changelogBuiltWith}

// releaseBuildJobs are the release.yml jobs that make what a release ships (#4arwt2s): each Mac package on a Mac of
// its own, or on Linux around the cohere-swift that Mac built (#hhxxbsy); the Linux and Windows packages on Ubuntu; and
// the assembly of the checksums, the dispatcher and the extension from them; and the two that build the steward those
// run (#dypwb4p), the gate's for Linux and the Intel Mac's, since how a steward is compiled can change what it stages.
var releaseBuildJobs = []string{"changed", "build-mac", "sign-mac", "build-other", "steward-darwin-x64", "assemble"}

// releaseJobPin is release.yml's build jobs, each one's whole definition: the runner images whose Xcode builds
// cohere-swift, their environments, whose `GOFLAGS` or `GOEXPERIMENT` would change the bits, and every step that
// builds, signs, stages or assembles them (the Go Square's must on #401).
var releaseJobPin = releasePin{file: ".github/workflows/release.yml",
	what: "release.yml's build jobs (" + strings.Join(releaseBuildJobs, ", ") + ")", read: releaseJob}

// releaseDriver is what builds every binary a release ships: the packages `steward release` stages them with, whose
// options shape them, and releaseVerbFile, the verb's own steps and flags (#dypwb4p). Not the rest of command/steward,
// which ships nothing, so a change to steward's other verbs releases nothing.
const releaseDriver = "internal/release/packaging"

// releaseVerbFile is `steward release`'s declaration, compared whole: the stages and flags it hands releaseDriver.
const releaseVerbFile = "command/steward/release.go"

// releaseMacSigner and releaseMacStaging are the scripts the sign-mac job makes a Mac package with, each compared whole:
// the signer it fetches, by its sha256, and what it stages and signs a package from.
const (
	releaseMacSigner  = ".github/scripts/fetch-rcodesign.sh"
	releaseMacStaging = ".github/scripts/stage-mac-on-linux.sh"
)

// releasedBinaries are the binaries a release ships, in the order the answer names them: cohere, which links
// TypeScript's shims through the workspace and stamps the compiler's upstream from `.gitmodules`; and cohere-swift,
// built by SwiftPM from swift_language, whose Package.swift names its Swift tools and whose Package.resolved pins what
// it links. cohere-dispatch is a dev checkout's launcher, and no release ships it. A release follows what users
// install, not only binaries (system_cohere's ruling on #5dzpmgm), so the parts after them ship on their own too, each
// naming itself on the answer, and each made by the build jobs: the configuration type the dispatcher package carries
// and the licenses and notices every package carries, read from the lists the release copies them by, so one added
// there is compared here; and the VS Code extension, its sources but what its `.vscodeignore` leaves out, and the
// script that packages it, which names the packager's version and writes what the .vsix carries beside them.
var releasedBinaries = []releasedBinary{
	{name: "cohere", starts: []string{"command/cohere", releaseDriver},
		also: []string{
			typescript_submodule.Path,
			".gitmodules",
			".github/scripts/release-go-version.sh",
			releaseMacSigner,
			releaseMacStaging,
			releaseVerbFile,
		},
		pins: []releasePin{releaseGoPin, releaseJobPin}},
	{name: "cohere-swift", starts: []string{releaseDriver}, also: []string{"swift_language", releaseMacSigner,
		releaseMacStaging, releaseVerbFile},
		pins: []releasePin{releaseJobPin}},
	{name: "schemas", also: shippedSchemas(), pins: []releasePin{releaseJobPin}},
	{name: "notices", also: release.LegalFileNames, pins: []releasePin{releaseJobPin}},
	{name: "vscode-extension", also: []string{".github/scripts/package-vscode-extension.sh"},
		pins: []releasePin{releaseJobPin}, shipped: "editors/vscode", shippedIgnore: ".vscodeignore"},
}

// shippedSchemas are the generated files the dispatcher package ships: the configuration type a project's Cohere.ts
// imports, by its path in the repository.
func shippedSchemas() []string {
	return []string{release.SchemaDirectoryName + "/" + release.CohereConfigurationTypesFileName}
}

// changelogSeries is the heading release-go-version.sh reads the 0.2 series' Go under, `## 0.2` alone.
const changelogSeries = "## 0.2"

// changelogGoVersion is the line release-go-version.sh reads the Go from.
var changelogGoVersion = regexp.MustCompile(`^Built with (go1\.[0-9]+\.[0-9]+)([^0-9].*)?$`)

// changelogBuiltWith is the Go the changelog's 0.2 section names on its `Built with go1.N.P` line, read as
// release-go-version.sh reads it, or empty when it names none.
func changelogBuiltWith(contents string) string {
	inside := false
	for line := range strings.SplitSeq(contents, "\n") {
		if strings.HasPrefix(line, "## ") {
			inside = line == changelogSeries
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

// releaseJob is release.yml's build jobs, releaseBuildJobs, each one's every line from its key to the next job's, in
// the file's order, or empty when the file lacks any of them, so a workflow reshaped out from under this refuses the
// answer rather than reading as the same.
func releaseJob(contents string) string {
	jobs, inside := []string{}, false
	found := map[string]bool{}
	for line := range strings.SplitSeq(contents, "\n") {
		trimmed := strings.TrimSpace(line)
		if indent := len(line) - len(strings.TrimLeft(line, " ")); indent == 4 && strings.HasSuffix(trimmed, ":") {
			name := strings.TrimSuffix(trimmed, ":")
			inside = slices.Contains(releaseBuildJobs, name)
			if inside {
				found[name] = true
			}
		}
		if inside {
			jobs = append(jobs, line)
		}
	}
	if len(found) != len(releaseBuildJobs) {
		return ""
	}
	return strings.TrimRight(strings.Join(jobs, "\n"), "\n ")
}

// releaseXcodeChosen says whether the build jobs choose their Xcode themselves, by `xcode-select` or `DEVELOPER_DIR`.
// One that doesn't builds on the runner image's default, which GitHub may move under the same image name, so the answer
// says that its Swift isn't keyed.
func releaseXcodeChosen(job string) bool {
	return strings.Contains(job, "xcode-select") || strings.Contains(job, "DEVELOPER_DIR")
}

// releaseTag is a release's tag, `v0.2.<N>`, N picked by release-version.sh at its cut (#bx51gh9, #bk1rvy9). A
// prerelease's, a rehearsal's with a suffix, is no release, so it is never what the binaries are compared with.
var releaseTag = regexp.MustCompile(`^v0\.2\.([0-9]+)$`)

// releaseTagFormat is the `for-each-ref` format releaseTags reads: the tag's name, its object and, for an annotated
// tag, the commit it peels to.
const releaseTagFormat = "%(refname:short) %(objectname) %(*objectname)"

// listedTag is a release tag, its name, the number it ends in and the commit it names.
type listedTag struct {
	name   string
	number int
	commit string
}

// releaseTags are listed's release tags, lines in releaseTagFormat, newest first by the number each name ends in.
func releaseTags(listed string) []listedTag {
	tags := []listedTag{}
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
		if parseError != nil {
			continue
		}
		// An annotated tag's peeled commit, the line's third field, is the commit it names; a lightweight tag names
		// its commit as its own object.
		tags = append(tags, listedTag{name: fields[0], number: number, commit: fields[len(fields)-1]})
	}
	slices.SortFunc(tags, func(first listedTag, second listedTag) int { return second.number - first.number })
	return tags
}

// lastRelease is the newest of tags whose commit `HEAD`'s history holds, in repository, and what it passed over: a tag
// on a commit main never held, as a pushed tag the release refused leaves, is no release of this history, so the
// merges since the last real one still ship (the Go Square's must on #401). A tag is pushed only once its release
// has published (cfbbc3c91), so one in the history is a release that happened.
func lastRelease(repository string, tags []listedTag) (listedTag, []string, error) {
	passed := []string{}
	for _, tag := range tags {
		_, ancestorError := gitOutput(repository, "merge-base", "--is-ancestor", tag.commit, "HEAD")
		if ancestorError == nil {
			return tag, passed, nil
		}
		// Exit 1 is git's no; anything else is a git that couldn't say.
		var exited *exec.ExitError
		if !errors.As(ancestorError, &exited) || exited.ExitCode() != 1 {
			return listedTag{}, nil, ancestorError
		}
		passed = append(passed, tag.name+" is on no commit of HEAD's history")
	}
	return listedTag{}, passed, nil
}

// binariesChanged names, of releasedBinaries in their order, each whose inputs differ between released, the last
// release's commit, and head, both read in repository, with the first input that differs for each.
func binariesChanged(repository string, released string, head string) ([]string, []string) {
	changed, because := []string{}, []string{}
	for _, binary := range releasedBinaries {
		differs := pinsDiffer(repository, released, head, binary.pins)
		for _, start := range binary.starts {
			if differs == "" {
				differs = buildInputsDiffer(repository, released, head, start, binary.also, binary.name, true)
			}
		}
		if differs == "" {
			differs = pathsDiffer(repository, released, head, binary.also, binary.name)
		}
		if differs == "" && binary.shipped != "" {
			differs = shippedDiffer(repository, released, head, binary.shipped, binary.shippedIgnore, binary.name)
		}
		if differs != "" {
			changed = append(changed, binary.name)
			because = append(because, binary.name+" by "+differs)
		}
	}
	return changed, because
}

// pinRead is what pin names at revision in repository, empty where its file or the file's pin is missing.
func pinRead(repository string, revision string, pin releasePin) string {
	// Ignored: a revision whose tree holds no such file names nothing, which reads as none.
	contents, _ := gitOutput(repository, "show", revision+":"+pin.file)
	return pin.read(contents)
}

// pinsDiffer says the first of pins that differs between two revisions, from and to, in repository, as `<what>
// (<file>)`, with the Go named from and to, or is empty when each is the same. A pin the release didn't name differs.
func pinsDiffer(repository string, from string, to string, pins []releasePin) string {
	for _, pin := range pins {
		released, now := pinRead(repository, from, pin), pinRead(repository, to, pin)
		if released != "" && released == now {
			continue
		}
		if pin.file == releaseGoPin.file {
			return fmt.Sprintf("%s, %s to %s (%s)", pin.what, noneOr(released), noneOr(now), pin.file)
		}
		return fmt.Sprintf("%s (%s)", pin.what, pin.file)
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

// shippedDiffer names the first file of directory that ships whose object differs between two revisions, from and
// to, in repository, or a file that ships at one and not the other, or is empty when every one is the same. What
// ships is each file of directory but those its ignore file, read at that revision, leaves out (ignoredWhenShipped).
// what names the part in a reason the trees couldn't be read for, which counts as differing.
func shippedDiffer(repository string, from string, to string, directory string, ignore string, what string) string {
	shipped := [2]map[string]string{}
	for index, revision := range []string{from, to} {
		listing, listError := readTreeListing(repository, revision)
		if listError != nil {
			return "the tree " + what + " is built from, which could not be read"
		}
		// Ignored: a revision with no ignore file ships every file, which is what its absence means.
		rules, _ := gitOutput(repository, "show", revision+":"+directory+"/"+ignore)
		shipped[index] = map[string]string{}
		for entryPath, object := range listing.objects {
			name, inside := strings.CutPrefix(entryPath, directory+"/")
			if !inside || listing.holdsBelow(entryPath) || ignoredWhenShipped(name, rules) {
				continue
			}
			shipped[index][name] = object
		}
	}
	names := slices.Sorted(maps.Keys(shipped[0]))
	for name := range shipped[1] {
		if _, before := shipped[0][name]; !before {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		if shipped[0][name] != shipped[1][name] {
			return directory + "/" + name
		}
	}
	return ""
}

// ignoredWhenShipped says whether rules, an ignore file's lines as vsce reads them, leave out name, a path inside the
// directory they govern. It reads the two shapes the extension's `.vscodeignore` uses, a name's suffix (`*.test.js`)
// and a directory whole (`test-vscode/**`); any other pattern leaves nothing out, so a rule it can't read compares
// more, never less.
func ignoredWhenShipped(name string, rules string) bool {
	for line := range strings.SplitSeq(rules, "\n") {
		rule := strings.TrimSpace(line)
		switch {
		case rule == "" || strings.HasPrefix(rule, "#"):
			continue
		case strings.HasSuffix(rule, "/**") && !strings.ContainsAny(strings.TrimSuffix(rule, "/**"), "*?[!"):
			if strings.HasPrefix(name, strings.TrimSuffix(rule, "**")) {
				return true
			}
		case strings.HasPrefix(rule, "*") && !strings.ContainsAny(rule[1:], "*?[/!"):
			if strings.HasSuffix(path.Base(name), rule[1:]) {
				return true
			}
		}
	}
	return false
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
// hold neither the release tag nor its commit, and nor can a `HEAD` that names no pin, since a release built from it
// can't be built. With no release in `HEAD`'s history every binary is changed, since none was released.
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
	for _, pin := range []releasePin{releaseGoPin, releaseJobPin} {
		if pinRead(repository, head, pin) == "" {
			return "", "", fmt.Errorf("%s at %s doesn't name %s, read as the release reads it, so no release could "+
				"be built from it", pin.file, shortCommit(head), pin.what)
		}
	}
	notes := []string{}
	if !releaseXcodeChosen(pinRead(repository, head, releaseJobPin)) {
		notes = append(notes, "cohere-swift's Xcode is the runner image's default, which no file in git names, so a "+
			"new Xcode under the same image isn't seen")
	}
	listed, listError := gitOutput(repository, "for-each-ref", "--format="+releaseTagFormat, "refs/tags/v0.2.*")
	if listError != nil {
		return "", "", listError
	}
	release, passed, releaseError := lastRelease(repository, releaseTags(listed))
	if releaseError != nil {
		return "", "", releaseError
	}
	notes = append(passed, notes...)
	if release.name == "" {
		every := []string{}
		for _, binary := range releasedBinaries {
			every = append(every, binary.name)
		}
		return withNotes("binaries compared with no release: no tag v0.2.N is in HEAD's history, so none was "+
			"released", notes), binariesLine(every), nil
	}
	changed, because := binariesChanged(repository, release.commit, head)
	said := "none of what they are built from differs"
	if len(because) > 0 {
		said = strings.Join(because, "; ")
	}
	return withNotes(fmt.Sprintf("binaries at %s compared with %s (%s): %s", shortCommit(head), release.name,
		shortCommit(release.commit), said), notes), binariesLine(changed), nil
}

// withNotes is said with each of notes after it, as a sentence of its own.
func withNotes(said string, notes []string) string {
	return strings.Join(append([]string{said}, notes...), ". ")
}

// runBinariesChanged is binaries-changed in the checkout at directory, handed arguments: its exit code, 0 with an
// answer, 1 when it has none and 2 for a command line it refuses; what it says on stderr; and the answer for stdout,
// empty with none.
func runBinariesChanged(directory string, arguments []string) (int, string, string) {
	if len(arguments) > 0 {
		return 2, fmt.Sprintf("steward: binaries-changed takes no arguments, and was given %q", arguments), ""
	}
	said, line, answerError := binariesAnswer(directory)
	if answerError != nil {
		return 1, fmt.Sprintf("steward: binaries-changed can't answer: %v", answerError), ""
	}
	return 0, "steward: " + said, line
}

// binariesChangedVerb runs binaries-changed in the working directory's checkout and returns its exit code.
func binariesChangedVerb(arguments []string) int {
	code, said, line := runBinariesChanged(".", arguments)
	fmt.Fprintln(streams.Errors, said)
	if line != "" {
		// What was said first is delivered first, so the answer is the last line of everything printed.
		streams.Show(streams.Errors)
		fmt.Fprintln(streams.Output, line)
	}
	return code
}
