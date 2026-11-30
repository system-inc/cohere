//go:build unix

package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// binariesFixtureFiles are a repository shaped as cohere's is for what its binaries are built from: command/cohere
// reaching internal/rules, which embeds its policy, beside cohere's profile; command/cohere-dispatch reaching
// internal/launch; TypeScript, whose shims cohere links; swift_language, which cohere-swift is built from; the
// changelog naming the Go, release.yml the Xcode; and documentation, which nothing is built from.
var binariesFixtureFiles = map[string]string{
	"go.mod": "module example.com/fixture\n\ngo 1.27\n",
	"go.sum": "",
	"command/cohere/main.go": "package main\n\nimport _ \"example.com/fixture/internal/rules\"\n\n" +
		"func main() {}\n",
	"command/cohere/default.pgo": "profile\n",
	"internal/rules/rules.go": "package rules\n\nimport _ \"embed\"\n\n//go:embed policy.json\n" +
		"var policy []byte\n",
	"internal/rules/policy.json":      "{}\n",
	"internal/rules/rules_test.go":    "package rules\n",
	"command/cohere-dispatch/main.go": "package main\n\nimport _ \"example.com/fixture/internal/launch\"\n\nfunc main() {}\n",
	"internal/launch/launch.go":       "package launch\n",
	"TypeScript/shims.txt":            "shims\n",
	"swift_language/Package.swift":    "// swift-tools-version: 6.2\n",
	"CHANGELOG.md": "# Changelog\n\n## 0.2\n\nBuilt with go1.27.4. A note.\n\n" +
		"## 0.1.1 (2026-11-03)\n\nBuilt with go1.27.1.\n",
	".github/workflows/release.yml": "jobs:\n    plan:\n        runs-on: ubuntu-latest\n" +
		"    release:\n        needs: plan\n        runs-on: macos-26\n",
	"documentation/readme.md": "# readme\n",
}

// commitBinariesFixture commits binariesFixtureFiles in fixture's repository, the release, and returns its commit.
func commitBinariesFixture(fixture *repositoryFixture) string {
	fixture.test.Helper()
	for name, contents := range binariesFixtureFiles {
		writeFixtureFile(fixture.test, filepath.Join(fixture.repository, name), contents)
	}
	fixture.git(fixture.repository, "add", ".")
	fixture.git(fixture.repository, "commit", "-q", "-m", fixtureSubject("the release"))
	return fixture.git(fixture.repository, "rev-parse", "HEAD")
}

