package front_door

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"testing"
)

// mutatingFunctions is each function of the standard library's sort, slices and maps packages that writes into the
// slice or map its first argument holds, by package path: what sorts, reverses, compacts, deletes, inserts or
// replaces in place, and maps.Copy's destination. sort.Sort and sort.Stable take an interface, whose slice is the
// operand of the conversion handed to them.
var mutatingFunctions = map[string][]string{
	"sort": {"Float64s", "Ints", "Slice", "SliceStable", "Sort", "Stable", "Strings"},
	"slices": {
		"Compact", "CompactFunc", "Delete", "DeleteFunc", "Insert", "Replace", "Reverse", "Sort", "SortFunc",
		"SortStableFunc",
	},
	"maps": {"Copy", "DeleteFunc"},
}

// mutatingBuiltins is each builtin that writes into what its first argument holds, or, for close, the channel itself.
var mutatingBuiltins = []string{"clear", "close", "copy", "delete"}

// writeReader finds the writes a package's function bodies make to its package-level variables.
type writeReader struct {
	fileSet     *token.FileSet
	checked     *types.Package
	information *types.Info
	// aliases is each local variable holding a reference into a package-level variable, and that variable.
	aliases map[*types.Var]*types.Var
}

// packageVariableOf is the package-level variable of the reader's own code, declared outside its tests, that
// identifier names, or nil.
func (reader *writeReader) packageVariableOf(identifier *ast.Ident) *types.Var {
	variable, isVariable := reader.information.Uses[identifier].(*types.Var)
	if isVariable && variable.Parent() == reader.checked.Scope() && !isTestFile(reader.fileSet, variable.Pos()) {
		return variable
	}
	return nil
}

// localOf is the local variable identifier declares or names, or nil for anything else.
func (reader *writeReader) localOf(identifier *ast.Ident) *types.Var {
	object := reader.information.Defs[identifier]
	if object == nil {
		object = reader.information.Uses[identifier]
	}
	variable, isVariable := object.(*types.Var)
	if !isVariable || variable.IsField() || variable.Parent() == reader.checked.Scope() || identifier.Name == "_" {
		return nil
	}
	return variable
}

// indirects reports whether reaching through operand, by an index, a field or a dereference, leaves operand's own
// memory for memory it shares: operand is a pointer, a slice or a map, or a type the guard cannot see.
func (reader *writeReader) indirects(operand ast.Expr) bool {
	operandType := reader.information.TypeOf(operand)
	if operandType == nil {
		return true
	}
	switch underlying := operandType.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map:
		return true
	case *types.Basic:
		return underlying.Kind() == types.Invalid
	}
	return false
}

// rootOf is the package-level variable location reaches, through its fields, its elements, its slices, what it points
// to, its address and a conversion, directly or through a local that aliases it, and whether the path from an aliasing
// local went through memory the local shares. Nil when location is rooted in anything else: a local of its own, a
// parameter, a call's result, an import or a test's own variable.
func (reader *writeReader) rootOf(location ast.Expr) (*types.Var, bool) {
	current, shared := location, false
	for {
		switch typed := current.(type) {
		case *ast.Ident:
			if variable := reader.packageVariableOf(typed); variable != nil {
				return variable, true
			}
			if local := reader.localOf(typed); local != nil && reader.aliases[local] != nil {
				return reader.aliases[local], shared
			}
			return nil, false
		case *ast.SelectorExpr:
			shared = shared || reader.indirects(typed.X)
			current = typed.X
		case *ast.IndexExpr:
			shared = shared || reader.indirects(typed.X)
			current = typed.X
		case *ast.StarExpr:
			shared = true
			current = typed.X
		case *ast.SliceExpr:
			current = typed.X
		case *ast.ParenExpr:
			current = typed.X
		case *ast.UnaryExpr:
			if typed.Op != token.AND {
				return nil, false
			}
			current = typed.X
		case *ast.CallExpr:
			// A conversion's result is its operand.
			if len(typed.Args) != 1 || !reader.information.Types[typed.Fun].IsType() {
				return nil, false
			}
			current = typed.Args[0]
		default:
			return nil, false
		}
	}
}

