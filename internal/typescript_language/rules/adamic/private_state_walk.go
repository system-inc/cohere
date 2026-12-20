package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// privateStateWalkDepth bounds how deep the walk goes into a value's type: a property of a property, an element of an
// array, a member of a union, each one step.
const privateStateWalkDepth = 12

// privateStateWalk answers whether a type holds an instance of a class with private fields, for one file's checker.
// adamic/no-private-state-clone asks it of each value a structured clone takes, and NoPrivateStateClone's doc says what
// "holds" means.
type privateStateWalk struct {
	typeChecker *checker.Checker
	program     rule.Program

	// answers keeps each type's answer, the held class's name or "" for none, once the walk below it was whole.
	answers map[*checker.Type]string

	// inside is the types the walk is in, so a type that holds itself ends the walk there rather than looping.
	inside map[*checker.Type]bool
}

// heldClassAt names the class with private fields the value at node holds, and "" when it holds none.
func (walk *privateStateWalk) heldClassAt(node *ast.Node) string {
	className, _ := walk.heldClass(walk.typeChecker.GetTypeAtLocation(node), 0)
	return className
}

// heldClass names the class with private fields a value of valueType holds at any depth, and "" for none. whole is
// false when the walk stopped at its depth or at a type it was inside, so its "" is not kept as the type's answer.
func (walk *privateStateWalk) heldClass(valueType *checker.Type, depth int) (className string, whole bool) {
	if valueType == nil {
		return "", true
	}
	if answer, answered := walk.answers[valueType]; answered {
		return answer, true
	}
	if depth > privateStateWalkDepth || walk.inside[valueType] {
		return "", false
	}
	walk.inside[valueType] = true
	className, whole = walk.heldClassBelow(valueType, depth)
	delete(walk.inside, valueType)
	if className != "" || whole {
		walk.answers[valueType] = className
	}
	return className, whole
}

// heldClassBelow is heldClass for one type, unasked before.
func (walk *privateStateWalk) heldClassBelow(valueType *checker.Type, depth int) (string, bool) {
	flags := valueType.Flags()
	switch {
	case flags&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0:
		// Nothing the rule can see: a known gap, named in the rule's doc.
		return "", true
	case flags&(checker.TypeFlagsUnion|checker.TypeFlagsIntersection) != 0:
		return walk.heldClassInAny(valueType.Types(), depth)
	case flags&checker.TypeFlagsInstantiable != 0:
		constraint := checker.CheckerGetBaseConstraintOfType(walk.typeChecker, valueType)
		if constraint == nil || constraint == valueType {
			return "", true
		}
		return walk.heldClass(constraint, depth+1)
	case flags&checker.TypeFlagsObject == 0:
		return "", true
	}
	if len(checker.CheckerGetSignaturesOfType(walk.typeChecker, valueType, checker.SignatureKindCall)) != 0 ||
		len(checker.CheckerGetSignaturesOfType(walk.typeChecker, valueType, checker.SignatureKindConstruct)) != 0 {
		return "", true
	}
	properties := checker.CheckerGetPropertiesOfType(walk.typeChecker, valueType)
	for _, property := range properties {
		if privateStateIsPrivateField(property) {
			return walk.typeChecker.TypeToString(valueType), true
		}
	}
	// A lib interface or class holds a program's value only through its type arguments. A mapped type lib declares,
	// a Record or a Partial, is the program's own shape under lib's name, so it is walked like any other.
	if symbol := valueType.Symbol(); symbol != nil &&
		symbol.Flags()&(ast.SymbolFlagsInterface|ast.SymbolFlagsClass) != 0 &&
		rule.IsSymbolFromDefaultLibrary(walk.program, symbol) {
		if valueType.ObjectFlags()&checker.ObjectFlagsReference == 0 {
			return "", true
		}
		return walk.heldClassInAny(checker.CheckerGetTypeArguments(walk.typeChecker, valueType), depth)
	}
	whole := true
	for _, property := range properties {
		if !privateStateIsData(property) {
			continue
		}
		className, propertyWhole := walk.heldClass(checker.CheckerGetTypeOfSymbol(walk.typeChecker, property), depth+1)
		if className != "" {
			return className, true
		}
		whole = whole && propertyWhole
	}
	for _, index := range walk.typeChecker.GetIndexInfosOfType(valueType) {
		className, indexWhole := walk.heldClass(index.ValueType(), depth+1)
		if className != "" {
			return className, true
		}
		whole = whole && indexWhole
	}
	return "", whole
}

