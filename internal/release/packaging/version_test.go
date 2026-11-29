package release

import (
	"runtime/debug"
	"strings"
	"testing"
)

// The defect these guard is a label that outlives what it describes. The vendored compiler moved
// from `microsoft/typescript-go`, which is archived, to `microsoft/TypeScript`, and a `--version`
// line that still said "typescript-go" would have kept printing a commit against a repository it
// does not exist in. That is a true fact wearing a wrong name: the reader checks the hash, finds it
// well-formed, and has no way to learn it resolves nowhere.

func TestVersionNamesTheRepositoryAlongsideTheCommit(test *testing.T) {
	test.Parallel()

	provenance := Provenance{
		Version:          "1.2.3",
		CompilerCommit:   "d6c4afddb2c55f4a9dea7b59293a99a8fdea1799",
		CompilerUpstream: "microsoft/TypeScript",
		GoToolchain:      "go1.27.0",
		Platform:         "darwin/arm64",
	}

	rendered := provenance.String()

	// A commit hash is not lookup-able without the repository it lives in, and two pins from either
	// side of the migration are both forty hex characters.
	if !strings.Contains(rendered, "microsoft/TypeScript@d6c4afddb2c55f4a9dea7b59293a99a8fdea1799") {
		test.Errorf("the compiler line does not pair the repository with the commit:\n%s", rendered)
	}

	// The old label must not survive anywhere, because it is now false rather than merely stale.
	if strings.Contains(rendered, "typescript-go") {
		test.Errorf("the output still says typescript-go, which is the archived upstream:\n%s", rendered)
	}
}

func TestVersionDegradesToTheBareCommitWhenTheUpstreamIsUnknown(test *testing.T) {
	test.Parallel()

	// A submodule with no configured origin still yields the commit, which is the fact a bug report
	// needs most. What it must not do is print a dangling "@" or invent a repository.
	for _, upstream := range []string{"", "unknown"} {
		provenance := Provenance{
			Version:          "1.2.3",
			CompilerCommit:   "abc123",
			CompilerUpstream: upstream,
			GoToolchain:      "go1.27.0",
			Platform:         "darwin/arm64",
		}

		rendered := provenance.String()
		if strings.Contains(rendered, "@") {
			test.Errorf("upstream %q produced a dangling separator:\n%s", upstream, rendered)
		}
		if !strings.Contains(rendered, "abc123") {
			test.Errorf("upstream %q lost the commit entirely:\n%s", upstream, rendered)
		}
	}
}

func TestVersionSaysWhenItIsALocalBuild(test *testing.T) {
	test.Parallel()

	// An unstamped build's version number identifies nothing, and a reader who treats "dev" as a
	// release would go looking for rules that were never published.
	local := Provenance{Version: "dev", CompilerCommit: "unknown", GoToolchain: "go1.27.0", Platform: "darwin/arm64"}
	if !local.IsDevelopment() {
		test.Fatalf("a dev build did not identify as one")
	}
	if !strings.Contains(local.String(), "local build") {
		test.Errorf("a dev build does not say so:\n%s", local.String())
	}

	released := Provenance{
		Version:        "1.2.3",
		CompilerCommit: "abc123",
		GoToolchain:    "go1.27.0",
		Platform:       "darwin/arm64",
	}
	if released.IsDevelopment() {
		test.Fatalf("a released build identified as development")
	}
	if strings.Contains(released.String(), "local build") {
		test.Errorf("a released build claims to be local:\n%s", released.String())
	}
}

func TestVersionSaysWhenTheBuildTreeWasDirty(test *testing.T) {
	test.Parallel()

	// A version number identifies what was released. It cannot say whether the release is
	// reproducible, and in a worktree several members edit at once those come apart constantly: a
	// release staged mid-flight embeds someone's uncommitted work, ships, and reports a version that
	// no commit produces.
	dirty := Provenance{
		Version:            "1.2.3",
		CompilerCommit:     "abc123",
		CompilerUpstream:   "microsoft/TypeScript",
		GoToolchain:        "go1.27.0",
		SourceTreeModified: true,
		Platform:           "darwin/arm64",
	}
	if !strings.Contains(dirty.String(), "uncommitted changes") {
		test.Errorf("a binary built from a dirty tree does not say so:\n%s", dirty.String())
	}

	// And the ordinary case stays quiet. A line asserting "clean" on every release is noise that
	// hides the one time it matters.
	clean := dirty
	clean.SourceTreeModified = false
	if strings.Contains(clean.String(), "uncommitted") {
		test.Errorf("a clean build carries a dirty-tree warning:\n%s", clean.String())
	}
}

