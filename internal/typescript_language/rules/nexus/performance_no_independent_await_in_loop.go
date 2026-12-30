package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/doc_tags"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/performance-no-independent-await-in-loop.json`.
var (
	performanceNoIndependentAwaitInLoopText = policy.MessageOf(
		"nexus/performance-no-independent-await-in-loop",
		"independentAwaitInLoop",
	)
	performanceNoIndependentAwaitInLoopContractTag = policy.MessageOf(
		"nexus/performance-no-independent-await-in-loop",
		"contractTag",
	)
)

// performanceNoIndependentAwaitInLoopContractTagName is the doc tag the rule's contract was once written in,
// `@runsInOrder`, refused wherever a doc comment carries it.
const performanceNoIndependentAwaitInLoopContractTagName = "runsInOrder"

func messagePerformanceNoIndependentAwaitInLoop() rule.Message {
	return rule.Message{
		Id:          performanceNoIndependentAwaitInLoopText.Id,
		Description: performanceNoIndependentAwaitInLoopText.Render(nil),
	}
}

// PerformanceNoIndependentAwaitInLoop reports a loop over a collection whose iterations wait on
// each other for no reason the code can show.
//
//	invalid: for (const station of stations) { results.push(await checkStation(station)); }
//	invalid: for (const feed of this.feeds) { try { results.push(await feed.fetch()); }
//	         catch (error) { results.push(failed(error)); } }
//	invalid: for (let index = 0; index < files.length; index++) { await upload(files[index]); }
//	valid:   while (hasMore) { const page = await list(cursor); cursor = page.next; }
//	valid:   for (const page of pages) { cursor = await fetchPage(page, cursor); }
//	valid:   for (const chapter of chapters) { console.log(chapter.name); await printRecipes(chapter); }
//	valid:   for (const host of hosts) { if (await isUp(host)) return host; }
//	valid:   for (const item of items) { await sleep(250); await send(item); }
//	valid:   for (const batch of arrayChunk(ids, 30)) { results.push(...(await Promise.all(batch.map(read)))); }
//	valid:   for (const callback of this.successCallbacks) { await callback(); }
//
// # Why this exists rather than `no-await-in-loop`
//
// Upstream's rule reports every await inside every loop: hundreds of findings on a large project, and a
// hand-classified sample put three quarters of them as deliberately sequential (pagination, polling, retries,
// ordered output). A rule that is wrong three times in four teaches its reader to suppress it unread. This one is
// the same question asked with the program in hand: it reports only when the loop's iterations can be shown not to
// depend on each other, so the finding is nearly always a real `Promise.all`.
//
// # When it fires, and every condition must hold
//
// The loop iterates a collection. A `for...of` that is not `for await`, or the indexed form
// `for (let i = 0; i < xs.length; i++)` whose body never writes `i`. `while`, `do`, `for...in`, a
// `for await`, and any other `for` header (an attempt counter, a cursor, `;;`) never fire, because
// those are the shapes of retry, polling and pagination.
//
// The loop itself holds an await. An await inside a nested loop belongs to that loop and is judged
// there, so a finding names the innermost loop that waits, once, however many awaits it holds. An
// await inside a nested function does not count, because the function is not called by being
// written. An await on the for-of iterable runs once and does not count either. Nor does an await on
// `Promise.all` or `Promise.allSettled` over the loop's own element mapped (`Promise.all(batch.map(read))`
// in a loop over chunks): each chunk's items already start together, and running the chunks in turn is
// the bounded pool the finding would ask for.
//
// Two more awaits do not count, because each calls code whose order the loop cannot judge. An await on the
// loop's own element called as a function (`await callback()` over a list of callbacks, `await
// hooks[index]()`) runs code the loop was handed rather than work it starts on an item, and a list of
// hooks or cleanups is usually run in turn on purpose. A method called on the element (`await
// user.save()`) is the item's own work and still counts. And an await on a call to a method whose
// declaration, or a method it overrides or implements at any depth, returns `RunsInOrderType<...>` does
// not count, so a hook's contract is said once where the hook is declared rather than at every loop
// that runs the hooks:
//
//	interface ModuleInterface {
//	    // A module's setup can rely on every module listed before it.
//	    onInitialize(configuration: ConfigurationInterface): RunsInOrderType<Promise<void>>;
//	}
//
// The marker is an identity alias declared once in Nexus, read from the return type as written and
// recognized by its declaration's name and shape (type_checking.ContractMarkers), through any import
// alias, re-export or namespace import, or one non-generic alias whose body names it. A class
// implementing the interface needn't repeat it. The method is the one the call resolves to through the
// checker, found as nexus/correctness-no-caller-data-mutation finds a `MutatedType` contract, so a
// method that only shares a marked one's name is not it. The marker goes on a method declaration or an
// interface's method signature.
//
// The contract was a doc tag first, `@runsInOrder <why>`, which TypeScript can't see. It is read
// nowhere now (#6bjfem3): a doc comment carrying it, on a method or anywhere else in the file, is
// reported (`contractTag`), naming the marker that replaced it, and the tag declines nothing.
//
// No loop-carried state. Every identifier in the body is resolved through the checker, and a
// binding is outer when none of its declarations lies inside the loop. Then:
//
//   - a write to an outer binding anywhere in the body (assignment, compound assignment, `++`,
//     destructuring) is silence: that is a cursor, an attempt count or an accumulator;
//   - a `var` declared in the body is silence, because it is function-scoped and so outlives the
//     iteration that wrote it;
//   - in the indexed form, a write to the index in the body is silence;
//   - a compound assignment or `++` on an outer property (`summary.total += n`) is silence;
//   - a plain `=` into an outer property or element that an await follows in the body is silence,
//     because the awaited work can read what it set without naming it:
//     `process.argv = [process.execPath, file]; await import(file);` runs each module under its own
//     argv. Outer is the checker's answer for the chain's root, `this` included, so a `#` member
//     counts as a plain one, and a write in a function the body defines is not the iteration's own;
//   - a call that reads and consumes outer state (`pop`, `shift`, `splice`, `next`, `read`, `sort`,
//     `reverse` on an outer receiver) is silence.
//
// Collecting results is allowed, because it is what `Promise.all` returns: `push`, `unshift`, `set`,
// `add`, `append`, `delete` on an outer receiver, `Object.assign(outer, ...)`, a plain `=` into an
// outer property or element after the body's last await, and `delete outer[key]` are sinks. A sink is
// allowed only while the collection it fills is not read anywhere else in the body or by the loop's
// own iterable: once `results.length` names the archive, or `seen.has(key)` decides what runs, the
// iterations depend on each other. Paths are compared as property chains, so filling `this.cache` does
// not conflict with calling `this.fetch`, while reading `cursor` whole does conflict with writing
// `cursor.after`.
//
// `Object.assign(accumulator, await load())` is a sink on the same terms. Its result depends on
// order only where two loads return the same key, and `Promise.all` keeps that order too, so
// assigning the settled results in sequence reproduces it exactly. That is the editor shortcut
// loader among the whole-file fixtures, and it reports.
//
// No exit on an awaited result. A `break`, a `return`, a `throw` not caught inside the body, or a
// labeled `continue` to an outer loop leaves the loop, and it is silence when its guard reads a
// value derived from an await: the `if` or `switch` it sits under, the test of an inner loop it sits
// in, a `catch` whose `try` awaits, a `try` that awaits before the exit and has a `catch`, an earlier
// statement that jumps on such a value, or the exit's own expression. "Derived" is a fixpoint over
// the body's own declarations and assignments, and a catch parameter whose `try` awaits counts. An
// exit whose guard reads no awaited value is not loop-carried (a validation `throw` before the first
// await), so it does not silence the rule. A plain `continue`, and a `try/catch` whose catch records
// the failure and moves on, are fine: that is the library catalog feeds fixture, and it reports.
//
// No ordered side effect. Matched by name, anywhere in the body including callbacks, because these
// are about what the reader sees and a callback runs inside the iteration:
//
//   - `console.*`, `process.stdout.*`, `process.stderr.*`, nexus's standard-streams capabilities,
//     `StandardOutput.*` read as `console` and `StandardError.*` as `process.stderr`, and nexus's
//     `Log.*`, read as `console`, whose every method it stands in for;
//   - `setTimeout`, `setInterval`, `setImmediate`, and any call whose name starts with `sleep`,
//     `delay`, `wait`, `pause`, `throttle`, `backoff` or `rateLimit`, which reads as pacing or
//     polling;
//   - any call whose name, or whose receiver's last segment, contains `progress` or `spinner`;
//   - `write`, `writeSync`, `appendFile`, `appendFileSync`, which write into one stream or file in
//     order;
//   - `log`, `info`, `warn`, `error`, `debug` or `trace` on a receiver whose last segment contains
//     `log` (`logger.info`, `this.log.warn`), and a bare `log(...)`;
//   - a `yield`, which hands results out in order.
//
// nexus's bug functions, `rethrowIfBug`, `reportIfBug` and `recordIfBug`, known by the declaration a call resolves
// to as nexus/correctness-require-narrow-catch knows them, never count: each writes only for a bug, so a catch that
// opens with one is judged as the same catch without it. A function handed to one runs only for a bug and is not
// read either; its other arguments are.
//
// Inside a `catch` in the body, and one level into every function the body calls (resolved through
// the checker, imports followed), the list narrows to progress output and explicit pacing:
// `console.error`/`warn`/`debug`/`trace`, `process.stderr` and `StandardError`, nexus's `Log.error`
// and `Log.warning`, a `log`-receiver's `error`/`warn`, and `setTimeout` do not count there, and a
// callee's own `catch` blocks are not read. A failure report is not output whose order the reader
// follows, and a callee's `setTimeout` is a request timeout. `Log.information` and `Log.debug` still
// count there, since a callee that logs each item at those levels is showing its reader progress.
//
// These are names, not types, and the list is the whole of it: an ordered effect spelled some
// other way (a shared browser page, a migration runner executing statements in turn) is not seen
// and reports. The rule doc carries the false positives measured on a large project.
//
// A private name is matched without its `#`, here and on the sink and consuming lists, so a class
// moving its TypeScript-private `write` to `#write` keeps every verdict: a callee recording through
// `this.#write()` still makes its caller's loop ordered.
//
// # Test files
//
// No loop in test material is judged (test_material.IsTestMaterial): a `.Test` name before a script extension, a scenes
// file, or any file under a folder named `tests` below the project root. In a test one after another is nearly always
// meant, for a clock every round moves, a store every round writes, or a failure that names its round, and the code
// shows none of it. The contract tag is refused there as anywhere.
//
// # Why syntax rather than the control-flow graph
//
// The flow graph answers "does this block reach that one", and the questions here are narrower:
// which bindings outlive an iteration (a declaration-position test on resolved symbols), and which
// conditions guard an exit (the statements between the exit and the loop body, plus earlier
// siblings that jump). Both are answered by walking up from the node, conservatively: an earlier
// sibling that holds any tainted jump counts, even when that jump targets something inside the
// sibling. Over-approximating there costs a finding, never a false one.
//
// # Where the finding points
//
// At the loop header, from `for` to the closing parenthesis, so the line a suppression goes above is
// the loop rather than one of its awaits.
//
// # No fixer
//
// The rewrite is `Promise.all`, a bounded pool, or a deliberate suppression, and which one depends
// on how large the collection is and what the far side tolerates, which the syntax cannot say.
var PerformanceNoIndependentAwaitInLoop = rule.Rule[rule.NoOptions]{
	Name: "nexus/performance-no-independent-await-in-loop",

	// Every identifier in the loop body is resolved to its declaration to decide whether it outlives
	// an iteration, and the binder that answers that runs only with the program.
	NeedsTypeChecker: true,

	// A bug function is known by the file its declaration sits in, one the program's `paths` map nexus's
	// bug modules to, a compiler option. Whether the file is test material reads its path from the project root and
	// the `tests` folders Next serves as routes, both the program's compiler options.
	ProgramReads: rule.ReadsCompilerOptions,
	TypeReach:    rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil {
			return nil
		}

		// Read at the file's first loop rather than for every file, since most files hold none.
		var functions *bugFunctions
		markers := type_checking.NewContractMarkers(ruleContext.TypeChecker)
		check := func(node *ast.Node) {
			if functions == nil {
				read := newBugFunctions(ruleContext.TypeChecker, ruleContext.Program)
				functions = &read
			}
			analysis := newIndependentAwaitLoopAnalysis(ruleContext, *functions, markers, node)
			if analysis == nil || !analysis.isIndependent() {
				return
			}
			ruleContext.ReportRange(
				independentAwaitLoopHeaderRange(ruleContext, node, analysis.body),
				messagePerformanceNoIndependentAwaitInLoop(),
			)
		}

		listeners := rule.Listeners{
			// The contract tag declines nothing, so it is refused wherever a doc comment carries it rather than left to
			// look like it does.
			ast.KindSourceFile: func(node *ast.Node) {
				for _, tag := range doc_tags.InFile(
					ruleContext.SourceFile,
					performanceNoIndependentAwaitInLoopContractTagName,
				) {
					ruleContext.ReportNode(tag, rule.Message{
						Id:          performanceNoIndependentAwaitInLoopContractTag.Id,
						Description: performanceNoIndependentAwaitInLoopContractTag.Render(nil),
					})
				}
			},
		}
		if !test_material.IsTestMaterial(
			ruleContext.SourceFile.FileName().AsString(),
			ruleContext.FilePathFromRoot(),
			ruleContext.TestsRoutes(),
		) {
			listeners[ast.KindForOfStatement] = check
			listeners[ast.KindForStatement] = check
		}
		return listeners
	},
}

