package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// timerHandleSearch reads what one file does with a name, to say whether it holds a timer's handle.
//
// Three things prove a handle: the name is given what one of timerStarts answers, it is handed to one of timerClears,
// or its type says so (isType). Anything that says a length outweighs them, since a name that holds both is a time in
// one of its places: being given any number but `0` and `-1`, being given what arithmetic answers, `x += 1` and `x++`
// among it, or being the length a timer waits. Arithmetic that only reads the name, `start + x`, says nothing. `0`,
// `-1`, null and undefined are what a name holds while there is no timer, so beside a proof they say nothing, and alone
// they prove nothing.
//
// A name given another name's value holds what that one holds, so the other is read as well, and each is read once
// however they go round. A value the file doesn't explain, a parameter's or a call's of the program's own, could be
// either, so the name that holds it has to be cleared, or a name that takes its value from that one.
//
// A use is one of the same declaration, by its symbol, and never of the same spelling alone.
type timerHandleSearch struct {
	handles timerHandles
	// sources are the names the judged one's value comes from, itself first.
	sources []timerHandleSource
	// isProven is whether something says one of them holds a handle, and saysLength whether something says a length.
	isProven   bool
	saysLength bool
}

// timerHandleSource is a name a timerHandleSearch reads: its declaration, and whether it is cleared, itself or by a
// name that takes its value from it.
type timerHandleSource struct {
	declaration *ast.Node
	isCleared   bool
}

// findsOnlyAHandle reads each source and says whether what the name holds is a handle and nothing else.
func (search *timerHandleSearch) findsOnlyAHandle() bool {
	for index := 0; index < len(search.sources); index++ {
		isExplained := search.read(index)
		if search.saysLength || !isExplained && !search.sources[index].isCleared {
			return false
		}
	}
	return search.isProven
}

// read reads the source at index, its declaration and then its uses in the file, and says whether the file explains
// every value it is given. A const has one value, so one its declaration settles, by no other name, has no use worth
// reading. The names it takes its value from are cleared where it is.
func (search *timerHandleSearch) read(index int) bool {
	source, known := search.sources[index].declaration, len(search.sources)
	if search.handles.isType(source.Type()) {
		search.isProven = true
		return true
	}
	isExplained := search.readDeclaration(source)
	isConst := ast.IsVariableDeclaration(source) && ast.IsVarConst(source)
	if isConst && isExplained && len(search.sources) == known {
		return true
	}
	for _, use := range search.spelledAs(source) {
		isExplained = search.readUse(use, index) && isExplained
	}
	if search.sources[index].isCleared {
		for taken := known; taken < len(search.sources); taken++ {
			search.sources[taken].isCleared = true
		}
	}
	return isExplained
}

// readUse reads one identifier spelled as the source at index is, and says whether the file explains the value it
// gives the source: a key's, a write's, or none, which a read and another name of the spelling give.
func (search *timerHandleSearch) readUse(use *ast.Node, index int) bool {
	source := search.sources[index].declaration
	if value := search.valueOfKey(use, source); value != nil {
		return search.take(value)
	}
	if !search.isOf(reference.ReadSymbol(search.handles.ruleContext.TypeChecker, use), source) {
		return true
	}
	expression := use
	if use.Parent.Kind == ast.KindPropertyAccessExpression && use.Parent.Name() == use {
		expression = use.Parent
	}
	if write := type_checking.WriteOf(expression); write != nil {
		return search.takeWrite(expression, write)
	}
	if search.readArgument(expression) {
		search.sources[index].isCleared = true
	}
	return true
}

// readDeclaration takes the value a source's declaration gives it and says whether that explains it. A parameter, a
// binding, a loop's variable, a getter and an ambient const each hold a value that comes from somewhere else.
func (search *timerHandleSearch) readDeclaration(source *ast.Node) bool {
	switch source.Kind {
	case ast.KindPropertySignature:
		return true
	case ast.KindShorthandPropertyAssignment:
		return search.take(source.Name())
	case ast.KindPropertyDeclaration, ast.KindPropertyAssignment:
		return source.Initializer() == nil || search.take(source.Initializer())
	case ast.KindVariableDeclaration:
		if source.Initializer() == nil {
			return !ast.IsVarConst(source) && !ast.IsForInOrOfStatement(source.Parent.Parent)
		}
		return search.take(source.Initializer())
	case ast.KindParameter, ast.KindBindingElement:
		if source.Initializer() != nil {
			search.take(source.Initializer())
		}
	}
	return false
}

