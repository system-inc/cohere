//go:build unix

package main

import (
	"bufio"
	"bytes"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// binariesFixtureFiles are a repository shaped as cohere's is for what its binaries are built from: command/cohere
// reaching internal/rules, which embeds its policy, beside cohere's profile; command/cohere-dispatch reaching
// internal/launch; TypeScript, whose shims cohere links; swift_language, which cohere-swift is built from; and
// documentation, which nothing is built from.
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
	"documentation/readme.md":         "# readme\n",
}

// Each class of what a released binary is built from, changed since the release, names the binary it ships in, and a
// change to a test or to what nothing is built from names none (#5dzpmgm): a package cohere reaches, the policy it
// embeds, its profile, the module files, which pin go and what every Go binary links, TypeScript's shims, the
// launcher's own package, and swift_language for cohere-swift.
func TestEachClassOfABinarysInputsChangesIt(test *testing.T) {
	test.Parallel()
	for _, change := range []struct {
		file string
		want []string
	}{
		{file: "internal/rules/rules.go", want: []string{"cohere"}},
		{file: "internal/rules/policy.json", want: []string{"cohere"}},
		{file: "command/cohere/default.pgo", want: []string{"cohere"}},
		{file: "go.mod", want: []string{"cohere", "cohere-dispatch"}},
		{file: "TypeScript/shims.txt", want: []string{"cohere"}},
		{file: "internal/launch/launch.go", want: []string{"cohere-dispatch"}},
		{file: "swift_language/Package.swift", want: []string{"cohere-swift"}},
		{file: "internal/rules/rules_test.go", want: []string{}},
		{file: "documentation/readme.md", want: []string{}},
	} {
		test.Run(change.file, func(test *testing.T) {
			test.Parallel()
			fixture := newRepositoryFixture(test)
			released := commitBinariesFixture(fixture)
			writeFixtureFile(test, filepath.Join(fixture.repository, change.file),
				binariesFixtureFiles[change.file]+"// changed\n")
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

// commitBinariesFixture commits binariesFixtureFiles in fixture's repository, the release, and returns its commit.
func commitBinariesFixture(fixture *repositoryFixture) string {
	fixture.test.Helper()
	for name, contents := range binariesFixtureFiles {
		writeFixtureFile(fixture.test, filepath.Join(fixture.repository, name), contents)
	}
	fixture.git(fixture.repository, "add", ".")
	fixture.git(fixture.repository, "commit", "-q", "-m", fixtureSubject("the release"))
	return strings.TrimSpace(fixture.git(fixture.repository, "rev-parse", "HEAD"))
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

// The job says the line on the history Loom's runner laid: compared with the newest release tag there, it names what
// changed since; with no release tag every binary is changed, since none was released.
func TestTheJobSaysWhetherTheBinariesChangedSinceTheLastRelease(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	released := commitBinariesFixture(fixture)
	writeFixtureFile(test, filepath.Join(fixture.repository, "swift_language/Package.swift"),
		binariesFixtureFiles["swift_language/Package.swift"]+"// changed\n")
	fixture.git(fixture.repository, "commit", "-q", "-am", fixtureSubject("change swift_language"))
	merge := strings.TrimSpace(fixture.git(fixture.repository, "rev-parse", "HEAD"))
	history := test.TempDir()
	fixture.git(history, "clone", "-q", "--bare", fixture.repository, filepath.Join(history, "cohere.git"))
	said := func() string {
		var account bytes.Buffer
		job := &integrateJobRun{account: bufio.NewWriter(&account), history: history,
			repository: filepath.Join(history, "cohere.git"), merge: merge}
		job.sayBinaries()
		if flushError := job.account.Flush(); flushError != nil {
			test.Fatal(flushError)
		}
		return account.String()
	}
	if account := said(); !strings.Contains(account, integrateJobMarker+"binaries compared with no release") ||
		!strings.HasSuffix(account, integrateJobMarker+"binaries changed: cohere, cohere-dispatch, cohere-swift\n") {
		test.Errorf("with no release tag the account says:\n%s", account)
	}
	repository := filepath.Join(history, "cohere.git")
	fixture.git(repository, "tag", "-a", "-m", "0.2.4", "v0.2.4", released)
	fixture.git(repository, "tag", "v0.2.3", merge)
	if account := said(); !strings.Contains(account, integrateJobMarker+"binaries compared with v0.2.4 ("+
		shortCommit(released)+"): cohere-swift by swift_language\n") ||
		!strings.HasSuffix(account, integrateJobMarker+"binaries changed: cohere-swift\n") {
		test.Errorf("compared with v0.2.4 the account says:\n%s", account)
	}
}
