//go:build unix

package main

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// ownCensusTree is a tree shaped as cohere's own census reads it: a go.work using two modules, a Go file in each, an
// ignore file, the workspace's sums, and a document and a script, which no part of the census reads. Its TypeScript
// submodule is a gitlink, pinned at ownCensusPin (committedTreeWith).
var ownCensusTree = map[string]string{
	"go.work":                 "go 1.27\n\nuse (\n\t.\n\t./modules/side\n)\n",
	"go.work.sum":             "",
	"go.mod":                  "module example.com/census\n\ngo 1.27\n",
	"census.go":               "package census\n",
	"modules/side/go.mod":     "module example.com/side\n\ngo 1.27\n",
	"modules/side/side.go":    "package side\n",
	".gitignore":              "/.cache/\n",
	"documentation/README.md": "# census\n",
	"scripts/run.sh":          "#!/bin/sh\necho run\n",
}

// ownCensusPin is the commit ownCensusTree's TypeScript gitlink pins.
const ownCensusPin = "0123456789abcdef0123456789abcdef01234567"

// ownCensusReader is own_census's entry in whole_tree_readers.Readers, so the test keys the reader the integrate job
// does.
func ownCensusReader(test *testing.T) whole_tree_readers.Reader {
	test.Helper()
	index := slices.IndexFunc(whole_tree_readers.Readers, func(reader whole_tree_readers.Reader) bool {
		return reader.Directory == "internal/go_language/project/own_census"
	})
	if index < 0 {
		test.Fatal("own_census is not among whole_tree_readers.Readers")
	}
	return whole_tree_readers.Readers[index]
}

// ownCensusInputs are every input of own_census's key but the tree: its go, git, cc, repository, the value of each
// variable it reads, and its binary.
type ownCensusInputs struct {
	child      wholeTreeGo
	git        wholeTreeGit
	cc         wholeTreeCc
	repository wholeTreeRepository
	values     map[string]string
	binary     string
}

