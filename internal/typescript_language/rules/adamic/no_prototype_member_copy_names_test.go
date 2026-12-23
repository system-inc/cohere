package adamic

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// indexBuild is one way to build a program: in a directory below its own temporary one, on how many checkers, with its
// files listed first to last or last to first, which is the order they load in, and under which tsconfig.json, whose
// files the build lists itself, adamicConfiguration where it names none.
type indexBuild struct {
	directory     string
	checkers      int
	reversed      bool
	configuration string
}

// indexLibraryParses is the default library's files, parsed once for every program indexGraph builds.
var indexLibraryParses = program.NewLibraryParses()

// indexGraph builds the program of files, each TypeScript file outside node_modules one of its roots.
func indexGraph(test *testing.T, files map[string]string, build indexBuild) *program.Graph {
	test.Helper()
	// The compiler names an installed package's file by its real path, and macOS's temporary directory is a link.
	temporary, linkError := filepath.EvalSymlinks(test.TempDir())
	if linkError != nil {
		test.Fatal(linkError)
	}
	directory := filepath.Join(temporary, build.directory)
	writeAdamicSupport(test)(directory)
	var roots []string
	for _, name := range slices.Sorted(maps.Keys(files)) {
		path := filepath.Join(directory, filepath.FromSlash(name))
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(files[name]), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		if !strings.HasPrefix(name, "node_modules/") {
			roots = append(roots, name)
		}
	}
	if build.reversed {
		slices.Reverse(roots)
	}
	listed, listError := json.Marshal(roots)
	if listError != nil {
		test.Fatal(listError)
	}
	options, _, included := strings.Cut(cmp.Or(build.configuration, adamicConfiguration), `"include": `)
	if !included {
		test.Fatal("Adamic's configuration no longer includes its files where this test lists them")
	}
	configuration := options + `"files": ` + string(listed) + "\n}"
	configurationPath := filepath.Join(directory, "tsconfig.json")
	if writeError := os.WriteFile(configurationPath, []byte(configuration), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: configurationPath,
		CurrentDirectory:      directory,
		Checkers:              build.checkers,
		LibraryParses:         indexLibraryParses,
	})
	if buildError != nil {
		test.Fatalf("building: %v", buildError)
	}
	return graph
}

// walkProbe walks the program's files under adamic/no-prototype-member-copy's name and reads, with visit run on the
// first one walked in place of the rule. The other files pass by and wait on nothing, since visit may ask for every
// file to be read, which takes the workers walking them (rule.Context.ReadEachFile).
func walkProbe(test *testing.T, graph *program.Graph, visit func(ruleContext rule.Context)) {
	test.Helper()
	var visited atomic.Bool
	probe := NoPrototypeMemberCopy
	probe.Run = func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		if visited.CompareAndSwap(false, true) {
			visit(ruleContext)
		}
		return nil
	}
	if _, walkError := graph.Walk(context.Background(), graph.ProjectFiles(),
		[]rule.Entry{rule_testing.EntryOf(test, probe)}); walkError != nil {
		test.Fatalf("walking: %v", walkError)
	}
}

