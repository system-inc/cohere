//go:build unix

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/git_tree"
	release "github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// binariesFixtureReleaseJob is the fixture's build jobs, as release.yml's are shaped: runner images and an environment
// the build reads, the gate that builds Linux's steward, each Mac package on a Mac, its signing, the rest on Ubuntu,
// the Intel Mac's steward, then the assembly.
const binariesFixtureReleaseJob = "    changed:\n        runs-on: ubuntu-latest\n" +
	"    build-mac:\n        needs: plan\n        runs-on: macos-26\n        env:\n" +
	"            SIGNING: yes\n" +
	"    sign-mac:\n        needs: [plan, build-mac]\n        runs-on: ubuntu-latest\n" +
	"    build-other:\n        needs: plan\n        runs-on: ubuntu-latest\n" +
	"    steward-darwin-x64:\n        needs: plan\n        runs-on: ubuntu-latest\n" +
	"    assemble:\n        needs: [plan, sign-mac, build-other]\n        runs-on: ubuntu-latest\n"

// binariesFixtureFiles are a repository shaped as cohere's is for what its binaries are built from: command/cohere
// reaching internal/rules, which embeds its policy, beside cohere's profile; internal/release/packaging, the driver
// building both, with steward's release verb that hands it its options beside the rest of steward, which ships
// nothing; command/cohere-dispatch, a launcher no release ships; swift_language, which
// cohere-swift is built from; `.gitmodules`; the changelog naming the Go, read by release-go-version.sh; release.yml's
// jobs; and documentation, which nothing is built from. TypeScript is a gitlink, written by commitBinariesFixture.
var binariesFixtureFiles = map[string]string{
	"go.mod": "module example.com/fixture\n\ngo 1.27\n",
	"go.sum": "",
	"command/cohere/main.go": "package main\n\nimport _ \"example.com/fixture/internal/rules\"\n\n" +
		"func main() {}\n",
	"command/cohere/default.pgo": "profile\n",
	"internal/rules/rules.go": "package rules\n\nimport _ \"embed\"\n\n//go:embed policy.json\n" +
		"var policy []byte\n",
	"internal/rules/policy.json":   "{}\n",
	"internal/rules/rules_test.go": "package rules\n",
	"command/steward/release.go":   "package main\n\nimport _ \"example.com/fixture/internal/release/packaging\"\n",
	"command/steward/main.go": "package main\n\nimport _ \"example.com/fixture/internal/steward_only\"\n\n" +
		"func main() {}\n",
	"internal/steward_only/steward_only.go":   "package steward_only\n",
	"internal/release/packaging/packaging.go": "package packaging\n",
	"command/cohere-dispatch/main.go": "package main\n\nimport _ \"example.com/fixture/internal/launch\"\n\n" +
		"func main() {}\n",
	"internal/launch/launch.go":             "package launch\n",
	"swift_language/Package.swift":          "// swift-tools-version: 6.2\n",
	".gitmodules":                           "[submodule \"TypeScript\"]\n\turl = https://example.com/TypeScript\n",
	".github/scripts/release-go-version.sh": "#!/bin/bash\n",
	releaseMacSigner:                        "#!/bin/bash\nsha256=a\n",
	releaseMacStaging:                       "#!/bin/bash\n",
	"CHANGELOG.md": "# Changelog\n\n## 0.2\n\nBuilt with go1.27.4. A note.\n\n" +
		"## 0.1.1 (2026-11-03)\n\nBuilt with go1.27.1.\n",
	".github/workflows/release.yml": "jobs:\n    plan:\n        runs-on: ubuntu-latest\n" + binariesFixtureReleaseJob +
		"    proof:\n        runs-on: ubuntu-latest\n",
	"LICENSE-MIT":                                 "MIT\n",
	"editors/vscode/package.json":                 "{}\n",
	"editors/vscode/.vscodeignore":                "# what the .vsix leaves out\n*.test.js\ntest-vscode/**\n",
	"editors/vscode/format.test.js":               "test\n",
	"editors/vscode/test-vscode/run.js":           "run\n",
	".github/scripts/package-vscode-extension.sh": "npx --yes @vscode/vsce@4.0.0 package\n",
	"documentation/readme.md":                     "# readme\n",
}

