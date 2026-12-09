//go:build unix

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/format"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// goBumpFixtureFiles are the files go-bump moves a pin in and the one it reads copiedSources from, each shaped as
// cohere's own is around its pins, with `%GO%`, `%DIGEST%` and `%RELEASES%` standing in for the Go, its tree's digest
// and sharedReleases' line (goBumpFixture). Beside the pins most hold a mention of go1.27.4 as data, as cohere's files
// do, which no bump moves.
var goBumpFixtureFiles = map[string]string{
	goBumpChangelogFile: "# Changelog\n\nWhat each release of cohere changed.\n\n## 0.2\n\n" +
		"Built with %GO%. A cohere lists your Go packages in its own process only when your `go` is that exact\n" +
		"release, and otherwise asks `go list` (#10jd42n).\n\n## 0.1\n\n" +
		"  `⚠ the go command is go1.27.4 and cohere was built with go1.27.1, so go list listed the packages`,\n",
	goBumpIntegrateFile: "{\n    \"commands\": {\n" +
		goBumpIntegrateCommand("judge", "--merge {merge}") +
		goBumpIntegrateCommand("fill", "--fill") +
		goBumpIntegrateCommand("proof", "--proof {proof}") +
		"    },\n    // go1.27.4's module set, named as data.\n" +
		"    \"modules\": \"/opt/loom-tools/gomod-cohere\",\n}\n",
	goBumpGateFile: `package main

// macBoxGoroot is where Machines installs the Go toolchain on the house Macs, and macBoxToolchainDigest the gate's
// digest of it.
const (
	macBoxGoroot          = "/opt/loom-tools/%GO%"
	macBoxToolchainDigest = "%DIGEST%"
	macBoxPlatform        = "darwin/arm64"
)
`,
	goBumpMacGateTestFile: `package main

func TestTheGatesMacScriptCarriesTheMacsPinsAndItsScratch(test *testing.T) {
	test.Parallel()
	for _, want := range []string{
		"\nbase=~/scratch/system_cohere_tools\nmkdir -p \"$base\"; cd \"$base\"\n",
		"\ngoroot=\"/opt/loom-tools/%GO%\"; " +
			"digest=\"%DIGEST%\"\n",
		"\nnode=\"/opt/loom-tools/node-v24.19.0\"; " +
			"nodeDigest=\"27db838bb204ef7c21df2931f5656e4c8fb32e6e947f363a402b49714d32b5b1\"\n",
	} {
		if !strings.Contains(macBoxScript, want) {
			test.Errorf("the box's script lacks %q:\n%s", want, macBoxScript)
		}
	}
}
`,
	goBumpGateTestFile: `package main

func TestTheIntegrateJobsTestsRunOnThePathAProofsRowNames(test *testing.T) {
	test.Parallel()
	const proofRowPath = "/Applications/Xcode.app/Contents/Developer/usr/bin:/opt/loom-tools/%GO%/bin:" +
		"/opt/loom-tools/node-v24.19.0/bin:/usr/bin:/bin:/usr/sbin:/sbin"
	if path := integrateJobTestsPath(realGit); path != proofRowPath {
		test.Errorf("go1.27.4's path is %q", path)
	}
}
`,
	goBumpSharedFile: `package build

// CopiedToolchain is the Go release whose go/build the copied files are.
const CopiedToolchain = "go1.27.0"

// sharedReleases are the Go releases whose go/build sources are CopiedToolchain's byte for byte.
var sharedReleases = map[string]bool{
	%RELEASES%
}
`,
	goBumpCopiedSourcesFile: `package build

// copiedSources are the sha256 of each upstream file the copies are of.
var copiedSources = map[string]string{
	"go/build/build.go":           "%BUILD%",
	"go/build/read.go":            "%READ%",
	"internal/syslist/syslist.go": "%SYSLIST%",
}

func TestOnlyACopiedReleaseShares(test *testing.T) {
	for _, linked := range []string{CopiedToolchain, "go1.27.3", "go1.27.4"} {
		if sharing, _ := Sharing(linked); !sharing {
			test.Errorf("%s does not share", linked)
		}
	}
}
`,
}

// goBumpIntegrateCommand is one of the integrate job's commands as Integrate.jsonc spells it, named job, its verify
// handed verify: steward built and run with the toolchain on the path, which names its Go twice.
func goBumpIntegrateCommand(job string, verify string) string {
	toolchain := "PATH=/opt/loom-tools/%GO%/bin:$PATH GOTOOLCHAIN=local"
	return `        "` + job + `": "` + toolchain + ` go build -o \"$TMPDIR/steward\" ./command/steward && ` +
		toolchain + ` \"$TMPDIR/steward\" verify ` + verify + ` --task {task}",` + "\n"
}