// The census of cohere's own tree is keyed by everything its answer turns on (#8epv594), so a skip never replays a
// verdict an input moved: each Go file, go.mod, go.work, go.work.sum and ignore file it reads; the toolchain go tool
// dist list and the host's cgo answer from, by its root's digest, settings and variables, and never by where it lies;
// the git that lists the gitlinks; the cc whose presence decides cgo; the repository's object format and info/exclude,
// which the census's ignores read; each variable its test reads; and its binary. A document or a script edited, which
// the census never reads, leaves it.
func TestOwnCensusIsKeyedByEverythingItsAnswerTurnsOn(test *testing.T) {
	test.Parallel()
	reader := ownCensusReader(test)
	base := ownCensusInputs{
		child: wholeTreeGo{
			root:          "/go",
			modules:       "/modules",
			cache:         "/cache",
			toolchain:     "t1",
			settingValues: map[string]string{"GOEXPERIMENT": "s1"},
			variables:     map[string]string{"GOOS": "darwin", "CGO_ENABLED": "1"},
		},
		git: wholeTreeGit{path: "/tools/git", version: "git version 2.50", digest: "g1", run: "/tools/git"},
		cc: wholeTreeCc{name: "clang", path: "/tools/clang", digest: "c1", script: "s1", developer: "/developer",
			sdkPath: "/sdk", sdkVersion: "26.1"},
		repository: wholeTreeRepository{objectFormat: "sha1", exclude: "e1"},
		values:     map[string]string{},
		binary:     "b1",
	}
	for _, name := range reader.Environment {
		base.values[name] = "the " + name
	}
	key := func(test *testing.T, files map[string]string, inputs ownCensusInputs) string {
		test.Helper()
		root, listing := committedTreeWith(test, files, nil,
			map[string]string{typescript_submodule.Path: ownCensusPin}, nil)
		key, _, keyError := wholeTreeKey(root, listing, reader, func(name string) string { return inputs.values[name] },
			inputs.binary, "r", &inputs.child, &inputs.git, &inputs.cc, &inputs.repository,
			func(string) bool { return false }, "26B131")
		if keyError != nil {
			test.Fatal(keyError)
		}
		return key
	}
	edited := func(name string, contents string) map[string]string {
		files := maps.Clone(ownCensusTree)
		files[name] = contents
		return files
	}
	another := func(change func(*ownCensusInputs)) ownCensusInputs {
		inputs := base
		inputs.child.variables = maps.Clone(base.child.variables)
		inputs.values = maps.Clone(base.values)
		change(&inputs)
		return inputs
	}
	changes := []struct {
		name   string
		files  map[string]string
		inputs ownCensusInputs
		moves  bool
	}{
		{name: "a document edited", files: edited("documentation/README.md", "# the census\n"), inputs: base},
		{name: "a script edited", files: edited("scripts/run.sh", "#!/bin/sh\necho ran\n"), inputs: base},
		{name: "a Go file edited", files: edited("modules/side/side.go", "package side\n\n// Side is.\n"),
			inputs: base, moves: true},
		{name: "a build constraint added", files: edited("census.go", "//go:build linux\n\npackage census\n"),
			inputs: base, moves: true},
		{name: "go.mod edited", files: edited("modules/side/go.mod", "module example.com/side\n\ngo 1.28\n"),
			inputs: base, moves: true},
		{name: "go.work edited", files: edited("go.work", "go 1.27\n\nuse .\n"), inputs: base, moves: true},
		{name: "go.work.sum edited", files: edited("go.work.sum", "example.com/other v1.0.0 h1:x=\n"),
			inputs: base, moves: true},
		{name: "an ignore file edited", files: edited(".gitignore", "/.cache/\n/modules/side/\n"), inputs: base,
			moves: true},
		{name: "the same go at another root", files: ownCensusTree,
			inputs: another(func(inputs *ownCensusInputs) { inputs.child.root = "/another/go" })},
		{name: "another go toolchain", files: ownCensusTree,
			inputs: another(func(inputs *ownCensusInputs) { inputs.child.toolchain = "t2" }), moves: true},
		{name: "another go settings", files: ownCensusTree,
			inputs: another(
				func(inputs *ownCensusInputs) { inputs.child.settingValues = map[string]string{"GOEXPERIMENT": "s2"} },
			), moves: true},
		{name: "another go variable", files: ownCensusTree,
			inputs: another(func(inputs *ownCensusInputs) { inputs.child.variables["CGO_ENABLED"] = "0" }),
			moves:  true},
		{name: "another git version", files: ownCensusTree,
			inputs: another(func(inputs *ownCensusInputs) { inputs.git.version = "git version 2.51" }), moves: true},
		{name: "another git digest", files: ownCensusTree,
			inputs: another(func(inputs *ownCensusInputs) { inputs.git.digest = "g2" }), moves: true},
		{name: "another cc digest", files: ownCensusTree,
			inputs: another(func(inputs *ownCensusInputs) { inputs.cc.digest = "c2" }), moves: true},
		{name: "another cc name", files: ownCensusTree,
			inputs: another(func(inputs *ownCensusInputs) { inputs.cc.name = "gcc" }), moves: true},
		{name: "another repository exclude", files: ownCensusTree,
			inputs: another(func(inputs *ownCensusInputs) { inputs.repository.exclude = "e2" }), moves: true},
		{name: "another object format", files: ownCensusTree,
			inputs: another(func(inputs *ownCensusInputs) { inputs.repository.objectFormat = "sha256" }), moves: true},
		{name: "another binary", files: ownCensusTree,
			inputs: another(func(inputs *ownCensusInputs) { inputs.binary = "b2" }), moves: true},
	}
	for _, name := range reader.Environment {
		changes = append(changes, struct {
			name   string
			files  map[string]string
			inputs ownCensusInputs
			moves  bool
		}{name: "another " + name, files: ownCensusTree,
			inputs: another(func(inputs *ownCensusInputs) { inputs.values[name] = "another " + name }), moves: true})
	}
	// The variables its test log shows it reads (#8epv594), each held in the key.
	for _, name := range []string{"CC", "CGO_ENABLED", "GOFLAGS", "PATH", "PWD"} {
		if !slices.Contains(reader.Environment, name) {
			test.Errorf("own_census reads %s and its key doesn't hold it", name)
		}
	}
	baseKey := key(test, ownCensusTree, base)
	for _, change := range changes {
		test.Run(change.name, func(test *testing.T) {
			test.Parallel()
			if moved := key(test, change.files, change.inputs) != baseKey; moved != change.moves {
				test.Errorf("the key moved: %t, want %t", moved, change.moves)
			}
		})
	}
}

// The census walks the TypeScript submodule's copied tree, probing each directory's go.mod and `.git`, so own_census's
// entry judges that gitlink and its read proof vouches those reads (#8epv594): J-tzt0n92 refused them when it did not,
// with the submodule copied on Shackler. Each read here is one that job logged.
func TestOwnCensusReadsInsideTheTypeScriptSubmoduleAreVouched(test *testing.T) {
	test.Parallel()
	reader := ownCensusReader(test)
	root, listing := committedTreeWith(test, ownCensusTree, nil,
		map[string]string{typescript_submodule.Path: ownCensusPin}, nil)
	submodule := filepath.Join(root, filepath.FromSlash(typescript_submodule.Path))
	log := []string{
		"open " + submodule,
		"stat " + filepath.Join(submodule, "go.mod"),
		"stat " + filepath.Join(submodule, ".git"),
		"open " + filepath.Join(submodule, "packages"),
		"stat " + filepath.Join(submodule, "packages", "go.mod"),
		"stat " + filepath.Join(submodule, "packages", "typescript", ".git"),
	}
	if refused := wholeTreeReadsOutside(root, listing, reader, wholeTreeOutside{}, log); len(refused) > 0 {
		test.Errorf("own_census's key can't vouch for its census's reads in the submodule: %q", refused)
	}
}
