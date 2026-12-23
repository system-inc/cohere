package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/git_tree"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/testing/go_types"
	"github.com/system-inc/cohere/internal/testing/tagged_tests"
)

// What doesn't compile on Linux, found on a Mac (#pjrsrja). Every landing is judged on a Mac, and cohere on the tree
// type-checks Linux without a build tag and each tag on the Mac alone (project.BuildsFor), so a test file built with a
// tag that named a darwin file's helper landed green and compiled nowhere on Linux (#1463).
//
// The packages are type-checked from source, tests and all (go_types.Load), which compiles nothing: a go vet for
// Linux writes 9 GB of a second platform's archives into the Go cache, and stops at a package's first error. Two
// things a compile refuses are therefore not seen here: a `//go:embed` whose pattern matches no file, which fails on
// the Mac too, and a function with no body, which only a file built for Linux alone could hide from the Mac.
//
// readLinuxTypes is handed its packages and answers what it read, so each caller picks the packages and says the
// refusal its own way.

// linuxTypesSystem and linuxTypesArchitecture are the platform the types are read for, the Linux a release ships.
const (
	linuxTypesSystem       = "linux"
	linuxTypesArchitecture = "amd64"
	linuxTypesPlatform     = linuxTypesSystem + "/" + linuxTypesArchitecture
)

// linuxTypesErrorsShown is how many errors a refusal lists; the rest are counted.
const linuxTypesErrorsShown = 20

// linuxTypesTags are the build tags the types are read under, sorted, each once: every tag a tagged job runs tests
// with (tagged_tests.Rows), and `race`, which the race detector sets.
func linuxTypesTags() []string {
	tags := []string{"race"}
	for _, row := range tagged_tests.Rows {
		tags = append(tags, row.Tag)
	}
	slices.Sort(tags)
	return slices.Compact(tags)
}

// linuxTypesError is one error in a package of ours, its file named from the tree's root, and the tags it is under.
type linuxTypesError struct {
	said string
	tags []string
}

// linuxTypes is what readLinuxTypes read: how many of our packages it checked under each tag (checked), each
// error in one of ours once, in the order read (errors), and each package that isn't ours and has one (elsewhere).
type linuxTypes struct {
	checked   []linuxTypesChecked
	errors    []linuxTypesError
	elsewhere []string
}

// linuxTypesChecked is one tag and how many of our packages were checked under it, their tests with them.
type linuxTypesChecked struct {
	tag      string
	packages int
}

// readLinuxTypes type-checks the packages patterns name in tree, and everything they import, for Linux under each of
// tags, in environment, a step's share, on its part of that share's cores (linuxTypesWidth), and stops when stopping
// ends. ours says which import paths are our own packages. A load that failed or was stopped, or one that found none of
// ours, is an error, since nothing was then checked.
func readLinuxTypes(stopping context.Context, tree string, patterns []string, tags []string, environment []string,
	ours func(importPath string) bool) (linuxTypes, error) {
	read := linuxTypes{}
	// What a load held is gigabytes, given back to the system before the tests start beside this process.
	defer debug.FreeOSMemory()
	for _, tag := range tags {
		loaded, loadError := go_types.LoadUntil(stopping, linuxTypesLoad(tree, tag, environment), patterns...)
		if loadError != nil {
			return linuxTypes{}, fmt.Errorf("under the tag %s: %w", tag, loadError)
		}
		checked := linuxTypesChecked{tag: tag}
		for _, root := range loaded.Roots {
			if ours(root.ImportPath) {
				checked.packages++
			}
		}
		if checked.packages == 0 {
			return linuxTypes{}, fmt.Errorf("under the tag %s: %s name none of our packages", tag,
				strings.Join(patterns, " "))
		}
		read.checked = append(read.checked, checked)
		for _, each := range loaded.Source {
			for _, found := range each.Errors {
				read.note(tree, tag, each.ImportPath, found, ours)
			}
		}
	}
	return read, nil
}