// goBumpSources are the fixture toolchain's go/build sources, by their paths below its root, which the fixture's
// copiedSources holds the sha256 of.
var goBumpSources = map[string]string{
	"src/go/build/build.go":           "package build // build.go\n",
	"src/go/build/read.go":            "package build // read.go\n",
	"src/internal/syslist/syslist.go": "package syslist\n",
}

// goBumpTreeFiles is a Go release's tree for the fixture, its sources and the files every release holds, by their
// paths below its root, with sources standing for the go/build sources.
func goBumpTreeFiles(version string, sources map[string]string) map[string]string {
	files := map[string]string{
		"VERSION":          version + "\ntime 2026-12-01T00:00:00Z\n",
		"bin/go":           "a go of " + version + "\n",
		"bin/gofmt":        "a gofmt\n",
		"src/fmt/print.go": "package fmt\n",
		// Byte order puts a capital before a lower case letter and `-` before `.`, which a sort by any other
		// collation would not.
		"src/Zebra.txt": "zebra\n", "src/a-b.txt": "a-b\n", "src/a.b.txt": "a.b\n",
	}
	maps.Copy(files, sources)
	return files
}

// goBumpFixture is the fixture's files with goVersion, digest and releases, sharedReleases' line, in their places,
// and copiedSources the sha256 of goBumpSources.
func goBumpFixture(goVersion string, digest string, releases string) map[string]string {
	replacer := strings.NewReplacer("%GO%", goVersion, "%DIGEST%", digest, "%RELEASES%", releases,
		"%BUILD%", goBumpSum(goBumpSources["src/go/build/build.go"]),
		"%READ%", goBumpSum(goBumpSources["src/go/build/read.go"]),
		"%SYSLIST%", goBumpSum(goBumpSources["src/internal/syslist/syslist.go"]))
	files := map[string]string{}
	for file, template := range goBumpFixtureFiles {
		files[file] = replacer.Replace(template)
	}
	return files
}

// goBumpSum is contents' sha256, in hex.
func goBumpSum(contents string) string {
	sum := sha256.Sum256([]byte(contents))
	return hex.EncodeToString(sum[:])
}

// goBumpExpectedDigest is the gate's digest of a tree holding files, by their paths below its root, as its shell
// command makes it, written apart from goTreeDigest so the two are held to each other: every file's sha256sum line, in
// the byte order `LC_ALL=C sort -z` puts the paths in, through one more sha256.
func goBumpExpectedDigest(files map[string]string) string {
	paths := slices.Collect(maps.Keys(files))
	slices.Sort(paths)
	listing := ""
	for _, below := range paths {
		listing += goBumpSum(files[below]) + "  ./" + below + "\n"
	}
	return goBumpSum(listing)
}

// goBumpTarball is a tarball shaped as go.dev's are: a gzipped tar of a go/ tree, each directory an entry before what
// it holds, files, its regular files by their paths below go/, and links, its symbolic links and what each points to.
func goBumpTarball(test *testing.T, files map[string]string, links map[string]string) []byte {
	test.Helper()
	buffer := &bytes.Buffer{}
	zipped := gzip.NewWriter(buffer)
	archive := tar.NewWriter(zipped)
	written := map[string]bool{}
	directory := func(name string) {
		if written[name] {
			return
		}
		written[name] = true
		header := &tar.Header{Name: name, Typeflag: tar.TypeDir, Mode: 0o755}
		if writeError := archive.WriteHeader(header); writeError != nil {
			test.Fatal(writeError)
		}
	}
	directories := func(below string) {
		directory("go/")
		parts := strings.Split(below, "/")
		for index := 1; index < len(parts); index++ {
			directory("go/" + strings.Join(parts[:index], "/") + "/")
		}
	}
	for _, below := range slices.Sorted(maps.Keys(files)) {
		directories(below)
		header := &tar.Header{Name: "go/" + below, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(files[below]))}
		if writeError := archive.WriteHeader(header); writeError != nil {
			test.Fatal(writeError)
		}
		if _, writeError := archive.Write([]byte(files[below])); writeError != nil {
			test.Fatal(writeError)
		}
	}
	for _, below := range slices.Sorted(maps.Keys(links)) {
		directories(below)
		header := &tar.Header{Name: "go/" + below, Typeflag: tar.TypeSymlink, Linkname: links[below], Mode: 0o777}
		if writeError := archive.WriteHeader(header); writeError != nil {
			test.Fatal(writeError)
		}
	}
	if closeError := archive.Close(); closeError != nil {
		test.Fatal(closeError)
	}
	if closeError := zipped.Close(); closeError != nil {
		test.Fatal(closeError)
	}
	return buffer.Bytes()
}