// take reads a value a source is given and says whether the file explains it: what a timer answers, nothing at all, a
// length, or another name of the file, which is then read in its turn.
func (search *timerHandleSearch) take(expression *ast.Node) bool {
	value := ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions)
	switch value.Kind {
	case ast.KindNullKeyword, ast.KindVoidExpression:
		return true
	case ast.KindNumericLiteral:
		search.saysLength = search.saysLength || value.Text() != "0"
		return true
	case ast.KindPrefixUnaryExpression:
		operand := value.AsPrefixUnaryExpression().Operand
		isNone := value.AsPrefixUnaryExpression().Operator == ast.KindMinusToken &&
			operand.Kind == ast.KindNumericLiteral && operand.Text() == "1"
		search.saysLength = search.saysLength || !isNone
		return true
	case ast.KindPostfixUnaryExpression:
		search.saysLength = true
		return true
	case ast.KindCallExpression:
		isStart := search.handles.isStart(value.Expression())
		search.isProven = search.isProven || isStart
		return isStart
	case ast.KindConditionalExpression:
		sides := value.AsConditionalExpression()
		isWhenTrueExplained := search.take(sides.WhenTrue)
		return search.take(sides.WhenFalse) && isWhenTrueExplained
	case ast.KindBinaryExpression:
		return search.takeBinary(value.AsBinaryExpression())
	case ast.KindIdentifier, ast.KindPropertyAccessExpression:
		return search.takeName(value)
	}
	return false
}

// takeBinary is take for a value of two sides: either of a fallback's, the last of an assignment's or of a comma's, and
// a length for arithmetic.
func (search *timerHandleSearch) takeBinary(value *ast.BinaryExpression) bool {
	switch value.OperatorToken.Kind {
	case ast.KindQuestionQuestionToken, ast.KindBarBarToken:
		isLeftExplained := search.take(value.Left)
		return search.take(value.Right) && isLeftExplained
	case ast.KindAmpersandAmpersandToken, ast.KindEqualsToken, ast.KindCommaToken:
		return search.take(value.Right)
	}
	search.saysLength = true
	return true
}

// takeName is take for another name's value. One this file declares joins the sources. One it doesn't is a length when
// its type is one number, as a const another file exports is, and is unexplained otherwise.
func (search *timerHandleSearch) takeName(value *ast.Node) bool {
	name := value
	if value.Kind == ast.KindPropertyAccessExpression {
		name = value.Name()
	}
	if name.Kind == ast.KindIdentifier && name.Text() == "undefined" {
		return true
	}
	symbol := reference.ReadSymbol(search.handles.ruleContext.TypeChecker, name)
	for _, declaration := range rule.DeclarationsIn(search.handles.ruleContext.SourceFile, symbol) {
		if !holdsItsOwnValue(declaration) {
			continue
		}
		isKnown := slices.ContainsFunc(search.sources, func(source timerHandleSource) bool {
			return source.declaration == declaration
		})
		if !isKnown {
			search.sources = append(search.sources, timerHandleSource{declaration: declaration})
		}
		return true
	}
	valueType := search.handles.ruleContext.TypeChecker.GetTypeAtLocation(value)
	isLength := valueType != nil && valueType.Flags()&checker.TypeFlagsNumberLiteral != 0
	search.saysLength = search.saysLength || isLength
	return isLength
}

// holdsItsOwnValue reports a declaration readDeclaration reads.
func holdsItsOwnValue(declaration *ast.Node) bool {
	switch declaration.Kind {
	case ast.KindVariableDeclaration, ast.KindParameter, ast.KindBindingElement, ast.KindPropertyDeclaration,
		ast.KindPropertySignature, ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment, ast.KindGetAccessor:
		return true
	}
	return false
}