// Each class of what a released binary is built from, changed since the release, names the binary it ships in, and a
// change to a test or to what nothing is built from names none (#5dzpmgm): a package cohere reaches, the policy it
// embeds, its profile, the module files, TypeScript's shims, the launcher's own package, swift_language for
// cohere-swift, the changelog's Go for both Go binaries and release.yml's Xcode for cohere-swift. Another section of
// the changelog, or another job's runner, is no toolchain a release is built with.
func TestEachClassOfABinarysInputsChangesIt(test *testing.T) {
	test.Parallel()
	for _, change := range []struct {
		name, file, from, to string
		want                 []string
	}{
		{name: "a package cohere reaches", file: "internal/rules/rules.go", want: []string{"cohere"}},
		{name: "the policy cohere embeds", file: "internal/rules/policy.json", want: []string{"cohere"}},
		{name: "cohere's profile", file: "command/cohere/default.pgo", want: []string{"cohere"}},
		{name: "the module files", file: "go.mod", want: []string{"cohere", "cohere-dispatch"}},
		{name: "TypeScript's shims", file: "TypeScript/shims.txt", want: []string{"cohere"}},
		{name: "the launcher's package", file: "internal/launch/launch.go", want: []string{"cohere-dispatch"}},
		{name: "swift_language", file: "swift_language/Package.swift", want: []string{"cohere-swift"}},
		{name: "the Go", file: "CHANGELOG.md", from: "go1.27.4", to: "go1.27.5",
			want: []string{"cohere", "cohere-dispatch"}},
		{name: "the Xcode", file: ".github/workflows/release.yml", from: "macos-26\n", to: "macos-27\n",
			want: []string{"cohere-swift"}},
		{name: "another changelog section", file: "CHANGELOG.md", from: "go1.27.1", to: "go1.27.2", want: []string{}},
		{name: "another job's runner", file: ".github/workflows/release.yml", from: "ubuntu-latest",
			to: "ubuntu-24.04", want: []string{}},
		{name: "a test", file: "internal/rules/rules_test.go", want: []string{}},
		{name: "documentation", file: "documentation/readme.md", want: []string{}},
	} {
		test.Run(change.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRepositoryFixture(test)
			released := commitBinariesFixture(fixture)
			contents := binariesFixtureFiles[change.file] + "// changed\n"
			if change.from != "" {
				contents = strings.Replace(binariesFixtureFiles[change.file], change.from, change.to, 1)
			}
			writeFixtureFile(test, filepath.Join(fixture.repository, change.file), contents)
			fixture.git(fixture.repository, "commit", "-q", "-am", fixtureSubject("change "+change.file))
			changed, because := binariesChanged(fixture.repository, released, "HEAD")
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

// The release compared with is the newest `v0.2.<N>` by its number, so v0.2.10 is newer than v0.2.9, an annotated
// tag's commit the one it peels to; a rehearsal's tag, a prerelease, and another minor's are never releases of 0.2.
func TestTheLastReleaseIsTheHighestNumberedTag(test *testing.T) {
	test.Parallel()
	listed := "v0.2.9 aaaa \n" +
		"v0.2.10 bbbb cccc\n" +
		"v0.2.11-rc1 dddd \n" +
		"v0.1.1 eeee \n" +
		"v0.2.x ffff \n"
	if name, commit := lastReleaseTag(listed); name != "v0.2.10" || commit != "cccc" {
		test.Errorf("the last release is %q at %q, want v0.2.10 at the commit it peels to, cccc", name, commit)
	}
	if name, commit := lastReleaseTag("v0.1.1 eeee \nv0.2.3-rc1 dddd \n"); name != "" || commit != "" {
		test.Errorf("with no release of 0.2 the last is %q at %q, want none", name, commit)
	}
}

// The changelog's Go is read from the 0.2 section alone, whether it is the series' one section or a release's
// heading in it, and a section naming none, or a release.yml whose release job names no runner, reads as none, so
// it is a change rather than the same.
func TestThePinsAreReadFromTheirOwnPlaces(test *testing.T) {
	test.Parallel()
	for contents, want := range map[string]string{
		"## 0.2\n\nBuilt with go1.27.4. More.\n":                         "go1.27.4",
		"## 0.2.0 (unreleased)\n\nBuilt with go1.27.4.\n":                "go1.27.4",
		"## 0.3\n\nBuilt with go1.28.0.\n## 0.2\n\nBuilt with go1.27.4.": "go1.27.4",
		"## 0.20\n\nBuilt with go1.27.4.\n":                              "",
		"## 0.2\n\nNo Go named.\n## 0.1.1\n\nBuilt with go1.27.1.\n":     "",
	} {
		if read := changelogBuiltWith(contents); read != want {
			test.Errorf("the changelog %q names %q, want %q", contents, read, want)
		}
	}
	for contents, want := range map[string]string{
		binariesFixtureFiles[".github/workflows/release.yml"]:    "macos-26",
		"jobs:\n    publish:\n        runs-on: macos-26\n":       "",
		"jobs:\n    release:\n        needs: plan\n    proof:\n": "",
	} {
		if read := releaseJobRunner(contents); read != want {
			test.Errorf("release.yml %q runs its release on %q, want %q", contents, read, want)
		}
	}
}

// binaries-changed answers for the checkout it runs in: compared with the newest release tag there, it names what
// changed since and why; with no release tag every binary is changed; and a shallow checkout, which may hold neither
// the tag nor its commit, gets no answer, so the workflow fails rather than releasing on every merge.
func TestBinariesChangedAnswersForItsCheckout(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	released := commitBinariesFixture(fixture)
	writeFixtureFile(test, filepath.Join(fixture.repository, "swift_language/Package.swift"),
		binariesFixtureFiles["swift_language/Package.swift"]+"// changed\n")
	fixture.git(fixture.repository, "commit", "-q", "-am", fixtureSubject("change swift_language"))
	said, line, answerError := binariesAnswer(fixture.repository)
	if answerError != nil || line != "binaries changed: cohere, cohere-dispatch, cohere-swift" ||
		!strings.Contains(said, "no tag v0.2.N") {
		test.Errorf("with no release tag the answer is %q, %q, %v", said, line, answerError)
	}
	fixture.git(fixture.repository, "tag", "-a", "-m", "0.2.4", "v0.2.4", released)
	fixture.git(fixture.repository, "tag", "v0.2.3", "HEAD")
	said, line, answerError = binariesAnswer(fixture.repository)
	if answerError != nil || line != "binaries changed: cohere-swift" ||
		!strings.HasSuffix(said, "compared with v0.2.4 ("+shortCommit(released)+"): cohere-swift by swift_language") {
		test.Errorf("compared with v0.2.4 the answer is %q, %q, %v", said, line, answerError)
	}
	fixture.git(fixture.repository, "tag", "v0.2.5", "HEAD")
	if _, line, answerError = binariesAnswer(fixture.repository); answerError != nil || line != "binaries unchanged" {
		test.Errorf("compared with a release at its own commit the answer is %q, %v", line, answerError)
	}
	shallow := filepath.Join(test.TempDir(), "shallow")
	fixture.git(test.TempDir(), "clone", "-q", "--depth", "1", "file://"+fixture.repository, shallow)
	if _, line, answerError = binariesAnswer(shallow); answerError == nil ||
		!strings.Contains(answerError.Error(), "fetch-depth: 0") {
		test.Errorf("a shallow checkout's answer is %q, %v, want a refusal naming fetch-depth", line, answerError)
	}
}