// indexContents is all the index of one program holds, a line each, in the order of the lines: each accessor's classes,
// each site, each class's sites, each narrowing from anything, each generic type's instantiations and what is handed
// over by each package. Every name is written as the index holds it.
func indexContents(test *testing.T, files map[string]string, build indexBuild) string {
	test.Helper()
	graph := indexGraph(test, files, build)
	if graph.Workers() != build.checkers {
		test.Fatalf("the program is on %d checkers, want %d", graph.Workers(), build.checkers)
	}
	var lines []string
	line := func(held ...string) {
		lines = append(lines, strings.Join(held, "\t"))
	}
	walkProbe(test, graph, func(ruleContext rule.Context) {
		flow := copyIndexOf(ruleContext.Program, nil, ruleContext.ReadEachFile).flow
		for member, holding := range flow.classes {
			for place, class := range holding {
				line("member", member, strconv.Itoa(place), class.name)
			}
		}
		numbers := flow.numbers
		written := func(number uint32) string {
			key := numbers.flowKey(number)
			return fmt.Sprintf("%s<%s>%t", key.declaration, key.text, key.open)
		}
		for key := range uint32(len(numbers.keys)) {
			for _, target := range flow.roads.of(key) {
				line("site", written(key), written(target))
			}
		}
		for number, name := range numbers.names {
			for _, target := range flow.seeds.of(uint32(number)) {
				line("seed", name, written(target))
			}
			for _, key := range flow.instantiations.of(uint32(number)) {
				line("generic", name, written(key))
			}
		}
		for _, key := range flow.narrowedFromAnything {
			line("narrowed", written(key))
		}
		for from, keys := range flow.handed {
			for _, key := range keys.numbers() {
				line("handed", from.name, from.directory, written(key))
			}
		}
	})
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

// spendIds moves the process on by more nodes and symbols than a fixture's whole program asks an id of, so an id left
// in a name can't agree between two builds.
func spendIds() {
	for range 100_000 {
		ast.GetNodeId(&ast.Node{})
		ast.GetSymbolId(&ast.Symbol{})
	}
}

// indexNameRows are the kinds of name the index holds, each with a line of the index that proves the fixture makes one.
var indexNameRows = map[string]struct {
	files map[string]string
	holds string
}{
	"a class, and a type a site carries it to": {
		files: map[string]string{"Case.ts": styleCase + "export const styled: Style = new Lazy();\n"},
		holds: "seed\tCase.ts#264:Lazy\tCase.ts#265:Style<>false",
	},
	"a generic type's argument": {
		files: map[string]string{
			"Box.ts": "export interface Box<Value> {\n\tcontent?: Value;\n}\n",
			"Case.ts": "import type { Box } from './Box.ts';\n" + styleCase +
				"declare const lazy: Box<Lazy>;\nexport const boxed: Box<Style> = lazy;\n",
		},
		holds: "site\tBox.ts#265:Box<Case.ts#264:Lazy<>>false\tBox.ts#265:Box<Case.ts#265:Style<>>false",
	},
	"an alias in a type argument": {
		files: map[string]string{
			"Box.ts": "export interface Box<Value> {\n\tcontent?: Value;\n}\n",
			"Case.ts": "import type { Box } from './Box.ts';\nexport type Either = 'one' | 'two';\n" +
				"declare const one: Box<'one'>;\nexport const boxed: Box<Either> = one;\n",
		},
		holds: "site\tBox.ts#265:Box<\"one\">false\tBox.ts#265:Box<Case.ts#266:Either<>>false",
	},
	"an accessor under a well-known symbol": {
		files: map[string]string{
			"Case.ts": "export class Tagged {\n\tget [Symbol.toStringTag](): string {\n\t\treturn 'tagged';\n\t}\n}\n",
		},
		holds: "SymbolConstructor/172:toStringTag\t",
	},
	"an accessor under a symbol of the program's": {
		files: map[string]string{
			"Tag.ts": "export const tag: unique symbol = Symbol('tag');\n",
			"Case.ts": "import { tag } from './Tag.ts';\n" +
				"export class Tagged {\n\tget [tag](): string {\n\t\treturn 'tagged';\n\t}\n}\n",
		},
		holds: "member\t\xFE@Tag.ts#261:tag\t0\tCase.ts#264:Tagged",
	},
	"a module a tuple holds": {
		files: map[string]string{
			"Shapes.ts": "export const count: number = 1;\n",
			"Case.ts": "import * as shapes from './Shapes.ts';\n" +
				"declare const held: [typeof shapes];\nexport const pair: readonly [typeof shapes] = held;\n",
		},
		holds: "[Shapes.ts<>]",
	},
	"an enum's member a tuple holds": {
		files: map[string]string{
			"Level.ts": "export declare enum Level {\n\tLow,\n\tHigh,\n}\n",
			"Case.ts": "import type { Level } from './Level.ts';\ndeclare const held: [Level.Low];\n" +
				"export const pair: readonly [Level.Low] = held;\n",
		},
		holds: "[Level.ts#267:Level/306:Low]",
	},
	"a type a package hands over": {
		files: withFiles(carrierPackage("export declare function defaults(): ErrorOptions;\n"), map[string]string{
			"Case.ts": "import { defaults } from 'pack';\nexport const copy = { ...defaults() };\n",
		}),
		holds: "handed\tpack\tnode_modules/pack\t",
	},
	"an interface two files declare": {
		files: map[string]string{
			"Apple.d.ts": "interface Shared {\n\tcontent?: string;\n}\n",
			"Zebra.d.ts": "interface Shared {\n\tcolor?: string;\n}\n",
			"Case.ts":    styleCase + "export const shared: Shared = new Lazy();\n",
		},
		holds: "seed\tCase.ts#264:Lazy\tApple.d.ts#265:Shared<>false",
	},
	"an object literal written with no name": {
		files: map[string]string{
			"Make.ts": "export function make() {\n\tvoid { first: 1 };\n\treturn { content: 'made' };\n}\n",
			"Case.ts": "import { make } from './Make.ts';\n" + styleCase + "export const styled: Style = make();\n",
		},
		holds: "site\tMake.ts#263:make/211:~2<>false\tCase.ts#265:Style<>false",
	},
}

// TestTheIndexIsNamedAlikeInEveryRun: what adamic/no-prototype-member-copy's index holds is the same byte for byte
// when one text is built twice, in two folders, on two counts of checkers, with its files loaded in the other order and
// the process's ids moved on between, for each kind of name it holds.
func TestTheIndexIsNamedAlikeInEveryRun(test *testing.T) {
	test.Parallel()
	for name, row := range indexNameRows {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := withFiles(row.files, map[string]string{
				"Other.ts":  "export const other: number = 1;\n",
				"Reader.ts": "import { other } from './Other.ts';\nexport const read: number = other;\n",
			})
			first := indexContents(test, files, indexBuild{directory: "one", checkers: 1})
			spendIds()
			again := indexContents(test, files, indexBuild{directory: "another/deeper", checkers: 3, reversed: true})
			if again != first {
				test.Errorf("the index is named otherwise the second time:\n%s\n\nfirst:\n%s", again, first)
			}
			if !strings.Contains(first, row.holds) {
				test.Errorf("the index holds no %q, so the row proves nothing:\n%s", row.holds, first)
			}
		})
	}
}

