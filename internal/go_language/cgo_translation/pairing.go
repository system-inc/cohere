package cgo_translation

import (
	"fmt"
	"go/ast"
	"go/token"
	"reflect"
	"slices"
	"strings"
)

// The names of the tool's own that its edits are told by: what every variable it keeps an argument in begins with, and
// the name it imports unsafe under for itself, the variables that may hold an address, and the function it checks a
// pointer with.
const (
	keptPrefix     = "_cgo"
	unsafeForTool  = "_cgo_unsafe"
	addressedPiece = "_cgoIndex"
	checksPointer  = "_cgoCheckPointer"
)

// The types the walk treats apart from any other field of a node.
var (
	positionType     = reflect.TypeFor[token.Pos]()
	commentGroupType = reflect.TypeFor[*ast.CommentGroup]()
	fieldListType    = reflect.TypeFor[ast.FieldList]()
)

// unwalkedFields are the fields of a node the walk passes over: the parser's own resolution of a name, which leads to
// the name's declaration and back, and whether an empty statement's semicolon was written, which printing decides anew.
var unwalkedFields = map[string]bool{"Obj": true, "Implicit": true}

// lastFields are the position fields that end their node, by how many bytes before the node's end each stands: one for
// a closing bracket, and none for the end of a literal itself. So where the tool made a node of a name of C's, the node
// still ends where the name did.
var lastFields = map[string]token.Pos{"Rparen": 1, "Rbrace": 1, "Rbrack": 1, "Closing": 1, "ValueEnd": 0}

// pairing is one walk of a translation's tree beside the tree of the file as written. It writes nothing until the whole
// walk has passed (settle), so a translation that does not pair keeps every node and position it had.
type pairing struct {
	edits *Edits

	// moves are the positions to give the translation's nodes, in order, a later one of a field in place of an earlier.
	moves []move

	// replacements are what fields of the translation's nodes are to hold in place of what they do: the author's
	// comments, the part of an argument the tool reads through a variable of its own, and what its printing dropped.
	replacements []replacement

	// lists are the statement lists whose author wrote empty statements among them.
	lists []statementList

	// calls are the calls the tool wrapped, to be put back.
	calls []wrappedCall

	// kept is what each variable the tool made in the wrapped call being walked holds, by name, taken out as the
	// argument it is a piece of is paired.
	kept map[string]ast.Expr

	// near is the last position of the file as written the walk passed, for a Mismatch.
	near token.Pos
}

type move struct {
	field reflect.Value
	to    token.Pos
}

type replacement struct {
	field reflect.Value
	by    reflect.Value
}

// wrappedCall is a call of the tool's literal and what stands in its place: function, the tool's name for the C
// function, called with arguments, at the parentheses of written.
type wrappedCall struct {
	call      *ast.CallExpr
	function  ast.Expr
	arguments []ast.Expr
	written   *ast.CallExpr
}

// statementList is a field that holds statements, and the author's list of them, which holds empty ones too.
type statementList struct {
	field   reflect.Value
	written reflect.Value
}

// Reposition gives translated, the cgo tool's translation of a file, the shape, the positions and the comments of
// written, the same file as its author wrote it: each call the tool wrapped is the call alone again, what its printing
// dropped is back, and all that is left of the tool's is the names it gave C's. It returns where in written those are.
// The two are parsed with comments, and written into the file set the positions are to be read in. On a Mismatch
// translated is as it was.
//
// Mutates: translated its nodes gain written's positions and comments, and its wrapped calls are put back
func Reposition(translated *ast.File, written *ast.File) (*Edits, error) {
	walk := &pairing{
		edits: &Edits{starts: map[token.Pos]bool{}},
		near:  written.Package,
	}
	declarations := translated.Decls
	if len(declarations) > 0 && importsUnsafeForTool(declarations[0]) {
		// Only the literals the tool wraps a call in name it, for the types of their variables, and none is left.
		declarations = declarations[1:]
	}
	if pairError := walk.pair(reflect.ValueOf(translated.Name), reflect.ValueOf(written.Name)); pairError != nil {
		return nil, pairError
	}
	if pairError := walk.pair(reflect.ValueOf(declarations), reflect.ValueOf(written.Decls)); pairError != nil {
		return nil, pairError
	}
	walk.settle()
	translated.Decls = declarations
	translated.Imports = slices.DeleteFunc(translated.Imports, isUnsafeForTool)
	translated.Doc, translated.Comments = written.Doc, written.Comments
	translated.Package, translated.FileStart, translated.FileEnd = written.Package, written.FileStart, written.FileEnd
	return walk.edits, nil
}

