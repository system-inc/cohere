// The walk that finds upstream's `Todo`s, laid out as upstream's `lowerStatement`, `lowerExpression`
// and `lowerAssignment` are. See compiler_bailouts.go for why it is a walk of its own.
package high_level_intermediate_representation

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// Upstream's reason texts that do not vary. A reason naming a node type is built where it is raised.
const (
	todoThrowInTry          = "(BuildHIR::lowerStatement) Support ThrowStatement inside of try/catch"
	todoTryWithoutCatch     = "(BuildHIR::lowerStatement) Handle TryStatement without a catch clause"
	todoTryWithFinally      = "(BuildHIR::lowerStatement) Handle TryStatement with a finalizer ('finally') clause"
	todoForWithoutVariable  = "(BuildHIR::lowerStatement) Handle non-variable initialization in ForStatement"
	todoForWithoutTest      = "(BuildHIR::lowerStatement) Handle empty test in ForStatement"
	todoForAwait            = "(BuildHIR::lowerStatement) Handle for-await loops"
	todoFunctionScoped      = "(BuildHIR::lowerStatement) Handle var kinds in VariableDeclaration"
	todoTaggedInterpolation = "(BuildHIR::lowerExpression) Handle tagged template with interpolations"
	todoTaggedCooked        = "(BuildHIR::lowerExpression) Handle tagged template where cooked value is different " +
		"from raw value"
	todoUpdateCaptured = "(BuildHIR::lowerExpression) Handle UpdateExpression to variables captured " +
		"within lambdas."
	todoUpdateGlobal        = "(BuildHIR::lowerExpression) Support UpdateExpression where argument is a global"
	todoMetaProperty        = "(BuildHIR::lowerExpression) Handle MetaProperty expressions other than import.meta"
	todoComputedInPattern   = "(BuildHIR::lowerAssignment) Handle computed properties in ObjectPattern"
	todoFbtLocal            = "Support local variables named `fbt`"
	todoFbtDuplicate        = "Support duplicate fbt tags"
	todoUnreachableFunction = "Support functions with unreachable code that may contain hoisted declarations"
	todoValueBlockInTry     = "Support value blocks (conditional, logical, optional chaining, etc) within a " +
		"try/catch statement"
	todoDefaultInTry = "Unexpected terminal kind `goto` for ternary test block"
	todoForOfInit    = "Support non-trivial for..of inits"
	todoForInInit    = "Support non-trivial for..in inits"
)

// Upstream's texts for the `Invariant`s the walk records, each measured on 1.0.0. A loop's is the text of
// the shapes measured; others raise the value-block `Todo` instead (see `valueBlockInTry`).
const (
	invariantOptionalInTry = "Unexpected terminal in optional"
	invariantLoopInTry     = "Expected non-existing phi operand's predecessor to have been mapped to a new terminal"
	invariantForOfDefault  = "Expected branch block to end in an instruction that sets the test value"
)

// reachability is whether upstream's control-flow graph keeps the block a construct lowers into.
//
// Upstream's `HIRBuilder.build` keeps a block reached through successor edges from the entry, and
// also a block that is the fallthrough of such a block, emptied of its instructions. Any other block
// is dropped, and if it held a function expression, upstream throws
// `Support functions with unreachable code that may contain hoisted declarations`. So a block is in
// one of three states, and only the first propagates: a block kept only as a fallthrough is not
// "used", so nothing it leads to is either (`getReversePostorderedBlocks`).
type reachability uint8

const (
	// reachUsed is a block reached through successor edges.
	reachUsed reachability = iota
	// reachFallthrough is a block kept only because a used block names it as its fallthrough.
	reachFallthrough
	// reachNone is a block the graph drops.
	reachNone
)

// successorOf is the state of a block a terminal in a block of state from leads to: used only from a
// used block.
func successorOf(from reachability) reachability {
	if from == reachUsed {
		return reachUsed
	}
	return reachNone
}

