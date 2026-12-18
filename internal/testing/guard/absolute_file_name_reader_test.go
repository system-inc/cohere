package guard

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// absoluteFileNameReader reads one package's files for the scan.
type absoluteFileNameReader struct {
	scan    *absoluteFileNameScan
	scanned absoluteFileNamePackage
}

// propagate marks every variable, field, parameter and return the file hands an absolute path, and reports whether
// it marked anything new.
func (reader absoluteFileNameReader) propagate(file *ast.File) bool {
	changed := false
	mark := func(object types.Object, taint pathTaint) {
		if object == nil || taint == 0 || !holdsText(object.Type()) {
			return
		}
		if reader.scan.variables[object]|taint != reader.scan.variables[object] {
			reader.scan.variables[object] |= taint
			changed = true
		}
	}
	markReturn := func(function types.Object, taint pathTaint) {
		if function == nil || taint == 0 {
			return
		}
		if reader.scan.returns[function]|taint != reader.scan.returns[function] {
			reader.scan.returns[function] |= taint
			changed = true
		}
	}

	var walk func(body ast.Node, owner types.Object)
	walk = func(body ast.Node, owner types.Object) {
		ast.Inspect(body, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.FuncLit:
				// A literal's returns are its own, not the enclosing function's: the variable's that holds it.
				walk(typed.Body, reader.scan.literals[typed])
				return false
			case *ast.AssignStmt:
				reader.assign(typed.Lhs, typed.Rhs, func(target ast.Expr, taint pathTaint) {
					mark(reader.storage(target), taint)
				})
				for _, target := range typed.Lhs {
					// A map keyed by a path holds the path: `candidates[directory] = true`.
					if element, isElement := target.(*ast.IndexExpr); isElement {
						if collection := reader.scanned.typeInformation.TypeOf(element.X); collection != nil {
							if _, isMap := collection.Underlying().(*types.Map); isMap {
								mark(reader.storage(element.X), reader.taint(element.Index))
							}
						}
					}
				}
			case *ast.ValueSpec:
				names := make([]ast.Expr, len(typed.Names))
				for index, name := range typed.Names {
					names[index] = name
				}
				reader.assign(names, typed.Values, func(target ast.Expr, taint pathTaint) {
					mark(reader.storage(target), taint)
				})
			case *ast.RangeStmt:
				if taint := reader.taint(typed.X); taint != 0 {
					if typed.Key != nil {
						mark(reader.storage(typed.Key), taint)
					}
					if typed.Value != nil {
						mark(reader.storage(typed.Value), taint)
					}
				}
			case *ast.ReturnStmt:
				for _, result := range typed.Results {
					markReturn(owner, reader.taint(result))
				}
			case *ast.CompositeLit:
				reader.fields(typed, mark)
			case *ast.CallExpr:
				reader.arguments(typed, mark)
			}
			return true
		})
	}
	for _, declaration := range file.Decls {
		if function, isFunctiontion := declaration.(*ast.FuncDecl); isFunctiontion {
			if function.Body != nil {
				walk(function.Body, reader.scanned.typeInformation.Defs[function.Name])
			}
			continue
		}
		walk(declaration, nil)
	}
	return changed
}

// assign hands each target what its value holds: one value each, or every target what one call returns.
func (reader absoluteFileNameReader) assign(targets []ast.Expr, values []ast.Expr,
	hand func(target ast.Expr, taint pathTaint)) {
	switch {
	case len(values) == len(targets):
		for index, target := range targets {
			hand(target, reader.taint(values[index]))
		}
	case len(values) == 1:
		taint := reader.taint(values[0])
		for _, target := range targets {
			hand(target, taint)
		}
	}
}

// storage is the variable or field a target stores into: a name, a field, or the collection an element is stored in.
func (reader absoluteFileNameReader) storage(target ast.Expr) types.Object {
	information := reader.scanned.typeInformation
	switch typed := target.(type) {
	case *ast.Ident:
		if object := information.Defs[typed]; object != nil {
			return object
		}
		return information.Uses[typed]
	case *ast.SelectorExpr:
		if selection := information.Selections[typed]; selection != nil {
			return selection.Obj()
		}
		return information.Uses[typed.Sel]
	case *ast.IndexExpr:
		return reader.storage(typed.X)
	case *ast.StarExpr:
		return reader.storage(typed.X)
	case *ast.ParenExpr:
		return reader.storage(typed.X)
	}
	return nil
}