func TestCompilerUpstreamNormalizesBothUrlShapes(test *testing.T) {
	test.Parallel()

	// git accepts ssh and https remotes, and a build machine's choice of clone should not change
	// what a release reports. Otherwise two reports of the same pin look different, and a reader
	// comparing them sees a discrepancy that is not one.
	cases := map[string]string{
		"git@github.com:microsoft/TypeScript.git":     "microsoft/TypeScript",
		"https://github.com/microsoft/TypeScript.git": "microsoft/TypeScript",
		"https://github.com/microsoft/TypeScript":     "microsoft/TypeScript",
		"git@github.com:microsoft/typescript-go.git":  "microsoft/typescript-go",
	}
	for remote, expected := range cases {
		if got := NormalizeUpstream(remote); got != expected {
			test.Errorf("%s normalized to %q, wanted %q", remote, got, expected)
		}
	}

	// Anything that is not a recognizable owner/name pair degrades rather than inventing a label.
	//
	// `https://github.com/` is the case a length check alone gets wrong, and it was wrong here: its
	// segments are ["https:", "", "github.com", ""], four of them, so a guard on count passes and
	// the last two join to "/github.com". That is not a repository, and `--version` printed it as
	// though it were one. Both halves have to be non-empty, not merely present.
	for _, unusable := range []string{"", "   ", "not-a-url", "https://github.com/", "https://github.com", "/"} {
		if got := NormalizeUpstream(unusable); got != "unknown" {
			test.Errorf("%q normalized to %q rather than unknown", unusable, got)
		}
	}

	// Shapes git accepts that are not the two obvious ones. A scheme-prefixed ssh url and a plain
	// local path both reach this function on a real machine, and neither should degrade.
	for url, expected := range map[string]string{
		"ssh://git@github.com/microsoft/TypeScript.git": "microsoft/TypeScript",
		// Not a machine path: a local path NormalizeUpstream trims, read by no test.
		"/Users/someone/local/prettier": "local/prettier",
	} {
		if got := NormalizeUpstream(url); got != expected {
			test.Errorf("%s normalized to %q, wanted %q", url, got, expected)
		}
	}
}

/*
 * The binary names the commit it was built from, on its own line.
 *
 * `Version` reads "dev" for every local build, which says nothing about which rules the binary
 * holds. Every measurement taken with it is reproducible only if it can name its own vintage, and
 * two numbers taken from binaries at different commits look exactly like a contradiction: that
 * happened today between me and `@system`, where 287 and 217 were both true and three graph repairs
 * had landed in between.
 *
 * The revision was already in the binary. Go's linker stamps `vcs.revision` on any build inside a
 * version-controlled tree, and `resolveCompilerCommit` was already reading it. It surfaced only
 * inside the compiler line's fallback text, under a label a reader asking "which cohere is this"
 * would not look at.
 *
 * The empty case is the load-bearing half. A build outside a repository, or with `-buildvcs=false`,
 * carries no stamp, and printing "unknown" there would read as a lost stamp rather than a build
 * that never had one. Absent evidence is not evidence.
 */
func TestVersionNamesItsOwnCommit(test *testing.T) {
	test.Parallel()

	withCommit := Provenance{
		Version:        "dev",
		Platform:       "darwin/arm64",
		GoToolchain:    "go1.27.0",
		CompilerCommit: "abc123",
		SelfCommit:     "9627c14720cdabcdef0123456789abcdef012345",
	}.String()
	if !strings.Contains(withCommit, "commit:         9627c14720cd") {
		test.Errorf("a stamped build does not name its commit on its own line:\n%s", withCommit)
	}

	withoutCommit := Provenance{
		Version:        "dev",
		Platform:       "darwin/arm64",
		GoToolchain:    "go1.27.0",
		CompilerCommit: "abc123",
	}.String()
	if strings.Contains(withoutCommit, "commit:") {
		test.Errorf("an unstamped build grew a commit line it cannot support:\n%s", withoutCommit)
	}
}