// note adds found, an error of the package at importPath under tag, to read: one of ours with its file from tree, once
// however many of the package's test builds repeat it, and any other by its package alone.
func (read *linuxTypes) note(tree string, tag string, importPath string, found error,
	ours func(importPath string) bool) {
	// A test build is named `<path> [<tested>.test]`, and an external test package `<path>_test` in it.
	tested, _, _ := strings.Cut(importPath, " [")
	if !ours(strings.TrimSuffix(tested, "_test")) {
		if !slices.Contains(read.elsewhere, tested) {
			read.elsewhere = append(read.elsewhere, tested)
		}
		return
	}
	said := found.Error()
	// go names a file under the tree as it was handed it or by its real path.
	for _, root := range []string{tree, resolvedPath(tree)} {
		said = strings.ReplaceAll(said, root+string(filepath.Separator), "")
	}
	said = strings.Join(strings.Fields(said), " ")
	index := slices.IndexFunc(read.errors, func(held linuxTypesError) bool { return held.said == said })
	if index < 0 {
		read.errors = append(read.errors, linuxTypesError{said: said, tags: []string{tag}})
		return
	}
	if !slices.Contains(read.errors[index].tags, tag) {
		read.errors[index].tags = append(read.errors[index].tags, tag)
	}
}

// refusal is why what was read doesn't compile on Linux, empty when it does: each error in our own packages with its
// file, its line and its tags, at most linuxTypesErrorsShown and the rest counted. Errors in other packages alone are
// a refusal too, naming the packages, since ours don't build on what doesn't compile.
func (read linuxTypes) refusal() string {
	if len(read.errors) == 0 {
		if len(read.elsewhere) == 0 {
			return ""
		}
		return "a package ours import doesn't compile for " + linuxTypesPlatform + ", so ours don't either: " +
			strings.Join(read.elsewhere, ", ")
	}
	counted := fmt.Sprintf("%d errors", len(read.errors))
	if len(read.errors) == 1 {
		counted = "1 error"
	}
	lines := []string{"this doesn't compile for " + linuxTypesPlatform + ", " + counted + "; the landing's own tests " +
		"run on a Mac, so nothing else here would say so"}
	for _, each := range read.errors[:min(len(read.errors), linuxTypesErrorsShown)] {
		lines = append(lines, "  "+each.said+" (-tags "+strings.Join(each.tags, ", -tags ")+")")
	}
	if more := len(read.errors) - linuxTypesErrorsShown; more > 0 {
		lines = append(lines, fmt.Sprintf("  and %d more", more))
	}
	return strings.Join(lines, "\n")
}

// said is what a pass says was checked: the platform, and how many of our packages under each tag.
func (read linuxTypes) said() string {
	counts := []string{}
	for _, each := range read.checked {
		counts = append(counts, fmt.Sprintf("%d under -tags %s", each.packages, each.tag))
	}
	return "our packages type-checked for " + linuxTypesPlatform + ", " + strings.Join(counts, ", ")
}

// linuxTypesCoresPart is the part of its share's cores the type-check takes, and linuxTypesCoresLeast the fewest: a
// quarter, since it runs beside go vet, the rule CPU budget, the unit isolation and cohere on the tree, which are the
// ones the job is waiting on, and never under two, since on one it outlasts them all and the job waits on it alone.
const (
	linuxTypesCoresPart  = 4
	linuxTypesCoresLeast = 2
)

// linuxTypesWidth is how many cores the type-check takes of environment, a step's share (coresVariable).
func linuxTypesWidth(environment []string) int {
	// Ignored: a share that names no cores gives the fewest.
	cores, _ := strconv.Atoi(environmentValue(environment, coresVariable))
	return max(linuxTypesCoresLeast, cores/linuxTypesCoresPart)
}