// fields marks each struct field a composite literal hands an absolute path.
func (reader absoluteFileNameReader) fields(literal *ast.CompositeLit, mark func(types.Object, pathTaint)) {
	literalType := reader.scanned.typeInformation.TypeOf(literal)
	if literalType == nil {
		return
	}
	structType, isStruct := literalType.Underlying().(*types.Struct)
	if !isStruct {
		return
	}
	for index, element := range literal.Elts {
		if pair, isPair := element.(*ast.KeyValueExpr); isPair {
			if key, isIdentifier := pair.Key.(*ast.Ident); isIdentifier {
				mark(reader.scanned.typeInformation.Uses[key], reader.taint(pair.Value))
			}
			continue
		}
		if index < structType.NumFields() {
			mark(structType.Field(index), reader.taint(element))
		}
	}
}

// arguments hands each parameter of a function the scanned packages declare what its argument holds, and a method's
// receiver what the expression it is called on holds.
func (reader absoluteFileNameReader) arguments(call *ast.CallExpr, mark func(types.Object, pathTaint)) {
	declaration, read := reader.scan.declarations[reader.calleeFunction(call)]
	if !read {
		return
	}
	if declaration.receiver != nil && len(declaration.receiver.List) > 0 &&
		len(declaration.receiver.List[0].Names) > 0 {
		if selector, isSelector := ast.Unparen(call.Fun).(*ast.SelectorExpr); isSelector {
			mark(reader.definitionOf(declaration.receiver.List[0].Names[0]), reader.taint(selector.X))
		}
	}
	var parameters []*ast.Ident
	for _, field := range declaration.parameters.List {
		parameters = append(parameters, field.Names...)
	}
	for index, argument := range call.Args {
		if len(parameters) == 0 {
			break
		}
		parameter := parameters[min(index, len(parameters)-1)]
		mark(reader.definitionOf(parameter), reader.taint(argument))
	}
}

// definitionOf is the object a declaring name defines, read from whichever package declared it.
func (reader absoluteFileNameReader) definitionOf(name *ast.Ident) types.Object {
	for _, scanned := range reader.scan.packages {
		if object := scanned.typeInformation.Defs[name]; object != nil {
			return object
		}
	}
	return nil
}

// calleeFunction is what a call reaches, as declarations keys it: a function or method, its generic origin for an
// instance, or the variable holding a literal. Anything else, a builtin or a function value handed in, is not read.
func (reader absoluteFileNameReader) calleeFunction(call *ast.CallExpr) types.Object {
	object := reader.calleeObject(call)
	if function, isFunction := object.(*types.Func); isFunction {
		return function.Origin()
	}
	return object
}

// calleeObject is the object a call names: a function, a method, or a package-level variable holding a function,
// as the TypeScript shims hand on tspath's.
func (reader absoluteFileNameReader) calleeObject(call *ast.CallExpr) types.Object {
	information := reader.scanned.typeInformation
	callee := ast.Unparen(call.Fun)
	if indexed, isIndexed := callee.(*ast.IndexExpr); isIndexed {
		callee = indexed.X
	}
	if indexed, isIndexed := callee.(*ast.IndexListExpr); isIndexed {
		callee = indexed.X
	}
	switch typed := callee.(type) {
	case *ast.Ident:
		return information.Uses[typed]
	case *ast.SelectorExpr:
		if selection := information.Selections[typed]; selection != nil {
			return selection.Obj()
		}
		return information.Uses[typed.Sel]
	}
	return nil
}

