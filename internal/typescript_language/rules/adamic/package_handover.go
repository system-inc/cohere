package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// flowPackage is an installed package, by its name and the directory it is installed in, as rule.FingerprintPath spells
// it, which packageReach.directoryOf reads back.
type flowPackage struct {
	name      string
	directory string
}

// packageTaking is one package declaration and the way the program takes a value from it.
type packageTaking struct {
	declaration *ast.Node
	way         packageTakingWay
}

// packageTakingWay is a way a program takes a value from what a package declares.
type packageTakingWay int

const (
	// packageValueRead is a read of a property or of a value the package exports.
	packageValueRead packageTakingWay = iota
	// packageResultTaken is a call's result.
	packageResultTaken
	// packageCallbackGiven is a callback given to a parameter or a property, passed what the package calls it with.
	packageCallbackGiven
)

/*
 * packageHandover reads where a program takes a value from an installed package's declaration under a type that package
 * doesn't declare: the default library's (Adamic's third ruling on #bhn8acw, item 4) or another package's. A package
 * can hand over a class of its own under such a type, `defaults(): ResponseInit` or `attributes(): HTMLAttributes`
 * returning a Carrier, and no site of the program names the class. So this is the one road by which a package's class
 * reaches such a type that no site of the program writes: the type taken admits every accessor class of that package
 * and of each package it depends on (flowAdmissions.handedOver). A type the package declares itself needs none
 * (packageReach.declaresType).
 *
 * A program takes such a value three ways, each read from what the package declares: a call's result, by the called
 * signature's return type; a read of a property or of a value the package exports, by its declared type; and a
 * callback's parameter, by the type of the parameter, property or JSX attribute the callback is given to, though the
 * package is only declarations, as `@types/node` is, since they describe a runtime that calls it. A function written
 * over a global, `globalThis.fetch = stub`, is no such callback (flowReading.takeCallbackSlot). A type parameter of the
 * package's own is passed over, since what stands for it is what the program gave.
 */
type packageHandover struct {
	names *flowTypeNames
	// packages is each file's installed package, and the zero package for any other file.
	packages map[*ast.SourceFile]flowPackage
	// seen is each package declaration already read, by the way the file takes a value from it. It is one file's, since
	// a second file that takes the same value takes it too.
	seen map[packageTaking]bool
	// taken is the types the file takes from each package that the package doesn't declare.
	taken map[flowPackage][]flowKey
}

// newPackageHandover is one file's, read through names, with nothing taken yet. packages is kept from file to file.
func newPackageHandover(names *flowTypeNames, packages map[*ast.SourceFile]flowPackage) *packageHandover {
	return &packageHandover{
		names:    names,
		packages: packages,
		seen:     map[packageTaking]bool{},
		taken:    map[flowPackage][]flowKey{},
	}
}

// handed is what the file takes from every package, in no order (copyPart.settle).
func (handover *packageHandover) handed() []copyHanded {
	var handed []copyHanded
	for from, keys := range handover.taken {
		for _, key := range keys {
			handed = append(handed, copyHanded{from: from, key: key})
		}
	}
	return handed
}

// read adds what node takes from a package. A call's and a JSX element's signature is resolved before anything inside
// it is read (flowReading.partOf), so no callback's parameter is typed before inference.
func (handover *packageHandover) read(node *ast.Node) {
	typeChecker := handover.names.typeChecker
	switch node.Kind {
	case ast.KindCallExpression, ast.KindNewExpression, ast.KindTaggedTemplateExpression, ast.KindDecorator:
		signature := typeChecker.GetResolvedSignature(node)
		if signature == nil || !ast.IsFunctionLike(signature.Declaration()) {
			return
		}
		declaration := signature.Declaration()
		if from, installed := handover.packageOf(declaration); installed {
			handover.take(from, packageTaking{declaration, packageResultTaken}, func() []flowKey {
				return handover.foreignKeys(from, typeChecker.GetReturnTypeOfSignature(
					checker.CheckerGetSignatureFromDeclaration(typeChecker, declaration)))
			})
			for _, parameter := range declaration.Parameters() {
				handover.takeCallback(from, parameter)
			}
		}
	case ast.KindIdentifier:
		if !ast.IsExpression(node) || !ast.IsExpressionNode(node) {
			return
		}
		symbol := typeChecker.GetSymbolAtLocation(node)
		if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
			symbol = checker.SkipAlias(symbol, typeChecker)
		}
		handover.takeValue(symbol)
	case ast.KindPropertyAccessExpression:
		handover.takeValue(typeChecker.GetSymbolAtLocation(node.AsPropertyAccessExpression().Name()))
	case ast.KindElementAccessExpression:
		if argument := node.AsElementAccessExpression().ArgumentExpression; argument != nil &&
			ast.IsStringLiteralLike(argument) {
			handover.takeValue(typeChecker.GetSymbolAtLocation(argument))
		}
	case ast.KindBindingElement:
		if node.Parent == nil || node.Parent.Kind != ast.KindObjectBindingPattern {
			return
		}
		name := node.AsBindingElement().PropertyName
		if name == nil {
			name = node.Name()
		}
		if key := ast.GetPropertyNameForPropertyNameNode(name); key != ast.InternalSymbolNameMissing {
			handover.takeValue(typeChecker.GetPropertyOfType(typeChecker.GetTypeAtLocation(node.Parent), key))
		}
	}
}