// binariesFixturePin and binariesFixtureMovedPin are TypeScript's gitlink at the release and moved.
const (
	binariesFixturePin      = "1111111111111111111111111111111111111111"
	binariesFixtureMovedPin = "2222222222222222222222222222222222222222"
)

// commitBinariesFixture commits binariesFixtureFiles in fixture's repository, with the compiler a gitlink at
// typescript_submodule.Path, the release, and returns its commit.
func commitBinariesFixture(fixture *repositoryFixture) string {
	fixture.test.Helper()
	for name, contents := range binariesFixtureFiles {
		writeFixtureFile(fixture.test, filepath.Join(fixture.repository, name), contents)
	}
	// Every file the release's own lists ship, so one listed there is in the fixture too (TestEachListedFileShips).
	for _, name := range slices.Concat(shippedSchemas(), release.LegalFileNames) {
		writeFixtureFile(fixture.test, filepath.Join(fixture.repository, name), name+"\n")
	}
	fixture.git(fixture.repository, "add", ".")
	fixture.git(fixture.repository, "update-index", "--add", "--cacheinfo", "160000,"+binariesFixturePin+","+
		typescript_submodule.Path)
	fixture.git(fixture.repository, "commit", "-q", "-m", fixtureSubject("the release"))
	return fixture.git(fixture.repository, "rev-parse", "HEAD")
}

// commitBinariesChange commits one change on top of released, commitBinariesFixture's commit, and returns the new
// commit: the entry at file is mode's object of contents, or the commit contents names for a gitlink. It is made from
// git's objects through an index in a folder of test's own, so it moves no branch and touches no checkout, and tests
// running at once can each make theirs in one repository: git writes an object whole under its name, whoever else is
// writing it. Like `git commit`, it refuses a change that changes nothing, which would read as one no binary is built
// from, and update-index without `--add` refuses a file the release doesn't hold.
func commitBinariesChange(test *testing.T, fixture *repositoryFixture, released string, file string,
	mode git_tree.Mode, contents string) string {
	test.Helper()
	// A slice of its own: tests running at once would write an append's last element over one another's.
	environment := slices.Concat(fixture.environment,
		[]string{"GIT_INDEX_FILE=" + filepath.Join(test.TempDir(), "index")})
	object := contents
	if mode != git_tree.ModeGitlink {
		object = fixtureGit(test, environment, fixture.repository, contents, "hash-object", "-w", "--stdin")
	}
	fixtureGit(test, environment, fixture.repository, "", "read-tree", released)
	fixtureGit(test, environment, fixture.repository, "", "update-index", "--cacheinfo",
		mode.String()+","+object+","+file)
	tree := fixtureGit(test, environment, fixture.repository, "", "write-tree")
	if tree == fixtureGit(test, environment, fixture.repository, "", "rev-parse", released+"^{tree}") {
		test.Fatalf("the change to %s leaves the release's tree as it was", file)
	}
	return fixtureGit(test, environment, fixture.repository, "", "commit-tree", tree, "-p", released, "-m",
		fixtureSubject("change "+file))
}