// taint is what an expression holds of an absolute path.
func (reader absoluteFileNameReader) taint(expression ast.Expr) pathTaint {
	information := reader.scanned.typeInformation
	switch typed := expression.(type) {
	case *ast.Ident:
		object := information.Uses[typed]
		if object == nil {
			object = information.Defs[typed]
		}
		return reader.scan.variables[object]
	case *ast.SelectorExpr:
		object := reader.storage(typed)
		if field, isVariable := object.(*types.Var); isVariable && field.IsField() && field.Pkg() != nil {
			// A resolved module's file name is a source file's absolute name, and a tsconfig's path names the
			// project root.
			if field.Name() == "ResolvedFileName" && strings.HasSuffix(field.Pkg().Path(), "/rule") {
				return holdsFileName
			}
			if field.Name() == "ConfigFilePath" ||
				(optionsBaseDirectories[field.Name()] && strings.HasSuffix(field.Pkg().Path(), "/rule")) {
				return holdsRoot
			}
		}
		return reader.scan.variables[object]
	case *ast.CallExpr:
		return reader.callTaint(typed)
	case *ast.BinaryExpr:
		if typed.Op == token.ADD {
			return reader.taint(typed.X) | reader.taint(typed.Y)
		}
	case *ast.ParenExpr:
		return reader.taint(typed.X)
	case *ast.StarExpr:
		return reader.taint(typed.X)
	case *ast.UnaryExpr:
		return reader.taint(typed.X)
	case *ast.IndexExpr:
		if collection := information.TypeOf(typed.X); collection != nil {
			if basic, isBasic := collection.Underlying().(*types.Basic); isBasic && basic.Info()&types.IsString != 0 {
				// A byte of a path is not text a pattern is tested against.
				return 0
			}
		}
		return reader.taint(typed.X)
	case *ast.SliceExpr:
		taint := reader.taint(typed.X)
		if typed.Low != nil && typed.High != nil && taint&holdsFileName != 0 &&
			(reader.isComputed(typed.Low) || reader.isComputed(typed.High)) {
			// A piece between two positions is a folder's name, as a hand-written splitter cuts one. A piece from
			// the start is the path's directories, absolute still, and keeps what it held.
			return taint | holdsSegment
		}
		if reader.isComputed(typed.Low) {
			return 0
		}
		return taint
	case *ast.TypeAssertExpr:
		return reader.taint(typed.X)
	case *ast.KeyValueExpr:
		return reader.taint(typed.Value)
	case *ast.CompositeLit:
		var taint pathTaint
		for _, element := range typed.Elts {
			taint |= reader.taint(element)
		}
		return taint
	}
	return 0
}

// isComputed is whether a slice bound is a position the code computed, not a constant. A slice from a computed
// position to the end starts past the last slash, past a root's length, or past where a pattern matched, so what is
// left is the base name or a path below a directory, and a position found by testing the name for text is that test,
// which the scan names where it is made.
func (reader absoluteFileNameReader) isComputed(bound ast.Expr) bool {
	return bound != nil && reader.scanned.typeInformation.Types[bound].Value == nil
}

// callTaint is what a call's result holds of an absolute path.
func (reader absoluteFileNameReader) callTaint(call *ast.CallExpr) pathTaint {
	information := reader.scanned.typeInformation
	if callee, known := information.Types[call.Fun]; known && callee.IsType() {
		if len(call.Args) == 1 && holdsText(callee.Type) {
			return reader.taint(call.Args[0])
		}
		return 0
	}
	object := reader.calleeObject(call)
	name := calleeName(object)
	if function, isFunction := object.(*types.Func); isFunction {
		if receiver := function.Signature().Recv(); receiver != nil && fileNameMethods[function.Name()] &&
			declaredByTheSyntaxTree(receiver.Type()) {
			return holdsFileName
		}
	}
	if rootReaders[name] {
		return holdsRoot
	}
	if pathFromRootReaders[name] {
		return 0
	}
	if prefixCutters[name] && len(call.Args) == 2 && information.Types[call.Args[1]].Value == nil {
		// A prefix the code computed is a directory, so what is left is the path below it; a constant prefix only
		// takes a slash or a dot off an absolute name.
		return 0
	}
	if !resultHoldsText(information.TypeOf(call)) {
		return 0
	}
	if segmenters[name] {
		var taint pathTaint
		for _, argument := range call.Args {
			taint |= reader.taint(argument)
		}
		if taint&holdsFileName != 0 {
			taint |= holdsSegment
		}
		return taint
	}
	if function := reader.calleeFunction(call); function != nil {
		if _, read := reader.scan.declarations[function]; read {
			// A function the scan reads returns what its body returns, which its parameters' paths reach.
			return reader.scan.returns[function]
		}
	}
	var taint pathTaint
	for _, argument := range call.Args {
		taint |= reader.taint(argument)
	}
	if selector, isSelector := ast.Unparen(call.Fun).(*ast.SelectorExpr); isSelector {
		if selection := information.Selections[selector]; selection != nil && selection.Kind() == types.MethodVal {
			taint |= reader.taint(selector.X)
		}
	}
	return taint
}