// independentAwaitLoopPath is a property chain rooted at an outer binding or at `this`.
type independentAwaitLoopPath struct {
	segments []string
	root     *ast.Node
}

func newIndependentAwaitLoopAnalysis(
	ruleContext rule.Context,
	functions bugFunctions,
	markers *type_checking.ContractMarkers,
	loop *ast.Node,
) *independentAwaitLoopAnalysis {
	analysis := &independentAwaitLoopAnalysis{
		ruleContext:    ruleContext,
		loop:           loop,
		taintedSymbols: map[*ast.Symbol]bool{},
		orderedBodies:  map[*ast.Node]bool{},
		bugFunctions:   functions,
		markers:        markers,
	}

	switch loop.Kind {
	case ast.KindForOfStatement:
		statement := loop.AsForInOrOfStatement()
		// `for await` is asynchronous iteration: the source hands out the next item when it is ready,
		// which is the deliberate sequential case rather than the mistake.
		if statement.AwaitModifier != nil {
			return nil
		}
		analysis.body = statement.Statement
		analysis.collection = statement.Expression

	case ast.KindForStatement:
		statement := loop.AsForStatement()
		indexName, collection := independentAwaitLoopIndexedShape(statement)
		if indexName == nil {
			return nil
		}
		analysis.indexSymbol = ruleContext.TypeChecker.GetSymbolAtLocation(indexName)
		if analysis.indexSymbol == nil {
			return nil
		}
		analysis.body = statement.Statement
		analysis.collection = collection

	default:
		return nil
	}

	if analysis.body == nil {
		return nil
	}
	return analysis
}

