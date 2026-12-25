package nexus

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

// keptState is what files, one package's, keep from one ask to the next, as the names of the package's declarations
// that hold it, sorted: each variable or type with a lock or an atomic value in it, and each variable a function
// writes, locked or not. A variable made by sync.OnceValue and its like is none: it is written once, under a lock of
// its own. Nor is one only init writes, which runs before anything asks.
//
// It is read from the syntax alone, so a variable whose map or slice is handed to a function that writes it there is
// missed, and one a function takes the address of whole counts as written.
func keptState(files []*ast.File) []string {
	kept := map[string]bool{}
	variables := map[string]bool{}
	for _, file := range files {
		for _, declaration := range file.Decls {
			general, isGeneral := declaration.(*ast.GenDecl)
			if !isGeneral {
				continue
			}
			for _, specification := range general.Specs {
				switch specified := specification.(type) {
				case *ast.TypeSpec:
					if holdsLock(specified.Type) {
						kept[specified.Name.Name] = true
					}
				case *ast.ValueSpec:
					if general.Tok != token.VAR {
						continue
					}
					for _, name := range specified.Names {
						variables[name.Name] = true
						if holdsLock(specified) {
							kept[name.Name] = true
						}
					}
				}
			}
		}
	}
	for _, file := range files {
		for _, declaration := range file.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction || function.Body == nil || function.Recv == nil && function.Name.Name == "init" {
				continue
			}
			local := localNames(function)
			for _, name := range writtenNames(function.Body) {
				if variables[name] && !local[name] {
					kept[name] = true
				}
			}
		}
	}
	return slices.Sorted(maps.Keys(kept))
}

// holdsLock is whether node names a type of sync or sync/atomic, the functions that write once under a lock of their
// own aside.
func holdsLock(node ast.Node) bool {
	holds := false
	ast.Inspect(node, func(inner ast.Node) bool {
		selector, isSelector := inner.(*ast.SelectorExpr)
		if !isSelector {
			return true
		}
		if from, isName := selector.X.(*ast.Ident); isName && (from.Name == "atomic" ||
			from.Name == "sync" && !strings.HasPrefix(selector.Sel.Name, "OnceValue") &&
				selector.Sel.Name != "OnceFunc") {
			holds = true
		}
		return true
	})
	return holds
}

// localNames is every name function declares itself, its parameters among them, which hides a package's variable.
func localNames(function *ast.FuncDecl) map[string]bool {
	local := map[string]bool{}
	ast.Inspect(function, func(node ast.Node) bool {
		switch declared := node.(type) {
		case *ast.Field:
			for _, name := range declared.Names {
				local[name.Name] = true
			}
		case *ast.ValueSpec:
			for _, name := range declared.Names {
				local[name.Name] = true
			}
		case *ast.AssignStmt:
			if declared.Tok == token.DEFINE {
				for _, target := range declared.Lhs {
					if name, isName := target.(*ast.Ident); isName {
						local[name.Name] = true
					}
				}
			}
		case *ast.RangeStmt:
			if declared.Tok == token.DEFINE {
				for _, target := range []ast.Expr{declared.Key, declared.Value} {
					if name, isName := target.(*ast.Ident); isName {
						local[name.Name] = true
					}
				}
			}
		}
		return true
	})
	return local
}

// writtenNames is the variable at the root of everything body writes: an assignment's targets, what `++` counts, a map
// an entry is deleted from or that is cleared, and a variable whose address is taken whole.
func writtenNames(body *ast.BlockStmt) []string {
	written := []string{}
	add := func(target ast.Expr) {
		if name := rootName(target); name != "" {
			written = append(written, name)
		}
	}
	ast.Inspect(body, func(node ast.Node) bool {
		switch writes := node.(type) {
		case *ast.AssignStmt:
			if writes.Tok != token.DEFINE {
				for _, target := range writes.Lhs {
					add(target)
				}
			}
		case *ast.IncDecStmt:
			add(writes.X)
		case *ast.RangeStmt:
			if writes.Tok == token.ASSIGN {
				add(writes.Key)
				add(writes.Value)
			}
		case *ast.UnaryExpr:
			if name, isName := writes.X.(*ast.Ident); isName && writes.Op == token.AND {
				add(name)
			}
		case *ast.CallExpr:
			if called, isName := writes.Fun.(*ast.Ident); isName && len(writes.Args) > 0 &&
				(called.Name == "delete" || called.Name == "clear") {
				add(writes.Args[0])
			}
		}
		return true
	})
	return written
}