// takeValue adds what reading the value symbol names takes, when a package declares it.
func (handover *packageHandover) takeValue(symbol *ast.Symbol) {
	if symbol == nil || symbol.Flags()&(ast.SymbolFlagsVariable|ast.SymbolFlagsProperty|ast.SymbolFlagsAccessor) == 0 {
		return
	}
	for _, declaration := range symbol.Declarations() {
		if from, installed := handover.packageOf(declaration); installed {
			handover.take(from, packageTaking{declaration, packageValueRead}, func() []flowKey {
				return handover.foreignKeys(from, handover.declaredType(declaration))
			})
		}
	}
}

// takeCallbackOf adds what a callback given to the property symbol names is passed, when a package declares it.
func (handover *packageHandover) takeCallbackOf(symbol *ast.Symbol) {
	if symbol == nil {
		return
	}
	for _, declaration := range symbol.Declarations() {
		if from, installed := handover.packageOf(declaration); installed {
			handover.takeCallback(from, declaration)
		}
	}
}

// takeCallback adds what a callback given to a parameter or property from declares, slot, is passed: the type of each
// parameter of each call signature the slot's declared type has.
func (handover *packageHandover) takeCallback(from flowPackage, slot *ast.Node) {
	handover.take(from, packageTaking{slot, packageCallbackGiven}, func() []flowKey {
		typeChecker := handover.names.typeChecker
		var keys []flowKey
		handover.names.eachObject(handover.declaredType(slot), func(object *checker.Type, _ bool) {
			for _, signature := range typeChecker.GetSignaturesOfType(object, checker.SignatureKindCall) {
				for _, parameter := range signature.Parameters() {
					keys = append(keys, handover.foreignKeys(from, typeChecker.GetTypeOfSymbol(parameter))...)
				}
			}
		})
		return keys
	})
}

// take adds the types keysOf gives for one taking to what is taken from a package, each read once.
func (handover *packageHandover) take(from flowPackage, taking packageTaking, keysOf func() []flowKey) {
	if handover.seen[taking] {
		return
	}
	handover.seen[taking] = true
	for _, key := range keysOf() {
		if !slices.Contains(handover.taken[from], key) {
			handover.taken[from] = append(handover.taken[from], key)
		}
	}
}

// declaredType is the type a declaration gives its value, with any type parameter still in place.
func (handover *packageHandover) declaredType(declaration *ast.Node) *checker.Type {
	symbol := handover.names.typeChecker.GetSymbolOfDeclaration(declaration)
	if symbol == nil {
		return nil
	}
	return handover.names.typeChecker.GetTypeOfSymbol(symbol)
}

// foreignKeys names each type the default library or another package declares that a type from declares is or holds: a
// union or intersection member and a type argument, a package's own generic type's included, since the value it holds
// is read out of it under a type parameter. The package's own type parameters are passed over.
func (handover *packageHandover) foreignKeys(from flowPackage, declared *checker.Type) []flowKey {
	names := handover.names
	var keys []flowKey
	var walk func(current *checker.Type, depth int)
	walk = func(current *checker.Type, depth int) {
		if current == nil || depth > flowTypeDepth {
			return
		}
		switch {
		case current.Flags()&checker.TypeFlagsUnionOrIntersection != 0:
			for _, member := range current.Types() {
				walk(member, depth+1)
			}
		case current.Flags()&checker.TypeFlagsObject != 0:
			arguments := names.containerArguments(current)
			if symbol := flowTypeSymbol(current); len(arguments) == 0 {
				isLibrary := names.declaredByLibrary(symbol)
				if isLibrary || handover.declaredByAnother(from, symbol) {
					keys = append(keys, names.keyOf(current, 0))
				}
				if !isLibrary {
					arguments = names.heldArguments(current)
				}
			}
			for _, argument := range arguments {
				walk(argument, depth+1)
			}
		}
	}
	walk(declared, 0)
	return keys
}

// declaredByAnother is whether an installed package other than from declares symbol, by its first declaration.
func (handover *packageHandover) declaredByAnother(from flowPackage, symbol *ast.Symbol) bool {
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return false
	}
	declaring, installed := handover.packageOf(symbol.Declarations()[0])
	return installed && !isSamePackage(declaring.name, from.name)
}

// packageOf is the installed package declaring declaration, and whether one does.
func (handover *packageHandover) packageOf(declaration *ast.Node) (flowPackage, bool) {
	file, program := ast.GetSourceFileOfNode(declaration), handover.names.program
	from, known := handover.packages[file]
	if !known {
		if name, directory, installed := rule.InstalledPackageOf(program, file); installed &&
			!rule.IsSourceFileDefaultLibrary(program, file) {
			from = flowPackage{name: name, directory: rule.FingerprintPath(program, directory)}
		}
		handover.packages[file] = from
	}
	return from, from.name != ""
}