// independentAwaitLoopIndexedShape recognizes `for (let i = <start>; i < xs.length; i++)` and
// answers the counter's name node and `xs`, or nil when the header is anything else.
//
// The `.length` bound is the whole point. An attempt counter (`attempt <= maximumAttempts`), a poll
// budget (`attempt < 60 && state === 'Queued'`) and an infinite `for (;;)` are the same syntax
// with a different meaning, and the bound is what tells a walk over a collection from a retry.
func independentAwaitLoopIndexedShape(statement *ast.ForStatement) (*ast.Node, *ast.Node) {
	if statement.Initializer == nil || statement.Initializer.Kind != ast.KindVariableDeclarationList ||
		statement.Condition == nil || statement.Incrementor == nil {
		return nil, nil
	}
	declarations := statement.Initializer.AsVariableDeclarationList().Declarations
	if declarations == nil || len(declarations.Nodes) != 1 {
		return nil, nil
	}
	declaration := declarations.Nodes[0].AsVariableDeclaration()
	indexName := declaration.Name()
	if indexName == nil || indexName.Kind != ast.KindIdentifier || declaration.Initializer == nil {
		return nil, nil
	}

	condition := ast.SkipParentheses(statement.Condition)
	if condition.Kind != ast.KindBinaryExpression {
		return nil, nil
	}
	comparison := condition.AsBinaryExpression()
	if comparison.OperatorToken.Kind != ast.KindLessThanToken {
		return nil, nil
	}
	left := ast.SkipParentheses(comparison.Left)
	right := ast.SkipParentheses(comparison.Right)
	if left.Kind != ast.KindIdentifier || left.Text() != indexName.Text() ||
		right.Kind != ast.KindPropertyAccessExpression ||
		right.AsPropertyAccessExpression().Name().Text() != "length" {
		return nil, nil
	}

	if !independentAwaitLoopIncrementsByOne(ast.SkipParentheses(statement.Incrementor), indexName.Text()) {
		return nil, nil
	}
	return indexName, right.AsPropertyAccessExpression().Expression
}

