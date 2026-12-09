package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// steward go-bump: cohere moved onto the newest stable Go, with no person in the loop (#c5e2s7p), since Kirk's rule is
// the newest Go always. A daily workflow runs it in a checkout of main, then builds and tests on the Go it moved to and
// opens a pull request. It reads go.dev's listing of every release, and when its newest stable Go is newer than the one
// CHANGELOG.md's `Built with` line names, it fetches that Go's darwin-arm64 tarball, refuses one whose sha256 isn't the
// listing's or that holds a symbolic link, digests its tree as the house Macs' gate does (sharedBoxToolchainCheck), and
// moves every pin that names the Go from the old to the new: each an exact replacement found the number of times it
// should be, or the verb refuses naming the file, writing nothing. Its last line on stdout is goBumpMovedLine's, or
// says cohere already builds with the newest. documentation/generated/changelog.json is the workflow's to regenerate.

// goBumpListing is go.dev's listing of every Go release, older patches among them, which its default listing drops.
const goBumpListing = "https://go.dev/dl/?mode=json&include=all"

// goBumpDownloads is where go.dev serves each file its listing names, by the file's name after it.
const goBumpDownloads = "https://go.dev/dl/"

// goBumpRoot is the directory a Go release's tarball holds its tree under, the goroot once it is installed.
const goBumpRoot = "go/"

// goBumpLineWidth is how wide a line of Go may be, a tab counted as goBumpTabWidth columns, as cohere's own Go is held.
const (
	goBumpLineWidth = 120
	goBumpTabWidth  = 4
)

// The files go-bump moves a pin in, by their paths in the repository, and goBumpCopiedSourcesFile, which it only reads.
const (
	goBumpChangelogFile     = "CHANGELOG.md"
	goBumpIntegrateFile     = ".loom/workflows/Integrate.jsonc"
	goBumpGateFile          = "command/steward/shared_box_gate.go"
	goBumpMacGateTestFile   = "command/steward/mac_box_gate_test.go"
	goBumpGateTestFile      = "command/steward/shared_box_gate_test.go"
	goBumpSharedFile        = "internal/go_language/load/build/context.go"
	goBumpCopiedSourcesFile = "internal/go_language/load/build/context_test.go"
)

// goStableVersion is a stable Go release's version, `go1.<minor>.<patch>`. A release candidate or a beta, and the
// releases before go1.21 that named their first patch `go1.<minor>`, never match.
var goStableVersion = regexp.MustCompile(`^go1\.([0-9]+)\.([0-9]+)$`)

// goRelease is a release in go.dev's listing, and goReleaseFile a file of it.
type goRelease struct {
	Version string          `json:"version"`
	Stable  bool            `json:"stable"`
	Files   []goReleaseFile `json:"files"`
}

type goReleaseFile struct {
	Filename string `json:"filename"`
	Sha256   string `json:"sha256"`
}

// goVersionOrder is a stable Go version's minor and patch, which order releases numerically, and whether version is
// one.
func goVersionOrder(version string) (int, int, bool) {
	matched := goStableVersion.FindStringSubmatch(version)
	if matched == nil {
		return 0, 0, false
	}
	minor, minorError := strconv.Atoi(matched[1])
	patch, patchError := strconv.Atoi(matched[2])
	if minorError != nil || patchError != nil {
		return 0, 0, false
	}
	return minor, patch, true
}

// goVersionCompare orders two stable Go versions numerically, by minor and then patch, so go1.28.0 is newer than
// go1.27.12, as a comparison of the strings would not say.
func goVersionCompare(first string, second string) int {
	firstMinor, firstPatch, _ := goVersionOrder(first)
	secondMinor, secondPatch, _ := goVersionOrder(second)
	if firstMinor != secondMinor {
		return firstMinor - secondMinor
	}
	return firstPatch - secondPatch
}