// goBumpListed is a release as go.dev's listing names it, its darwin-arm64 tarball's sha256 darwinSum, beside a
// Linux tarball of its own, which go-bump never reads.
func goBumpListed(version string, stable bool, darwinSum string) string {
	return fmt.Sprintf(`{"version": %q, "stable": %t, "files": [`+
		`{"filename": "%s.src.tar.gz", "os": "", "arch": "", "version": %q, "sha256": %q, "size": 1, `+
		`"kind": "source"}, `+
		`{"filename": "%s.darwin-arm64.tar.gz", "os": "darwin", "arch": "arm64", "version": %q, "sha256": %q, `+
		`"size": 1, "kind": "archive"}]}`,
		version, stable, version, version, goBumpSum("source"), version, version, darwinSum)
}

// goBumpListingOf is go.dev's listing of releases, each as goBumpListed says it.
func goBumpListingOf(releases ...string) []byte {
	return []byte("[\n" + strings.Join(releases, ",\n") + "\n]\n")
}

// goBumpServer serves what go-bump fetches by its URL, and refuses any other, so a test sees no network and fails on
// a fetch it didn't serve.
func goBumpServer(served map[string][]byte) goBumpFetch {
	return func(url string) ([]byte, error) {
		contents, found := served[url]
		if !found {
			return nil, fmt.Errorf("the test serves no %s", url)
		}
		return contents, nil
	}
}

// goBumpCheckout writes files into a checkout of the test's own and returns its root.
func goBumpCheckout(test *testing.T, files map[string]string) string {
	test.Helper()
	root := test.TempDir()
	for file, contents := range files {
		writeFixtureFile(test, filepath.Join(root, filepath.FromSlash(file)), contents)
	}
	return root
}

// goBumpHolds fails the test on each of files whose contents in the checkout at root aren't the ones given.
func goBumpHolds(test *testing.T, root string, files map[string]string) {
	test.Helper()
	for _, file := range slices.Sorted(maps.Keys(files)) {
		contents, readError := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if readError != nil {
			test.Fatal(readError)
		}
		if string(contents) != files[file] {
			test.Errorf("%s holds\n%s\nwant\n%s", file, contents, files[file])
		}
	}
}

// goBumpReleasesThrough4 is sharedReleases' line as cohere's read before go1.27.5.
const goBumpReleasesThrough4 = `"go1.27.0": true, "go1.27.1": true, "go1.27.2": true, "go1.27.3": true, ` +
	`"go1.27.4": true,`

// goBumpOldDigest stands for go1.27.4's digest in the fixture's pins.
var goBumpOldDigest = goBumpSum("go1.27.4's tree")

// A checkout already on go.dev's newest stable Go is said to be, and nothing is fetched past the listing or written.
func TestGoBumpSaysCohereAlreadyBuildsWithTheNewestAndWritesNothing(test *testing.T) {
	test.Parallel()
	before := goBumpFixture("go1.27.5", goBumpOldDigest, goBumpReleasesThrough4)
	root := goBumpCheckout(test, before)
	listing := goBumpListingOf(goBumpListed("go1.28rc1", false, goBumpSum("rc")),
		goBumpListed("go1.27.5", true, goBumpSum("5")), goBumpListed("go1.27.4", true, goBumpSum("4")))
	said, bumpError := goBump(root, goBumpServer(map[string][]byte{goBumpListing: listing}))
	if bumpError != nil {
		test.Fatal(bumpError)
	}
	want := []string{"go-bump: cohere already builds with go1.27.5, and go.dev's newest stable Go is go1.27.5"}
	if !slices.Equal(said, want) {
		test.Errorf("go-bump said %q, want %q", said, want)
	}
	goBumpHolds(test, root, before)
}