// continuationOf is the state of the block after a construct: used when some used path jumps to it,
// otherwise kept as the fallthrough of a used block, otherwise dropped.
func continuationOf(from reachability, jumpedTo bool) reachability {
	if jumpedTo {
		return reachUsed
	}
	if from == reachUsed {
		return reachFallthrough
	}
	return reachNone
}

// exceptionHandler is one `catch` on upstream's handler stack, `enterTryCatch`.
type exceptionHandler struct {
	// reached is whether an instruction in a used block of the `try` body made the handler a
	// successor, through the `maybe-throw` terminal `HIRBuilder.push` ends every such block with.
	reached bool
}

// jumpTarget is one construct a `break` or `continue` can name, upstream's `loop`, `switch` and
// `label` scopes.
type bailoutJumpTarget struct {
	label     string
	loop      bool
	switching bool
	// broken and continued are whether a `break` or `continue` from a used block named this target.
	broken    bool
	continued bool
}

// bailoutFrame is one function being lowered: upstream gives each its own `HIRBuilder`.
type bailoutFrame struct {
	reach    reachability
	handlers []*exceptionHandler
	jumps    []*bailoutJumpTarget
	// nested is whether this is a function inside the compiled one. Upstream runs `pruneMaybeThrows`
	// and `dropManualMemoization` on the compiled function's own graph only, which decides what a value
	// block inside a `try` body raises: see `valueBlockInTry`.
	nested bool
	// emitted is whether this function survives to codegen: the compiled function does, and a nested
	// one does when it was lowered into a used block of a function that does. A block kept only as a
	// fallthrough is emptied, so a function lowered there is never built, and the passes after lowering
	// never see it.
	emitted bool
	// unreachableFunction is the first function expression this function lowered into a dropped block.
	unreachableFunction *ast.Node
}

// bailoutWalk carries one compilation's state.
type bailoutWalk struct {
	typeChecker *checker.Checker
	sourceFile  *ast.SourceFile
	root        *ast.Node
	// context is upstream's context identifiers for the compiled function.
	context map[*ast.Symbol]bool

	frame *bailoutFrame
	// lowered are the `Todo`s lowering pushes and keeps going after, in order.
	lowered []CompilerBailout
	// thrown is a `Todo` upstream throws, which ends compilation with that error alone.
	thrown *CompilerBailout
	// abandoned is an error of another category upstream throws, which ends compilation with no `Todo`.
	abandoned bool
	// reactive and generated are the first `Todo`s of the two later passes, which upstream reaches only
	// when lowering raised nothing.
	reactive  *CompilerBailout
	generated *CompilerBailout
	// invariants are the shapes where upstream raises an `Invariant`, an internal error rather than a
	// `Todo`, in the order met: see `invariant`.
	invariants []CompilerBailout
}

// findCompilationTodos returns the `Todo`s upstream raises compiling one function, and beside them the
// shapes where it raises an `Invariant`.
//
// One thrown `Todo` replaces everything: a throw unwinds past the errors lowering had collected, so
// upstream logs only it. Otherwise lowering's own list stands, and only an empty list lets the
// function reach the later passes. The `Invariant` shapes are kept whatever the `Todo`s are, since
// what they mean depends on what else the function holds, which hir.Compilation weighs.
func findCompilationTodos(node *ast.Node, typeChecker *checker.Checker) ([]CompilerBailout, []CompilerBailout) {
	walk := &bailoutWalk{
		typeChecker: typeChecker,
		sourceFile:  ast.GetSourceFileOfNode(node),
		root:        node,
		context:     map[*ast.Symbol]bool{},
	}
	if thrown := walk.findUpstreamContextIdentifiers(); thrown != nil {
		return []CompilerBailout{*thrown}, nil
	}
	walk.visitFunction(node)
	switch {
	case walk.abandoned:
		return nil, walk.invariants
	case walk.thrown != nil:
		return []CompilerBailout{*walk.thrown}, walk.invariants
	case len(walk.lowered) > 0:
		return walk.lowered, walk.invariants
	case walk.reactive != nil:
		return []CompilerBailout{*walk.reactive}, walk.invariants
	case walk.generated != nil:
		return []CompilerBailout{*walk.generated}, walk.invariants
	}
	return nil, walk.invariants
}

