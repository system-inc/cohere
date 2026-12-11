package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// A whole tree reader's key holds what each of its inputs is, never where it lies on this machine (#zbaxvhs), so the
// same tools at other paths, a Mac's proof and Shackler's job, name one key and one verdict store folder
// (readerVerdictStore), and a different tool names another. A path the tree or go's root holds is named from that
// root (wholeTreePlaces.keyed); a place no answer turns on, a cache or the wrapper's temporary root, by its role; and a
// tool by its version and digest beside its path, which only the read proof and the scripts that run it hold. A value
// naming a path anywhere else, whose content no key reads, gives its reader no key.

// keyedTreeRole and keyedGoRootRole are what a key names the copied tree's root and its go's root by, each path beneath
// either written after it.
const (
	keyedTreeRole   = "<tree>"
	keyedGoRootRole = "<go root>"
)

// keyedReaderDirectory, keyedTemporaryRoot and the `PATH` roles are what a key holds of the variables the wrapper sets,
// in place of their paths (integrateJobRun.wholeTreeValue): `PWD`, the reader's directory, which the key's reader
// input names from the tree's root; `TMPDIR` and `GOTMPDIR`, the root the wrapper makes fresh for each run and removes
// after, whose place no verdict turns on; and each directory of `PATH` by what it holds, each of which the key holds
// by what it is. A unix socket's path is capped at 104 bytes on macOS, and Shackler's temporary root is about 110
// characters, so a reader that made sockets there could pass at one place and fail at another; no reader does.
const (
	keyedReaderDirectory = "<the reader's directory in the tree>"
	keyedTemporaryRoot   = "<the wrapper's temporary root>"
	keyedGoBin           = "<go's bin>"
	keyedGitScript       = "<git's script>"
	keyedCcScript        = "<cc's script>"
	keyedGoWitness       = "<the go that holds the -race run out of the tree>"
)

// keyedVerdictCacheProgram is what a key names the runner's own verdict-cache program by (wholeTreeRoles).
const keyedVerdictCacheProgram = "<the runner's verdict-cache program>"

// goBuildCaches are the variables whose value is go's content-addressed build cache, by the role a key names each by:
// `GOCACHE`, and `COHERE_TESTS_GO_CACHE`, the build cache a sealed test hands every go command it starts
// (own_go_cache.Seal), which the integrate job keeps beside its own between jobs. No answer turns on where either lies
// or what it holds besides, so a key names each by its role (wholeTreeRoles) and a reader that starts go may read
// under each (wholeTreeGo.buildCaches). One definition both read: the tests' cache once had a role and no reads, so a
// keyed reader whose tests opened entries there was refused (J-7xshaa7), and before that neither (J-5bfy113).
var goBuildCaches = map[string]string{
	"GOCACHE":                         "<the build cache>",
	own_go_cache.TestsGoCacheVariable: "<the tests' Go cache>",
}

// withGoBuildCaches is roles with each of goBuildCaches added.
func withGoBuildCaches(roles map[string]string) map[string]string {
	maps.Copy(roles, goBuildCaches)
	return roles
}

// wholeTreeRoles are the go settings and variables whose value is a place no answer of a reader's turns on, each keyed
// by its role when its value is one absolute path, and literally otherwise, so `GOENV=off` or a `GOPATH` list keys
// apart from a file there, its paths named or refused as any value's are (keyed). The roles are: go's build cache and
// its module cache, which hold what they hold by content and version; the go path and its bin, which a build in module
// mode reads nothing from; the go env file, whose settings go env reports in the others; telemetry's directory; and
// the temporary root. What a reader's go child reads of the module cache is pinned in its key: the go.sum files it
// reads in the tree are in the contents part for every reader that starts go (goChildReads), so a cache at another
// place, or holding other versions besides, answers its builds alike.
//
// `GOCACHEPROG` is a command line, and takes its role, keyedVerdictCacheProgram, only when it is the runner's own
// verdict-cache program over its shared folder (runnerVerdictCache), since what that program serves is go's build
// cache, content-addressed as `GOCACHE` is, its snapshot, owned folder and notes folder only where this job keeps
// them. Any other program is keyed literally, so one named by its whole path gives no key.
//
// Go's build caches take their roles from goBuildCaches, the one definition the read proof reads too.
var wholeTreeRoles = withGoBuildCaches(map[string]string{
	"GOMODCACHE":     "<the module cache>",
	"GOPATH":         "<the go path>",
	"GOBIN":          "<the go path's bin>",
	"GOENV":          "<the go env file>",
	"GOTELEMETRYDIR": "<telemetry's directory>",
	"GOTMPDIR":       "<the temporary root>",
})

