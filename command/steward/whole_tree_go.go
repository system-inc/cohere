package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/git_tree"
	"github.com/system-inc/cohere/internal/testing/package_closure"
)

// A whole tree reader that starts go (#a7n5308): guard's tests run go list and go build, so their key and their proof
// take in the one child the list allows, the go of the toolchain that built the keyed binary, whose `bin` is all the
// wrapper's `PATH` holds (wholeTreeWrapper). What that go is and the environment it reads come from the build of the
// readers, which runs in the environment their run will have (buildWholeTreeReaders), and each part is said on a line
// of its own (boxWholeTreeGoMarker).

// boxWholeTreeGoMarker opens each line a build of the whole tree readers says of the go it ran: `root`, `modules` and
// `cache`, each followed by that directory, `toolchain` followed by the digest the build checked that root against
// when it is the pinned toolchain's, `environment` followed by `go env -json` in base64, `cgo` followed by what
// `go env CGO_ENABLED` answers under the build's whole `PATH`, and `variable` followed by a variable's name and its
// value in base64, for every `GO` and `CGO_` variable of the build's environment and every name the build was asked of
// (wholeTreeVariables).
const boxWholeTreeGoMarker = "steward-gate: whole tree go "

// wholeTreeGo is the go a reader's test starts, as the build of the readers found it: its root, whose `bin` the
// wrapper's `PATH` names first; its module cache and its build cache, which a test may read under; its `go env -json`,
// each setting by name; each variable of the build's environment the build said, by its value, `CGO_ENABLED` held at
// what go answered under the build's whole `PATH` (readWholeTreeGo); and toolchain, the digest of its root
// (goRootDigest), which is what a key holds of it, as the build said it or the job read it, empty until either has. The
// root and the caches are the read proof's and the wrapper's alone; a key holds the settings and variables path-free
// (keyedSettings, keyedVariables).
type wholeTreeGo struct {
	root          string
	modules       string
	cache         string
	settingValues map[string]string
	variables     map[string]string
	toolchain     string
	// verdictCacheProgram is the build's `GOCACHEPROG` when it is the runner's own verdict-cache program over its
	// shared folder (runnerVerdictCache), which a key names by its role, empty for any other (wholeTreeRoles).
	verdictCacheProgram string
}

// buildCaches are the directories a reader that starts go may read under as go's build cache (goBuildCaches): the one
// go env answered, and each other variable of goBuildCaches the build said a value of, by its absolute path.
func (child *wholeTreeGo) buildCaches() []string {
	caches := []string{child.cache}
	for _, name := range slices.Sorted(maps.Keys(goBuildCaches)) {
		if value := child.variables[name]; filepath.IsAbs(value) && !slices.Contains(caches, value) {
			caches = append(caches, value)
		}
	}
	return caches
}

// poolMovedVariables are what moves between two runs of one toolchain over one tree, so no part of a key or a digest
// holds them: `GOMAXPROCS`, which steward's pool sets by its load, and `GOGCCFLAGS`, which go env reports with a
// -ffile-prefix-map naming a build directory of its own each run (golang/go#42628), and whose rest follows `GOARCH`
// and `CC`, which the settings hold, as load leaves it out (CgoToolchainNames). `GOFLAGS`' -p, which a box's core
// budget sets (sharedBoxGate), is the other, taken out by withoutPoolFlags.
var poolMovedVariables = []string{"GOMAXPROCS", "GOGCCFLAGS"}