// stopped is whether a thrown error has ended the compilation.
func (walk *bailoutWalk) stopped() bool {
	return walk.thrown != nil || walk.abandoned
}

// lower records a `Todo` lowering pushes and continues past.
func (walk *bailoutWalk) lower(reason string, node *ast.Node) {
	if walk.stopped() {
		return
	}
	walk.lowered = append(walk.lowered, walk.bailout(reason, CompilerStageLowering, node))
}

// throw records a `Todo` upstream throws.
func (walk *bailoutWalk) throw(reason string, node *ast.Node) {
	if walk.stopped() {
		return
	}
	thrown := walk.bailout(reason, CompilerStageLowering, node)
	walk.thrown = &thrown
}

// reactiveTodo records the first `Todo` of `BuildReactiveFunction`, which visits only used blocks of
// functions that are emitted.
func (walk *bailoutWalk) reactiveTodo(reason string, node *ast.Node) {
	if walk.reactive == nil && walk.frame.emitted && walk.frame.reach == reachUsed {
		reactive := walk.bailout(reason, CompilerStageReactiveFunction, node)
		walk.reactive = &reactive
	}
}

// generatedTodo records the first `Todo` of `CodegenReactiveFunction`.
func (walk *bailoutWalk) generatedTodo(reason string, node *ast.Node) {
	if walk.generated == nil && walk.frame.emitted && walk.frame.reach == reachUsed {
		generated := walk.bailout(reason, CompilerStageCodegen, node)
		walk.generated = &generated
	}
}

// invariant records a shape where upstream raises an `Invariant`, in a used block of a function that is
// emitted, since the passes that raise them read only those. Upstream bails on each, but an `Invariant` is
// the compiler's own internal error, so its text is no reason a rule could promise, and for a loop the
// pass raises a `Todo` instead for some shapes: hir.Compilation reads each as undecided.
func (walk *bailoutWalk) invariant(reason string, node *ast.Node) {
	if walk.stopped() || !walk.frame.emitted || walk.frame.reach != reachUsed {
		return
	}
	walk.invariants = append(walk.invariants, CompilerBailout{
		Category: CompilerBailoutCategoryInvariant,
		Reason:   reason,
		Range:    tokenRange(walk.sourceFile, node),
	})
}

func (walk *bailoutWalk) bailout(reason string, stage CompilerStage, node *ast.Node) CompilerBailout {
	return CompilerBailout{
		Category: CompilerBailoutCategoryTodo,
		Stage:    stage,
		Reason:   reason,
		Range:    tokenRange(walk.sourceFile, node),
	}
}

// pushed is one instruction appended to the current block, `HIRBuilder.push`.
//
// Inside a `try` body every push ends the block with a `maybe-throw` whose successors are the next
// block and the handler, so a push in a used block reaches the handler, and a push in a block kept
// only as a fallthrough leaves the rest of the body dropped.
func (walk *bailoutWalk) pushed() {
	frame := walk.frame
	if len(frame.handlers) == 0 {
		return
	}
	switch frame.reach {
	case reachUsed:
		frame.handlers[len(frame.handlers)-1].reached = true
	case reachFallthrough:
		frame.reach = reachNone
	}
}

// loweredFunctionExpression is a function expression instruction in the current block: a function
// declaration, a function expression, or an arrow. An object method is a different instruction and
// upstream's unreachable check does not look at it.
func (walk *bailoutWalk) loweredFunctionExpression(node *ast.Node) {
	if walk.frame.reach == reachNone && walk.frame.unreachableFunction == nil {
		walk.frame.unreachableFunction = node
	}
}