// Each class of what a released binary is built from, changed since the release, names the binary it ships in, and a
// change to a test or to what nothing shipped is built from names none (#5dzpmgm): a package cohere reaches, the
// policy it embeds, its profile, TypeScript's gitlink, `.gitmodules`, the changelog's Go and the script that reads it;
// the module files, the release driver's packages and steward's release verb, which build both; any line of
// release.yml's build jobs, its environment as well as its runner, and the scripts one signs with; and swift_language
// for cohere-swift. Another section of the changelog, another job of release.yml, the launcher no release ships and
// steward's other verbs are none of it.
func TestEachClassOfABinarysInputsChangesIt(test *testing.T) {
	test.Parallel()
	both := []string{"cohere", "cohere-swift"}
	every := []string{"cohere", "cohere-swift", "schemas", "notices", "vscode-extension"}
	// One repository, committed once, for every case: each adds a commit of its own that no other reads and compares
	// it with the release by name, and none moves a branch or changes the checkout, so they are safe to run at once.
	fixture := newRepositoryFixture(test)
	released := commitBinariesFixture(fixture)
	for _, change := range []struct {
		name, file, from, to string
		want                 []string
	}{
		{name: "a package cohere reaches", file: "internal/rules/rules.go", want: []string{"cohere"}},
		{name: "the policy cohere embeds", file: "internal/rules/policy.json", want: []string{"cohere"}},
		{name: "cohere's profile", file: "command/cohere/default.pgo", want: []string{"cohere"}},
		{name: "TypeScript's gitlink", file: typescript_submodule.Path, want: []string{"cohere"}},
		{name: "the submodules' file", file: ".gitmodules", want: []string{"cohere"}},
		{name: "the Go", file: "CHANGELOG.md", from: "go1.27.4", to: "go1.27.5", want: []string{"cohere"}},
		{name: "the script reading the Go", file: ".github/scripts/release-go-version.sh", want: []string{"cohere"}},
		{name: "the signer of a Mac package made on Linux", file: releaseMacSigner, from: "sha256=a", to: "sha256=b",
			want: both},
		{name: "the script staging one there", file: releaseMacStaging, want: both},
		{name: "the module files", file: "go.mod", want: both},
		{name: "the release driver's packages", file: "internal/release/packaging/packaging.go", want: both},
		{name: "steward's release verb", file: "command/steward/release.go", want: both},
		{name: "steward's other verbs", file: "command/steward/main.go", want: []string{}},
		{name: "a package only steward's other verbs reach", file: "internal/steward_only/steward_only.go",
			want: []string{}},
		{name: "the build jobs' environment", file: ".github/workflows/release.yml", from: "SIGNING: yes",
			to: "GOEXPERIMENT: x", want: every},
		{name: "the build jobs' runner", file: ".github/workflows/release.yml", from: "macos-26\n",
			to: "macos-27\n", want: every},
		{name: "swift_language", file: "swift_language/Package.swift", want: []string{"cohere-swift"}},
		{name: "the configuration type", file: "schema/CohereConfiguration.d.ts", want: []string{"schemas"}},
		{name: "a license", file: "LICENSE-MIT", want: []string{"notices"}},
		{name: "the VS Code extension", file: "editors/vscode/package.json", want: []string{"vscode-extension"}},
		{name: "the script packaging the extension", file: ".github/scripts/package-vscode-extension.sh",
			from: "vsce@4.0.0", to: "vsce@4.0.1", want: []string{"vscode-extension"}},
		{
			name: "what the extension leaves out",
			file: "editors/vscode/.vscodeignore",
			want: []string{"vscode-extension"},
		},
		{name: "an extension test the .vsix leaves out", file: "editors/vscode/format.test.js", want: []string{}},
		{name: "the extension's test host", file: "editors/vscode/test-vscode/run.js", want: []string{}},
		{name: "another changelog section", file: "CHANGELOG.md", from: "go1.27.1", to: "go1.27.2", want: []string{}},
		{name: "another job", file: ".github/workflows/release.yml", from: "ubuntu-latest", to: "ubuntu-24.04",
			want: []string{}},
		{name: "the launcher no release ships", file: "internal/launch/launch.go", want: []string{}},
		{name: "a test", file: "internal/rules/rules_test.go", want: []string{}},
		{name: "documentation", file: "documentation/readme.md", want: []string{}},
	} {
		test.Run(change.name, func(test *testing.T) {
			test.Parallel()
			mode, contents := git_tree.ModeRegular, binariesFixtureFiles[change.file]+"// changed\n"
			if change.file == typescript_submodule.Path {
				mode, contents = git_tree.ModeGitlink, binariesFixtureMovedPin
			} else if change.from != "" {
				contents = strings.Replace(binariesFixtureFiles[change.file], change.from, change.to, 1)
			}
			head := commitBinariesChange(test, fixture, released, change.file, mode, contents)
			changed, because := binariesChanged(fixture.repository, released, head)
			if !slices.Equal(changed, change.want) {
				test.Errorf("the binaries changed are %q (%q), want %q", changed, because, change.want)
			}
			if want := map[bool]string{true: "binaries unchanged", false: "binaries changed: " +
				strings.Join(change.want, ", ")}[len(change.want) == 0]; binariesLine(changed) != want {
				test.Errorf("the line is %q, want %q", binariesLine(changed), want)
			}
		})
	}
}