// settle writes what the walk decided.
func (walk *pairing) settle() {
	for _, each := range walk.moves {
		each.field.SetInt(int64(each.to))
	}
	for _, each := range walk.replacements {
		each.field.Set(each.by)
	}
	for _, each := range walk.lists {
		restoreEmptyStatements(each)
	}
	for _, each := range walk.calls {
		each.call.Fun, each.call.Args = each.function, each.arguments
		each.call.Lparen, each.call.Rparen = each.written.Lparen, each.written.Rparen
		// Its dots stay out: the tool never reads those of `C.CBytes(data...)`, so go builds a file with them, and the
		// type checker would refuse them.
	}
}

// mismatch is a Mismatch where the walk is.
func (walk *pairing) mismatch(reason string, arguments ...any) error {
	return &Mismatch{At: walk.near, Reason: fmt.Sprintf(reason, arguments...)}
}

// pair walks two values of the two trees, of one type: a node, a list of them or a field of one.
func (walk *pairing) pair(translated reflect.Value, written reflect.Value) error {
	switch translated.Kind() {
	case reflect.Interface, reflect.Pointer:
		return walk.pairNodes(translated, written)
	case reflect.Slice:
		return walk.pairLists(translated, written)
	case reflect.Struct:
		return walk.pairFields(translated, written)
	default:
		if !translated.Equal(written) {
			return walk.mismatch("cgo's translation holds %v where the file holds %v", translated, written)
		}
		return nil
	}
}

// pairNodes walks two nodes, or two fields that hold one or none.
func (walk *pairing) pairNodes(translated reflect.Value, written reflect.Value) error {
	if translated.Type() == commentGroupType {
		walk.replacements = append(walk.replacements, replacement{field: translated, by: written})
		return nil
	}
	if translated.IsNil() || written.IsNil() {
		if translated.IsNil() != written.IsNil() {
			list, isList := written.Interface().(*ast.FieldList)
			if isList && translated.IsNil() && len(list.List) == 0 {
				// The parentheses of a function that gives no result, which printing drops.
				walk.replacements = append(walk.replacements, replacement{field: translated, by: written})
				return nil
			}
			return walk.mismatch("cgo's translation and the file differ in whether a %s is there", translated.Type())
		}
		return nil
	}
	if original, isExpression := written.Interface().(ast.Expr); isExpression {
		if expression, isBoth := translated.Interface().(ast.Expr); isBoth {
			held, pairError := walk.pairExpressions(expression, original)
			if pairError == nil && held != expression {
				walk.replacements = append(walk.replacements, replacement{field: translated, by: reflect.ValueOf(held)})
			}
			return pairError
		}
	}
	if original, isImport := written.Interface().(*ast.ImportSpec); isImport && original.Path.Value == importedPath {
		if specification, isBoth := translated.Interface().(*ast.ImportSpec); isBoth &&
			specification.Path.Value != importedPath {
			return walk.pairImportOfC(specification, original)
		}
	}
	if translated.Kind() == reflect.Pointer {
		return walk.pair(translated.Elem(), written.Elem())
	}
	return walk.pairDynamic(translated.Elem(), written.Elem())
}

// pairDynamic walks two nodes held as an interface, which must be of one kind.
func (walk *pairing) pairDynamic(translated reflect.Value, written reflect.Value) error {
	if translated.Type() != written.Type() {
		return walk.mismatch("cgo's translation holds a %s where the file holds a %s", translated.Type(),
			written.Type())
	}
	return walk.pair(translated, written)
}

