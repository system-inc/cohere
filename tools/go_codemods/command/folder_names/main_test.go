package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/rename/workspace"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// writeTree writes files under a new root. It is no git repository: the tests move with a recordingMover, never
// gitMove, so nothing reads one.
func writeTree(test *testing.T, files map[string]string) string {
	root := test.TempDir()
	for name, contents := range files {
		filename := filepath.Join(root, name)
		if makeError := os.MkdirAll(filepath.Dir(filename), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(filename, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return root
}

// movedFolder is one move a recordingMover made, relative to the root.
type movedFolder struct {
	source      string
	destination string
}

// recordingMover moves a folder as git mv does on disk, with one rename, and records each move: what gitMove would
// have been asked, so a test sees each folder handed to the mover whole, from and to its paths.
type recordingMover struct {
	moves []movedFolder
}

func (recorder *recordingMover) move(root string, source string, destination string) error {
	recorder.moves = append(recorder.moves, movedFolder{source: source, destination: destination})
	return os.Rename(
		filepath.Join(root, filepath.FromSlash(source)),
		filepath.Join(root, filepath.FromSlash(destination)),
	)
}

// statFile is the file's information, whose identity os.SameFile compares: a rename keeps it, and a file deleted
// and written anew does not.
func statFile(test *testing.T, root string, name string) os.FileInfo {
	test.Helper()
	information, statError := os.Stat(filepath.Join(root, name))
	if statError != nil {
		test.Fatal(statError)
	}
	return information
}

func readFile(test *testing.T, root string, name string) string {
	contents, readError := os.ReadFile(filepath.Join(root, name))
	if readError != nil {
		test.Fatal(readError)
	}
	return string(contents)
}

func exists(root string, name string) bool {
	_, statError := os.Stat(filepath.Join(root, name))
	return statError == nil
}

// fixtureMoves moves goengine to go_engine, and markertype, nested in it, to marker_type inside the new folder.
var fixtureMoves = []folderMove{
	{OldFolder: "goengine", NewFolder: "go_engine", NewPackage: "go_engine"},
	{OldFolder: "goengine/markertype", NewFolder: "go_engine/marker_type", NewPackage: "marker_type"},
}

// fixtureModule is the moved package and what lives in it.
var fixtureModule = map[string]string{
	"go.work": "go 1.27\n\nuse .\n",
	"go.mod":  "module fixture\n\ngo 1.27\n",
	"goengine/engine.go": `// Package goengine runs the engine.
package goengine

import "fixture/goengine/markertype"

// Run runs.
func Run() int { return markertype.Marker + 1 }
`,
	"goengine/engine_test.go": `package goengine_test

import (
	"testing"

	"fixture/goengine"
)

func TestRun(test *testing.T) {
	if goengine.Run() != 2 {
		test.Fatal("Run")
	}
}
`,
	"goengine/markertype/marker.go": `// Package markertype holds the marker.
package markertype

// Marker is one.
const Marker = 1
`,
	"goengine/load/load.go": `// Package load keeps its name and moves with its parent.
package load

import "fixture/goengine/markertype"

// Loaded is the marker.
var Loaded = markertype.Marker
`,
	"goengine/data/notes.txt": "a file that is not Go moves too\n",
}

func withFiles(base map[string]string, extra map[string]string) map[string]string {
	result := map[string]string{}
	for name, contents := range base {
		result[name] = contents
	}
	for name, contents := range extra {
		result[name] = contents
	}
	return result
}

// Every decision on one tree: the clauses and docs of the moved folders, an external test package's clause, a
// nested folder moving with its parent and keeping its name, every import path, an implicit import's qualifiers,
// an alias spelling the old name dropped, another alias kept, a local in the way renamed in camel case, a fixture
// under testdata read without types, a file only Windows builds read with Windows' types, and a file importing
// nothing moved left byte for byte.
func TestFolderNamesMoveRewriteAndProve(test *testing.T) {
	test.Parallel()
	untouched := `package other

import "strings"

// Upper reads goengine as a word, not a package.
func Upper(goengine string) string { return strings.ToUpper(goengine) }
`
	root := writeTree(test, withFiles(fixtureModule, map[string]string{
		"user/user.go": `package user

import (
	"fixture/goengine"
	"fixture/goengine/load"
)

// Use reads the engine.
func Use() int { return goengine.Run() + load.Loaded }
`,
		"user/aliased.go": `package user

import goengine "fixture/goengine"

// Again reads the engine through an alias that spells its old name.
func Again() int { return goengine.Run() }
`,
		"user/renamed.go": `package user

import engine "fixture/goengine"

// Named reads the engine through an alias of its own.
func Named() int { return engine.Run() }
`,
		"user/shadow.go": `package user

import "fixture/goengine"

// Shadow has a local the new name would capture.
func Shadow() int {
	go_engine := 3
	return go_engine + goengine.Run()
}
`,
		"user/platform_windows.go": `package user

import "fixture/goengine"

// Windows reads the engine on Windows only.
func Windows() int { return goengine.Run() }
`,
		"user/testdata/fixture.go": `package fixture

import "fixture/goengine"

var value = goengine.Run()
`,
		"other/other.go": untouched,
	}))
	notesBefore := statFile(test, root, "goengine/data/notes.txt")
	markerBefore := statFile(test, root, "goengine/markertype/marker.go")

	var output bytes.Buffer
	recorder := &recordingMover{}
	if exitCode := run(root, fixtureMoves, false, recorder.move, &output); exitCode != 0 {
		test.Fatalf("exit %d:\n%s", exitCode, output.String())
	}
	for _, gone := range []string{"goengine", "go_engine/markertype"} {
		if exists(root, gone) {
			test.Errorf("%s still exists", gone)
		}
	}
	if readFile(test, root, "go_engine/data/notes.txt") != "a file that is not Go moves too\n" {
		test.Error("the file that is not Go did not move with its folder")
	}
	want := map[string]string{
		"go_engine/engine.go": `// Package go_engine runs the engine.
package go_engine

import "fixture/go_engine/marker_type"

// Run runs.
func Run() int { return marker_type.Marker + 1 }
`,
		"go_engine/engine_test.go": `package go_engine_test

import (
	"testing"

	"fixture/go_engine"
)

func TestRun(test *testing.T) {
	if go_engine.Run() != 2 {
		test.Fatal("Run")
	}
}
`,
		"go_engine/marker_type/marker.go": `// Package marker_type holds the marker.
package marker_type

// Marker is one.
const Marker = 1
`,
		"go_engine/load/load.go": `// Package load keeps its name and moves with its parent.
package load

import "fixture/go_engine/marker_type"

// Loaded is the marker.
var Loaded = marker_type.Marker
`,
		"user/user.go": `package user

import (
	"fixture/go_engine"
	"fixture/go_engine/load"
)

// Use reads the engine.
func Use() int { return go_engine.Run() + load.Loaded }
`,
		"user/aliased.go": `package user

import "fixture/go_engine"

// Again reads the engine through an alias that spells its old name.
func Again() int { return go_engine.Run() }
`,
		"user/renamed.go": `package user

import engine "fixture/go_engine"

// Named reads the engine through an alias of its own.
func Named() int { return engine.Run() }
`,
		"user/shadow.go": `package user

import "fixture/go_engine"

// Shadow has a local the new name would capture.
func Shadow() int {
	goEngine := 3
	return goEngine + go_engine.Run()
}
`,
		"user/platform_windows.go": `package user

import "fixture/go_engine"

// Windows reads the engine on Windows only.
func Windows() int { return go_engine.Run() }
`,
		"user/testdata/fixture.go": `package fixture

import "fixture/go_engine"

var value = go_engine.Run()
`,
		"other/other.go": untouched,
	}
	for name, contents := range want {
		if got := readFile(test, root, name); got != contents {
			test.Errorf("%s:\n%s\nwant:\n%s", name, got, contents)
		}
	}
	for _, line := range []string{
		"edits: 26 in 10 files: 3 package clauses, 2 package docs, 10 import paths, 1 aliases dropped, 1 aliases kept, 8 qualifiers, 1 locals renamed, 1 files read without types",
		"proof in memory: ",
		"proof in memory, platform windows/amd64: 1 files,",
		"proof on disk: ",
	} {
		if !strings.Contains(output.String(), line) {
			test.Errorf("output lacks %q:\n%s", line, output.String())
		}
	}
	if strings.Contains(output.String(), "mismatch:") {
		test.Errorf("mismatches:\n%s", output.String())
	}
	// Each folder went to the mover whole, the outer first and the nested one from inside its parent's new folder,
	// which is what lets git mv carry the history. A file that is not Go, and one rewritten after the move, are the
	// files the mover moved, not new ones written in their place.
	wantMoves := []movedFolder{
		{source: "goengine", destination: "go_engine"},
		{source: "go_engine/markertype", destination: "go_engine/marker_type"},
	}
	if !slices.Equal(recorder.moves, wantMoves) {
		test.Errorf("moved %v, want %v", recorder.moves, wantMoves)
	}
	if !os.SameFile(notesBefore, statFile(test, root, "go_engine/data/notes.txt")) ||
		!os.SameFile(markerBefore, statFile(test, root, "go_engine/marker_type/marker.go")) {
		test.Error("a moved file was written anew rather than moved")
	}
}

// A declaration at package level spelling the new name cannot be renamed out of the way by the local engine, so
// the whole pass is refused and the tree is left as it was.
func TestFolderNamesRefuseAPackageLevelNameInTheWay(test *testing.T) {
	test.Parallel()
	user := `package user

import "fixture/goengine"

var go_engine = 2

// Use reads the engine.
func Use() int { return goengine.Run() + go_engine }
`
	root := writeTree(test, withFiles(fixtureModule, map[string]string{"user/user.go": user}))
	var output bytes.Buffer
	recorder := &recordingMover{}
	if exitCode := run(root, fixtureMoves, false, recorder.move, &output); exitCode != 1 {
		test.Fatalf("exit %d, want 1:\n%s", exitCode, output.String())
	}
	if !strings.Contains(
		output.String(),
		"go_engine is declared at package level, in the way of the import's new name",
	) {
		test.Errorf("no refusal for the package-level name:\n%s", output.String())
	}
	if len(recorder.moves) > 0 ||
		!exists(root, "goengine/engine.go") ||
		exists(root, "go_engine") ||
		readFile(test, root, "user/user.go") != user {
		test.Error("a refused pass changed the tree")
	}
}

// A dry run proves the moves in memory and changes nothing.
func TestFolderNamesDryRunWritesNothing(test *testing.T) {
	test.Parallel()
	root := writeTree(test, fixtureModule)
	var output bytes.Buffer
	recorder := &recordingMover{}
	if exitCode := run(root, fixtureMoves, true, recorder.move, &output); exitCode != 0 {
		test.Fatalf("exit %d:\n%s", exitCode, output.String())
	}
	if !strings.Contains(output.String(), "dry run: proven in memory") || len(recorder.moves) > 0 ||
		exists(root, "go_engine") ||
		readFile(test, root, "goengine/engine.go") != fixtureModule["goengine/engine.go"] {
		test.Errorf("the dry run changed the tree or proved nothing:\n%s", output.String())
	}
}

// A clause that is not the folder's name, or its external test's, is refused rather than guessed.
func TestFolderNamesRefuseAClauseTheMappingDidNotExpect(test *testing.T) {
	test.Parallel()
	moves := []folderMove{
		{OldFolder: "goengine/markertype", NewFolder: "goengine/marker_type", NewPackage: "marker_type"},
	}
	mapping, mappingError := newMapping("fixture", moves)
	if mappingError != nil {
		test.Fatal(mappingError)
	}
	if _, nameError := mapping.NewPackageName("goengine/markertype", "marker"); nameError == nil {
		test.Error("package marker in markertype was not refused")
	}
	if name, nameError := mapping.NewPackageName(
		"goengine/markertype",
		"markertype_test",
	); nameError != nil || name != "marker_type_test" {
		test.Errorf("markertype_test reads %s (%v), want marker_type_test", name, nameError)
	}
	if name, nameError := mapping.NewPackageName("goengine", "goengine"); nameError != nil || name != "goengine" {
		test.Errorf("a folder no line moves renamed its package to %s (%v)", name, nameError)
	}
}

// A nested line must land inside its parent's new folder, and the paths translate by the longest prefix.
func TestFolderNamesMappingComposesNestedMoves(test *testing.T) {
	test.Parallel()
	if _, mappingError := newMapping("fixture", []folderMove{
		{OldFolder: "goengine", NewFolder: "go_engine", NewPackage: "go_engine"},
		{OldFolder: "goengine/markertype", NewFolder: "goengine/marker_type", NewPackage: "marker_type"},
	}); mappingError == nil {
		test.Error("a nested move outside its parent's new folder was accepted")
	}
	mapping, mappingError := newMapping("fixture", fixtureMoves)
	if mappingError != nil {
		test.Fatal(mappingError)
	}
	for old, want := range map[string]string{
		"fixture/goengine":                         "fixture/go_engine",
		"fixture/goengine/markertype":              "fixture/go_engine/marker_type",
		"fixture/goengine/markertype/inner":        "fixture/go_engine/marker_type/inner",
		"fixture/goengine/load":                    "fixture/go_engine/load",
		"fixture/goengineering":                    "fixture/goengineering",
		"other.example/goengine":                   "other.example/goengine",
		"fixture/goengine_test":                    "fixture/go_engine_test",
		"fixture/goengine [fixture/goengine.test]": "fixture/go_engine [fixture/go_engine.test]",
	} {
		if got := mapping.NewPackageId(old); got != want {
			test.Errorf("%s maps to %s, want %s", old, got, want)
		}
	}
}

// A package with only test files has its clause in a _test.go file, and it moves and takes the new name the same
// way: crosscompile's only file is cross_compile_test.go.
func TestFolderNamesRenameAPackageWithOnlyTestFiles(test *testing.T) {
	test.Parallel()
	root := writeTree(test, map[string]string{
		"go.work": "go 1.27\n\nuse .\n",
		"go.mod":  "module fixture\n\ngo 1.27\n",
		"crosscompile/cross_compile_test.go": `package crosscompile

import "testing"

func TestCompiles(test *testing.T) {}
`,
	})
	moves := []folderMove{{OldFolder: "crosscompile", NewFolder: "cross_compile", NewPackage: "cross_compile"}}
	var output bytes.Buffer
	recorder := &recordingMover{}
	if exitCode := run(root, moves, false, recorder.move, &output); exitCode != 0 {
		test.Fatalf("exit %d:\n%s", exitCode, output.String())
	}
	want := `package cross_compile

import "testing"

func TestCompiles(test *testing.T) {}
`
	if got := readFile(test, root, "cross_compile/cross_compile_test.go"); got != want {
		test.Errorf("cross_compile_test.go:\n%s\nwant:\n%s", got, want)
	}
	if exists(root, "crosscompile") || !strings.Contains(output.String(), "1 package clauses") {
		test.Errorf("the folder did not move or the clause was not counted:\n%s", output.String())
	}
	if wantMoves := []movedFolder{{source: "crosscompile", destination: "cross_compile"}}; !slices.Equal(
		recorder.moves,
		wantMoves,
	) {
		test.Errorf("moved %v, want %v", recorder.moves, wantMoves)
	}
}

// A move whose parent stays may land under another parent, a new shelf the mover needs made first, and every importer
// follows; a move into a folder that itself moves is refused.
func TestFolderNamesMoveOntoANewShelf(test *testing.T) {
	test.Parallel()
	if _, mappingError := newMapping("fixture", []folderMove{
		{OldFolder: "goengine", NewFolder: "go_engine", NewPackage: "go_engine"},
		{OldFolder: "user", NewFolder: "goengine/user", NewPackage: "user"},
	}); mappingError == nil {
		test.Error("a move into a folder that moves was accepted")
	}
	root := writeTree(test, fixtureModule)
	moves := []folderMove{
		{OldFolder: "goengine/markertype", NewFolder: "shelf/marker_type", NewPackage: "marker_type"},
	}
	var output bytes.Buffer
	recorder := &recordingMover{}
	if exitCode := run(root, moves, false, recorder.move, &output); exitCode != 0 {
		test.Fatalf("exit %d:\n%s", exitCode, output.String())
	}
	if exists(root, "goengine/markertype") || !exists(root, "shelf/marker_type/marker.go") {
		test.Errorf("the folder did not land on the new shelf:\n%s", output.String())
	}
	got := readFile(test, root, "goengine/load/load.go")
	if !strings.Contains(got, `import "fixture/shelf/marker_type"`) || !strings.Contains(got, "marker_type.Marker") {
		test.Errorf("the importer did not follow:\n%s", got)
	}
	if wantMoves := []movedFolder{{source: "goengine/markertype", destination: "shelf/marker_type"}}; !slices.Equal(
		recorder.moves,
		wantMoves,
	) {
		test.Errorf("moved %v, want %v", recorder.moves, wantMoves)
	}
}

// A folder whose clause already holds the new name catches up to its package: it moves, its clause and its
// importers' qualifiers stay, and only the import paths follow.
func TestFolderNamesMoveAFolderOntoItsPackagesName(test *testing.T) {
	test.Parallel()
	root := writeTree(test, map[string]string{
		"go.work": "go 1.27\n\nuse .\n",
		"go.mod":  "module fixture\n\ngo 1.27\n",
		"lint/checking/checking.go": `// Package type_checking checks types.
package type_checking

// Checked is one.
const Checked = 1
`,
		"lint/checking/checking_test.go": `package type_checking_test

import (
	"testing"

	"fixture/lint/checking"
)

func TestChecked(test *testing.T) {
	if type_checking.Checked != 1 {
		test.Fatal("Checked")
	}
}
`,
		"user/user.go": `package user

import "fixture/lint/checking"

// Use reads the check.
var Use = type_checking.Checked
`,
	})
	moves := []folderMove{{OldFolder: "lint/checking", NewFolder: "shelf/type_checking", NewPackage: "type_checking"}}
	recorder := &recordingMover{}
	var output bytes.Buffer
	if exitCode := run(root, moves, false, recorder.move, &output); exitCode != 0 {
		test.Fatalf("exit %d:\n%s", exitCode, output.String())
	}
	if exists(root, "lint/checking") || !strings.Contains(output.String(), "0 package clauses") {
		test.Errorf("the folder did not move, or a clause holding its name was rewritten:\n%s", output.String())
	}
	if got := readFile(test, root, "shelf/type_checking/checking.go"); !strings.HasPrefix(
		got,
		"// Package type_checking checks types.\npackage type_checking\n",
	) {
		test.Errorf("the clause changed:\n%s", got)
	}
	want := `package user

import "fixture/shelf/type_checking"

// Use reads the check.
var Use = type_checking.Checked
`
	if got := readFile(test, root, "user/user.go"); got != want {
		test.Errorf("user.go:\n%s\nwant:\n%s", got, want)
	}
}

// A local in the way of a one-word new name cannot step aside to its camel case, which is the same word, so the
// pass is refused and the tree is left as it was.
func TestFolderNamesRefuseALocalInTheWayOfAOneWordName(test *testing.T) {
	test.Parallel()
	user := `package user

import "fixture/goengine/markertype"

// Use reads the marker.
func Use() int {
	marker := 2
	return markertype.Marker + marker
}
`
	root := writeTree(test, withFiles(fixtureModule, map[string]string{"user/user.go": user}))
	moves := []folderMove{{OldFolder: "goengine/markertype", NewFolder: "goengine/marker", NewPackage: "marker"}}
	recorder := &recordingMover{}
	var output bytes.Buffer
	if exitCode := run(root, moves, false, recorder.move, &output); exitCode != 1 {
		test.Fatalf("exit %d, want 1:\n%s", exitCode, output.String())
	}
	if !strings.Contains(output.String(), "the local marker is in the import's way") {
		test.Errorf("no refusal for the local:\n%s", output.String())
	}
	if exists(root, "goengine/marker") || readFile(test, root, "user/user.go") != user {
		test.Error("a refused pass changed the tree")
	}
}

// A package that stays may import a moved one and be imported by another, as settings reads lint's rule and lint's
// registry reads settings. The proof in memory must not read the moved folders' old copies, which would import the
// old path beside a package that now imports the new one and fail to type-check.
func TestFolderNamesProveAroundAPackageThatStays(test *testing.T) {
	test.Parallel()
	root := writeTree(test, map[string]string{
		"go.work": "go 1.27\n\nuse .\n",
		"go.mod":  "module fixture\n\ngo 1.27\n",
		"lint/rule/rule.go": `package rule

// Bound is a configured rule.
type Bound struct{ Name string }
`,
		"settings/settings.go": `package settings

import "fixture/lint/rule"

// Decoder decodes a rule's options.
type Decoder func() rule.Bound
`,
		"lint/registry/registry.go": `package registry

import (
	"fixture/lint/rule"
	"fixture/settings"
)

// Decode is the registry's decoder.
var Decode settings.Decoder = func() rule.Bound { return rule.Bound{Name: "one"} }
`,
	})
	moves := []folderMove{
		{OldFolder: "lint/rule", NewFolder: "shelf/rule", NewPackage: "rule"},
		{OldFolder: "lint/registry", NewFolder: "shelf/registry", NewPackage: "registry"},
	}
	recorder := &recordingMover{}
	var output bytes.Buffer
	if exitCode := run(root, moves, false, recorder.move, &output); exitCode != 0 {
		test.Fatalf("exit %d:\n%s", exitCode, output.String())
	}
	if exists(root, "lint/rule") || !exists(root, "shelf/registry/registry.go") ||
		!strings.Contains(readFile(test, root, "settings/settings.go"), `import "fixture/shelf/rule"`) {
		test.Errorf("the folders did not move or settings did not follow:\n%s", output.String())
	}
}

// cgoModule holds a cgo package, cnative, which stays, and plainpkg, which moves. cgo's translation of cnative lives in
// the build cache and names runtime/cgo's declarations, which the load before the moves reads from export data and
// the load after them from cgo's own translation of runtime/cgo, named by a hash of the build's inputs. The proof loads
// the whole workspace, so cnative is fingerprinted on both sides though nothing of it moves.
var cgoModule = map[string]string{
	"go.work": "go 1.27\n\nuse .\n",
	"go.mod":  "module fixture\n\ngo 1.27\n",
	"cnative/native.go": `// Package cnative answers from C.
package cnative

/*
static int answer(void) { return 42; }
*/
import "C"

// Answer is C's answer.
func Answer() int { return int(C.answer()) }
`,
	"plainpkg/plain.go": `// Package plainpkg adds one.
package plainpkg

// AddOne adds one.
func AddOne(value int) int { return value + 1 }
`,
	"user/user.go": `// Package user reads both.
package user

import (
	"fixture/cnative"
	"fixture/plainpkg"
)

// Use reads them.
func Use() int { return plainpkg.AddOne(cnative.Answer()) }
`,
}

// A move proves beside a cgo package: a declaration outside the workspace, runtime/cgo's among them, is keyed by its
// package, kind and name, never by the file one load or the other reads it from (#6kv8azn).
func TestFolderNamesProveBesideACgoPackage(test *testing.T) {
	test.Parallel()
	// A cgo file under the moving folder's testdata is a fixture no load builds, so it moves without a refusal.
	root := writeTree(test, withFiles(cgoModule, map[string]string{
		"plainpkg/testdata/native/native.go": "package native\n\nimport \"C\"\n",
	}))
	moves := []folderMove{{OldFolder: "plainpkg", NewFolder: "plain_package", NewPackage: "plain_package"}}
	recorder := &recordingMover{}
	var output bytes.Buffer
	if exitCode := run(root, moves, false, recorder.move, &output); exitCode != 0 {
		test.Fatalf("exit %d:\n%s", exitCode, output.String())
	}
	if exists(root, "plainpkg") ||
		!strings.Contains(readFile(test, root, "user/user.go"), `"fixture/plain_package"`) {
		test.Errorf("the package did not move or its reader did not follow:\n%s", output.String())
	}
}

// A declaration outside the workspace keyed without its file still refuses a real mismatch (#6kv8azn): beside the
// cgo package the proof reads the same keys from the same load, and an expectation planted with another runtime/cgo
// declaration where the load resolves Incomplete is one mismatch.
func TestTheProofRefusesAWrongDeclarationOutsideTheWorkspace(test *testing.T) {
	test.Parallel()
	root := writeTree(test, cgoModule)
	loaded, loadError := workspace.Load(root, nil)
	if loadError != nil {
		test.Fatal(loadError)
	}
	mapping, mappingError := newMapping("fixture", nil)
	if mappingError != nil {
		test.Fatal(mappingError)
	}
	unchanged := translation{file: identity, packagePath: identity}
	var output bytes.Buffer
	writer := bufio.NewWriter(&output)
	if _, mismatches := expect(loaded.Roots, unchanged, nil, mapping, loaded.Root).compare(
		loaded.Roots,
		mapping,
		writer,
	); mismatches != 0 {
		test.Fatalf("%d mismatches of a load against itself", mismatches)
	}
	planted := expect(loaded.Roots, unchanged, nil, mapping, loaded.Root)
	plantedAt := 0
	for _, files := range planted.identifiers {
		for _, records := range files {
			for index := range records {
				if plantedAt == 0 &&
					strings.HasSuffix(records[index].Key, "there:runtime/cgo:*types.TypeName Incomplete") {
					records[index].Key = strings.Replace(records[index].Key, " Incomplete", " Incompletes", 1)
					plantedAt++
				}
			}
		}
	}
	if plantedAt != 1 {
		test.Fatal("no identifier resolves to runtime/cgo's Incomplete, so nothing was planted")
	}
	if _, mismatches := planted.compare(loaded.Roots, mapping, writer); mismatches != 1 {
		test.Errorf("%d mismatches, want the planted one", mismatches)
	}
}

// A cgo package's compiled files, cgo's translation in the Go cache, are named by a hash of each output, and a build
// into another cache may name one differently (J-s8hte11, #749's integration on Shackler): the proof keys them by
// their place among the compiled files, so a load against a fingerprint taken in another cache has no mismatch. Red
// when they are keyed by their cache path and the two caches name any of them differently.
//
// Not parallel: each load reads the process's `GOCACHE`, which own_go_cache.Set sets for the test.
func TestACgoPackagesCompiledFilesAreKeyedWhereverTheCacheNamesThem(test *testing.T) {
	root := writeTree(test, cgoModule)
	own_go_cache.Set(test, test.TempDir())
	before, beforeError := workspace.Load(root, nil)
	if beforeError != nil {
		test.Fatal(beforeError)
	}
	own_go_cache.Set(test, test.TempDir())
	after, afterError := workspace.Load(root, nil)
	if afterError != nil {
		test.Fatal(afterError)
	}
	mapping, mappingError := newMapping("fixture", nil)
	if mappingError != nil {
		test.Fatal(mappingError)
	}
	compiledOutside := 0
	for _, rootsPackage := range before.Roots {
		for _, filename := range rootsPackage.CompiledGoFiles {
			if !declaredInWorkspace(root, filename) {
				compiledOutside++
			}
		}
	}
	if compiledOutside == 0 {
		test.Fatal("no root package compiled a file outside the workspace, so cgo's translation was never read")
	}
	var output bytes.Buffer
	writer := bufio.NewWriter(&output)
	_, mismatches := expect(before.Roots, translation{file: identity, packagePath: identity}, nil, mapping,
		before.Root).compare(after.Roots, mapping, writer)
	if flushError := writer.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	if mismatches != 0 {
		test.Errorf("%d mismatches of a load against the same tree loaded into another cache:\n%s", mismatches,
			output.String())
	}
}

// compilerModule holds the compiler submodule as cohere's tree does: a module at typescript_submodule.Path, under the
// root but left out of every load's patterns, whose package plainpkg's reader also reads. The load reads it from
// export data, which a trimmed build names by import path, so its declarations are never under the root.
var compilerModule = map[string]string{
	"go.work":                            "go 1.27\n\nuse (\n\t.\n\t./libraries/typescript_go/tsc\n)\n",
	"go.mod":                             "module fixture\n\ngo 1.27\n",
	"libraries/typescript_go/tsc/go.mod": "module github.com/microsoft/TypeScript/tsc\n\ngo 1.27\n",
	"libraries/typescript_go/tsc/core/version.go": `// Package core holds the compiler's version.
package core

// Version is the compiler's version.
var Version = "7.0"
`,
	"plainpkg/plain.go": `// Package plainpkg adds one.
package plainpkg

// AddOne adds one.
func AddOne(value int) int { return value + 1 }
`,
	"user/user.go": `// Package user reads both.
package user

import (
	"fixture/plainpkg"

	"github.com/microsoft/TypeScript/tsc/core"
)

// Use reads them.
func Use() string { return core.Version + string(rune(plainpkg.AddOne(0))) }
`,
}

// A move proves beside the compiler submodule: a declaration in upstream's tree, under the root but read from export
// data, is keyed by its package, kind and name, as one outside the root is, never by the file a load names it by.
func TestFolderNamesProveBesideTheCompilerSubmodule(test *testing.T) {
	test.Parallel()
	root := writeTree(test, compilerModule)
	moves := []folderMove{{OldFolder: "plainpkg", NewFolder: "plain_package", NewPackage: "plain_package"}}
	recorder := &recordingMover{}
	var output bytes.Buffer
	if exitCode := run(root, moves, false, recorder.move, &output); exitCode != 0 {
		test.Fatalf("exit %d:\n%s", exitCode, output.String())
	}
	if exists(root, "plainpkg") ||
		!strings.Contains(readFile(test, root, "user/user.go"), `"fixture/plain_package"`) {
		test.Errorf("the package did not move or its reader did not follow:\n%s", output.String())
	}
}

// A moved package that holds cgo is refused by name before any proof (#twktfvk): cgo runs in the package's own
// folder, which the proof in memory cannot give it before the move, so the refusal says to move it by hand. The tree
// is left as it was, and the failure is the refusal, not cgo's chdir into a folder that does not exist yet.
func TestFolderNamesRefuseAMovedCgoPackage(test *testing.T) {
	test.Parallel()
	root := writeTree(test, cgoModule)
	moves := []folderMove{{OldFolder: "cnative", NewFolder: "c_native", NewPackage: "c_native"}}
	recorder := &recordingMover{}
	var output bytes.Buffer
	if exitCode := run(root, moves, false, recorder.move, &output); exitCode != 1 {
		test.Fatalf("exit %d, want 1:\n%s", exitCode, output.String())
	}
	if !strings.Contains(output.String(), `cnative holds cgo (native.go imports "C")`) ||
		!strings.Contains(output.String(), "move it by hand and let build and vet judge it") ||
		strings.Contains(output.String(), "chdir") {
		test.Errorf("no refusal naming cnative, or cgo ran in the new folder:\n%s", output.String())
	}
	if len(recorder.moves) > 0 || exists(root, "c_native") ||
		readFile(test, root, "cnative/native.go") != cgoModule["cnative/native.go"] {
		test.Error("a refused pass changed the tree")
	}
}

// A line whose folder its parent's move already carries to its destination is folded into the parent's move
// (#y413e8c): goengine moves to go_engine and carries goengine/load with it, so a line moving goengine/load to
// go_engine/load has nothing left to move, and handing it to the mover would ask git mv to move a folder into itself.
// The mover is asked for goengine alone, and the run says the line was carried.
func TestFolderNamesFoldALineItsParentCarries(test *testing.T) {
	test.Parallel()
	root := writeTree(test, fixtureModule)
	moves := []folderMove{
		{OldFolder: "goengine", NewFolder: "go_engine", NewPackage: "go_engine"},
		{OldFolder: "goengine/load", NewFolder: "go_engine/load", NewPackage: "load"},
	}
	recorder := &recordingMover{}
	var output bytes.Buffer
	if exitCode := run(root, moves, false, recorder.move, &output); exitCode != 0 {
		test.Fatalf("exit %d:\n%s", exitCode, output.String())
	}
	if wantMoves := []movedFolder{{source: "goengine", destination: "go_engine"}}; !slices.Equal(
		recorder.moves,
		wantMoves,
	) {
		test.Errorf("moved %v, want %v", recorder.moves, wantMoves)
	}
	if !strings.Contains(output.String(), "moved 1 folders, 1 carried by a parent's move") ||
		!exists(root, "go_engine/load/load.go") {
		test.Errorf("the carried line was not reported, or load did not arrive:\n%s", output.String())
	}
}