// newestStableGo is the newest of listing's releases that go.dev marks stable and whose version is a stable one's, or
// false when it lists none.
func newestStableGo(listing []goRelease) (goRelease, bool) {
	newest, found := goRelease{}, false
	for _, release := range listing {
		if _, _, stable := goVersionOrder(release.Version); !release.Stable || !stable {
			continue
		}
		if !found || goVersionCompare(release.Version, newest.Version) > 0 {
			newest, found = release, true
		}
	}
	return newest, found
}

// goTreeSums reads a Go release's tarball and returns the sha256 of each regular file of its tree, by its path below
// goBumpRoot. It refuses a tarball holding a symbolic link, as sharedBoxToolchainCheck refuses a toolchain holding
// one, and any other entry but a directory or a regular file, since a hard link or a device extracts to what the
// digest wouldn't vouch for. A path that isn't plainly below goBumpRoot (plainBelow), or one the tarball holds twice,
// is refused too, since the box's digest of the installed tree would not read it as this does.
func goTreeSums(tarball []byte) (map[string]string, error) {
	unzipped, gzipError := gzip.NewReader(bytes.NewReader(tarball))
	if gzipError != nil {
		return nil, fmt.Errorf("reading the tarball as gzip: %w", gzipError)
	}
	archive := tar.NewReader(unzipped)
	sums := map[string]string{}
	for {
		header, nextError := archive.Next()
		if errors.Is(nextError, io.EOF) {
			break
		}
		if nextError != nil {
			return nil, fmt.Errorf("reading the tarball: %w", nextError)
		}
		below, plain := plainBelow(header.Name)
		if !plain {
			return nil, fmt.Errorf("the tarball holds %q, which is no plain path below %s", header.Name, goBumpRoot)
		}
		switch header.Typeflag {
		case tar.TypeDir:
			continue
		case tar.TypeSymlink:
			return nil, fmt.Errorf("the tarball holds a symbolic link, %s to %s, which the gate's digest refuses",
				header.Name, header.Linkname)
		case tar.TypeReg:
		default:
			return nil, fmt.Errorf("the tarball holds %s, of tar type %q, neither a directory nor a regular file",
				header.Name, header.Typeflag)
		}
		if _, twice := sums[below]; twice {
			return nil, fmt.Errorf("the tarball holds %s twice", header.Name)
		}
		hash := sha256.New()
		if _, copyError := io.Copy(hash, archive); copyError != nil {
			return nil, fmt.Errorf("reading %s from the tarball: %w", header.Name, copyError)
		}
		sums[below] = hex.EncodeToString(hash.Sum(nil))
	}
	return sums, nil
}

// plainBelow is name's path below goBumpRoot, and whether it is plainly there: below it, with no step out of it or
// through an empty or dot name, and with no newline or backslash, which sha256sum prints escaped.
func plainBelow(name string) (string, bool) {
	below, inside := strings.CutPrefix(name, goBumpRoot)
	if !inside || strings.ContainsAny(below, "\n\\") {
		return "", false
	}
	return below, path.Clean("/"+below) == "/"+strings.TrimSuffix(below, "/")
}