// pairLists walks two lists, each less its empty statements, which printing drops, and puts the author's back.
func (walk *pairing) pairLists(translated reflect.Value, written reflect.Value) error {
	ofTranslated, ofWritten := withoutEmptyStatements(translated), withoutEmptyStatements(written)
	if len(ofTranslated) != len(ofWritten) {
		return walk.mismatch("cgo's translation holds %d of a %s where the file holds %d", len(ofTranslated),
			translated.Type().Elem(), len(ofWritten))
	}
	for index, each := range ofTranslated {
		if pairError := walk.pair(each, ofWritten[index]); pairError != nil {
			return pairError
		}
	}
	if written.Len() != len(ofWritten) {
		walk.lists = append(walk.lists, statementList{field: translated, written: written})
	}
	return nil
}

func withoutEmptyStatements(list reflect.Value) []reflect.Value {
	elements := make([]reflect.Value, 0, list.Len())
	for index := range list.Len() {
		if element := list.Index(index); !isEmptyStatement(element) {
			elements = append(elements, element)
		}
	}
	return elements
}

func isEmptyStatement(element reflect.Value) bool {
	if element.Kind() != reflect.Interface {
		return false
	}
	_, isEmpty := element.Interface().(*ast.EmptyStmt)
	return isEmpty
}

// restoreEmptyStatements gives list its author's empty statements, among the translation's own of the rest.
func restoreEmptyStatements(list statementList) {
	kept := withoutEmptyStatements(list.field)
	restored := reflect.MakeSlice(list.field.Type(), 0, list.written.Len())
	for index := range list.written.Len() {
		if each := list.written.Index(index); isEmptyStatement(each) {
			restored = reflect.Append(restored, each)
			continue
		}
		restored = reflect.Append(restored, kept[0])
		kept = kept[1:]
	}
	list.field.Set(restored)
}

// pairFields walks two nodes of one kind field by field.
func (walk *pairing) pairFields(translated reflect.Value, written reflect.Value) error {
	for index := range translated.NumField() {
		field := translated.Type().Field(index)
		if unwalkedFields[field.Name] {
			continue
		}
		ofTranslated, ofWritten := translated.Field(index), written.Field(index)
		if field.Type != positionType {
			if pairError := walk.pair(ofTranslated, ofWritten); pairError != nil {
				return pairError
			}
			continue
		}
		from, to := token.Pos(ofTranslated.Int()), token.Pos(ofWritten.Int())
		if to.IsValid() {
			walk.near = to
		}
		switch {
		case to.IsValid() && (from.IsValid() || translated.Type() == fieldListType):
			// The parentheses of a lone result, which printing drops, are the one position the file alone has.
			walk.moves = append(walk.moves, move{field: ofTranslated, to: to})
		case from.IsValid() != to.IsValid():
			return walk.mismatch("cgo's translation and the file differ in whether a %s has a %s", translated.Type(),
				field.Name)
		}
	}
	return nil
}

// pairExpressions walks two expressions, where all but one of the tool's edits are, and gives the one that is to stand
// where translated does: translated itself, the part of an argument it reads through a variable of the tool's, or
// either inside parentheses, those printing dropped or those of a name of C's (pairNameOfC).
func (walk *pairing) pairExpressions(translated ast.Expr, written ast.Expr) (ast.Expr, error) {
	if part, isPiece := walk.takePiece(translated); isPiece {
		return walk.pairExpressions(part, written)
	}
	switch original := written.(type) {
	case *ast.ParenExpr:
		if _, isKept := translated.(*ast.ParenExpr); !isKept {
			held, pairError := walk.pairExpressions(translated, original.X)
			return &ast.ParenExpr{Lparen: original.Lparen, X: held, Rparen: original.Rparen}, pairError
		}
	case *ast.SelectorExpr:
		_, isOfC := nameOfC(original)
		if _, isUnchanged := nameOfC(translated); isOfC && !isUnchanged {
			return walk.pairNameOfC(translated, original)
		}
	case *ast.CallExpr:
		call, isCall := translated.(*ast.CallExpr)
		if _, isOfC := nameOfC(original.Fun); isCall && isOfC {
			if literal := wrapperOf(call); literal != nil {
				return translated, walk.pairWrappedCall(call, literal, original)
			}
		}
	}
	return translated, walk.pairDynamic(reflect.ValueOf(translated).Elem(), reflect.ValueOf(written).Elem())
}