// A newer patch moves every pin from the old Go to it, the digest to its tree's as the gate computes it, and
// sharedReleases gains it, its go/build sources being the copy's; what names go1.27.4 as data stays, and the last line
// says the two Gos.
func TestGoBumpMovesEveryPinToANewerPatch(test *testing.T) {
	test.Parallel()
	root := goBumpCheckout(test, goBumpFixture("go1.27.4", goBumpOldDigest, goBumpReleasesThrough4))
	tree := goBumpTreeFiles("go1.27.5", goBumpSources)
	tarball := goBumpTarball(test, tree, nil)
	listing := goBumpListingOf(goBumpListed("go1.27.5", true, goBumpSum(string(tarball))),
		goBumpListed("go1.27.4", true, goBumpSum("4")))
	said, bumpError := goBump(root, goBumpServer(map[string][]byte{
		goBumpListing: listing, goBumpDownloads + "go1.27.5.darwin-arm64.tar.gz": tarball,
	}))
	if bumpError != nil {
		test.Fatal(bumpError)
	}
	digest := goBumpExpectedDigest(tree)
	goBumpHolds(test, root, goBumpFixture("go1.27.5", digest, goBumpReleasesThrough4+` "go1.27.5": true,`))
	if len(said) == 0 || said[len(said)-1] != "go-bump: moved cohere from go1.27.4 to go1.27.5" {
		test.Errorf("go-bump's last line isn't the move's:\n%s", strings.Join(said, "\n"))
	}
	for _, want := range []string{digest, "macBoxGoroot", "macBoxToolchainDigest", "proofRowPath",
		"added go1.27.5 to sharedReleases"} {
		if !strings.Contains(strings.Join(said, "\n"), want) {
			test.Errorf("go-bump never said %q:\n%s", want, strings.Join(said, "\n"))
		}
	}
}

// go-bump asks go.dev for its listing of every release, `include=all`, since the default listing holds only the
// newest patch of the two newest minors and would leave a checkout on an older minor nothing to compare against. The
// URLs are written out here rather than read from goBumpListing, so a listing URL that drops `include=all` fails. A
// listing shaped as the default one, go1.27.5 and go1.26.12 alone, still yields go1.27.5.
func TestGoBumpAsksForEveryReleaseAndPicksTheNewestFromADefaultListing(test *testing.T) {
	test.Parallel()
	root := goBumpCheckout(test, goBumpFixture("go1.27.4", goBumpOldDigest, goBumpReleasesThrough4))
	tree := goBumpTreeFiles("go1.27.5", goBumpSources)
	tarball := goBumpTarball(test, tree, nil)
	listing := goBumpListingOf(goBumpListed("go1.27.5", true, goBumpSum(string(tarball))),
		goBumpListed("go1.26.12", true, goBumpSum("12")))
	asked := []string{}
	said, bumpError := goBump(root, func(url string) ([]byte, error) {
		asked = append(asked, url)
		if strings.HasPrefix(url, "https://go.dev/dl/?") {
			return listing, nil
		}
		return tarball, nil
	})
	if bumpError != nil {
		test.Fatal(bumpError)
	}
	want := []string{"https://go.dev/dl/?mode=json&include=all", "https://go.dev/dl/go1.27.5.darwin-arm64.tar.gz"}
	if !slices.Equal(asked, want) {
		test.Errorf("go-bump asked for %q, want %q", asked, want)
	}
	if said[len(said)-1] != "go-bump: moved cohere from go1.27.4 to go1.27.5" {
		test.Errorf("go-bump's last line isn't the move to go1.27.5:\n%s", strings.Join(said, "\n"))
	}
}

// A tarball whose sha256 isn't the one go.dev's listing names is refused, saying both, and nothing is written.
func TestGoBumpRefusesATarballWhoseSha256IsNotTheListings(test *testing.T) {
	test.Parallel()
	before := goBumpFixture("go1.27.4", goBumpOldDigest, goBumpReleasesThrough4)
	root := goBumpCheckout(test, before)
	tarball := goBumpTarball(test, goBumpTreeFiles("go1.27.5", goBumpSources), nil)
	listed := goBumpSum("another tarball")
	_, bumpError := goBump(root, goBumpServer(map[string][]byte{
		goBumpListing: goBumpListingOf(goBumpListed("go1.27.5", true, listed)),
		goBumpDownloads + "go1.27.5.darwin-arm64.tar.gz": tarball,
	}))
	if bumpError == nil || !strings.Contains(bumpError.Error(), listed) ||
		!strings.Contains(bumpError.Error(), goBumpSum(string(tarball))) {
		test.Errorf("go-bump didn't refuse the tarball naming both sha256s: %v", bumpError)
	}
	goBumpHolds(test, root, before)
}

