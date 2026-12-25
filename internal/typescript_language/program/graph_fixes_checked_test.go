package program_test

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// What a run knows of fixes is of the program they leave, made from the one before them. A fix that changes a value or
// an import's kind changes nothing else; one that adds, drops, moves or respells an import, or changes what everyone
// sees, does, and so does a package saved meanwhile.
func TestFixesThatChangeWhoSeesWhomAreTold(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"/project/tsconfig.json": `{"compilerOptions": {"lib": ["ES2022"], "noEmit": true, "strict": true, ` +
			`"module": "esnext", "moduleResolution": "bundler", "allowImportingTsExtensions": true, "types": []}, ` +
			`"include": ["*.ts"]}`,
		"/project/first.ts":  "export interface First {\n  one: string;\n}\nexport const first = 1;\n",
		"/project/second.ts": "export const second = 2;\n",
		// Seen by those who import a.ts, until that hands on what another file declares.
		"/project/adds.ts": "export {};\ndeclare module './a' {\n  interface Added {}\n}\n",
		"/project/last.ts": "export type { Installed } from 'pkg';\n",
	}
	const importsFirst = "import { first } from './first';\n"
	const importsSecond = "import { second } from './second';\n"
	const imports = importsFirst + importsSecond
	const body = "export const both = first + second;\n"
	build := func(text string, installed string) *program.Graph {
		test.Helper()
		all := maps.Clone(files)
		// Named to be loaded first, so the order it imports the others in is the order they're loaded in.
		all["/project/a.ts"] = text
		all["/project/node_modules/pkg/index.d.ts"] = installed
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: "/project/tsconfig.json", CurrentDirectory: "/project",
			FileSystem: program.NewMemoryFileSystem(all), Checkers: 1,
		})
		if buildError != nil {
			test.Fatal(buildError)
		}
		return graph
	}
	const installed = "export type Installed = string;\n"
	before := build(imports+body, installed)
	for name, row := range map[string]struct {
		text   string
		isSame bool
	}{
		"a value":              {imports + "export const both = second + first;\n", true},
		"an import's kind":     {"import type { first } from './first';\n" + importsSecond + body, true},
		"an import added":      {imports + "import './last';\n" + body, false},
		"an import dropped":    {importsFirst + "export const both = first;\n", false},
		"an import respelled":  {"import { first } from './first.ts';\n" + importsSecond + body, false},
		"imports moved":        {importsSecond + importsFirst + body, false},
		"an export handed on":  {imports + "export { first } from './first';\n" + body, false},
		"an augmentation":      {imports + body + "declare module './first' {\n  interface First {}\n}\n", false},
		"a global declaration": {imports + body + "declare global {\n  type Kind = string;\n}\n", false},
	} {
		if isSame := before.DiffersByTextsAlone(build(row.text, installed)); isSame != row.isSame {
			test.Errorf("%s: only texts are said to differ: %t, want %t", name, isSame, row.isSame)
		}
	}
	// A file that adds to one module already, and then to another it imports, is loaded, resolved and seen as before.
	const addsFirst = "declare module './first' {\n  interface First {}\n}\n"
	const addsSecond = "declare module './second' {\n  interface Second {}\n}\n"
	adding := build(imports+body+addsFirst, installed)
	if !adding.DiffersByTextsAlone(build(imports+addsFirst+body, installed)) {
		test.Error("an augmentation that only moved in its file is told as more than text")
	}
	if adding.DiffersByTextsAlone(build(imports+body+addsFirst+addsSecond, installed)) {
		test.Error("an augmentation of one more module isn't told")
	}
	if before.DiffersByTextsAlone(build(imports+body, "export type Installed = number;\n")) {
		test.Error("a package saved between the two builds isn't told")
	}
	// The compiler gives a file's imports in any order, which with many of them is hardly ever the same twice.
	// Last, since these files are in every project built from here on.
	var many strings.Builder
	for index := range 12 {
		name := fmt.Sprintf("many%d", index)
		files["/project/"+name+".ts"] = "export const " + name + " = 1;\n"
		many.WriteString("import './" + name + "';\n")
	}
	if !build(many.String()+body, installed).DiffersByTextsAlone(build(many.String()+body+"// More.\n", installed)) {
		test.Error("a file of many imports with a comment added is told as more than text")
	}
}