// pairNameOfC gives every node the tool made of `C.name` the name's place, inside parentheses that start and end where
// the name does, which the tool writes itself around all but a type. An identifier ends its own length after it starts,
// and the tool's name is longer than C's, so without them every node that ends with the name would end past it, over
// the text that follows.
func (walk *pairing) pairNameOfC(translated ast.Expr, written *ast.SelectorExpr) (ast.Expr, error) {
	walk.near = written.Pos()
	isNamed, isKnown := false, true
	ast.Inspect(translated, func(node ast.Node) bool {
		switch each := node.(type) {
		case *ast.Ident:
			if namesC(each.Name, written.Sel.Name) {
				isNamed = true
				return true
			}
			// The function the tool hands a C function used as a value through, so it cannot be assigned to.
			isKnown = isKnown && each.Name == "_Cgo_ptr"
		case nil, *ast.ParenExpr, *ast.StarExpr, *ast.CallExpr:
		default:
			isKnown = false
		}
		return true
	})
	if !isNamed || !isKnown {
		return nil, walk.mismatch("cgo's translation holds no name of its own for C.%s", written.Sel.Name)
	}
	walk.standAt(reflect.ValueOf(translated), written.Pos(), written.End())
	walk.edits.starts[written.Pos()] = true
	if _, isParenthesized := translated.(*ast.ParenExpr); isParenthesized {
		return translated, nil
	}
	return &ast.ParenExpr{Lparen: written.Pos(), X: translated, Rparen: written.End() - 1}, nil
}

// pairWrappedCall walks a call the tool put in a function literal of its own, the C function's name from where the
// literal calls it and each argument from where the literal keeps it, and has them stand as the author's call.
func (walk *pairing) pairWrappedCall(call *ast.CallExpr, literal *ast.FuncLit, written *ast.CallExpr) error {
	walk.near = written.Pos()
	enclosing := walk.kept
	defer func() { walk.kept = enclosing }()
	walk.kept = map[string]ast.Expr{}
	called, unwrapError := walk.unwrap(literal)
	if unwrapError != nil {
		return unwrapError
	}
	if len(called.Args) != len(written.Args) {
		return walk.mismatch("cgo's translation wraps a call of %d arguments where the file's has %d", len(called.Args),
			len(written.Args))
	}
	function, functionError := walk.pairExpressions(called.Fun, written.Fun)
	if functionError != nil {
		return functionError
	}
	arguments := make([]ast.Expr, 0, len(written.Args))
	for index, argument := range written.Args {
		name := fmt.Sprintf("%s%d", keptPrefix, index)
		value, isKept := walk.kept[name]
		passed, isIdentifier := called.Args[index].(*ast.Ident)
		if !isKept || !isIdentifier || passed.Name != name {
			return walk.mismatch("cgo's translation keeps no argument %d of a call it wraps", index+1)
		}
		delete(walk.kept, name)
		held, pairError := walk.pairExpressions(value, argument)
		if pairError != nil {
			return pairError
		}
		arguments = append(arguments, held)
	}
	for name := range walk.kept {
		return walk.mismatch("cgo's translation keeps %s, which is part of no argument", name)
	}
	walk.calls = append(walk.calls, wrappedCall{call: call, function: function, arguments: arguments, written: written})
	return nil
}

// unwrap reads a literal the tool wrapped a call in, whose every statement must be one the tool writes: those that keep
// an argument, whose variables it adds to kept, those that check a pointer, and last the call, which it gives. A
// deferred call's literal returns a second one, which checks and calls.
func (walk *pairing) unwrap(literal *ast.FuncLit) (*ast.CallExpr, error) {
	for index, statement := range literal.Body.List {
		if name, value, isKept := keptBy(statement); isKept {
			walk.kept[name] = value
			continue
		}
		last := lastOf(statement)
		if index == len(literal.Body.List)-1 {
			switch each := last.(type) {
			case *ast.FuncLit:
				return walk.unwrap(each)
			case *ast.CallExpr:
				return each, nil
			}
		} else if checked, isCall := last.(*ast.CallExpr); isCall {
			if function, isIdentifier := checked.Fun.(*ast.Ident); isIdentifier && function.Name == checksPointer {
				continue
			}
		}
		break
	}
	return nil, walk.mismatch("cgo's translation wraps a call in a literal that does more than check and call it")
}