// takeWrite takes the value a write after the declaration gives a source and says whether the file explains it. An
// increment and a compound assignment are arithmetic, and a destructuring or a loop gives what comes from elsewhere.
func (search *timerHandleSearch) takeWrite(target *ast.Node, write *ast.Node) bool {
	if value := type_checking.AssignedValue(target); value != nil {
		return search.take(value)
	}
	switch write.Kind {
	case ast.KindPrefixUnaryExpression, ast.KindPostfixUnaryExpression:
		search.saysLength = true
		return true
	case ast.KindBinaryExpression:
		switch write.AsBinaryExpression().OperatorToken.Kind {
		case ast.KindEqualsToken:
			return false
		case ast.KindQuestionQuestionEqualsToken, ast.KindBarBarEqualsToken, ast.KindAmpersandAmpersandEqualsToken:
			return search.take(write.AsBinaryExpression().Right)
		}
		search.saysLength = true
		return true
	}
	return false
}

// readArgument reads a use that is handed to a function, whole or as a fallback's or a condition's side, and says
// whether that function clears it. The length a timer waits is one.
func (search *timerHandleSearch) readArgument(use *ast.Node) bool {
	argument := use
	for isWholeOf(argument.Parent, argument) {
		argument = argument.Parent
	}
	call := argument.Parent
	if call.Kind != ast.KindCallExpression {
		return false
	}
	switch slices.Index(call.Arguments(), argument) {
	case 0:
		if search.handles.isClear(call.Expression()) {
			search.isProven = true
			return true
		}
	case 1:
		search.saysLength = search.saysLength || search.handles.isWaiting(call.Expression())
	}
	return false
}

// isWholeOf reports an expression whose value may be part's own: parentheses, a cast, a fallback, or a condition that
// answers it.
func isWholeOf(expression *ast.Node, part *ast.Node) bool {
	switch expression.Kind {
	case ast.KindBinaryExpression:
		operator := expression.AsBinaryExpression().OperatorToken.Kind
		return operator == ast.KindQuestionQuestionToken || operator == ast.KindBarBarToken
	case ast.KindConditionalExpression:
		return expression.AsConditionalExpression().Condition != part
	}
	return ast.IsOuterExpression(expression, ast.OEKParentheses|ast.OEKAssertions)
}

// valueOfKey is the value a key of an object literal gives a member, source, that the literal's contextual type
// declares, `5` in `const menu: MenuInterface = { openTimeout: 5 }`, and nil for a use that is no such key.
func (search *timerHandleSearch) valueOfKey(use *ast.Node, source *ast.Node) *ast.Node {
	key := use.Parent
	if key == source || !isKeyOfLiteral(key) || key.Name() != use {
		return nil
	}
	typeChecker := search.handles.ruleContext.TypeChecker
	contextual := typeChecker.GetContextualType(key.Parent, checker.ContextFlagsIgnoreNodeInferences)
	for _, alternative := range type_checking.ContextualAlternatives(typeChecker, contextual) {
		if !search.isOf(typeChecker.GetPropertyOfType(alternative, use.Text()), source) {
			continue
		}
		if key.Kind == ast.KindShorthandPropertyAssignment {
			return use
		}
		return key.Initializer()
	}
	return nil
}

// isKeyOfLiteral reports a key that gives an object literal's member its value.
func isKeyOfLiteral(node *ast.Node) bool {
	return (node.Kind == ast.KindPropertyAssignment || node.Kind == ast.KindShorthandPropertyAssignment) &&
		node.Parent.Kind == ast.KindObjectLiteralExpression
}

// spelledAs is each identifier in the file spelled as source's name is, that name among them. A private name is looked
// for in its class, and any other in the file's index of identifiers.
func (search *timerHandleSearch) spelledAs(source *ast.Node) []*ast.Node {
	name := source.Name()
	if name.Kind == ast.KindComputedPropertyName {
		name = name.AsComputedPropertyName().Expression
	}
	if name.Kind == ast.KindPrivateIdentifier {
		return privateNamesIn(source.Parent, name.Text())
	}
	return reference.IdentifiersNamed(search.handles.ruleContext, name.Text())
}

// isOf reports a symbol that source declares.
func (search *timerHandleSearch) isOf(symbol *ast.Symbol, source *ast.Node) bool {
	return slices.Contains(rule.DeclarationsIn(search.handles.ruleContext.SourceFile, symbol), source)
}

// privateNamesIn is each private name spelled name in a class, which is the only place one can be used.
func privateNamesIn(class *ast.Node, name string) []*ast.Node {
	var names []*ast.Node
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindPrivateIdentifier && node.Text() == name {
			names = append(names, node)
		}
		return node.ForEachChild(visit)
	}
	class.ForEachChild(visit)
	return names
}