// carriesReference reports whether a value of valueType shares memory with what it was copied from: a pointer, a
// slice, a map, a channel, an interface, or a struct or array holding one, or a type the guard cannot see.
func carriesReference(valueType types.Type) bool {
	switch underlying := valueType.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Chan, *types.Interface:
		return true
	case *types.Basic:
		return underlying.Kind() == types.Invalid
	case *types.Array:
		return carriesReference(underlying.Elem())
	case *types.Struct:
		for index := range underlying.NumFields() {
			if carriesReference(underlying.Field(index).Type()) {
				return true
			}
		}
	}
	return false
}

// findAliases fills the reader's aliases from files: each local declared, assigned or ranged from an expression that
// reaches a package-level variable, or another such local, when the local's type carries a reference, so a write
// through it lands in the variable. Flow-insensitive, so a local once bound to a reference into a variable is held to
// alias it everywhere in its scope.
func (reader *writeReader) findAliases(files []*ast.File) {
	type binding struct {
		local *ast.Ident
		value ast.Expr
	}
	var bindings []binding
	bind := func(names []*ast.Ident, values []ast.Expr) {
		for index, name := range names {
			switch {
			case len(values) == len(names):
				bindings = append(bindings, binding{name, values[index]})
			case len(values) == 1 && index == 0:
				// The comma-ok forms: the first name is the value, the second a bool.
				bindings = append(bindings, binding{name, values[0]})
			}
		}
	}
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.AssignStmt:
				var names []*ast.Ident
				for _, written := range typed.Lhs {
					if identifier, isIdentifier := written.(*ast.Ident); isIdentifier {
						names = append(names, identifier)
					} else {
						names = append(names, nil)
					}
				}
				bind(names, typed.Rhs)
			case *ast.ValueSpec:
				bind(typed.Names, typed.Values)
			case *ast.RangeStmt:
				for _, written := range []ast.Expr{typed.Key, typed.Value} {
					if identifier, isIdentifier := written.(*ast.Ident); isIdentifier {
						bindings = append(bindings, binding{identifier, typed.X})
					}
				}
			}
			return true
		})
	}
	for changed := true; changed; {
		changed = false
		for _, bound := range bindings {
			if bound.local == nil {
				continue
			}
			local := reader.localOf(bound.local)
			if local == nil || reader.aliases[local] != nil || !carriesReference(local.Type()) {
				continue
			}
			if variable, _ := reader.rootOf(bound.value); variable != nil {
				reader.aliases[local] = variable
				changed = true
			}
		}
	}
}

// mutatingCallee reports whether call is one of mutatingFunctions or mutatingBuiltins, so its first argument is
// written.
func (reader *writeReader) mutatingCallee(call *ast.CallExpr) bool {
	callee := ast.Unparen(call.Fun)
	if index, isIndex := callee.(*ast.IndexExpr); isIndex {
		callee = index.X
	}
	switch typed := callee.(type) {
	case *ast.Ident:
		builtin, isBuiltin := reader.information.Uses[typed].(*types.Builtin)
		return isBuiltin && slices.Contains(mutatingBuiltins, builtin.Name())
	case *ast.SelectorExpr:
		holder, isIdentifier := typed.X.(*ast.Ident)
		if !isIdentifier {
			return false
		}
		imported, isImport := reader.information.Uses[holder].(*types.PkgName)
		return isImport && slices.Contains(mutatingFunctions[imported.Imported().Path()], typed.Sel.Name)
	}
	return false
}

// methodWrites reports, for selector naming a method, whether calling it writes what it is selected on: a pointer
// receiver, or a value receiver whose type is itself a pointer, a slice or a map. decided is false when the guard
// cannot see the method, its receiver's type being another package's.
func (reader *writeReader) methodWrites(selector *ast.SelectorExpr) (writes bool, decided bool) {
	selection, found := reader.information.Selections[selector]
	if !found {
		return false, false
	}
	if selection.Kind() != types.MethodVal {
		return false, true
	}
	method, isMethod := selection.Obj().(*types.Func)
	if !isMethod {
		return false, false
	}
	signature, isSignature := method.Type().(*types.Signature)
	if !isSignature || signature.Recv() == nil {
		return false, true
	}
	receiver := signature.Recv()
	switch receiver.Type().Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map:
		return true, true
	}
	return false, true
}