// wholeTreePathPattern is an absolute path in a value: a slash, then no second slash, at the value's start, after a
// space, `=`, `:` or `,`, or after a flag's dash and letters, up to the next space, `=`, `:` or `,`, so
// `-modfile=/x/go.mod` and cgo's `-I/opt/include` each hold one and a proxy's `https://` none.
var wholeTreePathPattern = regexp.MustCompile(`(?:^|[\s=:,]|-[A-Za-z]+)(/[^/\s=:,][^\s=:,]*|/$)`)

// wholeTreePlaces are where this job copied its tree and found its go, which a key names each path from (keyed).
type wholeTreePlaces struct {
	tree   string
	goRoot string
	// verdictCacheProgram is the runner's own verdict-cache program, the one `GOCACHEPROG` a key names by its role
	// (wholeTreeGo.verdictCacheProgram), empty when the job's is none or another.
	verdictCacheProgram string
}

// keyed is value with each absolute path in it written from the tree's root, as keyedTreeRole and the slash path
// beneath, or from go's root, as keyedGoRootRole and the path beneath, and every path it holds anywhere else, which no
// key can name without naming this machine.
func (places wholeTreePlaces) keyed(value string) (string, []string) {
	elsewhere := []string{}
	var written strings.Builder
	last := 0
	for _, found := range wholeTreePathPattern.FindAllStringSubmatchIndex(value, -1) {
		// The path is the submatch, what comes before it within the match the separator or the flag kept as it is.
		start, end := found[2], found[3]
		path := value[start:end]
		named := path
		for _, place := range []struct{ root, role string }{
			{places.tree, keyedTreeRole}, {places.goRoot, keyedGoRootRole},
		} {
			if place.root == "" || named != path {
				continue
			}
			if relative, inside := treeRelative(nil, place.root, path); inside {
				named = place.role
				if relative != "." {
					named += "/" + filepath.ToSlash(relative)
				}
			}
		}
		if named == path {
			elsewhere = append(elsewhere, path)
		}
		written.WriteString(value[last:start])
		written.WriteString(named)
		last = end
	}
	written.WriteString(value[last:])
	return written.String(), elsewhere
}

// keyedVariable is value, the variable name's, as a key holds it: its role when name has one and value is one absolute
// path (wholeTreeRoles), else value with its paths named from the tree or go's root (keyed), with every path it holds
// anywhere else. A reader's declared variables and a go's settings are keyed by it alike.
func (places wholeTreePlaces) keyedVariable(name string, value string) (string, []string) {
	if role, isRole := wholeTreeRoles[name]; isRole && filepath.IsAbs(value) &&
		!strings.ContainsRune(value, filepath.ListSeparator) {
		return role, nil
	}
	return places.keyed(value)
}

// keyedDigest is the digest of values, a go's settings or variables by name, as variablesDigest takes them, the
// pool's own out, with each role's value its role (wholeTreeRoles) and every other's paths named from the tree or go's
// root (keyed); or why one names a path anywhere else.
func (places wholeTreePlaces) keyedDigest(values map[string]string) (string, error) {
	written := map[string]string{}
	refused := []string{}
	for _, name := range slices.Sorted(maps.Keys(values)) {
		value := values[name]
		// What the pool moves, `GOGCCFLAGS`' build directory of its own each run among it, is no part of the digest,
		// so no path in it is either.
		if slices.Contains(poolMovedVariables, name) {
			continue
		}
		if name == "GOCACHEPROG" && places.verdictCacheProgram != "" &&
			strings.TrimSpace(value) == places.verdictCacheProgram {
			written[name] = keyedVerdictCacheProgram
			continue
		}
		keyedValue, elsewhere := places.keyedVariable(name, value)
		for _, path := range elsewhere {
			refused = append(refused, name+" names "+path)
		}
		if left := unnamedPathLeft(keyedValue); left != "" {
			refused = append(refused, name+" holds "+left)
		}
		written[name] = keyedValue
	}
	if len(refused) > 0 {
		return "", fmt.Errorf("its go's %s, outside the tree and go's root, which no key can name without naming this "+
			"machine", strings.Join(refused, ", "))
	}
	return variablesDigest(written), nil
}