// visitFunction lowers one function: its own `HIRBuilder`, its parameters and its body, then the
// unreachable check `build` makes, which runs only when lowering it and everything inside it raised
// nothing, since `lower` returns its errors before building.
func (walk *bailoutWalk) visitFunction(node *ast.Node) {
	outer := walk.frame
	walk.frame = &bailoutFrame{
		reach:   reachUsed,
		nested:  outer != nil,
		emitted: outer == nil || (outer.emitted && outer.reach == reachUsed),
	}
	loweredBefore := len(walk.lowered)

	if parameters := functionParameters(node); parameters != nil {
		for _, parameter := range parameters.Nodes {
			declaration := parameter.AsParameterDeclaration()
			if name := declaration.Name(); name != nil && name.Kind == ast.KindIdentifier && name.Text() == "this" {
				// Babel reads TypeScript's `this` parameter as a parameter named `this`, and
				// `resolveBinding` throws `UnsupportedSyntax` on it, which the unsupported-syntax rule
				// owns.
				walk.abandoned = true
				walk.frame = outer
				return
			}
			walk.visitBindingTarget(declaration.Name(), declaration.Initializer, parameter)
		}
	}
	if body := functionBody(node); body != nil {
		if body.Kind == ast.KindBlock {
			walk.visitStatements(body.AsBlock().Statements)
		} else {
			walk.visitExpression(body)
		}
	}

	if !walk.stopped() && len(walk.lowered) == loweredBefore && walk.frame.unreachableFunction != nil {
		walk.throw(todoUnreachableFunction, walk.frame.unreachableFunction)
	}
	walk.frame = outer
}

func (walk *bailoutWalk) visitStatements(statements *ast.NodeList) {
	if statements == nil {
		return
	}
	for _, statement := range statements.Nodes {
		walk.visitStatement(statement, "")
	}
}

// visitStatement is `lowerStatement`. label is the label a `LabeledStatement` hands a loop.
func (walk *bailoutWalk) visitStatement(node *ast.Node, label string) {
	if node == nil || walk.stopped() {
		return
	}
	frame := walk.frame
	switch node.Kind {
	case ast.KindBlock:
		walk.visitStatements(node.AsBlock().Statements)

	case ast.KindDebuggerStatement:
		walk.pushed()

	case ast.KindExpressionStatement:
		walk.visitExpression(node.AsExpressionStatement().Expression)

	case ast.KindVariableStatement:
		walk.visitDeclarationList(node.AsVariableStatement().DeclarationList)

	case ast.KindReturnStatement:
		if expression := node.AsReturnStatement().Expression; expression != nil {
			walk.visitExpression(expression)
		} else {
			walk.pushed()
		}
		frame.reach = reachNone

	case ast.KindThrowStatement:
		walk.visitExpression(node.AsThrowStatement().Expression)
		if len(frame.handlers) > 0 {
			walk.lower(todoThrowInTry, node)
		}
		frame.reach = reachNone

	case ast.KindIfStatement:
		statement := node.AsIfStatement()
		walk.visitExpression(statement.Expression)
		from := frame.reach
		frame.reach = successorOf(from)
		walk.visitStatement(statement.ThenStatement, "")
		jumpedTo := frame.reach == reachUsed
		if statement.ElseStatement != nil {
			frame.reach = successorOf(from)
			walk.visitStatement(statement.ElseStatement, "")
			jumpedTo = jumpedTo || frame.reach == reachUsed
		} else {
			// With no `else` the continuation is the branch's alternate, a successor.
			jumpedTo = jumpedTo || from == reachUsed
		}
		frame.reach = continuationOf(from, jumpedTo)

	case ast.KindWhileStatement:
		statement := node.AsWhileStatement()
		walk.valueBlockInTry(node, "")
		walk.visitLoop(label, func() {
			walk.visitExpression(statement.Expression)
			walk.visitStatement(statement.Statement, "")
		})

	case ast.KindDoStatement:
		statement := node.AsDoStatement()
		walk.valueBlockInTry(node, "")
		from := frame.reach
		target := walk.pushJump(label, true, false)
		frame.reach = successorOf(from)
		walk.visitStatement(statement.Statement, "")
		walk.popJump()
		// The test is reached by finishing the body or by a `continue`; the continuation by the
		// test's branch or a `break`.
		testReached := frame.reach == reachUsed || target.continued
		frame.reach = reachNone
		if testReached {
			frame.reach = reachUsed
		}
		walk.visitExpression(statement.Expression)
		frame.reach = continuationOf(from, testReached || target.broken)

	case ast.KindForStatement:
		walk.visitForStatement(node, label)

	case ast.KindForOfStatement, ast.KindForInStatement:
		walk.visitForInOrOf(node, label)

	case ast.KindSwitchStatement:
		walk.visitSwitch(node, label)

	case ast.KindTryStatement:
		walk.visitTry(node)

	case ast.KindLabeledStatement:
		statement := node.AsLabeledStatement()
		name := statement.Label.Text()
		if isLoopStatement(statement.Statement) {
			walk.visitStatement(statement.Statement, name)
			return
		}
		from := frame.reach
		target := walk.pushJump(name, false, false)
		frame.reach = successorOf(from)
		walk.visitStatement(statement.Statement, "")
		walk.popJump()
		frame.reach = continuationOf(from, frame.reach == reachUsed || target.broken)

	case ast.KindBreakStatement:
		target := walk.jumpTarget(node.AsBreakStatement().Label, false)
		if target != nil && frame.reach == reachUsed {
			target.broken = true
		}
		frame.reach = reachNone

	case ast.KindContinueStatement:
		target := walk.jumpTarget(node.AsContinueStatement().Label, true)
		if target != nil && frame.reach == reachUsed {
			target.continued = true
		}
		frame.reach = reachNone

	case ast.KindFunctionDeclaration:
		if name := node.Name(); name != nil {
			walk.visitDeclaredName(name)
		}
		walk.loweredFunctionExpression(node)
		walk.visitFunction(node)
		walk.pushed()

	case ast.KindClassDeclaration, ast.KindEnumDeclaration:
		// Lowered to an unsupported node and not entered: a class is `UnsupportedSyntax`, which the
		// unsupported-syntax rule owns, and an enum is skipped without an error.
		walk.pushed()
	}
}