// A revision whose tree can't be read is never taken for one that changed nothing: every part is named, each with its
// reason. The release's tree handed in place of its commit holds every pin as the release has it, and is no commit to
// list, so the tree is the reason; a revision that names nothing holds no pin, so the first pin of each is.
func TestATreeThatCannotBeReadChangesEveryBinary(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	released := commitBinariesFixture(fixture)
	jobs := " by release.yml's build jobs (changed, build-mac, sign-mac, build-other, steward-darwin-x64, assemble) " +
		"(.github/workflows/release.yml)"
	unread := " is built from, which could not be read"
	for _, unreadable := range []struct {
		name, head string
		want       []string
	}{
		{name: "a tree in place of a commit", head: fixture.git(fixture.repository, "rev-parse", released+"^{tree}"),
			want: []string{"cohere by the tree cohere" + unread, "cohere-swift by the tree cohere-swift" + unread,
				"schemas by the tree schemas" + unread, "notices by the tree notices" + unread,
				"vscode-extension by the tree vscode-extension" + unread}},
		{name: "a revision that names nothing", head: strings.Repeat("3", 40),
			want: []string{"cohere by the Go it's built with, go1.27.4 to none (CHANGELOG.md)", "cohere-swift" + jobs,
				"schemas" + jobs, "notices" + jobs, "vscode-extension" + jobs}},
	} {
		changed, because := binariesChanged(fixture.repository, released, unreadable.head)
		if every := []string{"cohere", "cohere-swift", "schemas", "notices", "vscode-extension"}; !slices.Equal(changed,
			every) || !slices.Equal(because, unreadable.want) {
			test.Errorf("%s: the binaries changed are %q (%q), want %q (%q)", unreadable.name, changed, because, every,
				unreadable.want)
		}
	}
}

// Release tags are read newest first by number, so v0.2.10 is newer than v0.2.9, an annotated tag's commit the one
// it peels to; a rehearsal's tag, a prerelease, and another minor's are never releases of 0.2.
func TestReleaseTagsAreReadNewestFirst(test *testing.T) {
	test.Parallel()
	tags := releaseTags("v0.2.9 aaaa \nv0.2.10 bbbb cccc\nv0.2.11-rc1 dddd \nv0.1.1 eeee \nv0.2.x ffff \n")
	want := []listedTag{{name: "v0.2.10", number: 10, commit: "cccc"}, {name: "v0.2.9", number: 9, commit: "aaaa"}}
	if !slices.Equal(tags, want) {
		test.Errorf("the release tags are %+v, want %+v", tags, want)
	}
}