// independentAwaitLoopIncrementsByOne accepts `i++`, `++i` and `i += 1`, the three spellings of
// stepping through a collection one element at a time.
func independentAwaitLoopIncrementsByOne(incrementor *ast.Node, indexName string) bool {
	isIndex := func(node *ast.Node) bool {
		unwrapped := ast.SkipParentheses(node)
		return unwrapped.Kind == ast.KindIdentifier && unwrapped.Text() == indexName
	}
	switch incrementor.Kind {
	case ast.KindPostfixUnaryExpression:
		unary := incrementor.AsPostfixUnaryExpression()
		return unary.Operator == ast.KindPlusPlusToken && isIndex(unary.Operand)
	case ast.KindPrefixUnaryExpression:
		unary := incrementor.AsPrefixUnaryExpression()
		return unary.Operator == ast.KindPlusPlusToken && isIndex(unary.Operand)
	case ast.KindBinaryExpression:
		binary := incrementor.AsBinaryExpression()
		right := ast.SkipParentheses(binary.Right)
		return binary.OperatorToken.Kind == ast.KindPlusEqualsToken && isIndex(binary.Left) &&
			right.Kind == ast.KindNumericLiteral && right.Text() == "1"
	}
	return false
}

// independentAwaitLoopIsBoundary answers whether a walk stops here because the code below is not
// run by being written: a function of any form, or a class static block.
func independentAwaitLoopIsBoundary(node *ast.Node) bool {
	return ast.IsFunctionLike(node) || node.Kind == ast.KindClassStaticBlockDeclaration
}