// visitDeclarationList is the `VariableDeclaration` case. Upstream refuses `var` and returns before
// lowering any initializer, so nothing inside one is looked at.
func (walk *bailoutWalk) visitDeclarationList(node *ast.Node) {
	if node.Flags&ast.NodeFlagsBlockScoped == 0 {
		walk.lower(todoFunctionScoped, node)
		return
	}
	for _, declaration := range node.AsVariableDeclarationList().Declarations.Nodes {
		variable := declaration.AsVariableDeclaration()
		if variable.Initializer != nil {
			walk.visitExpression(variable.Initializer)
			walk.visitBindingTarget(variable.Name(), nil, declaration)
			continue
		}
		if name := variable.Name(); name != nil && name.Kind == ast.KindIdentifier {
			walk.visitDeclaredName(name)
			walk.pushed()
		}
	}
}

// visitLoop lowers a loop whose continuation is a successor of a block it always reaches: a `while`,
// whose test branches out, and `for`, `for...of` and `for...in`, whose init leads to a test or a
// branch that does.
func (walk *bailoutWalk) visitLoop(label string, body func()) {
	frame := walk.frame
	from := frame.reach
	walk.pushJump(label, true, false)
	frame.reach = successorOf(from)
	body()
	walk.popJump()
	frame.reach = successorOf(from)
}

func (walk *bailoutWalk) visitForStatement(node *ast.Node, label string) {
	statement := node.AsForStatement()
	// The init block's instructions each end in a `maybe-throw`, and `BuildReactiveFunction` visits the
	// init as a value block.
	walk.valueBlockInTry(node, todoValueBlockInTry)
	walk.visitLoop(label, func() {
		if statement.Initializer == nil || statement.Initializer.Kind != ast.KindVariableDeclarationList {
			walk.lower(todoForWithoutVariable, node)
		} else {
			walk.visitDeclarationList(statement.Initializer)
		}
		walk.visitStatement(statement.Statement, "")
		if statement.Incrementor != nil {
			walk.visitExpression(statement.Incrementor)
		}
		if statement.Condition == nil {
			walk.lower(todoForWithoutTest, node)
		} else {
			walk.visitExpression(statement.Condition)
		}
	})
}

