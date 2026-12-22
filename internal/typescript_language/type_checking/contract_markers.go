package type_checking

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

/*
 * ContractMarker is a type a rule reads as a contract the code it marks makes, written in the type where the
 * contract applies rather than in a doc tag that names its subject as text (#6bjfem3). A parameter typed
 * `MutatedType<Value>` says it is an out-parameter, and renaming the parameter moves the marker with it, where a
 * renamed `@mutates <parameter>` would silently name nothing.
 *
 * Most markers are identity aliases, `type MutatedType<Value> = Value`, which TypeScript sees straight through: the
 * checker erases the alias from every type it produces and keeps no alias symbol for the instantiation. So a marker
 * is read from a type node as written (ContractMarkers.Annotates), never from a type. Three are empty interfaces. Two
 * are read from a heritage clause: one an interface extends, `extends AugmentationTargetInterface`
 * (ContractMarkers.Names), and one a class implements, `implements DeclarationInterface` (ContractMarkers.Implements).
 * The third is read from the type a value has, since the checker keeps an interface where it erases an alias:
 * `Value & TransportOutcomeInterface` holds the marker through inference, a Promise and a narrowing
 * (ContractMarkers.IsDeclaredBy).
 *
 * A marker is recognized by its declaration's name and shape, never by the path of the file declaring it, which stops
 * matching when a folder moves (#krzykxb). The shape (IsContractMarkerDeclaration) is what keeps a same-named
 * declaration that does something else from counting: an alias whose body isn't its own type parameter changes the
 * type it marks, and an interface with members or a supertype holds something. A project that declares its own copy in
 * the right shape declares the same contract, no wider than the doc tag it replaced, which any file could write.
 */
type ContractMarker struct {
	// Name is the marker's declared name.
	Name string

	// Interface is whether the marker is an empty interface a declaration extends, rather than an identity alias a
	// type node names.
	Interface bool

	// Placed is one further condition the marker's declaration must meet beyond its name and shape, nil for none.
	Placed func(declaration *ast.Node) bool
}

var (
	// MutatedMarker marks an out-parameter by contract: a write through it is the function's job
	// (nexus/correctness-no-caller-data-mutation, which refuses the `@mutates` tag it replaced).
	MutatedMarker = ContractMarker{Name: "MutatedType"}

	// ProcessStateMarker marks a parameter as state the whole process shares
	// (nexus/correctness-no-caller-data-mutation, which refuses the `@processState` tag it replaced).
	ProcessStateMarker = ContractMarker{Name: "ProcessStateType"}

	// InstallsAccessorMarker marks a decorator's return type: the decorator installs an accessor on the property it
	// decorates (nexus/correctness-no-caller-data-mutation, which refuses the `@installsAccessor` tag it replaced).
	InstallsAccessorMarker = ContractMarker{Name: "InstallsAccessorType"}

	// RunsInOrderMarker marks a method's return type: its calls run in turn by contract
	// (nexus/performance-no-independent-await-in-loop, which refuses the `@runsInOrder` tag it replaced).
	RunsInOrderMarker = ContractMarker{Name: "RunsInOrderType"}

	// AugmentationTargetMarker is the empty interface an interface extends to stay empty for declaration merging
	// (@typescript-eslint/no-empty-object-type, which refuses the `@augmentationTarget` tag it replaced).
	AugmentationTargetMarker = ContractMarker{Name: "AugmentationTargetInterface", Interface: true}

	// DeclarationMarker is the empty interface a class implements to make its instances declarations: values a module
	// exports and others read, as a schema is, rather than things that act. nexus/consistency-require-constant-casing
	// judges an exported `new` of such a class as data, so it is PascalCase. A class carries it when its own
	// `implements` list names the marker directly (ContractMarkers.Implements), or when a class up its `extends` chain
	// does; an interface that extends the marker carries nothing, even to a class implementing that interface.
	DeclarationMarker = ContractMarker{Name: "DeclarationInterface", Interface: true}

	// TransportOutcomeMarker is the empty interface the type of what a transport's request came back as carries: an
	// interface extends it, and a union holds it in each member's intersection, `Value & TransportOutcomeInterface`.
	// nexus/consistency-no-answer-in-outcome-name refuses `answer` in the name of a value whose type carries it.
	TransportOutcomeMarker = ContractMarker{Name: "TransportOutcomeInterface", Interface: true}

	// ExactMarker marks a parameter or a property signature as holding exactly the keys its type names (adamic's
	// single-spread, which refuses the `@exact` tag it replaced, and no-hidden-key-write). It counts only when written
	// exactly `export type ExactType<T> = T` (isExactTypeHome).
	ExactMarker = ContractMarker{Name: "ExactType", Placed: isExactTypeHome}
)