// TestADeclarationAddedAboveRenamesNothing: a declaration added above every other in a file, of each kind the file
// holds, leaves each name in the index as it was, those of the literals written with no name inside a function or a
// const among them.
func TestADeclarationAddedAboveRenamesNothing(test *testing.T) {
	test.Parallel()
	source := styleCase + "export function make() {\n\treturn { content: 'made' };\n}\n" +
		"export const kept = { content: 'kept' };\n" +
		"export const styles: Style[] = [new Lazy(), make(), kept];\n"
	above := "// A comment.\nexport interface Above {\n\tabove: number;\n}\nexport class Higher {\n\tabove = 1;\n}\n" +
		"export function higher() {\n\treturn { above: 1 };\n}\nexport const highest = { above: { above: 1 } };\n"
	before := indexContents(test, map[string]string{"Case.ts": source}, indexBuild{checkers: 1})
	after := indexContents(test, map[string]string{"Case.ts": above + source}, indexBuild{checkers: 1})
	if after != before {
		test.Errorf("a declaration added above renamed what the index holds:\n%s\n\nbefore:\n%s", after, before)
	}
	for _, held := range []string{"Case.ts#263:make/211:~1<>", "Case.ts#261:kept/211:~1<>", "Case.ts#264:Lazy"} {
		if !strings.Contains(before, held) {
			test.Errorf("the index holds no %q, so nothing here could be renamed:\n%s", held, before)
		}
	}
}

// TestNoTwoDeclarationsShareAName: every declaration of a file has a name no other has, so no road to one type is taken
// for a road to another: two classes of one name in two blocks, a type and a value of one name, a name that holds the
// character names are joined with, and declarations written with no name at all.
func TestNoTwoDeclarationsShareAName(test *testing.T) {
	test.Parallel()
	graph := indexGraph(test, map[string]string{
		"Case.ts": "export interface Shape {\n\tsize: number;\n}\nexport const Shape = { size: 1 };\n" +
			"export function pick(first: boolean) {\n" +
			"\tif(first) {\n\t\tclass Inner {}\n\t\treturn new Inner();\n\t}\n" +
			"\tclass Inner {}\n\treturn new Inner();\n}\n" +
			"export const slashed = { 'a/b': { c: {} }, a: { b: { c: {} } }, 1: {}, '1.0': {} };\n" +
			"export const paired = [{ x: {} }, { x: {} }, function() { return {}; }, () => ({})];\n" +
			"export const { size, ...rest } = Shape;\nvoid { x: { x: {} } };\nvoid { x: {} };\n" +
			"export class Counted {\n\tstatic a = {};\n\ta = {};\n\t#a = {};\n\t['computed'] = {};\n" +
			"\tget b() {\n\t\treturn {};\n\t}\n\tset b(value: object) {}\n}\n" +
			"export type Mapped = { [Key in 'a' | 'b']: { key: Key } };\nexport default { x: {} };\n",
	}, indexBuild{checkers: 1})
	walkProbe(test, graph, func(ruleContext rule.Context) {
		names := declarationNamesOf(ruleContext.Program)
		named := map[string]*ast.Node{}
		for _, sourceFile := range graph.ProjectFiles() {
			var visit func(node *ast.Node) bool
			visit = func(node *ast.Node) bool {
				if node.Symbol() != nil {
					name := names.of(ruleContext.Program, node)
					if other, taken := named[name]; taken {
						test.Errorf("%s names two declarations, at %d and at %d", name, other.Pos(), node.Pos())
					}
					named[name] = node
				}
				node.ForEachChild(visit)
				return false
			}
			sourceFile.AsNode().ForEachChild(visit)
		}
		for _, name := range []string{
			"Case.ts#263:pick/264:Inner", "Case.ts#263:pick/264:Inner~2", "Case.ts#278:default/211:~1",
		} {
			if named[name] == nil {
				test.Errorf("no declaration is named %s, of:\n%s", name,
					strings.Join(slices.Sorted(maps.Keys(named)), "\n"))
			}
		}
	})
}