// The formatter identity the launcher stamps with `-X` reaches release.Current, which main hands a run as its
// provenance and the format record keys on (TestTheRecordFollowsTheFormatterNotTheBinary, in command/cohere). An
// identity Current dropped would key every stamped build's record on its binary file, so a lint-only commit would
// reformat the tree.
//
// Not parallel: it sets the package's formatterIdentity, as the linker would, which every Current reads. A serial
// test ends before any parallel one starts, so none reads it while it is set.
func TestCurrentCarriesTheStampedFormatterIdentity(test *testing.T) {
	stamped := formatterIdentity
	test.Cleanup(func() { formatterIdentity = stamped })
	formatterIdentity = "formatter 1f2e3d"
	if identity := Current().FormatterIdentity; identity != "formatter 1f2e3d" {
		test.Errorf("a build stamped with formatter identity %q runs as %q", "formatter 1f2e3d", identity)
	}
}

// `--version` says whether the build was profile-guided and by which profile (#r6sqd2c): every profile is named
// default.pgo, so the name alone can't tell two releases apart, and the digest the release stamps does.
func TestVersionNamesTheProfileTheBuildCarried(test *testing.T) {
	test.Parallel()

	base := Provenance{Version: "0.2.0", Platform: "darwin/arm64", GoToolchain: "go1.27.1", CompilerCommit: "abc123"}

	guided := base
	guided.Profile = "default.pgo"
	guided.ProfileDigest = "08e8fbf79c3b51d2a1c4e2f0b9d3a7c6e5f4a3b2c1d0e9f8a7b6c5d4e3f2a1b0"
	if profileLine(guided) != "  profile:        default.pgo, sha256 08e8fbf79c3b" {
		test.Errorf("a profile-guided release doesn't name its profile by name and digest:\n%s", guided.String())
	}

	none := base
	if profileLine(none) != "  profile:        none" {
		test.Errorf("a build with no profile doesn't say so:\n%s", none.String())
	}

	// A digest with no profile in the build info describes nothing this binary was compiled with.
	stampedOnly := base
	stampedOnly.ProfileDigest = guided.ProfileDigest
	if profileLine(stampedOnly) != "  profile:        none" {
		test.Errorf("a stamped digest with no profile in the build reads as a profile:\n%s", stampedOnly.String())
	}

	// A local `go build` picks default.pgo up by Go's default and stamps nothing.
	unstamped := base
	unstamped.Profile = "default.pgo"
	if !strings.HasPrefix(profileLine(unstamped), "  profile:        default.pgo, its digest not stamped") {
		test.Errorf("a profile-guided build with no stamp doesn't say which profile is unknown:\n%s",
			unstamped.String())
	}
}

// profileLine is the one line of a provenance's rendering that names the profile, or "" when there is none.
func profileLine(provenance Provenance) string {
	for line := range strings.SplitSeq(provenance.String(), "\n") {
		if strings.HasPrefix(line, "  profile:") {
			return line
		}
	}
	return ""
}

func TestProfileIsReadFromTheBuildsPgoSetting(test *testing.T) {
	test.Parallel()

	if read := profileFromSettings([]debug.BuildSetting{
		{Key: "-trimpath", Value: "true"},
		{Key: "-pgo", Value: "default.pgo"},
		{Key: "GOARM64", Value: "v8.4"},
	}); read != "default.pgo" {
		test.Errorf("the settings of a profile-guided build read as profile %q", read)
	}
	if read := profileFromSettings([]debug.BuildSetting{{Key: "-trimpath", Value: "true"}}); read != "" {
		test.Errorf("the settings of a build with no profile read as profile %q", read)
	}
}