// writeReaderCase is one package of one file the reader reads, and the package-level variables it must find written.
type writeReaderCase struct {
	name    string
	source  string
	written []string
}

// writeReaderCases are each kind of write the reader must see and each read it must not take for one.
var writeReaderCases = []writeReaderCase{
	{"a write through a local slice", "var names = []string{\"a\"}\n\nfunc f() { local := names; local[0] = \"b\" }",
		[]string{"names"}},
	{"a write through a local map", "var table = map[string]int{}\n\nfunc f() { local := table; local[\"a\"] = 1 }",
		[]string{"table"}},
	{"a write through a local pointer", "var target = new(int)\n\nfunc f() { local := target; *local = 2 }",
		[]string{"target"}},
	{"the address taken", "var count int\n\nfunc f() { pointer := &count; _ = pointer }", []string{"count"}},
	{"clear", "var table = map[string]int{}\n\nfunc f() { clear(table) }", []string{"table"}},
	{"delete through a local map", "var table = map[string]int{}\n\nfunc f() { local := table; delete(local, \"a\") }",
		[]string{"table"}},
	{"slices.Sort", "import \"slices\"\n\nvar names = []string{}\n\nfunc f() { slices.Sort(names) }",
		[]string{"names"}},
	{"sort.Slice under another name", "import order \"sort\"\n\nvar names []string\n\n" +
		"func f() { order.Slice(names, func(first int, second int) bool { return first < second }) }",
		[]string{"names"}},
	{"a pointer-receiver method", "type counter struct{ count int }\n\nfunc (tally *counter) bump() { tally.count++ }" +
		"\n\nvar total counter\n\nfunc f() { total.bump() }", []string{"total"}},
	{"a call of a function a once made", "import \"sync\"\n\nvar answer = sync.OnceValue(func() int { return 1 })" +
		"\n\nfunc f() { _ = answer() }", []string{"answer"}},
	{"a send", "var signals = make(chan int, 1)\n\nfunc f() { signals <- 1 }", []string{"signals"}},
	{"a range by value", "var names = []string{\"a\"}\n\n" +
		"func f() { for _, name := range names { name = \"b\"; _ = name } }", nil},
	{"a local alias reassigned", "var names = []string{\"a\"}\n\nfunc f() { local := names; local = nil; _ = local }",
		nil},
	{"a value-receiver method", "type counter struct{ count int }\n\n" +
		"func (tally counter) read() int { return tally.count }\n\nvar total counter\n\nfunc f() { _ = total.read() }",
		nil},
}

// The reader the guard rests on sees each kind of write to a package-level variable, and takes no read for one, over a
// package of one file held in memory (#5e6zvke). The guard on this package's own files exercises only the kinds its
// code makes today, so a kind the reader lost, a mutating function dropped from its lists or a dereference read as
// memory the local does not share, would let a later such write pass unseen. Each case pins one.
func TestTheWriteReaderSeesEachKindOfWrite(test *testing.T) {
	test.Parallel()
	for _, testCase := range writeReaderCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			fileSet := token.NewFileSet()
			file, parseError := parser.ParseFile(fileSet, "fixture.go", "package main\n\n"+testCase.source+"\n",
				parser.SkipObjectResolution)
			if parseError != nil {
				test.Fatal(parseError)
			}
			files := []*ast.File{file}
			checked, information := checkedPackage(fileSet, files)
			writes, _ := packageVariableWritesOf(fileSet, files, checked, information)
			var written []string
			for name, where := range writes {
				if len(where.fromCode) > 0 {
					written = append(written, name)
				}
			}
			slices.Sort(written)
			if !slices.Equal(written, testCase.written) {
				test.Errorf("the reader found %v written, want %v, in\n%s", written, testCase.written, testCase.source)
			}
		})
	}
}