// rootName is the variable an expression reaches into, and empty for one that reaches into none by name.
func rootName(expression ast.Expr) string {
	switch reached := expression.(type) {
	case *ast.Ident:
		return reached.Name
	case *ast.SelectorExpr:
		return rootName(reached.X)
	case *ast.IndexExpr:
		return rootName(reached.X)
	case *ast.StarExpr:
		return rootName(reached.X)
	case *ast.ParenExpr:
		return rootName(reached.X)
	default:
		return ""
	}
}

// Every cache the rules keep is a row of the test that asks each at once, by the names of what holds it. The package's
// -race run is that test alone (command/steward's race_gated.go), so a cache with no row would have its lock held in
// place by nothing. A new one needs questions of its own there, and its lock taken out shown red under -race.
func TestEveryCacheTheRulesKeepIsAskedAtOnce(test *testing.T) {
	test.Parallel()
	entries, readError := os.ReadDir(".")
	if readError != nil {
		test.Fatal(readError)
	}
	files := []*ast.File{}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, parseError := parser.ParseFile(token.NewFileSet(), entry.Name(), nil, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		files = append(files, file)
	}
	asked := []string{}
	for _, row := range programCacheRows() {
		asked = append(asked, row.holds...)
	}
	slices.Sort(asked)
	kept := keptState(files)
	for _, name := range kept {
		if !slices.Contains(asked, name) {
			test.Errorf("%s is kept from one ask to the next, and no row of programCacheRows asks it at once", name)
		}
	}
	for _, name := range asked {
		if !slices.Contains(kept, name) {
			test.Errorf("a row of programCacheRows says it asks %s, which the rules don't keep", name)
		}
	}
}

// Each way a package keeps state is read, and what only looks like one isn't.
func TestKeptStateIsReadFromTheCode(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		source string
		want   []string
	}{
		{"a variable with a lock", "var cache struct {\n\tsync.Mutex\n\tnames []string\n}\n", []string{"cache"}},
		{"a type with a lock", "type folders struct {\n\tmutex sync.RWMutex\n}\n", []string{"folders"}},
		{"a variable made with a lock", "var cache = &struct{ held sync.Map }{}\n", []string{"cache"}},
		{"an atomic value", "var count atomic.Int64\n", []string{"count"}},
		{"written with no lock", "var last string\n\nfunc ask(name string) { last = name }\n", []string{"last"}},
		{"a map written with no lock",
			"var seen = map[string]bool{}\n\nfunc ask(name string) { seen[name] = true }\n", []string{"seen"}},
		{"a field's entry written", "var seen struct{ names map[string]bool }\n\n" +
			"func ask(name string) { seen.names[name] = true }\n", []string{"seen"}},
		{"counted", "var asks int\n\nfunc ask() { asks++ }\n", []string{"asks"}},
		{"deleted from", "var seen = map[string]bool{}\n\nfunc ask(name string) { delete(seen, name) }\n",
			[]string{"seen"}},
		{"its address taken", "var last string\n\nfunc ask() *string { return &last }\n", []string{"last"}},
		{"made once under its own lock", "var words = sync.OnceValue(func() []string { return nil })\n", nil},
		{"written by init", "var words []string\n\nfunc init() { words = []string{\"a\"} }\n", nil},
		{"only read", "var words = []string{\"a\"}\n\nfunc ask() string { return words[0] }\n", nil},
		{"a local of the same name",
			"var last string\n\nfunc ask() {\n\tlast := \"\"\n\tlast = \"a\"\n\t_ = last\n}\n", nil},
		{"a lock a function makes", "func ask() {\n\tvar wait sync.WaitGroup\n\twait.Wait()\n}\n", nil},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			file, parseError := parser.ParseFile(token.NewFileSet(), "planted.go", "package planted\n\n"+row.source,
				parser.SkipObjectResolution)
			if parseError != nil {
				test.Fatal(parseError)
			}
			if kept := keptState([]*ast.File{file}); !slices.Equal(kept, row.want) {
				test.Errorf("kept %v, want %v", kept, row.want)
			}
		})
	}
}