// linuxTypesLoad is the load of tree for Linux under tag, in environment: cgo off, as a build for another platform is,
// tag beside environment's own `GOFLAGS`, which a setting of it replaces whole, and its packages and its go commands
// held to linuxTypesWidth.
func linuxTypesLoad(tree string, tag string, environment []string) go_types.Configuration {
	width := linuxTypesWidth(environment)
	flags := strings.TrimSpace(environmentValue(environment, "GOFLAGS") + " -tags=" + tag)
	return go_types.Configuration{Directory: tree, Tests: true, Width: width, Environment: slices.Concat(environment,
		[]string{"GOOS=" + linuxTypesSystem, "GOARCH=" + linuxTypesArchitecture, "CGO_ENABLED=0",
			"GOFLAGS=" + flags, "GOMAXPROCS=" + strconv.Itoa(width)})}
}

// linuxTypesKey keys the landing's check for the replay store by everything it reads, from the tree's `HEAD` in git
// alone: every Go file, whatever its tags or its folder, and every file of a kind go lists beside them, by path and
// object; the files that pin the modules, and each submodule's pin; and the go that lists the packages, whose standard
// library they are checked against, which toolchain answers. The check's own code and its tags are Go files of the
// tree. A landing that touches none of them replays the last pass. A toolchain that doesn't answer gives no key, so
// the check runs and says why itself.
func linuxTypesKey(toolchain func() (string, error)) func(root string) (string, []string, error) {
	return func(root string) (string, []string, error) {
		listing, listError := readTreeListing(root, "HEAD")
		if listError != nil {
			return "", nil, listError
		}
		answered, toolchainError := toolchain()
		if toolchainError != nil {
			return "", nil, toolchainError
		}
		inputs, sources := []string{"toolchain " + answered}, []string{}
		for entryPath, object := range listing.objects {
			switch {
			case slices.Contains(buildModuleFiles, path.Base(entryPath)) ||
				listing.modes[entryPath] == git_tree.ModeGitlink:
				inputs = append(inputs, entryPath+" "+object)
			case path.Ext(entryPath) == ".go" ||
				slices.Contains(whole_tree_readers.BuildSourceSuffixes, path.Ext(entryPath)):
				sources = append(sources, entryPath+" "+object)
			}
		}
		slices.Sort(sources)
		// The thousands of sources are one input, their digest, so a record stays a page.
		digest := sha256.Sum256([]byte(strings.Join(sources, "\n")))
		inputs = append(inputs, "sources "+hex.EncodeToString(digest[:]))
		slices.Sort(inputs)
		key := sha256.Sum256([]byte(strings.Join(inputs, "\n")))
		return hex.EncodeToString(key[:]), inputs, nil
	}
}

// ownedImports says whether an import path is a package of one of covered's modules, the ones the gate judges. A
// module inside a submodule is its upstream's, and none of them.
func ownedImports(covered project.Workspace) func(importPath string) bool {
	owned := []string{}
	for _, module := range covered.Modules {
		if named := modulePath(filepath.Join(covered.Root, filepath.FromSlash(module.Directory)),
			module.Path); named != "" {
			owned = append(owned, named)
		}
	}
	return func(importPath string) bool {
		return slices.ContainsFunc(owned, func(module string) bool {
			return importPath == module || strings.HasPrefix(importPath, module+"/")
		})
	}
}

// checkLinuxTypes is the landing's check: every package of every module covered gates, in tree, for Linux under each
// of linuxTypesTags, stopped when stopping ends. It returns what a pass says, or why the merge is refused, a load that
// failed among it, since a check that read nothing never passes.
func checkLinuxTypes(stopping context.Context, tree string, covered project.Workspace, environment []string) (string,
	error) {
	read, readError := readLinuxTypes(stopping, tree, covered.Patterns(), linuxTypesTags(), environment,
		ownedImports(covered))
	if stopping.Err() != nil {
		return "", errors.New("the types for Linux were stopped before they were read")
	}
	if readError != nil {
		return "", fmt.Errorf("the packages couldn't be loaded for %s, so nothing says they compile on Linux: %w",
			linuxTypesPlatform, readError)
	}
	if refusal := read.refusal(); refusal != "" {
		return "", errors.New(refusal)
	}
	return read.said(), nil
}