// independentAwaitLoopFunctionBody answers the body a declaration runs when called, or nil: a
// function or method directly, or a variable or class field initialized with a function.
func independentAwaitLoopFunctionBody(declaration *ast.Node) *ast.Node {
	if sourceFile := ast.GetSourceFileOfNode(declaration); sourceFile == nil || sourceFile.IsDeclarationFile {
		return nil
	}
	switch declaration.Kind {
	case ast.KindFunctionDeclaration, ast.KindMethodDeclaration, ast.KindFunctionExpression, ast.KindArrowFunction:
		return declaration.Body()
	case ast.KindVariableDeclaration, ast.KindPropertyDeclaration:
		var initializer *ast.Node
		if declaration.Kind == ast.KindVariableDeclaration {
			initializer = declaration.AsVariableDeclaration().Initializer
		} else {
			initializer = declaration.AsPropertyDeclaration().Initializer
		}
		if initializer == nil {
			return nil
		}
		initializer = independentAwaitLoopSkipWrappers(initializer)
		if initializer.Kind == ast.KindFunctionExpression || initializer.Kind == ast.KindArrowFunction {
			return initializer.Body()
		}
	}
	return nil
}

// independentAwaitLoopStandardOutput and independentAwaitLoopStandardError are nexus's standard-streams capabilities,
// the names we write output through in place of `console` and `process.stderr`. A loop body writing through
// either shows its reader output in order, as `console` does; a callee's `StandardError` reports a failure, as its
// `process.stderr` does, so it stays quiet there.
const (
	independentAwaitLoopStandardOutput = "StandardOutput"
	independentAwaitLoopStandardError  = "StandardError"
)