// A tarball holding a symbolic link is refused, naming it, as the gate refuses a toolchain holding one, and nothing is
// written.
func TestGoBumpRefusesATarballHoldingASymbolicLink(test *testing.T) {
	test.Parallel()
	before := goBumpFixture("go1.27.4", goBumpOldDigest, goBumpReleasesThrough4)
	root := goBumpCheckout(test, before)
	tarball := goBumpTarball(test, goBumpTreeFiles("go1.27.5", goBumpSources), map[string]string{"bin/gofmt2": "gofmt"})
	_, bumpError := goBump(root, goBumpServer(map[string][]byte{
		goBumpListing: goBumpListingOf(goBumpListed("go1.27.5", true, goBumpSum(string(tarball)))),
		goBumpDownloads + "go1.27.5.darwin-arm64.tar.gz": tarball,
	}))
	if bumpError == nil || !strings.Contains(bumpError.Error(), "symbolic link, go/bin/gofmt2") {
		test.Errorf("go-bump didn't refuse the symbolic link: %v", bumpError)
	}
	goBumpHolds(test, root, before)
}

// A pin go-bump can't find as many times as it moves it is refused, naming its file, and no file is written, the ones
// whose pins it found among them.
func TestGoBumpRefusesAPinItCannotFindNamingItsFile(test *testing.T) {
	test.Parallel()
	before := goBumpFixture("go1.27.4", goBumpOldDigest, goBumpReleasesThrough4)
	before[goBumpGateTestFile] = strings.Replace(before[goBumpGateTestFile], "go1.27.4/bin:", "go1.27.3/bin:", 1)
	root := goBumpCheckout(test, before)
	tarball := goBumpTarball(test, goBumpTreeFiles("go1.27.5", goBumpSources), nil)
	_, bumpError := goBump(root, goBumpServer(map[string][]byte{
		goBumpListing: goBumpListingOf(goBumpListed("go1.27.5", true, goBumpSum(string(tarball)))),
		goBumpDownloads + "go1.27.5.darwin-arm64.tar.gz": tarball,
	}))
	if bumpError == nil || !strings.Contains(bumpError.Error(), goBumpGateTestFile+" names proofRowPath") ||
		!strings.Contains(bumpError.Error(), "0 times, where go-bump moves it 1") {
		test.Errorf("go-bump didn't refuse the pin it couldn't find, naming its file: %v", bumpError)
	}
	goBumpHolds(test, root, before)
}

// A release whose go/build sources differ from the ones copiedSources holds moves every other pin and leaves
// sharedReleases without it, saying which file differs, so the tests under it fail asking for the copy to move.
func TestGoBumpLeavesSharedReleasesAloneWhenGoBuildMoved(test *testing.T) {
	test.Parallel()
	root := goBumpCheckout(test, goBumpFixture("go1.27.4", goBumpOldDigest, goBumpReleasesThrough4))
	sources := maps.Clone(goBumpSources)
	sources["src/go/build/read.go"] = "package build // read.go, moved\n"
	tree := goBumpTreeFiles("go1.27.5", sources)
	tarball := goBumpTarball(test, tree, nil)
	said, bumpError := goBump(root, goBumpServer(map[string][]byte{
		goBumpListing: goBumpListingOf(goBumpListed("go1.27.5", true, goBumpSum(string(tarball)))),
		goBumpDownloads + "go1.27.5.darwin-arm64.tar.gz": tarball,
	}))
	if bumpError != nil {
		test.Fatal(bumpError)
	}
	goBumpHolds(test, root, goBumpFixture("go1.27.5", goBumpExpectedDigest(tree), goBumpReleasesThrough4))
	if !strings.Contains(strings.Join(said, "\n"), "without go1.27.5: its src/go/build/read.go differ") {
		test.Errorf("go-bump never said why sharedReleases stays:\n%s", strings.Join(said, "\n"))
	}
}