// interfaceMarkers are the markers above that are empty interfaces, which @typescript-eslint/no-empty-object-type lets
// stand empty where they are declared (ContractMarkers.NamesInterfaceMarker). A marker added above with Interface set
// is added here too.
var interfaceMarkers = []ContractMarker{AugmentationTargetMarker, DeclarationMarker, TransportOutcomeMarker}

// isExactTypeHome is whether an identity alias named ExactType is written exactly `export type ExactType<T> = T`: an
// exported alias whose one type parameter is named T. Adamic's ruling on #6bjfem3 holds the marker to that one
// spelling, in any file: Nexus's, Adamic's standard library's under its `adamic:` specifier, or a project's own. A copy
// in any other spelling is no marker, and a rule reports it where it is used as one, since it grants nothing.
func isExactTypeHome(declaration *ast.Node) bool {
	parameters := declaration.TypeParameters()
	return ast.HasSyntacticModifier(declaration, ast.ModifierFlagsExport) && len(parameters) == 1 &&
		parameters[0].Name().Text() == "T"
}

/*
 * IsContractMarkerDeclaration is whether a declaration is marker's own: named as marker is, and in its shape. An
 * alias marker is a type alias with one type parameter, no constraint and no default, whose body is exactly a
 * reference to that parameter. An interface marker is an exported interface with no type parameters, no heritage
 * clause and no members. Read from syntax alone, so it needs no checker.
 */
func IsContractMarkerDeclaration(declaration *ast.Node, marker ContractMarker) bool {
	if declaration == nil {
		return false
	}
	name := declaration.Name()
	if name == nil || name.Kind != ast.KindIdentifier || name.Text() != marker.Name {
		return false
	}
	shaped := false
	if marker.Interface {
		shaped = declaration.Kind == ast.KindInterfaceDeclaration && isEmptyExportedInterface(declaration)
	} else {
		shaped = declaration.Kind == ast.KindTypeAliasDeclaration && isIdentityAlias(declaration)
	}
	return shaped && (marker.Placed == nil || marker.Placed(declaration))
}

// isIdentityAlias is a type alias declaration whose one type parameter, with no constraint and no default, is its
// whole body, written with no parentheses and no type arguments.
func isIdentityAlias(declaration *ast.Node) bool {
	parameters := declaration.TypeParameters()
	if len(parameters) != 1 {
		return false
	}
	parameter := parameters[0].AsTypeParameterDeclaration()
	if parameter.Constraint != nil || parameter.DefaultType != nil {
		return false
	}
	body := declaration.Type()
	if body == nil || body.Kind != ast.KindTypeReference || len(body.TypeArguments()) > 0 {
		return false
	}
	bodyName := body.AsTypeReferenceNode().TypeName
	return bodyName.Kind == ast.KindIdentifier && bodyName.Text() == parameters[0].Name().Text()
}

// isEmptyExportedInterface is an exported interface declaration with no type parameters, no heritage clause and no
// members.
func isEmptyExportedInterface(declaration *ast.Node) bool {
	interfaceDeclaration := declaration.AsInterfaceDeclaration()
	return ast.HasSyntacticModifier(declaration, ast.ModifierFlagsExport) &&
		len(declaration.TypeParameters()) == 0 &&
		(interfaceDeclaration.HeritageClauses == nil || len(interfaceDeclaration.HeritageClauses.Nodes) == 0) &&
		len(declaration.Members()) == 0
}

