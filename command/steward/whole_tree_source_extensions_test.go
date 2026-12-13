//go:build unix

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/testing/guard/environment_variables/source_extensions"
)

// The environment variables' guard is judged by every kind of file its walk reads (#t46aak9): each extension of
// source_extensions.Extensions is judged at the root and below it, so an edit to any file the walk reads moves the
// guard's key, and its judges name none of them, so each kind is judged from the walk's own list and never a hand
// copy of it, which can drift: a hand-written list that left out .ts, .py, .bash and .cjs, which the walk read, would
// replay a stale pass on an edit to one, refused only by the read proof once a job ran it. Red with the entry's
// JudgesExtensions left unset, which the guard of every reader that declares the field can't see, since it reads
// only readers that declare it (TestEveryReaderThatJudgesExtensionsJudgesTheListItsWalkReadsBy).
func TestTheEnvironmentVariablesReaderJudgesEveryKindItsWalkReads(test *testing.T) {
	test.Parallel()
	index := slices.IndexFunc(whole_tree_readers.Readers, func(reader whole_tree_readers.Reader) bool {
		return reader.Directory == "internal/testing/guard/environment_variables"
	})
	if index < 0 {
		test.Fatal("no whole tree reader is the environment variables' guard")
	}
	unjudged := []string{}
	for _, extension := range source_extensions.Extensions {
		for _, entryPath := range []string{"source" + extension, "internal/kind/source" + extension} {
			if _, isJudged := whole_tree_readers.Readers[index].JudgedBy(entryPath); !isJudged {
				unjudged = append(unjudged, entryPath)
			}
		}
	}
	if len(unjudged) > 0 {
		test.Errorf("the environment variables' guard reads every file of %q outside testdata, and its entry "+
			"judges none of %q, so an edit to one replays its last pass", source_extensions.Extensions, unjudged)
	}
	for _, extension := range source_extensions.Extensions {
		if slices.Contains(whole_tree_readers.Readers[index].Judges, "**/*"+extension) {
			test.Errorf("the environment variables' guard's judges name **/*%s, a hand copy of the list its "+
				"walk reads by, which judgesExtensions judges already", extension)
		}
	}
}

// Every reader that declares JudgesExtensions declares exactly the list its walk reads by, element for element
// (#yr0b52d): a kind its key leaves out is one whose edit replays a stale pass. Its entry in reader.go must name the
// list as a bare `Extensions` variable of a package reader.go imports, and the reader's own test files must import
// that package and read that variable. The check reads the entry's source, not its value, because a value can't
// show where it came from: a slice such as `estree_tree_tests.Extensions[:3]`, a copy, or a literal of every kind
// would each compare equal to some list, and only the selector itself says the field is the walk's own variable,
// with no table of walks here to fall behind the registry. The readers come from the registry, each matched to its
// literal in reader.go by its directory. Red with estree's entry set to `estree_tree_tests.Extensions[:3]`, or
// native's to a literal missing one of native_tree_tests.Extensions.
func TestEveryReaderThatJudgesExtensionsJudgesTheListItsWalkReadsBy(test *testing.T) {
	test.Parallel()
	readerSource := filepath.Join("internal", "whole_tree_readers", "reader.go")
	parsed, parseError := parser.ParseFile(token.NewFileSet(), readerSource, nil, parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}
	judgesExtensions := readerEntriesJudgingExtensions(test, parsed)
	declaring := 0
	for _, reader := range whole_tree_readers.Readers {
		if len(reader.JudgesExtensions) == 0 {
			continue
		}
		declaring++
		expression, isFound := judgesExtensions[reader.Directory]
		if !isFound {
			test.Errorf("%s: declares JudgesExtensions, and %s holds no entry whose Directory is that literal and "+
				"whose JudgesExtensions is set, so where its list comes from can't be read", reader.Directory,
				readerSource)
			continue
		}
		selector, isSelector := expression.(*ast.SelectorExpr)
		var packageName *ast.Ident
		if isSelector {
			packageName, _ = selector.X.(*ast.Ident)
		}
		if packageName == nil || selector.Sel.Name != "Extensions" {
			test.Errorf("%s: its JudgesExtensions is %s, and must be a bare `Extensions` variable of the package "+
				"its walk reads by, since a slice, a copy or a literal can leave out a kind the walk reads, whose "+
				"edit would replay a stale pass", reader.Directory, types.ExprString(expression))
			continue
		}
		importPath, isImported := importedAs(test, parsed, packageName.Name)
		if !isImported {
			test.Errorf("%s: its JudgesExtensions is %s, and %s imports no package as %s", reader.Directory,
				types.ExprString(expression), readerSource, packageName.Name)
			continue
		}
		if !walksBy(test, reader.Directory, importPath) {
			test.Errorf("%s: its JudgesExtensions is %s, and no test file of its own imports %s and reads its "+
				"Extensions, so the list its key judges isn't shown to be the one its walk reads by",
				reader.Directory, types.ExprString(expression), importPath)
		}
	}
	if declaring == 0 {
		test.Error("no whole tree reader declares JudgesExtensions, so this guard holds nothing")
	}
}