// independentAwaitLoopLog is nexus's log, the name we write every console method through: `console.log` and
// `console.info` as `Log.information`, `console.debug` as `Log.debug`, `console.warn` as `Log.warning` and
// `console.error` as `Log.error`. A loop body logging through it shows its reader output in order, as `console` does.
const independentAwaitLoopLog = "Log"

// independentAwaitLoopCalleeQuietLogLevels are the levels a callee logs at to report a failure or a diagnostic rather
// than to show progress, so they do not make its caller's loop ordered, as console's error, warn and debug do not.
// Information is not among them: a callee that logs each item as information is showing its reader progress.
var independentAwaitLoopCalleeQuietLogLevels = map[string]bool{
	"error": true, "warning": true, "debug": true,
}

// independentAwaitLoopCalleeQuietConsoleMethods are the console methods a callee uses to report a
// problem rather than to show progress, so they do not make its caller's loop ordered.
var independentAwaitLoopCalleeQuietConsoleMethods = map[string]bool{
	"error": true, "warn": true, "debug": true, "trace": true, "assert": true,
}

// independentAwaitLoopIsCalleeOrderedCall is the narrower question asked inside a called function:
// progress output and explicit pacing only.
//
// Two exclusions from the loop-body list. A callee's `console.error` and `console.warn` report a
// failure (an advisory warning printed before a send is the measured case), and a callee's
// `setTimeout` is almost always a request timeout rather than a sleep (a device client that arms one
// per request), so neither says the caller's loop must run in order.
func independentAwaitLoopIsCalleeOrderedCall(callee *ast.Node) bool {
	unwrapped := independentAwaitLoopSkipWrappers(callee)
	switch unwrapped.Kind {
	case ast.KindIdentifier:
		if name := unwrapped.Text(); name == "setTimeout" || name == "setInterval" || name == "setImmediate" {
			return false
		}
	case ast.KindPropertyAccessExpression:
		access := unwrapped.AsPropertyAccessExpression()
		receiver := independentAwaitLoopSegments(access.Expression)
		method := independentAwaitLoopMemberName(access)
		if len(receiver) > 0 && receiver[0] == "console" && independentAwaitLoopCalleeQuietConsoleMethods[method] {
			return false
		}
		if len(receiver) >= 2 && receiver[0] == "process" && receiver[1] == "stderr" {
			return false
		}
		if len(receiver) > 0 && receiver[0] == independentAwaitLoopStandardError {
			return false
		}
		if len(receiver) > 0 && receiver[0] == independentAwaitLoopLog {
			// Answered here rather than by the `log`-receiver test below, which would also quiet `Log.debug`.
			return !independentAwaitLoopCalleeQuietLogLevels[method]
		}
		if len(receiver) > 0 && strings.Contains(strings.ToLower(receiver[len(receiver)-1]), "log") &&
			(method == "error" || method == "warn" || method == "debug" || method == "trace") {
			return false
		}
		if method == "setTimeout" || method == "setInterval" || method == "setImmediate" {
			return false
		}
	}
	return independentAwaitLoopIsOrderedCall(unwrapped)
}

var independentAwaitLoopPacingPrefixes = []string{
	"sleep",
	"delay",
	"wait",
	"pause",
	"throttle",
	"backoff",
	"ratelimit",
	"print",
}

var independentAwaitLoopStreamWrites = map[string]bool{
	"write": true, "writeSync": true, "appendFile": true, "appendFileSync": true,
}

var independentAwaitLoopLogMethods = map[string]bool{
	"log": true, "info": true, "warn": true, "error": true, "debug": true, "trace": true,
}