// The key of some fixes holds the text of each file that can see one, its comments too, as its own diagnostics are
// kept, and of the files those read what they show. It holds nothing of the rest.
func TestTheKeyOfFixesIsOfTheFilesThatSeeThem(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"/project/tsconfig.json": `{"compilerOptions": {"lib": ["ES2022"], "noEmit": true, "types": []}, ` +
			`"include": ["*.ts"]}`,
		"/project/read.ts":  "export const read = 1;\n",
		"/project/fixed.ts": "import { read } from './read';\nexport let fixed = read;\n",
		"/project/sees.ts":  "import { fixed } from './fixed';\nexport const sees = fixed;\n",
		"/project/apart.ts": "import { read } from './read';\nexport const apart = read;\n",
	}
	const fixedText = "import { read } from './read';\nexport const fixed = read;\n"
	keyWith := func(name string, suffix string, text string) [sha256.Size]byte {
		test.Helper()
		all := maps.Clone(files)
		all[name] += suffix
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: "/project/tsconfig.json", CurrentDirectory: "/project",
			FileSystem: program.NewMemoryFileSystem(all), Checkers: 1,
		})
		if buildError != nil {
			test.Fatal(buildError)
		}
		texts := map[string]string{"/project/fixed.ts": text, "/project/apart.ts": all["/project/apart.ts"]}
		if _, hasKey := graph.FixesKey(texts); hasKey {
			test.Fatal("a graph with no shapes has a key")
		}
		graph.Shapes, _ = graph.FileShapes(nil)
		key, hasKey := graph.FixesKey(texts)
		if !hasKey {
			test.Fatal("a graph with shapes has no key")
		}
		return key
	}
	key := keyWith("/project/read.ts", "", fixedText)
	for _, row := range []struct {
		name   string
		suffix string
		moves  bool
	}{
		{"/project/apart.ts", "export const more = 1;\n", false},
		{"/project/read.ts", "// A comment.\n", false},
		{"/project/read.ts", "export const more = 1;\n", true},
		{"/project/sees.ts", "// A comment.\n", true},
		{"/project/sees.ts", "export const more = 1;\n", true},
	} {
		if moves := keyWith(row.name, row.suffix, fixedText) != key; moves != row.moves {
			test.Errorf("with %q added to %s the key moves: %t, want %t", row.suffix, row.name, moves, row.moves)
		}
	}
	if keyWith("/project/read.ts", "", fixedText+"// Another fix.\n") == key {
		test.Error("other fixes have the same key")
	}
}

// fixesKeyAt is the key of texts over files, each by its path below root, in a project of files at root.
func fixesKeyAt(
	test *testing.T, root string, files map[string]string, texts map[string]string,
) [sha256.Size]byte {
	test.Helper()
	all := map[string]string{
		root + "/tsconfig.json": `{"compilerOptions": {"lib": ["ES2022"], "noEmit": true, "types": []}, ` +
			`"include": ["*.ts"]}`,
	}
	for name, text := range files {
		all[root+"/"+name] = text
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: root + "/tsconfig.json", CurrentDirectory: root,
		FileSystem: program.NewMemoryFileSystem(all), Checkers: 1,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	graph.Shapes, _ = graph.FileShapes(nil)
	fixed := map[string]string{}
	for name, text := range texts {
		fixed[root+"/"+name] = text
	}
	key, hasKey := graph.FixesKey(fixed)
	if !hasKey {
		test.Fatal("a graph with shapes has no key")
	}
	return key
}

// The key of some fixes is the same in a copy of the project elsewhere and on every build of it, and says which file
// each text is of. A fix to a file that declares a global is seen by the files that import nothing.
func TestTheKeyOfFixesSaysWhichFileIsWhich(test *testing.T) {
	test.Parallel()
	pair := map[string]string{"first.ts": "export let one = 1;\n", "second.ts": "export let two = 2;\n"}
	texts := map[string]string{"first.ts": "export const a = 1;\n", "second.ts": "export const b = 1;\n"}
	swapped := map[string]string{"first.ts": texts["second.ts"], "second.ts": texts["first.ts"]}
	key := fixesKeyAt(test, "/project", pair, texts)
	if fixesKeyAt(test, "/project", pair, swapped) == key {
		test.Error("two files with each other's fixed text have the same key")
	}
	if fixesKeyAt(test, "/elsewhere/copy", pair, texts) != key {
		test.Error("a copy of the project has another key")
	}

	// Files that import each other, all but the hub reading the same beside their comments.
	const hubFixed = "export const hub = 1;\n"
	ring := func(count int, commentOf func(index int) string) (files map[string]string, fixed map[string]string) {
		files = map[string]string{}
		var imports strings.Builder
		for index := range count {
			name := fmt.Sprintf("part%d", index)
			files[name+".ts"] = commentOf(index) + "import { hub } from './hub';\nexport const part = () => hub;\n"
			imports.WriteString("import './" + name + "';\n")
		}
		files["hub.ts"] = imports.String() + "export let hub = 1;\n"
		return files, map[string]string{"hub.ts": imports.String() + hubFixed}
	}
	inOrder, fixedRing := ring(2, func(index int) string { return fmt.Sprintf("// Part %d.\n", index) })
	commentsSwapped, _ := ring(2, func(index int) string { return fmt.Sprintf("// Part %d.\n", 1-index) })
	if fixesKeyAt(test, "/project", inOrder, fixedRing) == fixesKeyAt(test, "/project", commentsSwapped, fixedRing) {
		test.Error("two files that import each other have the same key with their comments swapped")
	}

	many, fixedMany := ring(12, func(int) string { return "" })
	manyKey := fixesKeyAt(test, "/project", many, fixedMany)
	for range 10 {
		if fixesKeyAt(test, "/project", many, fixedMany) != manyKey {
			test.Fatal("the same project built again has another key")
		}
	}

	global := map[string]string{
		"global.ts": "export {};\ndeclare global {\n  interface Held { one: string }\n}\n",
		"apart.ts":  "export const apart = 1;\n",
	}
	fixedGlobal := map[string]string{"global.ts": "export {};\ndeclare global {\n  type Held = string;\n}\n"}
	before := fixesKeyAt(test, "/project", global, fixedGlobal)
	global["apart.ts"] = "export const apart: Held = { one: '' };\n"
	if fixesKeyAt(test, "/project", global, fixedGlobal) == before {
		test.Error("a file that uses a global moves no key of a fix to it")
	}
}