// visitForInOrOf is the `ForOfStatement` and `ForInStatement` cases.
//
// The head binds the iterated value with `lowerAssignment` directly, never through the
// `VariableDeclaration` case, so `for (var x of xs)` is not refused for its `var`.
func (walk *bailoutWalk) visitForInOrOf(node *ast.Node, label string) {
	statement := node.AsForInOrOfStatement()
	isForOf := node.Kind == ast.KindForOfStatement
	if isForOf && statement.AwaitModifier != nil {
		walk.lower(todoForAwait, node)
		return
	}
	walk.visitExpression(statement.Expression)
	walk.valueBlockInTry(node, todoValueBlockInTry)
	walk.visitLoop(label, func() {
		walk.checkLoopHead(node, isForOf)
		walk.visitStatement(statement.Statement, "")
	})
}

// checkLoopHead lowers the head of a `for...of` or `for...in` and makes the check codegen makes of it.
//
// Codegen expects the head's sequence to be exactly the iterator step and one store, and throws
// `Support non-trivial for..of inits` otherwise: when the binding is a context variable, which stores
// as `StoreContext`; when a pattern nests a pattern, which lowers to a second destructure; and when
// the target is a property, which lowers to a load and a store.
//
// A default anywhere in a `for...of` head's pattern is a value block in the head, and outside a `try`
// body, where the value-block `Todo` comes first, upstream raises an `Invariant` on it, in the compiled
// function and in a nested one alike.
func (walk *bailoutWalk) checkLoopHead(node *ast.Node, isForOf bool) {
	head := node.AsForInOrOfStatement().Initializer
	reason := todoForInInit
	if isForOf {
		reason = todoForOfInit
		if len(walk.frame.handlers) == 0 && holdsDefault(head) {
			walk.invariant(invariantForOfDefault, node)
		}
	}
	if head.Kind == ast.KindVariableDeclarationList {
		declarations := head.AsVariableDeclarationList().Declarations.Nodes
		if len(declarations) == 0 {
			return
		}
		name := declarations[0].Name()
		walk.visitBindingTarget(name, nil, declarations[0])
		switch {
		case name.Kind == ast.KindIdentifier && walk.context[symbolAt(walk.typeChecker, name)]:
			walk.generatedTodo(reason, node)
		case ast.IsBindingPattern(name) && nestsPattern(name):
			walk.generatedTodo(reason, node)
		}
		return
	}
	walk.visitAssignmentTarget(head)
	switch ast.SkipParentheses(head).Kind {
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
		walk.generatedTodo(reason, node)
	}
}

// holdsDefault reports whether a loop head's pattern, declared or assigned, holds a default at any depth.
// A function inside the pattern is not looked into, since its defaults are its own.
func holdsDefault(head *ast.Node) bool {
	found := false
	var visit func(node *ast.Node)
	visit = func(node *ast.Node) {
		if node == nil || found || ast.IsFunctionLike(node) {
			return
		}
		switch node.Kind {
		case ast.KindBindingElement:
			if node.Initializer() != nil {
				found = true
				return
			}
		case ast.KindShorthandPropertyAssignment:
			if node.AsShorthandPropertyAssignment().ObjectAssignmentInitializer != nil {
				found = true
				return
			}
		case ast.KindBinaryExpression:
			if node.AsBinaryExpression().OperatorToken.Kind == ast.KindEqualsToken {
				found = true
				return
			}
		}
		node.ForEachChild(func(child *ast.Node) bool {
			visit(child)
			return found
		})
	}
	visit(head)
	return found
}