// independentAwaitLoopIsOrderedCall answers whether a call's callee names an effect whose order the
// reader can see. Names only; the doc comment on the rule carries the whole list.
func independentAwaitLoopIsOrderedCall(callee *ast.Node) bool {
	unwrapped := independentAwaitLoopSkipWrappers(callee)
	name := ""
	var receiver []string
	switch unwrapped.Kind {
	case ast.KindIdentifier:
		name = unwrapped.Text()
	case ast.KindPropertyAccessExpression:
		access := unwrapped.AsPropertyAccessExpression()
		name = independentAwaitLoopMemberName(access)
		receiver = independentAwaitLoopSegments(access.Expression)
	default:
		return false
	}

	if len(receiver) > 0 && (receiver[0] == "console" || receiver[0] == independentAwaitLoopStandardOutput ||
		receiver[0] == independentAwaitLoopStandardError || receiver[0] == independentAwaitLoopLog) {
		return true
	}
	if len(receiver) >= 2 && receiver[0] == "process" && (receiver[1] == "stdout" || receiver[1] == "stderr") {
		return true
	}
	if name == "setTimeout" || name == "setInterval" || name == "setImmediate" {
		return true
	}

	lowerName := strings.ToLower(name)
	for _, prefix := range independentAwaitLoopPacingPrefixes {
		if strings.HasPrefix(lowerName, prefix) {
			return true
		}
	}
	if strings.Contains(lowerName, "progress") || strings.Contains(lowerName, "spinner") {
		return true
	}
	if independentAwaitLoopStreamWrites[name] {
		return true
	}

	lastReceiver := ""
	if len(receiver) > 0 {
		lastReceiver = strings.ToLower(receiver[len(receiver)-1])
	}
	if strings.Contains(lastReceiver, "progress") || strings.Contains(lastReceiver, "spinner") {
		return true
	}
	if independentAwaitLoopLogMethods[name] && strings.Contains(lastReceiver, "log") {
		return true
	}
	return unwrapped.Kind == ast.KindIdentifier && name == "log"
}

// independentAwaitLoopSkipWrappers removes parentheses and non-null assertions, which change
// nothing about which value an expression names.
func independentAwaitLoopSkipWrappers(node *ast.Node) *ast.Node {
	current := node
	for current != nil {
		switch current.Kind {
		case ast.KindParenthesizedExpression:
			current = current.AsParenthesizedExpression().Expression
		case ast.KindNonNullExpression:
			current = current.AsNonNullExpression().Expression
		default:
			return current
		}
	}
	return current
}

// independentAwaitLoopMemberName answers the method a member access calls, spelled as the name lists
// above and the sink and consuming lists below spell it. A private name's `#` is not part of it, so
// `this.#write()` is the stream write `this.write()` is and a class's `#next()` consumes as its
// TypeScript-private `next()` does: the rule matches names, not visibility. A property chain keeps the
// `#`, since `this.#cache` and `this.cache` are two members and a write to one is no read of the other.
func independentAwaitLoopMemberName(access *ast.PropertyAccessExpression) string {
	return strings.TrimPrefix(access.Name().Text(), "#")
}

// independentAwaitLoopSegments spells a property chain as its names, `this.cache.entries` as
// `this`, `cache`, `entries`, or nil when the expression is not a plain chain.
func independentAwaitLoopSegments(node *ast.Node) []string {
	unwrapped := independentAwaitLoopSkipWrappers(node)
	switch unwrapped.Kind {
	case ast.KindIdentifier:
		return []string{unwrapped.Text()}
	case ast.KindThisKeyword:
		return []string{"this"}
	case ast.KindPropertyAccessExpression:
		access := unwrapped.AsPropertyAccessExpression()
		base := independentAwaitLoopSegments(access.Expression)
		if base == nil {
			return nil
		}
		return append(append([]string{}, base...), access.Name().Text())
	}
	return nil
}

// independentAwaitLoopRoot answers the identifier or `this` a property chain starts from.
func independentAwaitLoopRoot(node *ast.Node) *ast.Node {
	unwrapped := independentAwaitLoopSkipWrappers(node)
	switch unwrapped.Kind {
	case ast.KindIdentifier, ast.KindThisKeyword:
		return unwrapped
	case ast.KindPropertyAccessExpression:
		return independentAwaitLoopRoot(unwrapped.AsPropertyAccessExpression().Expression)
	}
	return nil
}