// ContractMarkers reads contract markers through one checker, for one rule's walk of one file, and answers each
// symbol once: a file names the same marker at many declarations.
type ContractMarkers struct {
	typeChecker *checker.Checker
	answers     map[contractMarkerQuestion]bool
}

// contractMarkerQuestion is whether one symbol, past any import alias, is one marker's declaration.
type contractMarkerQuestion struct {
	symbol *ast.Symbol
	marker string
}

// NewContractMarkers is a reader through typeChecker. With no checker it reads no marker, so a contract that needs
// one fails closed.
func NewContractMarkers(typeChecker *checker.Checker) *ContractMarkers {
	return &ContractMarkers{typeChecker: typeChecker, answers: map[contractMarkerQuestion]bool{}}
}

/*
 * Annotates is whether a type node, an annotation as written, names an alias marker: directly, past parentheses,
 * through any import alias, re-export or namespace import, or through one non-generic type alias whose body names it,
 * `type HubType = ProcessStateType<HubInterface>` with the annotation `HubType`, so a type can be declared as marked
 * once. through is that one alias's declaration, nil when the annotation names the marker itself.
 *
 * Nothing deeper is followed: a generic alias wrapping the marker, `type LocalType<Value> = MutatedType<Value>`, and a
 * union, array or any other node holding it name no marker, so a marker has one spelling and every other one fails
 * closed.
 */
func (markers *ContractMarkers) Annotates(typeNode *ast.Node, marker ContractMarker) (marked bool, through *ast.Node) {
	reference := typeReferenceOf(typeNode)
	if reference == nil {
		return false, nil
	}
	name := reference.AsTypeReferenceNode().TypeName
	if markers.Names(name, marker) {
		return true, nil
	}
	var named *ast.Node
	for _, declaration := range markers.declarationsOf(name) {
		if declaration.Kind == ast.KindTypeAliasDeclaration && len(declaration.TypeParameters()) == 0 {
			named = declaration
		}
	}
	if named == nil {
		return false, nil
	}
	body := typeReferenceOf(named.Type())
	if body == nil || !markers.Names(body.AsTypeReferenceNode().TypeName, marker) {
		return false, nil
	}
	return true, named
}

// AliasDeclarationOf is the type alias declaration a type node, past parentheses, names through any import alias, or
// nil: what a rule reads to say why a reference that looks like a marker is none.
func (markers *ContractMarkers) AliasDeclarationOf(typeNode *ast.Node) *ast.Node {
	reference := typeReferenceOf(typeNode)
	if reference == nil {
		return nil
	}
	for _, declaration := range markers.declarationsOf(reference.AsTypeReferenceNode().TypeName) {
		if declaration.Kind == ast.KindTypeAliasDeclaration {
			return declaration
		}
	}
	return nil
}

// typeReferenceOf is a type node past parentheses when it is a type reference, or nil.
func typeReferenceOf(typeNode *ast.Node) *ast.Node {
	inner := typeNode
	for inner != nil && inner.Kind == ast.KindParenthesizedType {
		inner = inner.Type()
	}
	if inner == nil || inner.Kind != ast.KindTypeReference {
		return nil
	}
	return inner
}

/*
 * Names is whether a name as written resolves, through any import alias, to marker's declaration: an identifier, a
 * qualified name in a type (`Markers.MutatedType`), or a property access in a heritage clause
 * (`Markers.AugmentationTargetInterface`). Every declaration of the symbol has to be marker's own
 * (IsContractMarkerDeclaration), whatever its kind, so an interface marker another declaration merges members into,
 * an interface with members or a class, is no longer one, and neither is an alias marker a value shares a name with.
 */
