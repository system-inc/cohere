package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// undeclaredKey is a key one component was given and doesn't declare.
type undeclaredKey struct {
	node      *ast.Node
	name      string    // the property's name, as the checker keys it
	attribute *ast.Node // the property or the spread it was given through
}

// componentKeys judges, over one file, the keys of its object literals that reach a component.
type componentKeys struct {
	ruleContext rule.Context
	typeChecker *checker.Checker
	holdsKeys   map[*checker.Type]bool // whether a type points at a key of this file, asked once a type
	undeclared  []undeclaredKey
	declared    map[*ast.Node]bool // the keys another component, a read or an argument's written type accounts for
	readers     []*ast.Node        // every place of the file that could read a key, asked only when one is undeclared
}

func newComponentKeys(ruleContext rule.Context) *componentKeys {
	return &componentKeys{
		ruleContext: ruleContext,
		typeChecker: ruleContext.TypeChecker,
		holdsKeys:   map[*checker.Type]bool{},
		declared:    map[*ast.Node]bool{},
	}
}

// keyVerdict is what a component's type, or an argument's, makes of one key.
type keyVerdict uint8

const (
	keyOpen       keyVerdict = iota // the target takes anything, or the compiler has judged the key where it is written
	keyDeclared                     // the target's written type declares the key
	keyInferred                     // the target's type was inferred from this very key
	keyUndeclared                   // the target's type has no such key
)

type keyTypePair struct{ source, target *checker.Type }

// judge compares what a component is given through one property or spread with what its type declares.
func (keys *componentKeys) judge(attribute, value *ast.Node) {
	if value == nil || neverHoldsKeys(value) {
		return
	}
	// The value's own type is asked first: nearly every value points at no key of this file, and stops here.
	source := keys.typeChecker.GetTypeAtLocation(value)
	if !keys.pointsAtKeys(source) {
		return
	}
	target := keys.typeChecker.GetContextualType(value, checker.ContextFlagsNone)
	isSpread := attribute.Kind == ast.KindJsxSpreadAttribute
	visited := map[keyTypePair]bool{}
	keys.compare(source, target, isSpread, visited, func(key *ast.Node, name string, verdict keyVerdict) {
		switch verdict {
		case keyDeclared, keyInferred:
			keys.declared[key] = true
		case keyUndeclared:
			isSeen := slices.ContainsFunc(keys.undeclared, func(each undeclaredKey) bool { return each.node == key })
			if !isSeen {
				keys.undeclared = append(keys.undeclared, undeclaredKey{key, name, attribute})
			}
		}
	})
}

// neverHoldsKeys reports a value whose syntax alone says it is no object of keys.
func neverHoldsKeys(value *ast.Node) bool {
	switch value.Kind {
	case ast.KindArrowFunction, ast.KindFunctionExpression, ast.KindStringLiteral, ast.KindNumericLiteral,
		ast.KindNoSubstitutionTemplateLiteral, ast.KindTemplateExpression, ast.KindTrueKeyword, ast.KindFalseKeyword,
		ast.KindNullKeyword, ast.KindJsxElement, ast.KindJsxSelfClosingElement, ast.KindJsxFragment,
		ast.KindPrefixUnaryExpression:
		return true
	}
	return false
}

// declarationsOf are a property's declarations in this file, with the key it was written at when a literal gave it.
func (keys *componentKeys) declarationsOf(property *ast.Symbol) []*ast.Node {
	return rule.DeclarationsIn(keys.ruleContext.SourceFile, property)
}

func isLiteralKey(declaration *ast.Node) bool {
	return declaration.Parent != nil && declaration.Parent.Kind == ast.KindObjectLiteralExpression
}

// carriesLiteral reports whether a type can be one an object literal gave: a literal's own, or a mapped one over it.
func carriesLiteral(part *checker.Type) bool {
	return part.Flags()&checker.TypeFlagsObject != 0 &&
		checker.ObjectFlagsOfType(part)&(checker.ObjectFlagsAnonymous|checker.ObjectFlagsMapped) != 0
}

func (keys *componentKeys) elementOf(list *checker.Type) *checker.Type {
	return checker.CheckerGetIndexTypeOfType(keys.typeChecker, list, checker.NumberTypeOfChecker(keys.typeChecker))
}

// pointsAtKeys reports whether a type, or the elements of the list it is, points at a key of this file.
func (keys *componentKeys) pointsAtKeys(source *checker.Type) bool {
	if source == nil || source.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsUnion) == 0 {
		return false
	}
	if holds, isKnown := keys.holdsKeys[source]; isKnown {
		return holds
	}
	keys.holdsKeys[source] = false
	holds := false
	for part := range type_checking.UnionTypePartsSequence(source) {
		if part.Flags()&checker.TypeFlagsObject == 0 {
			continue
		}
		if checker.CheckerIsArrayOrTupleType(keys.typeChecker, part) {
			holds = keys.pointsAtKeys(keys.elementOf(part))
		} else if carriesLiteral(part) {
			holds = slices.ContainsFunc(
				checker.CheckerGetPropertiesOfType(keys.typeChecker, part),
				func(property *ast.Symbol) bool {
					return slices.ContainsFunc(keys.declarationsOf(property), isLiteralKey)
				},
			)
		}
		if holds {
			break
		}
	}
	keys.holdsKeys[source] = holds
	return holds
}