// heldClassInAny is heldClass for the first of types that holds a class, each a step below.
func (walk *privateStateWalk) heldClassInAny(types []*checker.Type, depth int) (string, bool) {
	whole := true
	for _, each := range types {
		className, eachWhole := walk.heldClass(each, depth+1)
		if className != "" {
			return className, true
		}
		whole = whole && eachWhole
	}
	return "", whole
}

// heldClassInBatch names the class a Queue sendBatch's messages hold in a message that names no JSON or text content
// type, and "" for none. An array's or a tuple's element types are its messages, each union member one, so a message
// naming `contentType: 'json'` is passed over; messages in any other iterable can't be read one by one, so their
// whole type is walked.
func (walk *privateStateWalk) heldClassInBatch(messages *checker.Type) string {
	if messages == nil {
		return ""
	}
	if !checker.CheckerIsArrayOrTupleType(walk.typeChecker, messages) {
		className, _ := walk.heldClass(messages, 0)
		return className
	}
	for _, element := range checker.CheckerGetTypeArguments(walk.typeChecker, messages) {
		members := []*checker.Type{element}
		if element.Flags()&checker.TypeFlagsUnion != 0 {
			members = element.Types()
		}
		for _, message := range members {
			if walk.namesTextContentType(message) {
				continue
			}
			if className, _ := walk.heldClass(message, 0); className != "" {
				return className
			}
		}
	}
	return ""
}

// namesTextContentType is whether options of optionsType name a content type a Queue writes as text, `'json'` or
// `'text'`, every member of its type a literal of one of them. A content type that may be missing, or is any other
// string, is a v8 body's.
func (walk *privateStateWalk) namesTextContentType(optionsType *checker.Type) bool {
	if optionsType == nil {
		return false
	}
	contentType := walk.typeChecker.GetPropertyOfType(optionsType, "contentType")
	if contentType == nil {
		return false
	}
	valueType := checker.CheckerGetTypeOfSymbol(walk.typeChecker, contentType)
	members := []*checker.Type{valueType}
	if valueType.Flags()&checker.TypeFlagsUnion != 0 {
		members = valueType.Types()
	}
	for _, member := range members {
		if member.Flags()&checker.TypeFlagsStringLiteral == 0 {
			return false
		}
		if value := member.AsLiteralType().Value(); value != "json" && value != "text" {
			return false
		}
	}
	return true
}

// privateStateIsPrivateField is whether property is an ECMAScript private field: declared as a property, plain or an
// auto-accessor, whose name is a `#` name. A `#` method or accessor holds no state of its own.
func privateStateIsPrivateField(property *ast.Symbol) bool {
	declaration := property.ValueDeclaration()
	return declaration != nil && declaration.Kind == ast.KindPropertyDeclaration &&
		declaration.Name() != nil && declaration.Name().Kind == ast.KindPrivateIdentifier
}

// privateStateIsData is whether a clone copies property's value: a property declared as data. A method or an accessor
// lives on a class's prototype, which a clone leaves behind, a `#` one included. A `#` field never reaches here, since
// the class holding it is reported first. A property the checker made with no declaration, a mapped type's, is data.
func privateStateIsData(property *ast.Symbol) bool {
	for _, declaration := range property.Declarations() {
		switch declaration.Kind {
		case ast.KindMethodDeclaration, ast.KindMethodSignature, ast.KindGetAccessor, ast.KindSetAccessor:
			return false
		}
	}
	return true
}
