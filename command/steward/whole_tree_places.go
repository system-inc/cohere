package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// A whole tree reader's key holds what each of its inputs is, never where it lies on this machine (#zbaxvhs), so the
// same tools at other paths, a Mac's proof and Shackler's job, name one key and one verdict store folder
// (readerVerdictStore), and a different tool names another. A path the tree or go's root holds is named from that
// root (wholeTreePlaces.keyed); a place no answer turns on, a cache or the wrapper's temporary root, by its role; and a
// tool by its version and digest beside its path, which only the read proof and the scripts that run it hold. A value
// naming a path anywhere else, whose content no key reads, gives its reader no key.

// keyedTreeRole and keyedGoRootRole are what a key names the laid tree's root and its go's root by, each path beneath
// either written after it.
const (
	keyedTreeRole   = "<tree>"
	keyedGoRootRole = "<go root>"
)

// keyedReaderDirectory, keyedTemporaryRoot and the PATH roles are what a key holds of the variables the wrapper sets,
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

// wholeTreeRoles are the go settings and variables whose value is a place no answer of a reader's turns on, each
// keyed by its role whenever it is set: go's build cache, its cache program and its module cache, which hold what they
// hold by content and version, the module versions a reader reads pinned by the go.sum it judges; the go path and its
// bin, which a build in module mode reads nothing from; the go env file, whose settings go env reports in the others;
// telemetry's directory; and the temporary root.
var wholeTreeRoles = map[string]string{
	"GOCACHE":        "<the build cache>",
	"GOCACHEPROG":    "<the build cache's program>",
	"GOMODCACHE":     "<the module cache>",
	"GOPATH":         "<the go path>",
	"GOBIN":          "<the go path's bin>",
	"GOENV":          "<the go env file>",
	"GOTELEMETRYDIR": "<telemetry's directory>",
	"GOTMPDIR":       "<the temporary root>",
}

// wholeTreePathPattern is an absolute path in a value: a slash, then no second slash, at the value's start, after a
// space, `=`, `:` or `,`, or after a flag's dash and letters, up to the next space, `=`, `:` or `,`, so
// `-modfile=/x/go.mod` and cgo's `-I/opt/include` each hold one and a proxy's `https://` none.
var wholeTreePathPattern = regexp.MustCompile(`(?:^|[\s=:,]|-[A-Za-z]+)(/[^/\s=:,][^\s=:,]*|/$)`)

// wholeTreePlaces are where this job laid its tree and found its go, which a key names each path from (keyed).
type wholeTreePlaces struct {
	tree   string
	goRoot string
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
			if relative, inside := treeRelative(place.root, path); inside {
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
		if role, isRole := wholeTreeRoles[name]; isRole && value != "" {
			written[name] = role
			continue
		}
		keyedValue, elsewhere := places.keyed(value)
		for _, path := range elsewhere {
			refused = append(refused, name+" names "+path)
		}
		written[name] = keyedValue
	}
	if len(refused) > 0 {
		return "", fmt.Errorf("its go's %s, outside the tree and go's root, which no key can name without naming this "+
			"machine", strings.Join(refused, ", "))
	}
	return variablesDigest(written), nil
}

// rootShapeRefusal is why no key can stand for the laid tree at root wherever another machine lays it, empty when one
// can: a segment of its path, as given or by its real path, that starts with a dot or an underscore, or is testdata,
// vendor or node_modules. go and the house's walks treat such a directory apart, so code that reads the root's own
// path, a check for such a segment over a whole path, could answer otherwise at a place without one.
func rootShapeRefusal(root string) string {
	for _, spelled := range []string{filepath.Clean(root), resolvedPath(root)} {
		for segment := range strings.SplitSeq(filepath.ToSlash(spelled), "/") {
			if strings.HasPrefix(segment, ".") || strings.HasPrefix(segment, "_") || segment == "testdata" ||
				segment == "vendor" || segment == "node_modules" {
				return fmt.Sprintf("the laid tree's root %s has a segment %q, which go and the house's walks treat "+
					"apart, so a key can't stand for it wherever another machine lays it", spelled, segment)
			}
		}
	}
	return ""
}