func (markers *ContractMarkers) Names(name *ast.Node, marker ContractMarker) bool {
	return markers.IsDeclaredBy(markers.symbolOf(name), marker)
}

// NamesInterfaceMarker is whether a name resolves, as Names reads it, to the declaration of any marker that is an
// empty interface, so a rule about empty interfaces asks for the markers as a kind and names none of them.
func (markers *ContractMarkers) NamesInterfaceMarker(name *ast.Node) bool {
	symbol := markers.symbolOf(name)
	for _, marker := range interfaceMarkers {
		if markers.IsDeclaredBy(symbol, marker) {
			return true
		}
	}
	return false
}

// IsDeclaredBy is whether a symbol, past any import alias, is marker's: it has a declaration, and every one of them is
// marker's own (IsContractMarkerDeclaration). A type's own symbol is asked this way, where no name is written.
func (markers *ContractMarkers) IsDeclaredBy(symbol *ast.Symbol, marker ContractMarker) bool {
	if symbol == nil {
		return false
	}
	question := contractMarkerQuestion{symbol: symbol, marker: marker.Name}
	if answer, asked := markers.answers[question]; asked {
		return answer
	}
	declarations := symbol.Declarations()
	answer := len(declarations) > 0
	for _, declaration := range declarations {
		if !IsContractMarkerDeclaration(declaration, marker) {
			answer = false
			break
		}
	}
	markers.answers[question] = answer
	return answer
}

/*
 * Implements is whether a class's own `implements` list names an interface marker directly, each name read by Names,
 * so through any import alias or namespace import. Only the class's own list: what a base class implements is the
 * base's, which a rule reads by following `extends` itself, and an interface that extends the marker is no marker's
 * own declaration, so a class implementing that interface carries nothing.
 */
func (markers *ContractMarkers) Implements(class *ast.Node, marker ContractMarker) bool {
	if class == nil || !marker.Interface ||
		(class.Kind != ast.KindClassDeclaration && class.Kind != ast.KindClassExpression) {
		return false
	}
	clauses := class.ClassLikeData().HeritageClauses
	if clauses == nil {
		return false
	}
	for _, clause := range clauses.Nodes {
		heritage := clause.AsHeritageClause()
		if heritage.Token != ast.KindImplementsKeyword || heritage.Types == nil {
			continue
		}
		for _, implemented := range heritage.Types.Nodes {
			if markers.Names(heritageTypeName(implemented), marker) {
				return true
			}
		}
	}
	return false
}

// heritageTypeName is the name one entry of a heritage clause is written with, which the parser keeps as a type
// reference in an `implements` list and as an expression with type arguments in an `extends` one, or nil.
func heritageTypeName(entry *ast.Node) *ast.Node {
	switch entry.Kind {
	case ast.KindTypeReference:
		return entry.AsTypeReferenceNode().TypeName
	case ast.KindExpressionWithTypeArguments:
		return entry.Expression()
	}
	return nil
}

// declarationsOf are the declarations a name resolves to, past any import alias.
func (markers *ContractMarkers) declarationsOf(name *ast.Node) []*ast.Node {
	symbol := markers.symbolOf(name)
	if symbol == nil {
		return nil
	}
	return symbol.Declarations()
}

// symbolOf is the symbol a name resolves to, past any import alias: an identifier, a qualified name's right side, or
// a property access's name. nil with no checker or for any other node.
func (markers *ContractMarkers) symbolOf(name *ast.Node) *ast.Symbol {
	if markers.typeChecker == nil || name == nil {
		return nil
	}
	identifier := name
	switch name.Kind {
	case ast.KindQualifiedName:
		identifier = name.AsQualifiedName().Right
	case ast.KindPropertyAccessExpression:
		identifier = name.AsPropertyAccessExpression().Name()
	}
	if identifier.Kind != ast.KindIdentifier {
		return nil
	}
	symbol := markers.typeChecker.GetSymbolAtLocation(identifier)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, markers.typeChecker)
	}
	return symbol
}