// readerEntriesJudgingExtensions is each entry of reader.go's Readers that sets JudgesExtensions, by its Directory,
// the expression it sets the field to.
func readerEntriesJudgingExtensions(test *testing.T, parsed *ast.File) map[string]ast.Expr {
	test.Helper()
	entries := map[string]ast.Expr{}
	ast.Inspect(parsed, func(node ast.Node) bool {
		spec, isValue := node.(*ast.ValueSpec)
		if !isValue || len(spec.Names) != 1 || spec.Names[0].Name != "Readers" || len(spec.Values) != 1 {
			return true
		}
		list, isList := spec.Values[0].(*ast.CompositeLit)
		if !isList {
			test.Fatalf("Readers is %s, no composite literal", types.ExprString(spec.Values[0]))
		}
		for _, element := range list.Elts {
			entry, isEntry := element.(*ast.CompositeLit)
			if !isEntry {
				continue
			}
			directory := ""
			var judgesExtensions ast.Expr
			for _, field := range entry.Elts {
				keyValue, isKeyValue := field.(*ast.KeyValueExpr)
				if !isKeyValue {
					continue
				}
				key, isKey := keyValue.Key.(*ast.Ident)
				if !isKey {
					continue
				}
				switch key.Name {
				case "Directory":
					if literal, isLiteral := keyValue.Value.(*ast.BasicLit); isLiteral {
						// Ignored: a literal that doesn't unquote leaves directory empty, which matches no reader.
						directory, _ = strconv.Unquote(literal.Value)
					}
				case "JudgesExtensions":
					judgesExtensions = keyValue.Value
				}
			}
			if directory != "" && judgesExtensions != nil {
				entries[directory] = judgesExtensions
			}
		}
		return false
	})
	return entries
}

// importedAs is the path of the package parsed imports under name, and whether it imports one so: by its alias, or,
// unaliased, by the package clause of cohere's own package at that path.
func importedAs(test *testing.T, parsed *ast.File, name string) (string, bool) {
	test.Helper()
	for _, spec := range parsed.Imports {
		importPath, unquoteError := strconv.Unquote(spec.Path.Value)
		if unquoteError != nil {
			test.Fatal(unquoteError)
		}
		if spec.Name != nil {
			if spec.Name.Name == name {
				return importPath, true
			}
			continue
		}
		if cohereName, isCohere := coherePackageName(test, importPath); isCohere && cohereName == name {
			return importPath, true
		}
	}
	return "", false
}

// coherePackageName is the name the package clause of cohere's package at importPath gives, and whether importPath
// is one of cohere's packages.
func coherePackageName(test *testing.T, importPath string) (string, bool) {
	test.Helper()
	relative, isCohere := strings.CutPrefix(importPath, "github.com/system-inc/cohere/")
	if !isCohere {
		return "", false
	}
	sources, globError := filepath.Glob(filepath.Join("..", "..", filepath.FromSlash(relative), "*.go"))
	if globError != nil {
		test.Fatal(globError)
	}
	for _, source := range sources {
		if strings.HasSuffix(source, "_test.go") {
			continue
		}
		clause, parseError := parser.ParseFile(token.NewFileSet(), source, nil, parser.PackageClauseOnly)
		if parseError != nil {
			test.Fatalf("%s: %v", source, parseError)
		}
		return clause.Name.Name, true
	}
	return path.Base(importPath), true
}

