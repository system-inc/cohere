package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
)

// flowReading is one worker's reading of files for the index: its checker and program, the names it gives types, each
// file's installed package, and what the file being read takes from packages.
type flowReading struct {
	typeChecker *checker.Checker
	program     rule.Program
	names       *flowTypeNames
	packages    map[*ast.SourceFile]flowPackage
	handover    *packageHandover
}

// newFlowReading is a worker's reading with nothing read yet.
func newFlowReading(typeChecker *checker.Checker, program rule.Program) *flowReading {
	return &flowReading{
		typeChecker: typeChecker,
		program:     program,
		names:       newFlowTypeNames(typeChecker, program),
		packages:    map[*ast.SourceFile]flowPackage{},
	}
}

/*
 * partOf is what one file adds to the index, settled, read from that file alone: nothing here asks what an earlier file
 * held or whether any class holds an accessor, so the part is the same whichever files were read before it. A file that
 * isn't the project's own source (isOutsideProject) gives its classes alone: a declaration file or a package's file is
 * no place where the program carries a value or uses a function.
 *
 * A site whose slot names no type is no road, so its value is never asked about, unless it reads a name or a property,
 * where a narrowing may show. A call's or a JSX element's signature is resolved before any of its arguments is asked
 * about, as the checker's own check does: asking for a context-sensitive argument's type first fixes its parameters
 * before inference, and every later reader of them then reads an error type. The classes are read last for the same
 * reason, since one written in a callback may extend what the callback is passed.
 */
func (reading *flowReading) partOf(sourceFile *ast.SourceFile) copyPart {
	if isOutsideProject(reading.program, sourceFile) {
		return copyPart{classes: reading.accessorClassesIn(sourceFile)}
	}
	typeChecker := reading.typeChecker
	reading.handover = newPackageHandover(reading.names, reading.packages, sourceFile)
	var part copyPart
	carry := func(sources []flowKey, targets []flowKey) {
		for _, source := range sources {
			for _, target := range targets {
				part.roads = append(part.roads, copyRoad{from: source, to: target})
			}
		}
	}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindCallExpression, ast.KindNewExpression, ast.KindJsxOpeningElement,
			ast.KindJsxSelfClosingElement, ast.KindTaggedTemplateExpression, ast.KindDecorator:
			typeChecker.GetResolvedSignature(node)
		}
		reading.handover.read(node)
		reading.takeCallbackSlot(node)
		if flowSlot(node) {
			targets := reading.slotKeys(node)
			readsName := node.Kind == ast.KindIdentifier || node.Kind == ast.KindPropertyAccessExpression
			if key, isNamed := reading.names.literalKey(node); isNamed {
				// A literal is no class's instance and reads no name, so its road is all there is to it.
				carry([]flowKey{key}, targets)
			} else if len(targets) != 0 || readsName {
				valueType := typeChecker.GetTypeAtLocation(node)
				sources := reading.names.keysOf(valueType)
				if len(targets) != 0 {
					carry(sources, targets)
					for _, class := range reading.classesIn(valueType) {
						for _, target := range targets {
							part.seeds = append(part.seeds, copySeed{class: class, to: target})
						}
					}
				}
				if declared := flowDeclaredType(typeChecker, node); declared != nil && declared != valueType {
					if receivesEveryClass(typeChecker, declared) {
						part.narrowedFromAnything = append(part.narrowedFromAnything, sources...)
					} else {
						// The value the declared type held now holds the narrowed one: a road between the two.
						carry(reading.names.keysOf(declared), sources)
					}
				}
			}
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	part.handed = reading.handover.handed()
	part.uses = reading.usesIn(sourceFile)
	part.classes = reading.accessorClassesIn(sourceFile)
	part.settle()
	return part
}