// compare says, for each key of this file source points at, what target makes of it, through lists and nested keys.
//
// Mutates: visited the caller's pairs already compared, shared down the recursion so a type holding itself ends
func (keys *componentKeys) compare(
	source, target *checker.Type,
	isSpread bool,
	visited map[keyTypePair]bool,
	say func(key *ast.Node, name string, verdict keyVerdict),
) {
	if source == nil || target == nil {
		return
	}
	for part := range type_checking.UnionTypePartsSequence(source) {
		if visited[keyTypePair{part, target}] || !keys.pointsAtKeys(part) {
			continue
		}
		visited[keyTypePair{part, target}] = true
		if checker.CheckerIsArrayOrTupleType(keys.typeChecker, part) {
			var wanted []*checker.Type
			for _, alternative := range type_checking.ContextualAlternatives(keys.typeChecker, target) {
				if element := keys.elementOf(alternative); element != nil {
					wanted = append(wanted, element)
				}
			}
			if len(wanted) > 0 {
				keys.compare(keys.elementOf(part), keys.typeChecker.GetUnionType(wanted), false, visited, say)
			}
			continue
		}
		for _, property := range checker.CheckerGetPropertiesOfType(keys.typeChecker, part) {
			isHeld := false
			for _, key := range keys.declarationsOf(property) {
				if isLiteralKey(key) && keys.holdsWritten(key, property) {
					isHeld = true
					say(key, property.Name(), keys.verdictOf(key, property.Name(), part, target, isSpread))
				}
			}
			if !isHeld {
				continue
			}
			if inner := keys.typeChecker.GetTypeOfPropertyOfContextualType(target, property.Name()); inner != nil {
				keys.compare(checker.CheckerGetTypeOfSymbol(keys.typeChecker, property), inner, false, visited, say)
			}
		}
	}
}

// holdsWritten reports whether a property still holds the value written at the key it points at. The type a schema
// gives points at the schema's own keys, and holds another value than the one written there, so it is a written type.
func (keys *componentKeys) holdsWritten(key *ast.Node, property *ast.Symbol) bool {
	written := key.Symbol()
	if written == nil || written == property {
		return written != nil
	}
	held := checker.CheckerGetTypeOfSymbol(keys.typeChecker, property)
	value := checker.CheckerGetTypeOfSymbol(keys.typeChecker, written)
	if held.Flags()&checker.TypeFlagsAnyOrUnknown != 0 && value.Flags()&checker.TypeFlagsAnyOrUnknown == 0 {
		return false
	}
	return checker.CheckerIsTypeAssignableTo(keys.typeChecker, held, value) ||
		checker.CheckerIsTypeAssignableTo(keys.typeChecker, value, held)
}

func (keys *componentKeys) verdictOf(key *ast.Node, name string, part, target *checker.Type, isSpread bool) keyVerdict {
	if !checker.IsExcessPropertyCheckTarget(target) {
		return keyOpen
	}
	if checker.CheckerIsKnownProperty(keys.typeChecker, target, name, isSpread) {
		for _, alternative := range type_checking.ContextualAlternatives(keys.typeChecker, target) {
			if rule.HasDeclaration(keys.typeChecker.GetPropertyOfType(alternative, name), key) {
				return keyInferred
			}
		}
		return keyDeclared
	}
	if isSpread {
		return keyUndeclared
	}
	// The compiler refuses an unknown key of an object written in place, so what is left there it was told to leave.
	if checker.ObjectFlagsOfType(part)&checker.ObjectFlagsFreshLiteral != 0 &&
		slices.Contains(rule.DeclarationsIn(keys.ruleContext.SourceFile, part.Symbol()), key.Parent) {
		return keyOpen
	}
	// Written in place, the literal would be refused. One that wouldn't be is given to a type that takes any object.
	written := keys.typeChecker.GetTypeAtLocation(key.Parent)
	if checker.CheckerIsTypeAssignableTo(keys.typeChecker, written, target) {
		return keyOpen
	}
	return keyUndeclared
}