// wholeTreeUrlHost is a URL's scheme and host that may stand in a key's text, a proxy's `https://proxy.golang.org`
// among them, never `file://`, whose path is this machine's.
var wholeTreeUrlHost = regexp.MustCompile(`https?://[^/\s,|]+`)

// unnamedPathLeft is the first path text still holds once its paths were named (keyed) that no key can name, empty
// when it holds none. One is an absolute path: a slash that begins a path, at the start or after anything but a name's
// own characters or a role's `>`, an http or https URL's scheme and host aside, so a path the naming pattern can't see,
// after a quote, `@`, `;` or `(`, or in a `file://` URL, gives its reader no key rather than standing in the key as
// this machine's text. The other is a path with a `..` segment, `-overlay=../../x`, which read from where its reader
// runs names a place outside the tree that differs from machine to machine.
func unnamedPathLeft(text string) string {
	stripped := wholeTreeUrlHost.ReplaceAllString(text, "")
	for _, word := range strings.FieldsFunc(stripped, func(character rune) bool {
		return strings.ContainsRune(" \t\n=:,;'\"@()", character)
	}) {
		if slices.Contains(strings.Split(word, "/"), "..") {
			return word
		}
	}
	for index := 0; index < len(stripped); index++ {
		if stripped[index] != '/' {
			continue
		}
		if index > 0 {
			previous := stripped[index-1]
			if previous == '>' || previous == '.' || previous == '_' || previous == '-' || previous == '*' ||
				previous == '+' || previous == '~' || ('0' <= previous && previous <= '9') ||
				('a' <= previous && previous <= 'z') || ('A' <= previous && previous <= 'Z') {
				continue
			}
		}
		end := strings.IndexAny(stripped[index:], " \t\n\"'")
		if end < 0 {
			return stripped[index:]
		}
		return stripped[index : index+end]
	}
	return ""
}

// wholeTreeRootShape is what a key holds of a root that a reader's test can read the whole path of, through os.Getwd,
// t.TempDir or what git prints, without any read its proof would see: whether the path as given reaches it through a
// link, as /var and /tmp do on macOS, which code comparing a path with its real path or with git's answers by. And
// it is why no key can stand for that root wherever another machine copies it, empty when one can: a byte outside
// letters, digits, `.`, `_`, `-` and `/`, which a reader shelling out with the path unquoted reads otherwise; or a
// segment, as given or by its real path, that starts with a dot or an underscore, or is testdata, vendor or
// node_modules, which go and the house's walks treat apart. A path's length is no part of it: macOS caps a socket's
// path at 104 bytes, and no whole tree reader makes one.
func wholeTreeRootShape(root string) (string, string) {
	given, real := filepath.Clean(root), resolvedPath(root)
	for _, spelled := range []string{given, real} {
		if strings.ContainsFunc(spelled, func(character rune) bool {
			return !(character == '.' || character == '_' || character == '-' || character == '/' ||
				('0' <= character && character <= '9') || ('a' <= character && character <= 'z') ||
				('A' <= character && character <= 'Z'))
		}) {
			return "", fmt.Sprintf("the root %q holds a byte outside letters, digits, `.`, `_`, `-` and `/`, so a "+
				"key can't stand for it wherever another machine copies it", spelled)
		}
		for segment := range strings.SplitSeq(filepath.ToSlash(spelled), "/") {
			if strings.HasPrefix(segment, ".") || strings.HasPrefix(segment, "_") || segment == "testdata" ||
				segment == "vendor" || segment == "node_modules" {
				return "", fmt.Sprintf("the root %s has a segment %q, which go and the house's walks treat apart, so "+
					"a key can't stand for it wherever another machine copies it", spelled, segment)
			}
		}
	}
	if given != real {
		return "reached through a link", ""
	}
	return "reached directly", ""
}
