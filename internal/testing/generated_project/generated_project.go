/*
Package generated_project makes a TypeScript project as big as it is asked for, from a seed, with named edits to it.
What an edit costs, and what a cache holds, is measured on a project the size of a real one without reading or copying
anyone's.

The project type-checks, as it stands and after every edit, since a type error ends a run before lint. The same size,
seed and extras give the same bytes.

# What is in it

Every number below is a share of the size, so nothing depends on how big it is:

  - `Hub.ts`, whose one interface nine files in ten reach through a chain of two more; `Middle.ts`, which about a third
    reach; and `Leaf.ts`, which one in forty reaches.
  - Modules, each importing a few written before it, with type work of a real file's kinds: generic calls, an object
    literal passed on, a promise, a union taken apart and a mapped type over nested interfaces.
  - Classes with accessors, some inheriting one, some generic and one under `Symbol.toStringTag`, and two in an
    installed package, which hands one of them over under a type of the default library's.
  - Files that carry such a class to an interface, mostly the same few pairs; files that spread a value of an interface
    holding an accessor's name; and components, rendered in other files, that spread their props.

# States and commits

An edit is the whole text of each file it changes (Edit.Files), and only the two edits of one file touch the same one.
So any set of edits with one of each such pair is a state of the project too, and type-checks. A series of commits is a
series of such sets, and one commit may hold several edits in files that don't import each other. An edit names the
findings it brings (Edit.Finds), each in a file it doesn't change, so a caller can tell a stale answer from a fresh one.
*/
package generated_project

import (
	"cmp"
	_ "embed" // for go:embed
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/txtar"
)

// fixedText is every file each project holds, whatever its size, and moduleText the parts its modules are made of.
//
//go:embed fixed.txtar
var fixedText []byte

//go:embed module.txtar
var moduleText []byte

// projectSource is the folder a project's own TypeScript is in.
const projectSource = "source/"

// SmallestSize is the fewest files a project is made with: enough for a file of every kind.
const SmallestSize = 60

// CopyRule is the rule Project.Finds and Edit.Finds are findings of.
const CopyRule = "adamic/no-prototype-member-copy"

// File is one file, by its slash path below the project's folder.
type File struct {
	Path string
	Text string
}

// Project is a generated project.
type Project struct {
	// Files is every file, by path: Size TypeScript files of the project's own, its tsconfig.json and package.json, and
	// its installed packages.
	Files []File
	// Edits is every named edit.
	Edits []Edit
	// Finds is each file CopyRule reports once in, as the project stands.
	Finds []string
}

// Edit is one change to a project as it stands.
type Edit struct {
	// Name says where the edit is and what it is, `hub-type`.
	Name string
	// Files is each file the edit changes or adds, with its whole text after it.
	Files []File
	// Finds is each file CopyRule reports once in after the edit and not before it.
	Finds []string
}

// Extras is what a project holds beside what each one does. None changes a file it adds nothing to, so what is measured
// with one and without it differs by that alone.
type Extras struct {
	// Recursive has one module in modulesPerRecursive declare a tree, a linked ring and two generics that name each
	// other, and hand literals of them, nested in one another, to wider types.
	Recursive bool
	// Walked has every module declare what makes the rules' flow walk go far, the recursive types among it: a generic
	// interface whose twenty methods return it, some wrapped in another of itself, a class of that shape, two long
	// unions of literals, and a table of literals seen as a wider one. Its methods are written as methods, which the
	// walk goes into both ways, so a project with them has findings of @typescript-eslint/method-signature-style.
	Walked bool
	// Patterns has every module declare a component as ordinary code writes one: its props taken apart in its
	// parameter with a rest it spreads, what two hooks and a helper return taken apart by `const` patterns, and a few
	// members read by a written key. One in ten takes a function out of another module's namespace by a pattern.
	// Every module is a .tsx then.
	Patterns bool
	// PackageClasses is how many classes with methods the project's installed packages declare, 0 for none
	// (methodPackageFiles). With any, one module in modulesPerCallableCopy copies a value of an interface whose members
	// are all callable and are methods of some of those classes, and one in five of those hands such a class to it.
	PackageClasses int
	// OnlyCallableCopies leaves out every other copy and every component, so that what the rule does for a callable
	// member is all it is asked. The value copied is one a `let` holds, since the rule looks up who calls a function to
	// judge a copy of its parameter, whatever the members. The project then has none of the findings Project.Finds and
	// Edit.Finds name.
	OnlyCallableCopies bool
}

// modulesPerCallableCopy is how many modules there are to each one that copies a value with callable members alone.
const modulesPerCallableCopy = 10

// modulesPerRecursive is how many modules there are to each one Extras.Recursive adds to.
const modulesPerRecursive = 20

// Generate is the project of size TypeScript files made from seed, with extras.
func Generate(size int, seed uint64, extras Extras) (Project, error) {
	if size < SmallestSize {
		return Project{}, fmt.Errorf("a generated project has at least %d files, and %d were asked for", SmallestSize,
			size)
	}
	var files []File
	fixed, modules := filesOf(fixedText), size
	if extras.PackageClasses > 0 {
		for _, file := range methodPackageFiles(extras.PackageClasses) {
			fixed[file.Path] = file.Text
		}
	}
	finds := []string{glowCopyPath}
	if extras.OnlyCallableCopies {
		finds = nil
		for _, path := range []string{glowCopyPath, tallyCopyPath, glimmerCopyPath} {
			fixed[path] = strings.ReplaceAll(fixed[path], "return { ...shape };", "return shape;")
		}
	}
	for path, text := range fixed {
		files = append(files, File{Path: path, Text: text})
		if strings.HasPrefix(path, projectSource) {
			modules--
		}
	}
	parts := filesOf(moduleText)
	for _, module := range planModules(modules, seed) {
		module.recursive = extras.Walked || extras.Recursive && module.number%modulesPerRecursive == 0
		module.walked = extras.Walked
		module.patterns = extras.Patterns
		if extras.PackageClasses > 0 && module.number%modulesPerCallableCopy == 0 {
			module.callable = methodClass(module.number * 3 % extras.PackageClasses)
			module.isCallableCopied = true
		}
		if extras.OnlyCallableCopies {
			module.copies, module.component = false, false
		}
		files = append(files, File{Path: module.path(), Text: module.text(parts)})
	}
	slices.SortFunc(files, func(one File, other File) int { return cmp.Compare(one.Path, other.Path) })
	edits := editsOf(fixed)
	if extras.OnlyCallableCopies {
		for index := range edits {
			edits[index].Finds = nil
		}
	}
	return Project{Files: files, Edits: edits, Finds: finds}, nil
}

// filesOf is each file of a txtar archive, by name.
func filesOf(archive []byte) map[string]string {
	byName := map[string]string{}
	for _, file := range txtar.Parse(archive).Files {
		byName[file.Name] = string(file.Data)
	}
	return byName
}

// Write writes files below folder, making the folders each needs.
func Write(folder string, files []File) error {
	for _, file := range files {
		path := filepath.Join(folder, filepath.FromSlash(file.Path))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			return makeError
		}
		if writeError := os.WriteFile(path, []byte(file.Text), 0o644); writeError != nil {
			return writeError
		}
	}
	return nil
}