// report says each undeclared key nothing else in the file accounts for.
func (keys *componentKeys) report() {
	if len(keys.undeclared) == 0 {
		return
	}
	for _, reader := range keys.readers {
		keys.read(reader)
	}
	for _, each := range keys.undeclared {
		if keys.declared[each.node] {
			continue
		}
		text := undeclaredSpreadKeyText
		values := map[string]string{
			"key":       keys.writtenName(each.node.Name()),
			"component": keys.textOf(each.attribute.Parent.Parent.TagName()),
		}
		if each.attribute.Kind == ast.KindJsxAttribute {
			text = undeclaredKeyText
			values["property"] = keys.textOf(each.attribute.Name())
		}
		keys.ruleContext.ReportNode(each.node.Name(), rule.Message{Id: text.Id, Description: text.Render(values)})
	}
}

// writtenName is a key's name as the file writes it, with a string's quotes left off. A computed one is given as it
// stands, `[Symbol.iterator]`: the checker's own name for a symbol's key holds a number that differs between two runs.
func (keys *componentKeys) writtenName(name *ast.Node) string {
	if name.Kind == ast.KindComputedPropertyName {
		return keys.textOf(name)
	}
	return name.Text()
}

func (keys *componentKeys) textOf(node *ast.Node) string {
	textRange := rule.TokenRange(keys.ruleContext.SourceFile, node)
	return keys.ruleContext.SourceFile.Text()[textRange.Pos():textRange.End()]
}

// readsBinary reports an operator that reads a key by its name: `'key' in object`, and `({ key } = object)`.
func readsBinary(binary *ast.BinaryExpression) bool {
	return binary.OperatorToken.Kind == ast.KindInKeyword ||
		(binary.OperatorToken.Kind == ast.KindEqualsToken && binary.Left.Kind == ast.KindObjectLiteralExpression)
}

// read marks the undeclared keys one place of the file reads, by the key itself and never by its name alone.
func (keys *componentKeys) read(reader *ast.Node) {
	switch reader.Kind {
	case ast.KindPropertyAccessExpression:
		if keys.isUndeclaredName(reader.Name().Text()) {
			keys.markRead(keys.typeChecker.GetSymbolAtLocation(reader.Name()))
		}
	case ast.KindElementAccessExpression:
		// The checker names what is between the brackets: a string, a constant holding one, or a symbol.
		if name, isKnown := checker.CheckerGetAccessedPropertyName(keys.typeChecker, reader); isKnown {
			keys.readKey(reader.Expression(), name)
		}
	case ast.KindObjectBindingPattern:
		for _, element := range reader.AsBindingPattern().Elements.Nodes {
			name := element.AsBindingElement().PropertyName
			if name == nil {
				name = element.Name()
			}
			if element.AsBindingElement().DotDotDotToken == nil {
				keys.readNamed(reader, name)
			}
		}
	case ast.KindBinaryExpression:
		binary := reader.AsBinaryExpression()
		if binary.OperatorToken.Kind == ast.KindInKeyword {
			keys.readNamed(binary.Right, ast.SkipParentheses(binary.Left))
			return
		}
		for _, each := range binary.Left.AsObjectLiteralExpression().Properties.Nodes {
			keys.readNamed(binary.Right, each.Name())
		}
	case ast.KindCallExpression, ast.KindNewExpression:
		for _, argument := range reader.Arguments() {
			keys.readByArgument(argument)
		}
	}
}

// readByArgument counts an argument whose written type declares the key as a read of it.
func (keys *componentKeys) readByArgument(argument *ast.Node) {
	if argument.Kind == ast.KindSpreadElement || neverHoldsKeys(argument) {
		return
	}
	source := keys.typeChecker.GetTypeAtLocation(argument)
	if !keys.pointsAtKeys(source) {
		return
	}
	target := keys.typeChecker.GetContextualType(argument, checker.ContextFlagsNone)
	keys.compare(source, target, false, map[keyTypePair]bool{}, func(key *ast.Node, _ string, verdict keyVerdict) {
		if verdict == keyDeclared {
			keys.declared[key] = true
		}
	})
}

func (keys *componentKeys) isUndeclaredName(name string) bool {
	return slices.ContainsFunc(keys.undeclared, func(each undeclaredKey) bool { return each.name == name })
}

func (keys *componentKeys) markRead(property *ast.Symbol) {
	for _, declaration := range keys.declarationsOf(property) {
		keys.declared[declaration] = true
	}
}

// readNamed marks the key a name written as an identifier or a string reads off an expression's value.
func (keys *componentKeys) readNamed(holder, name *ast.Node) {
	if name != nil && (name.Kind == ast.KindIdentifier || ast.IsStringLiteralLike(name)) {
		keys.readKey(holder, name.Text())
	}
}

func (keys *componentKeys) readKey(holder *ast.Node, name string) {
	if !keys.isUndeclaredName(name) {
		return
	}
	for part := range type_checking.UnionTypePartsSequence(keys.typeChecker.GetTypeAtLocation(holder)) {
		keys.markRead(keys.typeChecker.GetPropertyOfType(part, name))
	}
}