// accessorClassesIn is each class of sourceFile whose instance type holds an accessor, its own or inherited, in the
// order they are written, each with its accessors' names sorted, since the checker lists the members of a class that an
// interface in another file declares more of by the order the two files loaded in.
func (reading *flowReading) accessorClassesIn(sourceFile *ast.SourceFile) []copyClass {
	names, program := reading.names.declarations, reading.program
	var classes []copyClass
	for _, declaration := range accessorCandidatesIn(sourceFile) {
		instance := classInstanceType(reading.typeChecker, declaration)
		if instance == nil {
			continue
		}
		var accessors []string
		for _, property := range reading.typeChecker.GetPropertiesOfType(instance) {
			if property.Flags()&ast.SymbolFlagsAccessor == 0 ||
				slices.ContainsFunc(property.Declarations(), ast.IsPrivateIdentifierClassElementDeclaration) {
				continue
			}
			accessors = append(accessors, accessorMemberName(program, reading.typeChecker, property))
		}
		if len(accessors) == 0 {
			continue
		}
		slices.Sort(accessors)
		classes = append(classes, copyClass{
			file: names.of(program, sourceFile.AsNode()), name: names.of(program, declaration), accessors: accessors,
		})
	}
	return classes
}

/*
 * slotKeys names every type of the slot node's value goes into: the slot's own, and, where a call or an element fills
 * in the declared slot's type parameter, the parameter's constraint, since that is the type the function's body reads
 * the value as. The constraint of a generic type whose own instantiation the slot names is left out: the body's
 * `Box<V>` joins every instantiation already, and naming it here would carry the value to all of them.
 */
func (reading *flowReading) slotKeys(node *ast.Node) []flowKey {
	slot := flowSlotOf(reading.typeChecker, node, 0)
	if slot.filled == nil {
		return nil
	}
	keys := reading.names.keysOf(slot.filled)
	if slot.declared == nil || slot.declared == slot.filled {
		return keys
	}
	filled := len(keys)
	for _, key := range reading.names.constraintKeysOf(slot.declared) {
		if key.open && slices.ContainsFunc(keys[:filled], func(each flowKey) bool {
			return each.declaration == key.declaration
		}) {
			continue
		}
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	return keys
}

// takeCallbackSlot adds what a callback written in an object literal's member, a JSX attribute or an assignment to a
// property is passed, when a package declares the property it is given to. A call's own parameters are read with the
// call (packageHandover.read). A function written over a global, `globalThis.fetch = stub`, is given to no package: who
// calls it afterwards is a site of the program's own.
func (reading *flowReading) takeCallbackSlot(node *ast.Node) {
	typeChecker := reading.typeChecker
	switch node.Kind {
	case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment, ast.KindMethodDeclaration:
		if node.Parent == nil || node.Parent.Kind != ast.KindObjectLiteralExpression ||
			flow.IsDestructuringTarget(node.Parent) {
			return
		}
		literalSlot := flowSlotOf(typeChecker, node.Parent, 0)
		key := ast.GetPropertyNameForPropertyNameNode(node.Name())
		if literalSlot.filled != nil && key != ast.InternalSymbolNameMissing {
			reading.eachProperty(literalSlot.filled, key)
		}
	case ast.KindJsxAttribute:
		if properties := flowJsxProperties(typeChecker, node); properties.filled != nil &&
			node.Name().Kind == ast.KindIdentifier {
			reading.eachProperty(properties.filled, node.Name().Text())
		}
	case ast.KindBinaryExpression:
		binary := node.AsBinaryExpression()
		if binary.OperatorToken.Kind == ast.KindEqualsToken &&
			binary.Left.Kind == ast.KindPropertyAccessExpression {
			target := binary.Left.AsPropertyAccessExpression()
			if !holdsGlobalObject(typeChecker, target.Expression) {
				reading.handover.takeCallbackOf(typeChecker.GetSymbolAtLocation(target.Name()))
			}
		}
	}
}

// holdsGlobalObject is whether expression, past parentheses and type assertions, is typed as the global object, by the
// symbol of its type rather than by any name: `typeof globalThis` itself, as `globalThis`, `@types/node`'s `global` and
// a binding of either are, or an intersection holding it, as lib.dom's `window` is.
func holdsGlobalObject(typeChecker *checker.Checker, expression *ast.Node) bool {
	global := checker.GlobalsOfChecker(typeChecker).Get("globalThis")
	held := typeChecker.GetTypeAtLocation(
		ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions))
	if global == nil || held == nil {
		return false
	}
	members := []*checker.Type{held}
	if held.Flags()&checker.TypeFlagsIntersection != 0 {
		members = held.Types()
	}
	return slices.ContainsFunc(members, func(member *checker.Type) bool { return member.Symbol() == global })
}