// lastOf is the expression statement is, alone or as the one result it returns, or nil.
func lastOf(statement ast.Stmt) ast.Expr {
	switch each := statement.(type) {
	case *ast.ExprStmt:
		return each.X
	case *ast.ReturnStmt:
		if len(each.Results) == 1 {
			return each.Results[0]
		}
	}
	return nil
}

// takePiece is the part of an argument translated reads through a variable of the tool's, and true, or false where it
// is no such variable. A `_cgoIndex0` may hold the address of the author's array and be read through it.
func (walk *pairing) takePiece(translated ast.Expr) (ast.Expr, bool) {
	name := translated
	if parenthesized, isParenthesized := name.(*ast.ParenExpr); isParenthesized {
		name = parenthesized.X
	}
	pointer, isRead := name.(*ast.StarExpr)
	if isRead {
		name = pointer.X
	}
	identifier, isIdentifier := name.(*ast.Ident)
	if !isIdentifier || (translated != name && !isRead) {
		return nil, false
	}
	part, isPiece := walk.kept[identifier.Name]
	if !isPiece {
		return nil, false
	}
	if isRead {
		address, isAddress := part.(*ast.UnaryExpr)
		if !isAddress || address.Op != token.AND || !strings.HasPrefix(identifier.Name, addressedPiece) {
			return nil, false
		}
		part = address.X
	}
	delete(walk.kept, identifier.Name)
	return part, true
}

// pairImportOfC stands the tool's import of unsafe at the import of "C" it took the place of.
func (walk *pairing) pairImportOfC(translated *ast.ImportSpec, written *ast.ImportSpec) error {
	walk.near = written.Path.Pos()
	if translated.Name == nil || translated.Name.Name != "_" || translated.Path.Value != unsafePath {
		return walk.mismatch("cgo's translation imports %s in place of \"C\"", translated.Path.Value)
	}
	walk.standAt(reflect.ValueOf(translated), written.Path.Pos(), written.Path.End())
	walk.edits.starts[written.Path.Pos()] = true
	for name, group := range map[string]*ast.CommentGroup{"Doc": written.Doc, "Comment": written.Comment} {
		walk.replacements = append(walk.replacements, replacement{
			field: reflect.ValueOf(translated).Elem().FieldByName(name), by: reflect.ValueOf(group),
		})
	}
	return nil
}

// standAt moves every position under a node of the tool's to start, and each that ends one so the node ends at end.
func (walk *pairing) standAt(node reflect.Value, start token.Pos, end token.Pos) {
	switch node.Kind() {
	case reflect.Interface, reflect.Pointer:
		if node.IsNil() {
			return
		}
		if node.Type() == commentGroupType {
			// A comment of the tool's own is none of the file's.
			if node.CanSet() {
				walk.replacements = append(walk.replacements,
					replacement{field: node, by: reflect.Zero(commentGroupType)})
			}
			return
		}
		walk.standAt(node.Elem(), start, end)
	case reflect.Slice:
		for index := range node.Len() {
			walk.standAt(node.Index(index), start, end)
		}
	case reflect.Struct:
		for index := range node.NumField() {
			field := node.Type().Field(index)
			if unwalkedFields[field.Name] {
				continue
			}
			if field.Type != positionType {
				walk.standAt(node.Field(index), start, end)
				continue
			}
			if !token.Pos(node.Field(index).Int()).IsValid() {
				continue
			}
			to := start
			if before, isLast := lastFields[field.Name]; isLast && end > start {
				to = end - before
			}
			walk.moves = append(walk.moves, move{field: node.Field(index), to: to})
		}
	default:
		// A name, a literal's text or an operator, which has no place of its own.
	}
}