// independentAwaitLoopSinkMethods fill a collection without reading it back, which is what
// `Promise.all` returns anyway.
var independentAwaitLoopSinkMethods = map[string]bool{
	"push": true, "unshift": true, "set": true, "add": true, "append": true, "delete": true,
}

// independentAwaitLoopIsSinkMethod answers whether a method fills its receiver: one of the exact
// names above, or a collection-building verb followed by a capitalized noun (`addPage`,
// `appendChild`, `insertRow`). The prefix form exists because a shared document built page by page
// is the same shape as a pushed array, and the one measured instance (`document.addPage` per page
// of a shared document, with `document` also handed to the await) read as independent until it was
// a sink whose receiver the body reads back. `address` and `inserted` stay out because the letter
// after the verb must be upper case.
func independentAwaitLoopIsSinkMethod(method string) bool {
	if independentAwaitLoopSinkMethods[method] {
		return true
	}
	for _, verb := range []string{"add", "append", "insert"} {
		if len(method) > len(verb) &&
			strings.HasPrefix(method, verb) &&
			method[len(verb)] >= 'A' &&
			method[len(verb)] <= 'Z' {
			return true
		}
	}
	return false
}

// independentAwaitLoopConsumingMethods read outer state and change it in one motion, so the next
// iteration sees what this one left.
var independentAwaitLoopConsumingMethods = map[string]bool{
	"pop": true, "shift": true, "splice": true, "next": true, "read": true, "sort": true, "reverse": true,
}

// isNameOnly answers whether an identifier occurrence names something other than a binding read or
// write: a declaration's own name, a member name, a label, or a type position.
func independentAwaitLoopIsNameOnly(identifier *ast.Node) bool {
	parent := identifier.Parent
	if parent == nil {
		return true
	}
	switch parent.Kind {
	case ast.KindPropertyAccessExpression:
		return parent.AsPropertyAccessExpression().Name() == identifier
	case ast.KindBreakStatement, ast.KindContinueStatement, ast.KindLabeledStatement,
		ast.KindJsxAttribute, ast.KindQualifiedName:
		return true
	case ast.KindShorthandPropertyAssignment:
		return false
	}
	return ast.IsDeclarationName(identifier) || ast.IsPartOfTypeNode(identifier)
}

// independentAwaitLoopReadSegments spells the longest property chain a read starts, so that
// `results.length` is one read of `results.length` rather than a read of `results`.
func independentAwaitLoopReadSegments(root *ast.Node) []string {
	segments := independentAwaitLoopSegments(root)
	current := root
	for {
		parent := current.Parent
		for parent != nil &&
			(parent.Kind == ast.KindParenthesizedExpression || parent.Kind == ast.KindNonNullExpression) {
			current = parent
			parent = current.Parent
		}
		if parent == nil || parent.Kind != ast.KindPropertyAccessExpression ||
			parent.AsPropertyAccessExpression().Expression != current {
			return segments
		}
		segments = append(segments, parent.AsPropertyAccessExpression().Name().Text())
		current = parent
	}
}

// independentAwaitLoopPathsOverlap answers whether one chain is a prefix of the other: reading
// `cursor` whole sees a write to `cursor.after`, and reading `results.length` sees a push to
// `results`, while `this.cache` and `this.fetch` are unrelated.
func independentAwaitLoopPathsOverlap(first []string, second []string) bool {
	if len(first) == 0 || len(second) == 0 {
		return false
	}
	shorter := min(len(first), len(second))
	for index := range shorter {
		if first[index] != second[index] {
			return false
		}
	}
	return true
}

// independentAwaitLoopHeaderRange spans `for (...)`, from the keyword to the closing parenthesis.
func independentAwaitLoopHeaderRange(ruleContext rule.Context, loop *ast.Node, body *ast.Node) core.TextRange {
	start := rule.TokenRange(ruleContext.SourceFile, loop).Pos()
	bodyStart := rule.TokenRange(ruleContext.SourceFile, body).Pos()
	header := strings.TrimRight(ruleContext.SourceFile.Text()[start:bodyStart], " \t\r\n")
	return core.NewTextRange(start, start+len(header))
}