// goTreeDigest is sharedBoxToolchainCheck's digest of a tree whose regular files have sums, by their paths below its
// root: `find . -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum | sha256sum`, the sha256 of each file's
// sha256sum line, `<sha256>  ./<path>`, its paths in byte order, which is the order Go sorts strings in.
func goTreeDigest(sums map[string]string) string {
	hash := sha256.New()
	for _, below := range slices.Sorted(maps.Keys(sums)) {
		fmt.Fprintf(hash, "%s  ./%s\n", sums[below], below)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// goBumpReplacement is a pin go-bump moves: in file, from becomes to, where from is found exactly count times. what
// names the pin in what the verb says.
type goBumpReplacement struct {
	file  string
	what  string
	from  string
	to    string
	count int
}

// goBumpReplacements are the pins that name the Go cohere builds with, moved from the old Go and its tree's digest to
// the new: the changelog's `Built with` line, release.yml's Go; the toolchain the integrate job's judge, fill and
// proof build steward with, twice in each; the house Macs' goroot and digest, which the gate checks a box's toolchain
// against; and the tests that hold the gate's script and the proof row's path to them. Each is spelled with the
// characters around it, so another version that merely starts with the old one never matches.
func goBumpReplacements(fromGo string, toGo string, fromDigest string, toDigest string) []goBumpReplacement {
	tools := path.Dir(macBoxGoroot) + "/"
	return []goBumpReplacement{
		{file: goBumpChangelogFile, what: "the `Built with` line release.yml installs its Go by",
			from: "\nBuilt with " + fromGo + ".", to: "\nBuilt with " + toGo + ".", count: 1},
		{file: goBumpIntegrateFile, what: "the toolchain the judge, fill and proof jobs build and run steward with",
			from: tools + fromGo + "/bin:", to: tools + toGo + "/bin:", count: 6},
		{file: goBumpGateFile, what: "macBoxGoroot",
			from: `"` + tools + fromGo + `"`, to: `"` + tools + toGo + `"`, count: 1},
		{file: goBumpGateFile, what: "macBoxToolchainDigest",
			from: `"` + fromDigest + `"`, to: `"` + toDigest + `"`, count: 1},
		{file: goBumpMacGateTestFile, what: "the goroot the box's script names",
			from: `goroot=\"` + tools + fromGo + `\"`, to: `goroot=\"` + tools + toGo + `\"`, count: 1},
		{file: goBumpMacGateTestFile, what: "the digest the box's script names",
			from: `digest=\"` + fromDigest + `\"`, to: `digest=\"` + toDigest + `\"`, count: 1},
		{file: goBumpGateTestFile, what: "proofRowPath",
			from: ":" + tools + fromGo + "/bin:", to: ":" + tools + toGo + "/bin:", count: 1},
	}
}

// goBumpFetch reads what a URL serves, go.dev's listing or a tarball, whole.
type goBumpFetch func(url string) ([]byte, error)

// goDevClient is go-bump's client for go.dev, its timeout long enough for a tarball of some 70 MB on a slow runner.
var goDevClient = &http.Client{Timeout: 10 * time.Minute}

// fetchFromGoDev is goBumpFetch over the network: what url serves, or an error when it answers anything but 200.
func fetchFromGoDev(url string) ([]byte, error) {
	response, getError := goDevClient.Get(url)
	if getError != nil {
		return nil, getError
	}
	defer func() {
		_ = response.Body.Close() // Ignored: the body was read whole or its read's error is the one returned.
	}()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", url, response.Status)
	}
	return io.ReadAll(response.Body)
}

// goBumpMovedLine is go-bump's last line once it moved cohere, which the workflow reads the two Gos from.
func goBumpMovedLine(fromGo string, toGo string) string {
	return fmt.Sprintf("go-bump: moved cohere from %s to %s", fromGo, toGo)
}

// goBump moves the checkout at root onto go.dev's newest stable Go, read through fetch, and returns what it says, a
// line each: that cohere already builds with the newest, or each pin it moved, ending on goBumpMovedLine. It refuses,
// writing nothing, on a tarball it can't vouch for or a pin it can't find as it expects.
func goBump(root string, fetch goBumpFetch) ([]string, error) {
	listed, listingError := fetch(goBumpListing)
	if listingError != nil {
		return nil, fmt.Errorf("reading go.dev's listing: %w", listingError)
	}
	listing := []goRelease{}
	if decodeError := json.Unmarshal(listed, &listing); decodeError != nil {
		return nil, fmt.Errorf("reading go.dev's listing as JSON: %w", decodeError)
	}
	newest, found := newestStableGo(listing)
	if !found {
		return nil, errors.New("go.dev's listing holds no stable Go")
	}
	changelog, readError := os.ReadFile(filepath.Join(root, goBumpChangelogFile))
	if readError != nil {
		return nil, readError
	}
	fromGo := changelogBuiltWith(string(changelog))
	if fromGo == "" {
		return nil, fmt.Errorf("%s's %s section names no Go on a `Built with go1.N.P` line", goBumpChangelogFile,
			changelogSeries)
	}
	if goVersionCompare(fromGo, newest.Version) >= 0 {
		return []string{fmt.Sprintf("go-bump: cohere already builds with %s, and go.dev's newest stable Go is %s",
			fromGo, newest.Version)}, nil
	}
	toGo := newest.Version

	// The house Macs' toolchain, the platform their gate compiles for, as go.dev names its tarball.
	filename := toGo + "." + strings.ReplaceAll(macBoxPlatform, "/", "-") + ".tar.gz"
	listedFile := goReleaseFile{}
	for _, file := range newest.Files {
		if file.Filename == filename {
			listedFile = file
		}
	}
	if listedFile.Filename == "" {
		return nil, fmt.Errorf("go.dev's listing of %s names no %s", toGo, filename)
	}
	tarball, tarballError := fetch(goBumpDownloads + filename)
	if tarballError != nil {
		return nil, fmt.Errorf("fetching %s: %w", filename, tarballError)
	}
	tarballSum := sha256.Sum256(tarball)
	if hex.EncodeToString(tarballSum[:]) != listedFile.Sha256 {
		return nil, fmt.Errorf("%s's sha256 is %s, not %q, the one go.dev's listing names", filename,
			hex.EncodeToString(tarballSum[:]), listedFile.Sha256)
	}
	sums, sumsError := goTreeSums(tarball)
	if sumsError != nil {
		return nil, fmt.Errorf("%s: %w", filename, sumsError)
	}
	toDigest := goTreeDigest(sums)

	gateSource, gateError := os.ReadFile(filepath.Join(root, goBumpGateFile))
	if gateError != nil {
		return nil, gateError
	}
	fromDigest, digestError := goStringConstant(gateSource, "macBoxToolchainDigest")
	if digestError != nil {
		return nil, fmt.Errorf("%s: %w", goBumpGateFile, digestError)
	}

	moved := map[string][]byte{}
	said := []string{fmt.Sprintf("go-bump: %s's sha256 is go.dev's, %s, and its tree digests to %s", filename,
		listedFile.Sha256, toDigest)}
	for _, replacement := range goBumpReplacements(fromGo, toGo, fromDigest, toDigest) {
		contents, held := moved[replacement.file]
		if !held {
			read, fileError := os.ReadFile(filepath.Join(root, replacement.file))
			if fileError != nil {
				return nil, fileError
			}
			contents = read
		}
		if found := bytes.Count(contents, []byte(replacement.from)); found != replacement.count {
			return nil, fmt.Errorf("%s names %s as %q %d times, where go-bump moves it %d, so the file is shaped "+
				"otherwise than go-bump knows: move its pin by hand, and go-bump with it", replacement.file,
				replacement.what, strings.TrimPrefix(replacement.from, "\n"), found, replacement.count)
		}
		moved[replacement.file] = bytes.ReplaceAll(contents, []byte(replacement.from), []byte(replacement.to))
		said = append(said, fmt.Sprintf("go-bump: moved %s in %s", replacement.what, replacement.file))
	}

	shared, sharedSaid, sharedError := goBumpSharedReleases(root, toGo, sums)
	if sharedError != nil {
		return nil, sharedError
	}
	if shared != nil {
		moved[goBumpSharedFile] = shared
	}
	said = append(said, sharedSaid)

	// Every pin is found and moved before any file is written, so a refusal leaves the checkout as it was.
	for _, file := range slices.Sorted(maps.Keys(moved)) {
		contents := moved[file]
		if strings.HasSuffix(file, ".go") {
			formatted, formatError := format.Source(contents)
			if formatError != nil {
				return nil, fmt.Errorf("%s once moved doesn't parse: %w", file, formatError)
			}
			contents = formatted
		}
		moved[file] = contents
	}
	for _, file := range slices.Sorted(maps.Keys(moved)) {
		if writeError := os.WriteFile(filepath.Join(root, file), moved[file], 0o644); writeError != nil {
			return nil, writeError
		}
	}
	return append(said, goBumpMovedLine(fromGo, toGo)), nil
}

// goBumpSharedReleases is goBumpSharedFile in the checkout at root with toGo added to sharedReleases, when the tree
// whose sums go-bump read ships the go/build sources TestTheToolchainsGoBuildIsTheCopys holds a shared release to, its
// copiedSources read from goBumpCopiedSourcesFile, or nil when it adds nothing; and what it did, said. When the sources
// differ it leaves the list alone and says which differ: the tests run under toGo then fail asking for the copy to
// move, which is the stop a person is wanted at.
func goBumpSharedReleases(root string, toGo string, sums map[string]string) ([]byte, string, error) {
	testSource, readError := os.ReadFile(filepath.Join(root, goBumpCopiedSourcesFile))
	if readError != nil {
		return nil, "", readError
	}
	copiedSources, sourcesError := goStringMap(testSource, "copiedSources")
	if sourcesError != nil {
		return nil, "", fmt.Errorf("%s: %w", goBumpCopiedSourcesFile, sourcesError)
	}
	differ := []string{}
	for _, source := range slices.Sorted(maps.Keys(copiedSources)) {
		if sums["src/"+source] != copiedSources[source] {
			differ = append(differ, "src/"+source)
		}
	}
	if len(differ) > 0 {
		return nil, fmt.Sprintf("go-bump: left sharedReleases in %s without %s: its %s differ from the copy's, so "+
			"TestTheToolchainsGoBuildIsTheCopys fails under it until the copy moves", goBumpSharedFile, toGo,
			strings.Join(differ, ", ")), nil
	}
	source, sharedError := os.ReadFile(filepath.Join(root, goBumpSharedFile))
	if sharedError != nil {
		return nil, "", sharedError
	}
	added, adds, addedError := withSharedRelease(source, toGo)
	if addedError != nil {
		return nil, "", fmt.Errorf("%s: %w", goBumpSharedFile, addedError)
	}
	if !adds {
		return nil, fmt.Sprintf("go-bump: sharedReleases in %s already lists %s", goBumpSharedFile, toGo), nil
	}
	return added, fmt.Sprintf("go-bump: added %s to sharedReleases in %s, its go/build sources the copy's", toGo,
		goBumpSharedFile), nil
}

// withSharedRelease is source, context.go's, with release added to sharedReleases after the last release it lists: on
// that release's line when the line stays within goBumpLineWidth, and else on a line of its own; and whether it added
// it, which it doesn't to a list that already holds it. It refuses a list not shaped as a map literal whose last entry
// ends in a comma.
func withSharedRelease(source []byte, release string) ([]byte, bool, error) {
	literal, fileSet, literalError := goVariableLiteral(source, "sharedReleases")
	if literalError != nil {
		return nil, false, literalError
	}
	if len(literal.Elts) == 0 {
		return nil, false, errors.New("sharedReleases lists no release to add one after")
	}
	for _, element := range literal.Elts {
		if entry, isEntry := element.(*ast.KeyValueExpr); isEntry {
			if key, isString := entry.Key.(*ast.BasicLit); isString && key.Value == strconv.Quote(release) {
				return source, false, nil
			}
		}
	}
	last := fileSet.Position(literal.Elts[len(literal.Elts)-1].End()).Offset
	if last >= len(source) || source[last] != ',' {
		return nil, false, errors.New("sharedReleases' last release ends in no comma, so a release can't follow it")
	}
	after := last + 1
	lineStart := bytes.LastIndexByte(source[:after], '\n') + 1
	entry := strconv.Quote(release) + ": true,"
	insertion := " " + entry
	if goLineColumns(string(source[lineStart:after])+insertion) > goBumpLineWidth {
		insertion = "\n\t" + entry
	}
	return slices.Concat(source[:after], []byte(insertion), source[after:]), true, nil
}

// goLineColumns is how many columns line takes, a tab counted as goBumpTabWidth.
func goLineColumns(line string) int {
	return len([]rune(line)) + strings.Count(line, "\t")*(goBumpTabWidth-1)
}

// goVariableLiteral is the composite literal source's package-level variable name is set to, with the file set its
// positions are in.
func goVariableLiteral(source []byte, name string) (*ast.CompositeLit, *token.FileSet, error) {
	value, fileSet, valueError := goDeclaredValue(source, token.VAR, name)
	if valueError != nil {
		return nil, nil, valueError
	}
	literal, isLiteral := value.(*ast.CompositeLit)
	if !isLiteral {
		return nil, nil, fmt.Errorf("%s is set to no composite literal", name)
	}
	return literal, fileSet, nil
}

// goStringConstant is the string source's package-level constant name is.
func goStringConstant(source []byte, name string) (string, error) {
	value, _, valueError := goDeclaredValue(source, token.CONST, name)
	if valueError != nil {
		return "", valueError
	}
	return goStringLiteral(value, name)
}

// goStringMap is the map of strings to strings source's package-level variable name is set to, as a literal.
func goStringMap(source []byte, name string) (map[string]string, error) {
	literal, _, literalError := goVariableLiteral(source, name)
	if literalError != nil {
		return nil, literalError
	}
	entries := map[string]string{}
	for _, element := range literal.Elts {
		entry, isEntry := element.(*ast.KeyValueExpr)
		if !isEntry {
			return nil, fmt.Errorf("%s holds an element that is no key and value", name)
		}
		key, keyError := goStringLiteral(entry.Key, name)
		if keyError != nil {
			return nil, keyError
		}
		value, valueError := goStringLiteral(entry.Value, name)
		if valueError != nil {
			return nil, valueError
		}
		entries[key] = value
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("%s holds nothing", name)
	}
	return entries, nil
}

// goStringLiteral is expression's string when it is a string literal, which name, the declaration it is read from,
// says it isn't otherwise.
func goStringLiteral(expression ast.Expr, name string) (string, error) {
	literal, isLiteral := expression.(*ast.BasicLit)
	if !isLiteral || literal.Kind != token.STRING {
		return "", fmt.Errorf("%s holds a value that is no string literal", name)
	}
	return strconv.Unquote(literal.Value)
}

// goDeclaredValue is the value source's package-level declaration of kind, a constant or a variable, gives name, with
// the file set its positions are in, read from the source rather than the binary's own, since go-bump moves a
// checkout's files.
func goDeclaredValue(source []byte, kind token.Token, name string) (ast.Expr, *token.FileSet, error) {
	fileSet := token.NewFileSet()
	parsed, parseError := parser.ParseFile(fileSet, "", source, parser.SkipObjectResolution)
	if parseError != nil {
		return nil, nil, parseError
	}
	for _, declaration := range parsed.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral || general.Tok != kind {
			continue
		}
		for _, specification := range general.Specs {
			value, isValue := specification.(*ast.ValueSpec)
			if !isValue {
				continue
			}
			for index, identifier := range value.Names {
				if identifier.Name == name && index < len(value.Values) {
					return value.Values[index], fileSet, nil
				}
			}
		}
	}
	return nil, nil, fmt.Errorf("it declares no %s %s", kind, name)
}

// goBumpVerb runs go-bump in the working directory's checkout, reading go.dev over the network, and returns its exit
// code: 0 once cohere builds with the newest stable Go, 1 when it refused, and 2 for a command line it refuses.
func goBumpVerb(arguments []string) int {
	if len(arguments) > 0 {
		fmt.Fprintf(streams.Errors, "steward: go-bump takes no arguments, and was given %q\n", arguments)
		return 2
	}
	said, bumpError := goBump(".", fetchFromGoDev)
	if bumpError != nil {
		fmt.Fprintf(streams.Errors, "steward: go-bump refused: %v\n", bumpError)
		return 1
	}
	for _, line := range said {
		fmt.Fprintln(streams.Output, line)
	}
	return 0
}