// walksBy reports whether a test file in directory, slash separated from the repository's root, imports importPath
// and reads that package's Extensions.
func walksBy(test *testing.T, directory string, importPath string) bool {
	test.Helper()
	files, globError := filepath.Glob(filepath.Join("..", "..", filepath.FromSlash(directory), "*_test.go"))
	if globError != nil {
		test.Fatal(globError)
	}
	for _, file := range files {
		parsed, parseError := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatalf("%s: %v", file, parseError)
		}
		local := ""
		for _, spec := range parsed.Imports {
			if spec.Path.Value != strconv.Quote(importPath) {
				continue
			}
			local = path.Base(importPath)
			if cohereName, isCohere := coherePackageName(test, importPath); isCohere {
				local = cohereName
			}
			if spec.Name != nil {
				local = spec.Name.Name
			}
		}
		if local == "" {
			continue
		}
		reads := false
		ast.Inspect(parsed, func(node ast.Node) bool {
			if selector, isSelector := node.(*ast.SelectorExpr); isSelector && selector.Sel.Name == "Extensions" {
				if identifier, isIdentifier := selector.X.(*ast.Ident); isIdentifier && identifier.Name == local {
					reads = true
				}
			}
			return !reads
		})
		if reads {
			return true
		}
	}
	return false
}

// A reader that judges extensions (JudgesExtensions) is keyed over a tree that holds no file of one of them, where a
// judges pattern naming it would be refused, and judges a file of that kind by its bytes once the tree holds one: its
// key moves when the file lands and again when it is edited, and its read proof vouches the file's open. A reader
// without the field keys the same edit alike and refuses that open, so it is the field that judges the file. Red with
// JudgesExtensions left out of JudgedBy.
func TestAnExtensionIsJudgedByContentOnceTheTreeHoldsOne(test *testing.T) {
	test.Parallel()
	judging := keyedReader
	judging.JudgesExtensions = []string{".py"}
	key := func(test *testing.T, files map[string]string, reader whole_tree_readers.Reader) string {
		test.Helper()
		root, listing := committedTree(test, files)
		key, _, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "" }, "b", "r", nil, nil,
			nil, nil, nil, "26B131")
		if keyError != nil {
			test.Fatalf("a reader that judges extensions gave no key over a tree of %d files: %v", len(files),
				keyError)
		}
		return key
	}
	const scriptPath = "scripts/tool.py"
	holding := maps.Clone(keyedTree)
	holding[scriptPath] = "print('tool')\n"
	edited := maps.Clone(holding)
	edited[scriptPath] = "print('edited')\n"
	none, held, moved := key(test, keyedTree, judging), key(test, holding, judging), key(test, edited, judging)
	if held == none || moved == held {
		test.Errorf("a .py file landing moved the key %t, and its edit moved it %t, want both", held != none,
			moved != held)
	}
	if key(test, holding, keyedReader) != key(test, edited, keyedReader) {
		test.Error("a .py file's edit moved the key of a reader that doesn't judge .py")
	}
	root, listing := committedTree(test, holding)
	scriptOnDisk := filepath.Join(root, filepath.FromSlash(scriptPath))
	if why := treeReadUnvouched(root, listing, judging, wholeTreeOutside{}, scriptOnDisk, false); why != "" {
		test.Errorf("the open of %s is refused for a reader that judges .py: %s", scriptPath, why)
	}
	if why := treeReadUnvouched(root, listing, keyedReader, wholeTreeOutside{}, scriptOnDisk, false); why == "" {
		test.Errorf("the open of %s is vouched for a reader that doesn't judge .py", scriptPath)
	}
}