// readWholeTreeGo is the go the build of the readers said (boxWholeTreeGoMarker), or why output says none: a build
// that says no root, module cache, build cache, environment or `CGO_ENABLED` names no go a key could hold.
func readWholeTreeGo(output []byte) (*wholeTreeGo, error) {
	child := &wholeTreeGo{variables: map[string]string{}}
	var settings []byte
	cgo := ""
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	scanner.Buffer(make([]byte, 0, 1<<16), 1<<24)
	for scanner.Scan() {
		said, isGo := strings.CutPrefix(scanner.Text(), boxWholeTreeGoMarker)
		if !isGo {
			continue
		}
		kind, rest, _ := strings.Cut(said, " ")
		switch kind {
		case "root":
			child.root = rest
		case "toolchain":
			child.toolchain = rest
		case "modules":
			child.modules = rest
		case "cache":
			child.cache = rest
		case "cgo":
			cgo = rest
		case "environment":
			decoded, decodeError := base64.StdEncoding.DecodeString(rest)
			if decodeError != nil {
				return nil, fmt.Errorf("the build's go environment doesn't decode: %w", decodeError)
			}
			settings = decoded
		case "variable":
			name, encoded, _ := strings.Cut(rest, " ")
			value, decodeError := base64.StdEncoding.DecodeString(encoded)
			if decodeError != nil {
				return nil, fmt.Errorf("the build's %s doesn't decode: %w", name, decodeError)
			}
			child.variables[name] = strings.TrimSuffix(string(value), "\n")
		}
	}
	if scanError := scanner.Err(); scanError != nil {
		return nil, scanError
	}
	for _, part := range []struct{ name, value string }{
		{"root", child.root}, {"module cache", child.modules}, {"build cache", child.cache},
		{"environment", string(settings)},
	} {
		if strings.TrimSpace(part.value) == "" {
			return nil, fmt.Errorf("the build said no go %s", part.name)
		}
	}
	if cgo != "0" && cgo != "1" {
		return nil, fmt.Errorf("the build's go said CGO_ENABLED %q, neither 0 nor 1", cgo)
	}
	// The value go answered whether or not the environment set it, which the wrapper exports to a reader that starts
	// go, so its go child never decides cgo's default by looking cc up on the narrow `PATH` it runs with.
	child.variables["CGO_ENABLED"] = cgo
	if decodeError := json.Unmarshal(settings, &child.settingValues); decodeError != nil {
		return nil, fmt.Errorf("the build's go env -json doesn't read: %w", decodeError)
	}
	return child, nil
}

// keyedSettings is the digest of child's `go env -json` settings for a reader's key over the tree copied at tree, with
// what the pool moves taken out (poolMovedVariables, withoutPoolFlags), so a load that gave the build other threads
// moves nothing, and each path in them path-free (wholeTreePlaces.keyedDigest): `GOROOT` and `GOTOOLDIR` from go's
// root, `GOMOD` and `GOWORK` from the tree's, and the caches and the go path by their roles. A setting naming a path
// anywhere else is why there is none.
func (child *wholeTreeGo) keyedSettings(tree string) (string, error) {
	return wholeTreePlaces{tree: tree, goRoot: child.root, verdictCacheProgram: child.verdictCacheProgram}.keyedDigest(
		child.settingValues)
}