// The newest stable Go is ordered by minor, then patch, as numbers: go1.28.0 over go1.27.12, go1.27.12 over go1.27.9,
// and a release candidate, a beta or a release go.dev doesn't mark stable never.
func TestGoBumpPicksANewMinorOverAnOlderMinorsNewerPatch(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		listed []goRelease
		want   string
	}{
		{[]goRelease{{Version: "go1.27.12", Stable: true}, {Version: "go1.28.0", Stable: true},
			{Version: "go1.27.11", Stable: true}}, "go1.28.0"},
		{[]goRelease{{Version: "go1.27.9", Stable: true}, {Version: "go1.27.12", Stable: true}}, "go1.27.12"},
		{[]goRelease{{Version: "go1.29rc1", Stable: true}, {Version: "go1.28beta1", Stable: true},
			{Version: "go1.28.1", Stable: false}, {Version: "go1.28.0", Stable: true}}, "go1.28.0"},
	} {
		if newest, found := newestStableGo(row.listed); !found || newest.Version != row.want {
			test.Errorf("newestStableGo(%v) is %s, want %s", row.listed, newest.Version, row.want)
		}
	}

	// And the move takes it: a checkout on go1.27.4 moves to go1.28.0, the tarball it fetches go1.28.0's.
	root := goBumpCheckout(test, goBumpFixture("go1.27.4", goBumpOldDigest, goBumpReleasesThrough4))
	tree := goBumpTreeFiles("go1.28.0", goBumpSources)
	tarball := goBumpTarball(test, tree, nil)
	listing := goBumpListingOf(goBumpListed("go1.29rc1", false, goBumpSum("rc")),
		goBumpListed("go1.27.12", true, goBumpSum("12")), goBumpListed("go1.28.0", true, goBumpSum(string(tarball))))
	said, bumpError := goBump(root, goBumpServer(map[string][]byte{
		goBumpListing: listing, goBumpDownloads + "go1.28.0.darwin-arm64.tar.gz": tarball,
	}))
	if bumpError != nil {
		test.Fatal(bumpError)
	}
	if said[len(said)-1] != "go-bump: moved cohere from go1.27.4 to go1.28.0" {
		test.Errorf("go-bump's last line isn't the move to go1.28.0:\n%s", strings.Join(said, "\n"))
	}
	goBumpHolds(test, root, goBumpFixture("go1.28.0", goBumpExpectedDigest(tree),
		goBumpReleasesThrough4+` "go1.28.0": true,`))
}

// sharedReleases gains a release on its last line while the line stays within 120 columns, and on a line of its own
// when it wouldn't, which the next release then joins; a release it already lists is left as it is.
func TestGoBumpStartsALineOfItsOwnWhenSharedReleasesLastIsFull(test *testing.T) {
	test.Parallel()
	full := goBumpReleasesThrough4 + ` "go1.27.5": true,`
	source := []byte(goBumpFixture("go1.27.5", goBumpOldDigest, full)[goBumpSharedFile])
	for _, step := range []struct {
		release string
		want    string
	}{
		{"go1.27.6", full + "\n\t\"go1.27.6\": true,"},
		{"go1.27.7", full + "\n\t\"go1.27.6\": true, \"go1.27.7\": true,"},
	} {
		added, adds, addError := withSharedRelease(source, step.release)
		if addError != nil || !adds {
			test.Fatalf("adding %s: %v, added %t", step.release, addError, adds)
		}
		formatted, formatError := format.Source(added)
		if formatError != nil {
			test.Fatal(formatError)
		}
		want := goBumpFixture("go1.27.5", goBumpOldDigest, step.want)[goBumpSharedFile]
		if string(formatted) != want {
			test.Errorf("adding %s gave\n%s\nwant\n%s", step.release, formatted, want)
		}
		for line := range strings.SplitSeq(string(formatted), "\n") {
			if goLineColumns(line) > goBumpLineWidth {
				test.Errorf("adding %s left a line of %d columns: %s", step.release, goLineColumns(line), line)
			}
		}
		source = formatted
	}
	kept, adds, keptError := withSharedRelease(source, "go1.27.3")
	if keptError != nil || adds || !bytes.Equal(kept, source) {
		test.Errorf("a release already listed was added (%t), or the list moved: %v", adds, keptError)
	}
}

// A tarball's entry is read by its path below go/, as the gate reads the installed tree from its root, and one outside
// go/, stepping out of it, through an empty or dot name, or holding what sha256sum prints escaped, is refused.
func TestGoBumpReadsOnlyPlainPathsBelowGo(test *testing.T) {
	test.Parallel()
	for name, want := range map[string]bool{
		"go/": true, "go/bin/go": true, "go/src/": true, "go/a.b": true,
		"other/bin/go": false, "go/../etc/passwd": false, "go/bin//go": false, "go/./bin": false,
		"go/a\nb": false, `go/a\b`: false,
	} {
		if _, plain := plainBelow(name); plain != want {
			test.Errorf("plainBelow(%q) is %t, want %t", name, plain, want)
		}
	}
}