// tests is every site in the file that tests a source file's absolute name for text, `path:line: package tests the
// absolute file name with function`.
func (reader absoluteFileNameReader) tests(file *ast.File) []string {
	var sites []string
	accepted := false
	installedAfter := token.NoPos
	report := func(at ast.Node, function string) {
		if accepted {
			// The rule reading here declares ReadsFileLocation (absoluteFileNameScan.readsLocation).
			return
		}
		if installedAfter.IsValid() && at.Pos() > installedAfter {
			// The program said the file is a package's before this reads its path (installedGate).
			return
		}
		position := reader.scanned.fileSet.Position(at.Pos())
		name := position.Filename
		if relative, relativeError := filepath.Rel(reader.scan.root, name); relativeError == nil {
			name = filepath.ToSlash(relative)
		}
		sites = append(sites, name+":"+strconv.Itoa(position.Line)+": "+reader.scanned.label+
			" tests the absolute file name with "+function)
	}
	var inspect func(node ast.Node) bool
	inspect = func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.FuncLit:
			if declares, isRun := reader.scan.ruleRuns[typed]; isRun {
				outer := accepted
				accepted = declares
				ast.Inspect(typed.Body, inspect)
				accepted = outer
				return false
			}
		case *ast.CallExpr:
			if reader.isFileNameRead(typed) {
				reader.scan.sources++
			}
			if function, flagged := reader.flaggedCall(typed); flagged {
				report(typed, function)
			}
		case *ast.BinaryExpr:
			if (typed.Op == token.EQL || typed.Op == token.NEQ) &&
				(reader.comparesToText(typed.X, typed.Y) || reader.comparesToText(typed.Y, typed.X)) {
				report(typed, typed.Op.String())
			}
		case *ast.SwitchStmt:
			if typed.Tag == nil || reader.taint(typed.Tag)&(holdsFileName|holdsSegment) != holdsFileName|holdsSegment {
				return true
			}
			for _, statement := range typed.Body.List {
				clause, isClause := statement.(*ast.CaseClause)
				if !isClause {
					continue
				}
				for _, value := range clause.List {
					if reader.isText(value) {
						report(value, "switch")
					}
				}
			}
		}
		return true
	}
	for _, declaration := range file.Decls {
		accepted = false
		installedAfter = token.NoPos
		if function, isFunction := declaration.(*ast.FuncDecl); isFunction {
			accepted = reader.scan.readsLocation[reader.scanned.typeInformation.Defs[function.Name]]
			installedAfter = reader.installedGate(function)
		}
		ast.Inspect(declaration, inspect)
	}
	return sites
}

// installedGate is where a function has returned unless the program said the file it reads is one the compiler found
// by searching node_modules, and NoPos when it never does: a statement of its body, `if ... ||
// !program.IsSourceFileFromExternalLibrary(file) || ... { ...; return }`, the call an operand of the condition's `||`
// chain, so the body below runs only where the program answered yes. Below it, the path under the last node_modules
// folder names the package the search found the file in wherever the checkout sits, since the folders above it are
// where the search began, so a test there is not reported (#cqzwpnc). Whether a file is installed is never read from
// its path: above the gate, and in any function without one, the test is reported.
func (reader absoluteFileNameReader) installedGate(function *ast.FuncDecl) token.Pos {
	if function.Body == nil {
		return token.NoPos
	}
	var asksTheProgram func(condition ast.Expr) bool
	asksTheProgram = func(condition ast.Expr) bool {
		switch typed := ast.Unparen(condition).(type) {
		case *ast.BinaryExpr:
			return typed.Op == token.LOR && (asksTheProgram(typed.X) || asksTheProgram(typed.Y))
		case *ast.UnaryExpr:
			call, isCall := ast.Unparen(typed.X).(*ast.CallExpr)
			if typed.Op != token.NOT || !isCall {
				return false
			}
			callee := reader.calleeObject(call)
			return callee != nil && callee.Name() == "IsSourceFileFromExternalLibrary" &&
				strings.HasPrefix(calleeName(callee), "rule.")
		}
		return false
	}
	for _, statement := range function.Body.List {
		gate, isIf := statement.(*ast.IfStmt)
		if !isIf || gate.Init != nil || gate.Else != nil || len(gate.Body.List) == 0 {
			continue
		}
		if _, returns := gate.Body.List[len(gate.Body.List)-1].(*ast.ReturnStmt); returns &&
			asksTheProgram(gate.Cond) {
			return gate.End()
		}
	}
	return token.NoPos
}

// isFileNameRead is whether a call reads a source file's name itself, rather than passing one on.
func (reader absoluteFileNameReader) isFileNameRead(call *ast.CallExpr) bool {
	function, isFunction := reader.calleeObject(call).(*types.Func)
	if !isFunction {
		return false
	}
	receiver := function.Signature().Recv()
	return receiver != nil && fileNameMethods[function.Name()] && declaredByTheSyntaxTree(receiver.Type())
}