// variablesDigest is the sha256 of values, each `name=value` in name order, the pool's own taken out.
func variablesDigest(values map[string]string) string {
	hash := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(values)) {
		if slices.Contains(poolMovedVariables, name) {
			continue
		}
		value := values[name]
		if name == "GOFLAGS" {
			value = withoutPoolFlags(value)
		}
		fmt.Fprintf(hash, "%s=%s\x00", name, value)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// withoutPoolFlags is goFlags less any -p, as `-p=N` or `-p N`, which says how many packages go builds at once and
// never what it builds: a box's core budget sets one there (sharedBoxGate), and steward's pool puts its own on each go
// command's line instead (goShareArguments).
func withoutPoolFlags(goFlags string) string {
	fields := strings.Fields(goFlags)
	kept := []string{}
	for index := 0; index < len(fields); index++ {
		if strings.HasPrefix(fields[index], "-p=") {
			continue
		}
		if fields[index] == "-p" {
			index++
			continue
		}
		kept = append(kept, fields[index])
	}
	return strings.Join(kept, " ")
}

// keyedVariables is the digest of child's `GO` and `CGO_` variables for a reader's key over the tree copied at tree,
// the pool's own taken out and each path in them path-free, as keyedSettings takes the settings, or why a variable
// names a path no key can.
func (child *wholeTreeGo) keyedVariables(tree string) (string, error) {
	values := map[string]string{}
	for name, value := range child.variables {
		if strings.HasPrefix(name, "GO") || strings.HasPrefix(name, "CGO_") {
			values[name] = value
		}
	}
	return wholeTreePlaces{tree: tree, goRoot: child.root, verdictCacheProgram: child.verdictCacheProgram}.keyedDigest(
		values)
}

// goChildModuleFiles are the files besides a package's own that a go child reads to resolve a build: each module's
// go.mod and go.sum, the workspace's go.work and go.work.sum, and a vendored build's modules.txt.
var goChildModuleFiles = []string{"go.mod", "go.sum", "go.work", "go.work.sum"}

// goChildReads is what a go a reader's test starts reads in the tree, which no test log shows, so a reader that starts
// go is keyed and proven on it by construction rather than by its own patterns (#a7n5308): every file go/build matches
// to a package, the .go files and package_closure.BuildSourceSuffixes' (go/build's list, a .syso among them), each
// module file (isGoModuleFile), and every file below a package whose files or test files embed, which is a superset of
// what its patterns embed. graph is the tree's packages as git holds them (readImportGraph).
func goChildReads(graph importGraph) func(entryPath string) bool {
	return func(entryPath string) bool {
		extension := path.Ext(entryPath)
		return extension == ".go" || slices.Contains(package_closure.BuildSourceSuffixes, extension) ||
			isGoModuleFile(entryPath) || package_closure.Below(graph.embeds, entryPath) ||
			package_closure.Below(graph.testEmbeds, entryPath)
	}
}

// goChildReadsOf is every, what any go child reads (goChildReads), narrowed for a reader that names the packages its go
// child starts from (whole_tree_readers.Reader.GoChildPackages, #xc18hvv) to the files of those and of each package of
// ours they import (package_closure.Closure.Holds), beside every module file, which go reads whichever packages it
// lists. They are read from the tree copied at tree, whose paths listing holds and which is its `HEAD` alone wherever a
// key is read (wholeTreeStage.plan). Nil every, a tree whose packages couldn't be read, stays nil.
//
// Each path is held as a case-insensitive volume finds it, macOS's default, where go asks for go.mod and reads Go.mod:
// a module file, a package's file or one the reader judges, however its letters are cased. A tree that holds a symbolic
// link is refused, since a read through one is of a file the key would hold by the link's name alone.
func goChildReadsOf(reader whole_tree_readers.Reader, tree string, listing *treeListing,
	every func(entryPath string) bool) (func(entryPath string) bool, error) {
	if len(reader.GoChildPackages) == 0 || every == nil {
		return every, nil
	}
	for _, entryPath := range slices.Sorted(maps.Keys(listing.modes)) {
		if listing.modes[entryPath] == git_tree.ModeSymbolicLink {
			return nil, fmt.Errorf("it names the packages its go child starts from, and the tree holds a symbolic "+
				"link, %s, whose target its key wouldn't hold", entryPath)
		}
	}
	for _, pattern := range reader.Judges {
		if pattern != strings.ToLower(pattern) {
			return nil, fmt.Errorf("it judges %q, a pattern with a capital, which no path matches once its letters "+
				"are folded", pattern)
		}
	}
	closure, readError := package_closure.Read(os.DirFS(tree), reader.GoChildPackages)
	if readError != nil {
		return nil, fmt.Errorf("the packages its go child starts from: %w", readError)
	}
	return func(entryPath string) bool {
		if closure.Holds(entryPath) || isGoModuleFile(strings.ToLower(entryPath)) {
			return true
		}
		_, isJudged := reader.JudgedBy(strings.ToLower(entryPath))
		return isJudged
	}, nil
}

// isGoModuleFile reports whether entryPath is a file go resolves a build through (goChildModuleFiles, and a vendored
// build's modules.txt), wherever it lies.
func isGoModuleFile(entryPath string) bool {
	return slices.Contains(goChildModuleFiles, path.Base(entryPath)) ||
		strings.HasSuffix("/"+entryPath, "/vendor/modules.txt")
}