// TestAFindingNamesASymbolAlikeInEveryRun: a finding about a member under a symbol, an accessor or a method, reads the
// same in two builds of one text with the process's ids moved on between, naming the member as it is written.
func TestAFindingNamesASymbolAlikeInEveryRun(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source string
		says   string
	}{
		"an accessor under a well-known symbol": {
			source: "export interface Held {\n\t[Symbol.toStringTag]: string;\n}\n" +
				"export class Tagged {\n\tget [Symbol.toStringTag](): string {\n\t\treturn 'tagged';\n\t}\n}\n" +
				"export const held: Held = new Tagged();\nexport const copy = { ...held };\n",
			says: "whose '[toStringTag]' is an accessor",
		},
		"a method under a symbol of the program's": {
			source: "export const tag: unique symbol = Symbol('tag');\n" +
				"export interface Held {\n\t[tag](): string;\n}\n" +
				"class Tagged {\n\t[tag](): string {\n\t\treturn 't';\n\t}\n}\n" +
				"export const tagged: Held = new Tagged();\n" +
				"export function copied(held: Held): object {\n\treturn { ...held };\n}\n",
			says: "declares '[tag]' as a function",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			said := func() string {
				test.Helper()
				graph := indexGraph(test, map[string]string{"Case.ts": row.source}, indexBuild{checkers: 1})
				walked, walkError := graph.Walk(context.Background(), graph.ProjectFiles(),
					[]rule.Entry{rule_testing.EntryOf(test, NoPrototypeMemberCopy)})
				if walkError != nil {
					test.Fatalf("walking: %v", walkError)
				}
				if len(walked.Diagnostics) != 1 {
					test.Fatalf("the rule reported %d findings, want the one copy", len(walked.Diagnostics))
				}
				return walked.Diagnostics[0].Message.Description
			}
			first := said()
			spendIds()
			if again := said(); again != first {
				test.Errorf("the finding reads otherwise the second time:\n%q\n\nfirst:\n%q", again, first)
			}
			if !strings.Contains(first, row.says) {
				test.Errorf("the finding %q does not say %q", first, row.says)
			}
		})
	}
}

// TestAnAccessorUnderASymbolIsKnownByTheSymbol: an accessor keyed by a unique symbol is lost by a copy whose type
// declares a member under that symbol, however the type writes it, and not by one that declares a member under another
// symbol of the same name.
func TestAnAccessorUnderASymbolIsKnownByTheSymbol(test *testing.T) {
	test.Parallel()
	tags := map[string]string{
		"First.ts":  "export const tag: unique symbol = Symbol('tag');\n",
		"Second.ts": "export const tag: unique symbol = Symbol('tag');\n",
	}
	tagged := "export class Tagged {\n\tget [first](): string {\n\t\treturn 'tagged';\n\t}\n\tlabel = 'tagged';\n}\n" +
		"export const held: Held = new Tagged();\nexport const copy = { ...held };\n"
	for name, fixture := range map[string]struct {
		held  string
		class string
	}{
		"the same symbol": {
			held: "export interface Held {\n\t[first]?: string;\n\tlabel: string;\n}\n", class: "Tagged",
		},
		"the same symbol, by a mapped type with no declaration of the member": {
			held: "export type Held = { [Key in typeof first]: string };\n", class: "Tagged",
		},
		"another symbol of the same name": {
			held: "import { tag as second } from './Second.ts';\n" +
				"export interface Held {\n\t[second]?: string;\n\tlabel: string;\n}\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectCarried(test, withFiles(tags, map[string]string{
				"Case.ts": "import { tag as first } from './First.ts';\n" + fixture.held + tagged,
			}), fixture.class)
		})
	}
}