// nestsPattern reports whether a binding pattern holds another pattern as an element.
func nestsPattern(pattern *ast.Node) bool {
	for _, element := range pattern.AsBindingPattern().Elements.Nodes {
		if element.Kind == ast.KindBindingElement {
			if name := element.Name(); name != nil && ast.IsBindingPattern(name) {
				return true
			}
		}
	}
	return false
}

// visitSwitch is the `SwitchStatement` case. Every case block is a successor of the switch, and the
// continuation is too when there is no `default`, since upstream appends it as the default's target.
func (walk *bailoutWalk) visitSwitch(node *ast.Node, label string) {
	statement := node.AsSwitchStatement()
	frame := walk.frame
	walk.visitExpression(statement.Expression)
	from := frame.reach
	target := walk.pushJump(label, false, true)
	clauses := statement.CaseBlock.AsCaseBlock().Clauses.Nodes
	hasDefault := false
	lastFinished := false
	for index, clause := range clauses {
		if clause.Kind == ast.KindDefaultClause {
			hasDefault = true
		} else {
			test := clause.AsCaseClause().Expression
			frame.reach = from
			walk.checkReorderable(test, true)
			walk.visitExpression(test)
		}
		frame.reach = successorOf(from)
		walk.visitStatements(clause.StatementList())
		if index == len(clauses)-1 {
			lastFinished = frame.reach == reachUsed
		}
	}
	walk.popJump()
	frame.reach = continuationOf(from, (from == reachUsed && !hasDefault) || lastFinished || target.broken)
}

// visitTry is the `TryStatement` case.
//
// With no `catch`, upstream raises its `Todo` and returns without lowering anything inside. With a
// `finally`, it raises its `Todo` and goes on, but never lowers the `finally` block. The handler is
// lowered with the outer handler stack, and only the `try` body runs under the new one.
func (walk *bailoutWalk) visitTry(node *ast.Node) {
	statement := node.AsTryStatement()
	if statement.CatchClause == nil {
		walk.lower(todoTryWithoutCatch, node)
		return
	}
	if statement.FinallyBlock != nil {
		walk.lower(todoTryWithFinally, node)
	}
	frame := walk.frame
	from := frame.reach
	handler := &exceptionHandler{}
	frame.handlers = append(frame.handlers, handler)
	frame.reach = successorOf(from)
	walk.visitStatement(statement.TryBlock, "")
	bodyFinished := frame.reach == reachUsed
	frame.handlers = frame.handlers[:len(frame.handlers)-1]

	frame.reach = reachNone
	if handler.reached {
		frame.reach = reachUsed
	}
	catchClause := statement.CatchClause.AsCatchClause()
	if catchClause.VariableDeclaration != nil {
		walk.visitBindingTarget(catchClause.VariableDeclaration.Name(), nil, catchClause.VariableDeclaration)
	}
	walk.visitStatement(catchClause.Block, "")
	handlerFinished := handler.reached && frame.reach == reachUsed
	frame.reach = continuationOf(from, bodyFinished || handlerFinished)
}

// pushJump opens a construct a `break` or `continue` can name.
func (walk *bailoutWalk) pushJump(label string, loop bool, switching bool) *bailoutJumpTarget {
	target := &bailoutJumpTarget{label: label, loop: loop, switching: switching}
	walk.frame.jumps = append(walk.frame.jumps, target)
	return target
}

func (walk *bailoutWalk) popJump() {
	walk.frame.jumps = walk.frame.jumps[:len(walk.frame.jumps)-1]
}

// jumpTarget resolves a `break` or `continue`: a labeled one to its label, an unlabeled `break` to the
// innermost loop or switch, an unlabeled `continue` to the innermost loop.
func (walk *bailoutWalk) jumpTarget(labelNode *ast.Node, isContinue bool) *bailoutJumpTarget {
	jumps := walk.frame.jumps
	for index := len(jumps) - 1; index >= 0; index-- {
		target := jumps[index]
		if labelNode != nil {
			if target.label == labelNode.Text() {
				return target
			}
			continue
		}
		if target.loop || (!isContinue && target.switching) {
			return target
		}
	}
	return nil
}