// eachProperty adds what a callback given to holder's property key is passed, in each member of a union, since a
// property only some members hold is no property of the union.
func (reading *flowReading) eachProperty(holder *checker.Type, key string) {
	for part := range type_checking.UnionTypePartsSequence(holder) {
		reading.handover.takeCallbackOf(reading.typeChecker.GetPropertyOfType(part, key))
	}
}

// flowDeclaredType is the declared type of a name or property a slot's value reads, which a narrowing there may have
// narrowed, and nil for any other value.
func flowDeclaredType(typeChecker *checker.Checker, node *ast.Node) *checker.Type {
	var symbol *ast.Symbol
	switch node.Kind {
	case ast.KindIdentifier:
		symbol = typeChecker.GetSymbolAtLocation(node)
		if node.Parent != nil && node.Parent.Kind == ast.KindShorthandPropertyAssignment {
			symbol = typeChecker.GetShorthandAssignmentValueSymbol(node.Parent)
		}
	case ast.KindPropertyAccessExpression:
		symbol = typeChecker.GetSymbolAtLocation(node.AsPropertyAccessExpression().Name())
	default:
		return nil
	}
	if symbol == nil || symbol.Flags()&(ast.SymbolFlagsVariable|ast.SymbolFlagsProperty) == 0 {
		return nil
	}
	return typeChecker.GetTypeOfSymbol(symbol)
}

// receivesEveryClass is a declared type a narrowing reads every class out of: `unknown`, `object` or `{}`.
func receivesEveryClass(typeChecker *checker.Checker, declared *checker.Type) bool {
	if declared.Flags()&(checker.TypeFlagsUnknown|checker.TypeFlagsNonPrimitive) != 0 {
		return true
	}
	return declared.Flags()&checker.TypeFlagsObject != 0 && declared.ObjectFlags()&checker.ObjectFlagsAnonymous != 0 &&
		len(typeChecker.GetPropertiesOfType(declared)) == 0 &&
		len(typeChecker.GetSignaturesOfType(declared, checker.SignatureKindCall)) == 0 &&
		len(typeChecker.GetSignaturesOfType(declared, checker.SignatureKindConstruct)) == 0 &&
		len(typeChecker.GetIndexInfosOfType(declared)) == 0
}

// classesIn names every class whose value valueType may hold: the class of each instance type it is or holds, as
// flowTypeNames reads it, and each class that one extends. One that holds no accessor is named too, since what its base
// in another file holds is that file's to say.
func (reading *flowReading) classesIn(valueType *checker.Type) []string {
	var found []string
	// withBases adds the class an instance type is of, and each class up its base chain, each once, seen ending a
	// cycle of bases.
	seen := map[*checker.Type]bool{}
	var withBases func(instance *checker.Type)
	withBases = func(instance *checker.Type) {
		if instance == nil || seen[instance] || !isClassInstance(instance) {
			return
		}
		seen[instance] = true
		if symbol := classSymbol(instance); symbol != nil {
			for _, declaration := range symbol.Declarations() {
				// An interface merged with the class declares its symbol too, and names no class.
				if !ast.IsClassLike(declaration) {
					continue
				}
				if name := reading.names.declarations.of(reading.program, declaration); !slices.Contains(found, name) {
					found = append(found, name)
				}
			}
		}
		if declared := declaredClassType(reading.typeChecker, instance); declared != nil {
			for _, base := range checker.CheckerGetBaseTypes(reading.typeChecker, declared) {
				withBases(base)
			}
		}
	}
	reading.names.eachObject(valueType, func(object *checker.Type, _ bool) {
		withBases(object)
	})
	return found
}