// The changelog's Go is read as release-go-version.sh reads it, under `## 0.2` alone, and release.yml's build jobs
// is its whole definition, up to the next job; each reads as none where it isn't there, and the job chooses its Xcode
// only by `xcode-select` or `DEVELOPER_DIR`.
func TestThePinsAreReadFromTheirOwnPlaces(test *testing.T) {
	test.Parallel()
	for contents, want := range map[string]string{
		"## 0.2\n\nBuilt with go1.27.4. More.\n":                         "go1.27.4",
		"## 0.3\n\nBuilt with go1.28.0.\n## 0.2\n\nBuilt with go1.27.4.": "go1.27.4",
		"## 0.2.0 (unreleased)\n\nBuilt with go1.27.4.\n":                "",
		"## 0.20\n\nBuilt with go1.27.4.\n":                              "",
		"## 0.2\n\nNo Go named.\n## 0.1.1\n\nBuilt with go1.27.1.\n":     "",
	} {
		if read := changelogBuiltWith(contents); read != want {
			test.Errorf("the changelog %q names %q, want %q", contents, read, want)
		}
	}
	if job := releaseJob(binariesFixtureFiles[".github/workflows/release.yml"]); job !=
		strings.TrimRight(binariesFixtureReleaseJob, "\n") {
		test.Errorf("release.yml's build jobs read %q, want the build jobs alone", job)
	}
	if job := releaseJob("jobs:\n    publish:\n        runs-on: macos-26\n"); job != "" {
		test.Errorf("a release.yml with no build jobs reads %q, want none", job)
	}
	// One of them missing is none at all, so a build job renamed or folded away refuses the answer.
	if job := releaseJob("jobs:\n    build-mac:\n        runs-on: macos-26\n    assemble:\n" +
		"        runs-on: ubuntu-latest\n"); job != "" {
		test.Errorf("a release.yml missing build-other reads %q, want none", job)
	}
	if releaseXcodeChosen(binariesFixtureReleaseJob) || !releaseXcodeChosen(binariesFixtureReleaseJob+
		"            DEVELOPER_DIR: /Applications/Xcode_26.1.app\n") {
		test.Error("the build jobs' Xcode choice is misread")
	}
	// A pin neither revision names is no pin shown the same.
	fixture := newRepositoryFixture(test)
	commitBinariesFixture(fixture)
	if differs := pinDiffers(fixture.repository, "HEAD", "HEAD", releasePin{file: "missing.txt", what: "a pin",
		read: func(string) string { return "" }}); differs == "" {
		test.Error("a pin no revision names reads as the same")
	}
}

// binaries-changed answers for the checkout it runs in: compared with the newest release tag in `HEAD`'s history, it
// names what changed since and why, passing over a tag on a commit the history never held; with no release every
// binary is changed; and it says when the Xcode isn't keyed. A shallow checkout, which may hold neither the tag nor its
// commit, and a `HEAD` whose build jobs are gone get no answer, so the workflow fails rather than skipping a release
// or cutting one on every merge. The verb exits 0, 1 or 2, its answer alone on stdout.
func TestBinariesChangedAnswersForItsCheckout(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	released := commitBinariesFixture(fixture)
	writeFixtureFile(test, filepath.Join(fixture.repository, "swift_language/Package.swift"),
		binariesFixtureFiles["swift_language/Package.swift"]+"// changed\n")
	// Each commit adds its file by name: `commit -a` would stage the gitlink, which has no checkout, as deleted.
	fixture.git(fixture.repository, "add", "swift_language/Package.swift")
	fixture.git(fixture.repository, "commit", "-q", "-m", fixtureSubject("change swift_language"))
	code, said, line := runBinariesChanged(fixture.repository, nil)
	if code != 0 ||
		line != "binaries changed: cohere, cohere-swift, schemas, notices, vscode-extension" ||
		!strings.Contains(said, "no tag v0.2.N") ||
		!strings.Contains(said, "cohere-swift's Xcode is the runner image's default") {
		test.Errorf("with no release tag the answer is %d, %q, %q", code, said, line)
	}
	fixture.git(fixture.repository, "tag", "-a", "-m", "0.2.4", "v0.2.4", released)
	fixture.git(fixture.repository, "tag", "v0.2.3", "HEAD")
	// A tag on a commit main never held, as a refused release's push leaves, is passed over.
	fixture.git(fixture.repository, "switch", "-q", "-c", "side", released)
	writeFixtureFile(test, filepath.Join(fixture.repository, "documentation/side.md"), "side\n")
	fixture.git(fixture.repository, "add", "documentation/side.md")
	fixture.git(fixture.repository, "commit", "-q", "-m", fixtureSubject("a side commit"))
	fixture.git(fixture.repository, "tag", "v0.2.9", "HEAD")
	fixture.git(fixture.repository, "switch", "-q", "main")
	code, said, line = runBinariesChanged(fixture.repository, nil)
	if code != 0 || line != "binaries changed: cohere-swift" || !strings.Contains(said, "compared with v0.2.4 ("+
		shortCommit(released)+"): cohere-swift by swift_language") ||
		!strings.Contains(said, "v0.2.9 is on no commit of HEAD's history") {
		test.Errorf("compared with v0.2.4 the answer is %d, %q, %q", code, said, line)
	}
	fixture.git(fixture.repository, "tag", "v0.2.5", "HEAD")
	if code, _, line = runBinariesChanged(fixture.repository, nil); code != 0 || line != "binaries unchanged" {
		test.Errorf("compared with a release at its own commit the answer is %d, %q", code, line)
	}
	if code, said, line = runBinariesChanged(fixture.repository, []string{"--all"}); code != 2 || line != "" ||
		!strings.Contains(said, "takes no arguments") {
		test.Errorf("handed an argument it answers %d, %q, %q", code, said, line)
	}
	shallow := filepath.Join(test.TempDir(), "shallow")
	fixture.git(test.TempDir(), "clone", "-q", "--depth", "1", "file://"+fixture.repository, shallow)
	if code, said, line = runBinariesChanged(shallow, nil); code != 1 || line != "" ||
		!strings.Contains(said, "fetch-depth: 0") {
		test.Errorf("a shallow checkout answers %d, %q, %q, want a refusal naming fetch-depth", code, said, line)
	}
	writeFixtureFile(test, filepath.Join(fixture.repository, ".github/workflows/release.yml"),
		"jobs:\n  release:\n    runs-on: macos-26\n")
	fixture.git(fixture.repository, "add", ".github/workflows/release.yml")
	fixture.git(fixture.repository, "commit", "-q", "-m", fixtureSubject("reindent release.yml"))
	if code, said, line = runBinariesChanged(fixture.repository, nil); code != 1 || line != "" ||
		!strings.Contains(said, "doesn't name release.yml's build jobs") {
		test.Errorf("a HEAD whose build jobs can't be read answers %d, %q, %q", code, said, line)
	}
}