// flaggedCall is the function's name when a call tests a source file's absolute name against text that is not itself
// an absolute path.
func (reader absoluteFileNameReader) flaggedCall(call *ast.CallExpr) (string, bool) {
	name := calleeName(reader.calleeObject(call))
	shape, isTest := textTests[name]
	if !isTest || shape.subject >= len(call.Args) {
		return "", false
	}
	if reader.taint(call.Args[shape.subject])&holdsFileName == 0 {
		return "", false
	}
	if shape.pattern >= 0 && shape.pattern < len(call.Args) {
		pattern := call.Args[shape.pattern]
		if reader.taint(pattern) != 0 {
			// Two absolute paths compared: the answer is the same wherever both sit.
			return "", false
		}
		if values, known := reader.patternValues(pattern, 0); known && shape.baseNameOnly != nil &&
			!slices.ContainsFunc(values, func(value string) bool { return !shape.baseNameOnly(value) }) {
			return "", false
		}
	}
	return name, true
}

// patternValues is every text a pattern can be, when the code spells them: a constant, a range over a list of
// constants or over a package-level list of them, and the concatenations of those.
func (reader absoluteFileNameReader) patternValues(pattern ast.Expr, depth int) ([]string, bool) {
	if depth > 4 {
		return nil, false
	}
	if text, isConstant := reader.constantText(pattern); isConstant {
		return []string{text}, true
	}
	switch typed := ast.Unparen(pattern).(type) {
	case *ast.BinaryExpr:
		if typed.Op != token.ADD {
			return nil, false
		}
		left, leftKnown := reader.patternValues(typed.X, depth+1)
		right, rightKnown := reader.patternValues(typed.Y, depth+1)
		if !leftKnown || !rightKnown || len(left)*len(right) > 256 {
			return nil, false
		}
		var values []string
		for _, first := range left {
			for _, second := range right {
				values = append(values, first+second)
			}
		}
		return values, true
	case *ast.Ident:
		object := reader.scanned.typeInformation.Uses[typed]
		if over, isRanged := reader.scan.ranged[object]; isRanged {
			return reader.listValues(over, depth+1)
		}
	}
	return nil, false
}

// listValues is every element of a list the code spells as constants: a composite literal, or a package-level
// variable initialized with one.
func (reader absoluteFileNameReader) listValues(list ast.Expr, depth int) ([]string, bool) {
	switch typed := ast.Unparen(list).(type) {
	case *ast.CompositeLit:
		var values []string
		for _, element := range typed.Elts {
			elementValues, known := reader.patternValues(element, depth)
			if !known {
				return nil, false
			}
			values = append(values, elementValues...)
		}
		return values, true
	case *ast.Ident:
		return reader.initializedValues(typed, depth)
	case *ast.SelectorExpr:
		return reader.initializedValues(typed.Sel, depth)
	}
	return nil, false
}

// initializedValues is every element of the package-level list a name refers to, when it is initialized with a
// composite literal of constants.
func (reader absoluteFileNameReader) initializedValues(name *ast.Ident, depth int) ([]string, bool) {
	initializer, initialized := reader.scan.initialized[reader.scanned.typeInformation.Uses[name]]
	if !initialized {
		return nil, false
	}
	literal, isLiteral := ast.Unparen(initializer).(*ast.CompositeLit)
	if !isLiteral {
		return nil, false
	}
	return reader.listValues(literal, depth)
}

// comparesToText is whether subject holds a piece of a source file's absolute name, a folder's name, and other is
// text that is no absolute path: a constant other than the empty string, or a name the code handed in, as
// `part == segment` compares each folder with the folder its caller asks after. A whole absolute name equals no
// constant a rule would write, and two absolute paths compared read the same at any location.
func (reader absoluteFileNameReader) comparesToText(subject ast.Expr, other ast.Expr) bool {
	if reader.taint(subject)&(holdsFileName|holdsSegment) != holdsFileName|holdsSegment || reader.taint(other) != 0 {
		return false
	}
	if text, isConstant := reader.constantText(other); isConstant {
		return text != ""
	}
	otherType := reader.scanned.typeInformation.TypeOf(other)
	return otherType != nil && holdsText(otherType)
}

// isText is whether an expression is constant text other than the empty string, which every location reads alike.
func (reader absoluteFileNameReader) isText(expression ast.Expr) bool {
	text, isConstant := reader.constantText(expression)
	return isConstant && text != ""
}

// constantText is an expression's value when it is a constant string, or a constant rune or byte as its text.
func (reader absoluteFileNameReader) constantText(expression ast.Expr) (string, bool) {
	value := reader.scanned.typeInformation.Types[expression].Value
	if value == nil {
		return "", false
	}
	switch value.Kind() {
	case constant.String:
		return constant.StringVal(value), true
	case constant.Int:
		if code, exact := constant.Int64Val(value); exact {
			return string(rune(code)), true
		}
	}
	return "", false
}