// IsNameOfC is whether node is what the tool made of a name of C's, in a translation that took its author's positions
// (Reposition): an expression in parentheses that starts where they do, which no file anyone wrote can hold. The name
// inside is longer than C's and ends past the parentheses, so what asks where code ends asks them and looks no further.
func IsNameOfC(node ast.Node) bool {
	parenthesized, isParenthesized := node.(*ast.ParenExpr)
	return isParenthesized && parenthesized.X.Pos() == parenthesized.Lparen
}

// NamedOfC is the tool's name for one of C's in expression, what the tool made of it (IsNameOfC), and nil where
// expression is anything else.
func NamedOfC(expression ast.Expr) *ast.Ident {
	if !IsNameOfC(expression) {
		return nil
	}
	var named *ast.Ident
	ast.Inspect(expression, func(node ast.Node) bool {
		if identifier, isIdentifier := node.(*ast.Ident); isIdentifier && toolsNameAlone.MatchString(identifier.Name) {
			named = identifier
		}
		return named == nil
	})
	return named
}

// nameOfC is the name expression gives of C's as its author writes one, `C.name`, and false where it is none.
func nameOfC(expression ast.Expr) (string, bool) {
	selector, isSelector := expression.(*ast.SelectorExpr)
	if !isSelector {
		return "", false
	}
	qualifier, isIdentifier := selector.X.(*ast.Ident)
	return selector.Sel.Name, isIdentifier && qualifier.Name == "C"
}

// wrapperOf is the function literal call calls where the tool wrote it around a call of the author's, or nil: one whose
// first statement keeps an argument. The tool defers through two, the outer returning the inner, so the arguments are
// evaluated where the author's `defer` stands.
func wrapperOf(call *ast.CallExpr) *ast.FuncLit {
	function := call.Fun
	if deferred, isDeferred := function.(*ast.CallExpr); isDeferred {
		function = deferred.Fun
	}
	literal, isLiteral := function.(*ast.FuncLit)
	if !isLiteral || len(literal.Body.List) == 0 {
		return nil
	}
	if _, _, keeps := keptBy(literal.Body.List[0]); !keeps {
		return nil
	}
	return literal
}

// keptBy is the variable of the tool's statement declares, and what it keeps there: `_cgo0 := value` or
// `var _cgo0 type = value`.
func keptBy(statement ast.Stmt) (string, ast.Expr, bool) {
	switch each := statement.(type) {
	case *ast.AssignStmt:
		if each.Tok != token.DEFINE || len(each.Lhs) != 1 || len(each.Rhs) != 1 {
			return "", nil, false
		}
		name, isIdentifier := each.Lhs[0].(*ast.Ident)
		if !isIdentifier || !strings.HasPrefix(name.Name, keptPrefix) {
			return "", nil, false
		}
		return name.Name, each.Rhs[0], true
	case *ast.DeclStmt:
		declaration, isGeneral := each.Decl.(*ast.GenDecl)
		if !isGeneral || len(declaration.Specs) != 1 {
			return "", nil, false
		}
		variable, isVariable := declaration.Specs[0].(*ast.ValueSpec)
		if !isVariable || len(variable.Names) != 1 || len(variable.Values) != 1 ||
			!strings.HasPrefix(variable.Names[0].Name, keptPrefix) {
			return "", nil, false
		}
		return variable.Names[0].Name, variable.Values[0], true
	}
	return "", nil, false
}

// importsUnsafeForTool is whether declaration is the import of unsafe the tool adds for its own use.
func importsUnsafeForTool(declaration ast.Decl) bool {
	general, isGeneral := declaration.(*ast.GenDecl)
	if !isGeneral || len(general.Specs) != 1 {
		return false
	}
	specification, isImport := general.Specs[0].(*ast.ImportSpec)
	return isImport && isUnsafeForTool(specification)
}

func isUnsafeForTool(imported *ast.ImportSpec) bool {
	return imported.Name != nil && imported.Name.Name == unsafeForTool
}