// Every path a released part is compared by is one this repository holds, so a path spelled wrong, which would never
// change and read as the same forever, fails here instead. The test runs in command/steward, two directories below
// the repository's root.
func TestEveryPathAReleasedPartIsComparedByIsHere(test *testing.T) {
	test.Parallel()
	for _, binary := range releasedBinaries {
		shipped := []string{}
		if binary.shipped != "" {
			shipped = []string{binary.shipped, binary.shipped + "/" + binary.shippedIgnore}
		}
		for _, entryPath := range slices.Concat(binary.starts, binary.also, shipped) {
			if _, statError := os.Stat(filepath.Join("..", "..", entryPath)); statError != nil {
				test.Errorf("%s is compared by %s, which this repository doesn't hold: %v", binary.name, entryPath,
					statError)
			}
		}
		for _, pin := range binary.pins {
			if _, statError := os.Stat(filepath.Join("..", "..", pin.file)); statError != nil {
				test.Errorf("%s is pinned by %s, which this repository doesn't hold: %v", binary.name, pin.file,
					statError)
			}
		}
	}
}

// Each file the release's own lists ship, the configuration type (shippedSchemas) and the
// licenses and notices (LegalFileNames), changed alone, names its part, so a file dropped from the comparison, or one
// added to a list, can't ship uncompared.
func TestEachListedFileShipsItsPart(test *testing.T) {
	test.Parallel()
	for part, names := range map[string][]string{"schemas": shippedSchemas(), "notices": release.LegalFileNames} {
		for _, name := range names {
			test.Run(name, func(test *testing.T) {
				test.Parallel()
				fixture := newRepositoryFixture(test)
				released := commitBinariesFixture(fixture)
				writeFixtureFile(test, filepath.Join(fixture.repository, name), name+" changed\n")
				fixture.git(fixture.repository, "add", name)
				fixture.git(fixture.repository, "commit", "-q", "-m", fixtureSubject("change "+name))
				if changed, because := binariesChanged(fixture.repository, released, "HEAD"); !slices.Equal(changed,
					[]string{part}) {
					test.Errorf("changing %s changes %q (%q), want %s alone", name, changed, because, part)
				}
			})
		}
	}
}
