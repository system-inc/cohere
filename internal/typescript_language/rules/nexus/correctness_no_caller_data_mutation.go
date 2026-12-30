package nexus

import (
	"slices"
	"strconv"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/doc_tags"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/policy"
)

// correctnessNoCallerDataMutationContractTag is what's said of a tag that is read nowhere any more. What's said of a
// change is caller_data_mutation_messages.go's.
var correctnessNoCallerDataMutationContractTag = policy.MessageOf(
	"nexus/correctness-no-caller-data-mutation",
	"contractTag",
)

// correctnessNoCallerDataMutationContractTags are the doc tags this rule's contracts were once written in, each
// refused wherever a doc comment carries it, by the marker option its message names: `@processState`, `@mutates` and
// `@installsAccessor`.
var correctnessNoCallerDataMutationContractTags = []struct {
	name   string
	marker policy.MessageOption
}{
	{"processState", correctnessNoCallerDataMutationContractTag.Option("marker", "processState")},
	{"mutates", correctnessNoCallerDataMutationContractTag.Option("marker", "mutates")},
	{"installsAccessor", correctnessNoCallerDataMutationContractTag.Option("marker", "installsAccessor")},
}

// CorrectnessNoCallerDataMutation reports a write through a parameter into data declared in project
// code: a property assigned, by itself, in a pattern or in a loop's head, an update, a `delete`, a call of a
// mutating collection method, or an `Object.assign`.
//
//	invalid: function check(diffs: DiffInterface[]) { diffs.push({ path }); console.log(path); }
//	invalid: function merge(messages: MessageInterface[]) { return messages.sort(byDate); }
//	invalid: function sign(request: RequestInterface) { request.headers['host'] = host; return request; }
//	invalid: function patched(order: OrderInterface, patch: PatchInterface) { return Object.assign(order, patch); }
//	invalid: function headed(lines: string[], title: string) { [lines[0], lines[1]] = [title, '']; return lines; }
//	valid:   function swapped(lines: string[]) { [lines[0], lines[1]] = [lines[1], lines[0]]; return lines; }
//	valid:   function paint(context: CanvasRenderingContext2D) { context.fillStyle = 'red'; }
//	valid:   function listen(port: MessagePort) { port.onmessage = handle; }
//	valid:   rows.forEach(function(row) { row.seen = true; });
//	valid:   function addItem(cart: CartInterface, item: ItemInterface): void { cart.items.push(item); }
//	invalid: function withItem(cart: CartInterface, item: ItemInterface) { addItem(cart, item); return cart; }
//
// # Where it came from
//
// `#e3yxyx7`. Upstream's `no-param-reassign` with `props: true` adds over a hundred findings in one of our
// own repositories, and they are two different things. More than half are writes into a caller's data object
// (a counter added into a running total the caller passed, a flag set on a shared hub, an entry's position, a
// navigation link's active flag, fields of a parsed package manifest), which are hidden side effects. Nearly
// all the rest are writes to host objects whose API is setting properties (a canvas context's `fillStyle`, a
// DOM event or element, `messagePort.onmessage`), which are how those APIs work. Upstream can only tell them
// apart with an allowance list of parameter names (`ignorePropertyModificationsFor`), which the doctrine
// forbids, so this rule draws the line where the type does.
//
// # The shape, exactly
//
//  1. A write (callerDataMutationWrite). The left side of any assignment operator, each target in a pattern
//     that is assigned to, `[lines[0], lines[1]] = [lines[1], lines[0]]`, or that stands in the head of a
//     `for...of` or a `for...in`, the operand of `++` or `--`, the operand of `delete`, what is handed to
//     `Object.assign`, `Object.defineProperty` or another of callerDataMutationHandedWriters to be changed, or
//     the receiver of a call of a mutating collection method: for an array `push`,
//     `unshift`, `pop`, `shift`, `splice`, `sort`, `reverse`, `fill`, `copyWithin`; for a Map or
//     WeakMap `set`, `delete`, and a Map's `clear`; for a Set or WeakSet `add`, `delete`, and a Set's
//     `clear`. Each method is resolved to the default library's declaration, so a project type with a
//     `push` of its own is not read as one. `sort` and `reverse` count although they return the array:
//     they sort it in place, and `return messages.sort(...)` hands the caller back its own list
//     reordered. `Object.assign` gives back its first argument as well, so what is written through its
//     answer is written to that.
//  2. Reached from a parameter. The written expression is a chain of property accesses, element
//     accesses and non-null assertions whose root is an identifier resolving, by symbol, to a parameter
//     of a function in this file, or to a name destructured from one (`function f({ entry })`).
//     Unreassigned local aliases and for-of elements retain that origin, and so does a name such a variable's
//     pattern takes, `const { entries } = state`, as its dotted form does (callerDataMutationUnpatterned).
//     Array copies made with filter, slice, splice, identity map, spread or concat retain element identity,
//     not container identity;
//     sort/reverse retain the receiver and find/at/shift/pop/indexing select its existing elements.
//     A reassigned local is followed only when its initializer and every write are shift/pop calls
//     returning elements from the same caller origin. Method
//     contracts are resolved to the default library, never inferred from a project's method name.
//  3. Into project data. The written property is declared in a source file of this program rather
//     than in a declaration file (`lib.*.d.ts`, `lib.dom.d.ts`, `@types/*`, a package's own types). A
//     write with no declared property (an element of an array or tuple, or an index-signature key)
//     counts when the receiver is the caller's data by this same test and its type is an array or
//     tuple, one of the default library's data-shaped mapped types (`Record`, `Partial`, `Required`,
//     `Pick`, `Omit`), or a type a source file declares. Only a property name or a literal key is
//     resolved as a property: `buffer[offset]` resolves `offset` to the variable, which a source file
//     declares. For a collection call, the collection is either the parameter itself or a property
//     reached from it that passes the same test. `param.canvas.width = 10` is silent: `width` is the
//     DOM's, and so is `element.dataset['x']`, a Record the DOM declares. An `Object.assign` writes each
//     property its other arguments have, by their types, and counts when any one of those would. One that
//     the first argument's type doesn't declare is a write as an undeclared key is, except in a function
//     or a class, `Object.assign(run, { label })`, which is how one is given a property.
//  4. Not in a helper. A function that only its own file calls, by its name, by a dot or by a `new`, is judged at
//     its calls and never where it writes, whatever else it does (caller_data_mutation_helpers.go). A call is
//     reported that hands it data of the calling function's own caller, a part of that or what a copy still
//     shares, or React's state (caller_data_mutation_react_state.go), and one that hands it anything else isn't:
//     what the calling function made, what the module or `this` holds, what another call gave it. So a mistake
//     in data the caller owns itself is let go. An exported function or a method others can call is quiet where
//     it gives nothing back and only changes what it was handed, since that's what it's there for, and its calls
//     in the file are judged as a helper's are (caller_data_mutation_act_reader.go says what counts as doing
//     something more). A method of the language's that runs one, `entries.forEach(strip)` or
//     `sales.reduce(addSale, {})`, is a call of it, which hands over the elements, and a reducer its start and its
//     own answers (callerDataMutationHandedByMethod). A function that stands in a list or a record the file
//     keeps to itself, whose calls can't be followed, is quiet too.
//  5. Once for each parameter, at the first write or call in the file that changes what it holds, and once for each
//     of React's states. One answer, a marker or a copy, answers for all of them (callerDataMutationFindings).
//     A value that may come from more than one, `[...home, ...away]` or `home ?? away`, is judged for each by itself,
//     so a marker on one answers for no other.
//
// # What it declines
//
// Each is a missed finding at worst, never a false one.
//
//   - A callback's parameter: a function expression or arrow passed straight to a call or `new`, or
//     invoked on the spot.
//     `reduce`'s accumulator is the reduce's own value, made at the call, and an element `forEach`
//     hands over belongs to the code iterating it, right there on the page. Measured on a large project
//     2026-10-03: nearly one finding in five was a callback parameter, every one a reduce accumulator, a
//     `forEach`/`map` element, or a syntax-tree visitor's node. The cost is the case where the iterated data
//     is itself the caller's:
//     `Object.entries(byGroup).map(function([group, items]) { return items.sort(...); })` reorders the
//     caller's arrays, and is not reported.
//   - A library's draft, which Redux Toolkit hands to a reducer and Immer to a recipe. It's known by its type as it's
//     written, one that takes `readonly` off in a declaration file, and by no library's name
//     (callerDataMutationDraftReader).
//   - A setter. `param.value = x` through a project class's `set value()` calls code the class wrote to
//     be called that way, which is an API rather than a write into data. So does an assignment or an
//     update of a property whose decorator installs an accessor on it (below).
//   - A parameter the function reassigns anywhere (`options = { ...options }`): a write may land in the
//     copy, and telling which is flow analysis this rule does not do.
//   - A write through `this`, through an unknown call's result, or through an `as` cast. Only the
//     array contracts above are followed through calls; map callbacks must return the element itself.
//   - A write whose target type is `any`: no declaration, and no receiver type to read.
//   - A write through a parameter whose declared type is process state (below).
//   - A write through a method's parameter that the method, or a method it overrides or implements,
//     declares an out-parameter, or through a function's parameter that the function declares one
//     (below).
//   - A write through an accumulator a recursion owns: a visited set or a counter a function on a cycle
//     of calls passes on, unchanged, to every call on the cycle, made fresh where the cycle is entered
//     (correctnessNoCallerDataMutationAccumulatorOf). `function walk(node, seen = new Set()) {
//     seen.add(node); for (const child of node.children) walk(child, seen); }` is the walk's own
//     bookkeeping. A `#` method is a function of the cycle as its TypeScript-private twin is, its calls
//     resolved by symbol. A cycle through a callback the checker can't resolve, a call on the cycle that
//     passes another value, and a caller outside the cycle that passes a value it shares each keep it
//     reported.
//
// # The contracts, said in the type
//
// Three contracts let a declaration say once what would otherwise be a suppression at every write. Each
// is a marker in the type where the contract applies, an identity alias TypeScript sees through:
// `MutatedType<Value>`, `ProcessStateType<Value>` and `InstallsAccessorType<Value>`, declared once in
// Nexus. The checker erases an identity alias from every type it produces, so each is read from the
// annotation as written, resolved through the checker to its declaration, and recognized by that
// declaration's name and shape rather than by where it is declared
// (type_checking.ContractMarkers). An annotation names a marker directly, through any import alias,
// re-export or namespace import, or through one non-generic alias whose body does, `type HubType =
// ProcessStateType<HubInterface>`. A generic alias wrapping the marker, a union or an array holding it,
// and a same-named alias of any other shape are no marker, and the write still reports. A marker needs
// no reason; the reason is an ordinary comment beside the declaration.
//
// Each was a doc tag first, `@processState`, `@mutates` and `@installsAccessor`, and a tag is invisible
// to TypeScript and names its subject as text, so a rename silently turns it off (#6bjfem3). None is
// read now. Each is reported wherever a doc comment in the file carries it (`contractTag`), on a
// declaration the rule once read or on any other, naming the marker that replaced it, and it exempts
// nothing, so the write it once excused reports too.
//
// # Process state: `ProcessStateType<Value>`
//
// Some objects are not a caller's data but state the whole process shares: a long-lived hub on
// `globalThis` that every helper is handed, an observer, a registry. Writing through one is what it is
// for, and suppressing each write says the same sentence at every site. So the parameter's type says
// it, once for the hub's type when an alias declares it:
//
//	// The live observer, one per process, which every helper updates.
//	type ObserverHubType = ProcessStateType<ObserverHubInterface>;
//	function reconcile(hub: ObserverHubType) { hub.count += 1; }
//
// A write through a parameter whose own annotation names the marker is then exempt. A name
// destructured from that parameter is not the parameter, and an unmarked parameter of the same type
// still reports.
//
// # An out-parameter by contract: `MutatedType<Value>`
//
// Some methods are handed a record to fill in, and that is their contract rather than a side effect.
// A scheduled job's abstract `run(entity, context)` in Base is the case: the scheduler persists
// `entity` after `run` returns, so every override writes its outcome onto it. Stating that at each of
// them says one sentence over and over. So the method that defines the contract says it once,
// on the parameter:
//
//	// The scheduler persists the record after run returns.
//	protected abstract run(entity: MutatedType<JobRecordInterface>, context: ContextInterface): Promise<void>;
//
// A write through that parameter is then exempt in the marked method and in every method that
// overrides or implements it, at any depth. The override is found through the checker: the class's
// and interface's base types are asked for a member of the method's name, and that member's own
// declarations are read, so a method that only shares the name, or the parameter's name, with a marked
// one overrides nothing and still reports. An override may rename the parameter, so it is matched by
// position in the marked declaration's list, never by name. Every other parameter of the method still
// reports, and so does a plain function's, since a method's contract reaches only methods.
//
// Any other function declares its own parameters and overrides nothing, so its own parameter may carry
// the marker too, as a kernel handed a buffer to fill does:
//
//	function times(into: MutatedType<number[]>, vector: number[]): void { ... }
//	const times = (into: MutatedType<number[]>, vector: number[]): void => { ... };
//
// That exempts writes through the marked parameter in that function alone, the same contract
// cohere-go/correctness-no-caller-data-mutation reads from a Go function's doc comment,
// `// Mutates: <parameter> <why>`. The marker is read on every function that has a body, an arrow, a
// callback written in place, a constructor and a setter among them, and on an interface's method signature.
//
// # A property written through an accessor: `InstallsAccessorType<Value>`
//
// Some decorators install a getter and a setter on the property they decorate when the object is built,
// which the checker can't see: an ORM's column decorator turns `@OrmColumn(...) declare status` into an
// accessor whose setter records the field as changed, so the repository writes back only what changed.
// Assigning such a property calls that setter, as assigning a declared `set value()` does, so the
// decorator's return type says so once:
//
//	// Every column gets a setter that records it as changed.
//	export function OrmColumn(type: ColumnType): InstallsAccessorType<PropertyDecorator> { ... }
//
// An assignment (any operator) or an update of a property one of whose declarations is decorated by a
// call of, or a reference to, a function whose declaration's return type is marked is then declined.
// The decorator is resolved by symbol through any import alias, never by name, and an overloaded
// function counts when any of its declarations does. Only the decorated property itself: a write into
// its value (`entity.meta.key = 1`), a collection call on it (`entity.tags.push(tag)`) and a `delete`
// of it reach no setter and still report, and so does a property decorated by an unmarked decorator.
// The marker goes on a function declaration; a decorator bound to a variable is not read.
//
// # No fix
//
// The repair is a contract change: return the new value, build a copy, or mark the parameter `MutatedType`.
// Which one is the author's call.
var CorrectnessNoCallerDataMutation = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-no-caller-data-mutation",

	// Symbol identity ties the chain's root to a parameter through shadowing, and says where each
	// written property and each mutating method is declared.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,

	// Whether `Record` and its kin and the mutating methods are the default library's, through
	// type_checking.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil {
			return nil
		}
		markers := type_checking.NewContractMarkers(ruleContext.TypeChecker)
		findings := callerDataMutationFindings{}
		checkWrite := func(node *ast.Node) {
			correctnessNoCallerDataMutationCheckWrite(ruleContext, markers, findings, node)
		}
		return rule.Listeners{
			// A contract tag is read nowhere, so it is refused wherever a doc comment carries it.
			ast.KindSourceFile: func(node *ast.Node) {
				for _, contractTag := range correctnessNoCallerDataMutationContractTags {
					for _, tag := range doc_tags.InFile(ruleContext.SourceFile, contractTag.name) {
						ruleContext.ReportNode(tag, rule.Message{
							Id: correctnessNoCallerDataMutationContractTag.Id,
							Description: correctnessNoCallerDataMutationContractTag.Render(
								map[string]string{"tag": contractTag.name},
								contractTag.marker,
							),
						})
					}
				}
			},
			ast.KindPropertyAccessExpression: checkWrite,
			ast.KindElementAccessExpression:  checkWrite,
			ast.KindCallExpression:           checkWrite,
			ast.KindEndOfFile:                func(node *ast.Node) { findings.report(ruleContext) },
		}
	},
}

// correctnessNoCallerDataMutationWriters are the mutating methods of the default library's
// collections, by the interface that declares them. The functions that change what they're handed are
// callerDataMutationHandedWriters.
var correctnessNoCallerDataMutationWriters = map[string]map[string]bool{
	"Array": {"push": true, "unshift": true, "pop": true, "shift": true, "splice": true, "sort": true,
		"reverse": true, "fill": true, "copyWithin": true},
	"Map":     {"set": true, "delete": true, "clear": true},
	"Set":     {"add": true, "delete": true, "clear": true},
	"WeakMap": {"set": true, "delete": true},
	"WeakSet": {"add": true, "delete": true},
}

// correctnessNoCallerDataMutationDataShapes are the default library's mapped types that only reshape
// data: an object typed through one of them is a record of keys and values, never a host object.
// `Readonly` is not here, since nothing can be written through it.
var correctnessNoCallerDataMutationDataShapes = map[string]bool{
	"Record": true, "Partial": true, "Required": true, "Pick": true, "Omit": true,
}

// correctnessNoCallerDataMutationWriterNames is every writer's name, the cheap gate a call passes
// before any checker question.
var correctnessNoCallerDataMutationWriterNames = callerDataMutationNamesOf(correctnessNoCallerDataMutationWriters)

// correctnessNoCallerDataMutationCheckWrite judges the change a node makes, where it makes one.
//
// Mutates: findings what is to be reported is kept there until the file's end
func correctnessNoCallerDataMutationCheckWrite(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	findings callerDataMutationFindings,
	node *ast.Node,
) {
	write, isWritten := callerDataMutationWriteAt(node)
	if !isWritten {
		return
	}
	// The holder, not the slot being replaced, must be shared. A copied array owns its
	// slots even when those slots still contain the caller's objects.
	sources := correctnessNoCallerDataMutationReach(ruleContext, write.holder, 0)
	if len(sources) == 0 || !write.isMade(ruleContext) {
		return
	}
	isData, accessor := write.landsInData(ruleContext, markers)
	if accessor != "" {
		ruleContext.Note(accessor)
	}
	if isData {
		callerDataMutationJudgeWrite(ruleContext, ruleContext.Program, markers, findings, sources, write)
	}
}

// correctnessNoCallerDataMutationExemption is what makes a change through a parameter somebody's stated intent, as the
// note key it's counted under: the parameter is process state, the accumulator of a recursion that owns it, or an
// out-parameter by contract. False where the change is one to judge.
func correctnessNoCallerDataMutationExemption(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	parameter *ast.Symbol,
) (string, bool) {
	if marked, isProcessState := correctnessNoCallerDataMutationProcessStateOf(
		ruleContext,
		markers,
		parameter,
	); isProcessState {
		return marked, true
	}
	if accumulator, isAccumulator := correctnessNoCallerDataMutationAccumulatorOf(
		ruleContext,
		ruleContext.Program,
		parameter,
	); isAccumulator {
		return accumulator, true
	}
	return correctnessNoCallerDataMutationOutParameterOf(ruleContext, markers, parameter)
}

// callerDataMutationReached is the parameter a value is reached from, and how many arrays or keyed objects deep in
// it: 0 for the parameter's own value or a property of it, 1 for an element of either, and so on. property is the first
// step on the way there where that is a property, `address` for `member.address`, and empty for the parameter's own
// value and for an element.
//
// isCopy says the value is a copy one level deep, and shared is the property in it that is still the parameter's, empty
// where its elements are. state is the call that gives a component its state, in the parameter's place, where the walk
// asked for that.
type callerDataMutationReached struct {
	parameter *ast.Symbol
	state     *ast.Node
	depth     int
	property  string
	isCopy    bool
	shared    string
}

// correctnessNoCallerDataMutationReach follows value identity, keeping the array container separate from its elements,
// for a value depth elements down in expression. A shallow copy shares elements only: it cannot establish identity at
// depth zero. Symbols and what is under way keep aliases shadow-safe and cycles bounded.
func correctnessNoCallerDataMutationReach(
	ruleContext rule.Context,
	expression *ast.Node,
	depth int,
) []callerDataMutationReached {
	walk := callerDataMutationNewWalk(ruleContext.Program, nil, false)
	return correctnessNoCallerDataMutationOrigins(ruleContext, expression, depth, "", walk)
}

// correctnessNoCallerDataMutationOrigins are the parameters an expression's value may be reached from at depth, by way
// of property where that is named, each once, and none where nothing says it's the caller's. Two of one parameter that
// lie at different places in it are two. A walk that asks after React's state ends there instead, with no parameter in
// what it gives back.
func correctnessNoCallerDataMutationOrigins(
	ruleContext rule.Context,
	expression *ast.Node,
	depth int,
	property string,
	walk *callerDataMutationWalk,
) []callerDataMutationReached {
	if expression == nil {
		return nil
	}
	place := callerDataMutationPlace{callerDataMutationAsked{expression: expression}, depth, property}
	return walk.once(place, func() ([]callerDataMutationReached, bool) {
		return callerDataMutationOriginsThrough(ruleContext, expression, depth, property, walk), false
	}).sources
}

// callerDataMutationOriginsThrough goes one step on from an expression, to everything its value may come from. Asked of
// an argument handed to a helper, it also follows the ways callerDataMutationHandedSource knows, and a name that is
// written again.
func callerDataMutationOriginsThrough(
	ruleContext rule.Context,
	expression *ast.Node,
	depth int,
	property string,
	walk *callerDataMutationWalk,
) []callerDataMutationReached {
	var found []callerDataMutationReached
	follow := func(from callerDataMutationHanded) []callerDataMutationReached {
		return from.origins(ruleContext, walk)
	}
	followAll := func(handed []callerDataMutationHanded) {
		for _, from := range handed {
			found = callerDataMutationJoined(found, follow(from))
		}
	}
	// At the same depth the node holds the value itself, and at another one an element is taken from it or put in it.
	next := func(node *ast.Node, nodeDepth int) []callerDataMutationReached {
		if nodeDepth == depth {
			return follow(callerDataMutationHanded{expression: node, depth: depth, property: property})
		}
		if nodeDepth > depth {
			return follow(callerDataMutationPartOf(node, nodeDepth, ""))
		}
		return follow(callerDataMutationHanded{expression: node, depth: nodeDepth})
	}
	// A new list of the node's elements.
	copyOf := func(node *ast.Node) []callerDataMutationReached {
		return follow(callerDataMutationCopyOf(node, depth, property))
	}
	unwrapped := ast.SkipParentheses(expression)
	if walk.isHandedOver {
		if unwrapped.Kind == ast.KindIdentifier {
			symbol := reference.ReadSymbol(ruleContext.TypeChecker, unwrapped)
			if symbol != nil && correctnessNoCallerDataMutationIsReassigned(ruleContext, symbol) {
				return walk.sourcesOfWrittenAgain(ruleContext, symbol, depth, property)
			}
		}
		if walk.isStateAsked && depth > 0 && unwrapped.Kind == ast.KindCallExpression &&
			callerDataMutationIsStateCall(ruleContext, walk.program, unwrapped) {
			return []callerDataMutationReached{{state: unwrapped, depth: depth, property: property}}
		}
		followAll(callerDataMutationHandedSource(ruleContext, walk.program, unwrapped, depth, property))
		if len(found) != 0 {
			// What is followed by one of those ways is followed by none below, but for `Object.assign`, whose first
			// argument was among them.
			return found
		}
	}
	switch unwrapped.Kind {
	case ast.KindNonNullExpression:
		return next(unwrapped.AsNonNullExpression().Expression, depth)
	case ast.KindPropertyAccessExpression:
		// Do not let an alias turn a host-owned property (such as element.dataset) into
		// project data merely because its new receiver is an identifier.
		if correctnessNoCallerDataMutationWritesData(ruleContext, unwrapped) {
			access := unwrapped.AsPropertyAccessExpression()
			return follow(callerDataMutationPartOf(access.Expression, depth, access.Name().Text()))
		}
	case ast.KindElementAccessExpression:
		access := unwrapped.AsElementAccessExpression()
		if index, ok := correctnessNoCallerDataMutationLiteralIndex(access.ArgumentExpression); ok && index >= 0 {
			if element := correctnessNoCallerDataMutationKnownElement(
				ruleContext,
				access.Expression,
				index,
			); element != nil {
				return next(element, depth)
			}
		}
		return next(access.Expression, depth+1)
	case ast.KindArrayLiteralExpression:
		if depth == 0 {
			return nil
		}
		for _, element := range unwrapped.AsArrayLiteralExpression().Elements.Nodes {
			if element.Kind == ast.KindSpreadElement {
				found = callerDataMutationJoined(found, copyOf(element.AsSpreadElement().Expression))
			} else {
				found = callerDataMutationJoined(found, next(element, depth-1))
			}
		}
	case ast.KindCallExpression:
		call := unwrapped.AsCallExpression()
		callee := ast.SkipParentheses(call.Expression)
		if callee.Kind != ast.KindPropertyAccessExpression {
			return nil
		}
		access := callee.AsPropertyAccessExpression()
		if write, isWritten := callerDataMutationWriteAt(unwrapped); isWritten && write.isHanded &&
			write.isMade(ruleContext) {
			if write.method.Text() != "assign" {
				// `Object.defineProperty(order, key, descriptor)` and its kin give back order.
				return next(write.holder, depth)
			}
			// `Object.assign(order, patch)` gives back order itself. What it copied from the others is followed only
			// for a value that is handed over, as what a spread copies is.
			for _, source := range callerDataMutationAssignedOnto(
				ruleContext.TypeChecker,
				call.Arguments.Nodes,
				depth,
				property,
			) {
				if source.step == callerDataMutationSame {
					return follow(source)
				}
			}
			return nil
		}
		if !correctnessNoCallerDataMutationArrayMethod(ruleContext, access.Name()) {
			return nil
		}
		switch access.Name().Text() {
		case "find", "at", "shift", "pop":
			if access.Name().Text() == "at" && len(call.Arguments.Nodes) == 1 {
				if index, ok := correctnessNoCallerDataMutationLiteralIndex(call.Arguments.Nodes[0]); ok {
					if element := correctnessNoCallerDataMutationKnownElement(
						ruleContext,
						access.Expression,
						index,
					); element != nil {
						return next(element, depth)
					}
				}
			}
			return next(access.Expression, depth+1)
		case "sort", "reverse":
			return next(access.Expression, depth)
		case "filter", "slice", "splice":
			if depth > 0 {
				return copyOf(access.Expression)
			}
		case "map":
			if depth > 0 &&
				len(call.Arguments.Nodes) > 0 &&
				correctnessNoCallerDataMutationIdentityCallback(ruleContext, call.Arguments.Nodes[0]) {
				return copyOf(access.Expression)
			}
		case "concat":
			if depth == 0 {
				return nil
			}
			found = callerDataMutationJoined(found, copyOf(access.Expression))
			for _, argument := range call.Arguments.Nodes {
				// concat flattens array arguments one level, but also accepts single elements.
				if checker.CheckerIsArrayOrTupleType(
					ruleContext.TypeChecker,
					ruleContext.TypeChecker.GetTypeAtLocation(argument),
				) {
					found = callerDataMutationJoined(found, copyOf(argument))
				} else {
					found = callerDataMutationJoined(found, next(argument, depth-1))
				}
			}
		}
	case ast.KindIdentifier:
		symbol := reference.ReadSymbol(ruleContext.TypeChecker, unwrapped)
		if parameter := correctnessNoCallerDataMutationParameterOf(ruleContext, symbol); parameter != nil {
			isCallbacks := correctnessNoCallerDataMutationIsCallback(ruleContext, parameter.Parent)
			if !isCallbacks && !walk.isStateAsked &&
				!correctnessNoCallerDataMutationIsReassigned(ruleContext, symbol) &&
				!callerDataMutationIsRestItself(ruleContext, symbol, depth, property) {
				return []callerDataMutationReached{{parameter: symbol, depth: depth, property: property}}
			}
			if !isCallbacks || !walk.isHandedOver {
				return nil
			}
		}
		for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, symbol) {
			if declaration.Kind == ast.KindParameter {
				taken := next(declaration, depth)
				if len(taken) == 0 && walk.isCallbackAsked {
					return []callerDataMutationReached{{parameter: symbol, depth: depth, property: property}}
				}
				return taken
			}
			isInPattern := declaration.Kind == ast.KindBindingElement
			if !isInPattern &&
				(declaration.Kind != ast.KindVariableDeclaration || declaration.Name().Kind != ast.KindIdentifier) {
				continue
			}
			function := declaration.Parent
			for function != nil && !ast.IsFunctionLike(function) {
				function = function.Parent
			}
			if function == nil {
				continue
			}
			if correctnessNoCallerDataMutationIsReassigned(ruleContext, symbol) {
				if isInPattern {
					return nil
				}
				return correctnessNoCallerDataMutationRemovalBindingOrigins(
					ruleContext,
					function,
					declaration,
					symbol,
					depth,
					next,
				)
			}
			// A name in a pattern is given what the pattern takes, which its declaration stands for below. Its own
			// initializer is only a default.
			given := declaration.Initializer()
			if isInPattern {
				given = declaration
			}
			if given != nil {
				isGivenOne := walk.isHandedOver &&
					correctnessNoCallerDataMutationIsPropertyWritten(ruleContext, symbol, depth, property)
				if isGivenOne && property != "" {
					return nil
				}
				if isGivenOne && len(follow(callerDataMutationHanded{expression: given})) == 0 {
					// Another name for the caller's own table is still the caller's, whatever is put in it.
					return nil
				}
				return next(given, depth)
			}
			if callerDataMutationLoopedOver(declaration) != nil {
				return next(declaration, depth)
			}
		}
	case ast.KindBindingElement:
		followAll(callerDataMutationUnpatterned(
			ruleContext,
			walk.program,
			unwrapped,
			depth,
			property,
			walk.isHandedOver,
		))
	case ast.KindParameter:
		if walk.isOutParameter(unwrapped) {
			return nil
		}
		followAll(callerDataMutationTakenFrom(ruleContext, walk.program, unwrapped, depth, property))
	case ast.KindVariableDeclaration:
		// What a variable is declared with, or an element of what a loop goes through.
		if initializer := unwrapped.Initializer(); initializer != nil {
			return next(initializer, depth)
		}
		return next(callerDataMutationLoopedOver(unwrapped), depth+1)
	}
	return found
}

// A removal loop can assign its element binding repeatedly without changing whose objects it
// holds. Require its initializer (if present) and every binding write to be a default-library
// shift/pop call with the same caller origin. Where a list is made of more than one of the caller's, only
// those that every call may take from count. Any fresh value, arbitrary assignment or update invalidates the
// binding; this is a narrow identity contract, not general assignment flow analysis.
func correctnessNoCallerDataMutationRemovalBindingOrigins(
	ruleContext rule.Context,
	function, declaration *ast.Node,
	symbol *ast.Symbol,
	depth int,
	originsOf func(*ast.Node, int) []callerDataMutationReached,
) []callerDataMutationReached {
	var origins []callerDataMutationReached
	// heldBy are those of sources whose parameter is among other's as well.
	heldBy := func(sources []callerDataMutationReached, other []callerDataMutationReached) []callerDataMutationReached {
		return slices.DeleteFunc(slices.Clone(sources), func(source callerDataMutationReached) bool {
			return !slices.ContainsFunc(other, func(reached callerDataMutationReached) bool {
				return reached.parameter == source.parameter
			})
		})
	}
	valid := true
	accept := func(value *ast.Node) {
		unwrapped := ast.SkipParentheses(value)
		if unwrapped.Kind != ast.KindCallExpression {
			valid = false
			return
		}
		callee := ast.SkipParentheses(unwrapped.AsCallExpression().Expression)
		if callee.Kind != ast.KindPropertyAccessExpression {
			valid = false
			return
		}
		name := callee.AsPropertyAccessExpression().Name()
		if (name.Text() != "shift" && name.Text() != "pop") ||
			!correctnessNoCallerDataMutationArrayMethod(ruleContext, name) {
			valid = false
			return
		}
		candidates := originsOf(unwrapped, depth)
		if origins == nil {
			origins = candidates
		} else {
			origins = callerDataMutationJoined(heldBy(origins, candidates), heldBy(candidates, origins))
		}
		valid = len(origins) != 0
	}
	if initializer := declaration.Initializer(); initializer != nil {
		accept(initializer)
	}
	var visit func(*ast.Node) bool
	visit = func(node *ast.Node) bool {
		if !valid {
			return true
		}
		if node.Kind == ast.KindIdentifier && node.Text() == symbol.Name() && reference.WritesToBinding(node) {
			resolved := ruleContext.TypeChecker.GetSymbolAtLocation(node)
			if parent := node.Parent; parent != nil && parent.Kind == ast.KindShorthandPropertyAssignment {
				if valueSymbol := ruleContext.TypeChecker.GetShorthandAssignmentValueSymbol(
					parent,
				); valueSymbol != nil {
					resolved = valueSymbol
				}
			}
			if resolved != symbol {
				return false
			}
			assigned := type_checking.AssignedValue(node)
			if assigned == nil {
				valid = false
				return true
			}
			accept(assigned)
		}
		node.ForEachChild(visit)
		return false
	}
	for _, parameter := range function.Parameters() {
		if initializer := parameter.Initializer(); initializer != nil {
			visit(initializer)
		}
	}
	if body := function.Body(); body != nil {
		visit(body)
	}
	if !valid {
		return nil
	}
	return origins
}

// A known slot takes precedence over an array's possible shared elements. In particular,
// [fresh, ...caller][0] and [...caller, fresh].at(-1) write to fresh, not to caller data.
func correctnessNoCallerDataMutationKnownElement(ruleContext rule.Context, array *ast.Node, index int) *ast.Node {
	// The place counted from the end the index counts from: 0 and -1 are the first there.
	wanted, place := index+1, index
	if index < 0 {
		wanted, place = index, -index-1
	}
	slots := correctnessNoCallerDataMutationKnownSlots(ruleContext, array, wanted, map[*ast.Node][]*ast.Node{})
	if place >= len(slots) {
		return nil
	}
	return slots[place]
}

// callerDataMutationPiece is a part of a new array: one element, or a list whose elements are all put there, nil for
// one that isn't known.
type callerDataMutationPiece struct {
	node   *ast.Node
	isList bool
}

// correctnessNoCallerDataMutationKnownSlots is what a new array is made of: the expression in each slot, and nil for
// an unknown-length segment. Only as many are given as are wanted, the first ones, or from the end back where wanted is
// negative, and none past a nil, since no position beyond one is known. Where wanted is 0 it's each different one, in
// no position: a list made of two copies of another, made of two of a third, has more slots than can be counted.
//
// Mutates: known what each array is made of is kept there, so that each is read once
func correctnessNoCallerDataMutationKnownSlots(
	ruleContext rule.Context,
	array *ast.Node,
	wanted int,
	known map[*ast.Node][]*ast.Node,
) []*ast.Node {
	unknown := []*ast.Node{nil}
	if array == nil {
		return unknown
	}
	if slots, isKnown := known[array]; isKnown {
		return slots
	}
	// What an array that is made of itself has there isn't known.
	known[array] = unknown
	pieces := callerDataMutationPiecesOf(ruleContext, array)
	if wanted < 0 {
		slices.Reverse(pieces)
	}
	var slots []*ast.Node
	held := map[*ast.Node]bool{}
	isDone := func() bool {
		return wanted != 0 && len(slots) != 0 && (slots[len(slots)-1] == nil || len(slots) == max(wanted, -wanted))
	}
	for _, piece := range pieces {
		more := []*ast.Node{piece.node}
		if piece.isList {
			more = correctnessNoCallerDataMutationKnownSlots(ruleContext, piece.node, wanted, known)
		}
		for _, slot := range more {
			if !isDone() && (wanted != 0 || !held[slot]) {
				slots = append(slots, slot)
				held[slot] = true
			}
		}
		if isDone() {
			break
		}
	}
	known[array] = slots
	return slots
}

// callerDataMutationPiecesOf are the parts a new array is written with. This is deliberately limited to literal
// construction and concat, not arbitrary array evaluation.
func callerDataMutationPiecesOf(ruleContext rule.Context, array *ast.Node) []callerDataMutationPiece {
	unknown := []callerDataMutationPiece{{nil, true}}
	unwrapped := ast.SkipParentheses(array)
	var pieces []callerDataMutationPiece
	switch unwrapped.Kind {
	case ast.KindArrayLiteralExpression:
		for _, element := range unwrapped.AsArrayLiteralExpression().Elements.Nodes {
			if element.Kind == ast.KindSpreadElement {
				pieces = append(pieces, callerDataMutationPiece{element.AsSpreadElement().Expression, true})
			} else {
				pieces = append(pieces, callerDataMutationPiece{element, false})
			}
		}
		return pieces
	case ast.KindIdentifier:
		symbol := ruleContext.TypeChecker.GetSymbolAtLocation(unwrapped)
		for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, symbol) {
			if declaration.Kind != ast.KindVariableDeclaration || declaration.Initializer() == nil {
				continue
			}
			function := declaration.Parent
			for function != nil && !ast.IsFunctionLike(function) {
				function = function.Parent
			}
			if function != nil && !correctnessNoCallerDataMutationIsReassigned(ruleContext, symbol) {
				return []callerDataMutationPiece{{declaration.Initializer(), true}}
			}
		}
	case ast.KindCallExpression:
		call := unwrapped.AsCallExpression()
		callee := ast.SkipParentheses(call.Expression)
		if callee.Kind != ast.KindPropertyAccessExpression {
			return unknown
		}
		access := callee.AsPropertyAccessExpression()
		if access.Name().Text() != "concat" || !correctnessNoCallerDataMutationArrayMethod(ruleContext, access.Name()) {
			return unknown
		}
		pieces = append(pieces, callerDataMutationPiece{access.Expression, true})
		for _, argument := range call.Arguments.Nodes {
			isList := checker.CheckerIsArrayOrTupleType(
				ruleContext.TypeChecker,
				ruleContext.TypeChecker.GetTypeAtLocation(argument),
			)
			pieces = append(pieces, callerDataMutationPiece{argument, isList})
		}
		return pieces
	}
	return unknown
}

func correctnessNoCallerDataMutationLiteralIndex(expression *ast.Node) (int, bool) {
	if expression == nil {
		return 0, false
	}
	unwrapped := ast.SkipParentheses(expression)
	sign := 1
	// The literal whose value is the index's magnitude, under its minus sign when there is one.
	magnitude := unwrapped
	if unwrapped.Kind == ast.KindPrefixUnaryExpression &&
		unwrapped.AsPrefixUnaryExpression().Operator == ast.KindMinusToken {
		sign = -1
		magnitude = unwrapped.AsPrefixUnaryExpression().Operand
	}
	if magnitude.Kind != ast.KindNumericLiteral {
		return 0, false
	}
	index, parseError := strconv.Atoi(magnitude.Text())
	return sign * index, parseError == nil
}

// Only the default library's Array/ReadonlyArray methods have these identity contracts. A project's
// method with the same name can return anything, even when its receiver has a caller origin.
func correctnessNoCallerDataMutationArrayMethod(ruleContext rule.Context, name *ast.Node) bool {
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(name)
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		owner := declaration.Parent
		if owner == nil || owner.Kind != ast.KindInterfaceDeclaration || owner.Name() == nil ||
			(owner.Name().Text() != "Array" && owner.Name().Text() != "ReadonlyArray") ||
			!rule.IsSourceFileDefaultLibrary(ruleContext.Program, ast.GetSourceFileOfNode(declaration)) {
			return false
		}
	}
	return true
}

// Accept only an unreassigned first parameter returned directly, as an expression or a single return
// statement. Object construction, arbitrary helpers and branching callbacks do not prove identity.
func correctnessNoCallerDataMutationIdentityCallback(ruleContext rule.Context, callback *ast.Node) bool {
	unwrapped := ast.SkipParentheses(callback)
	if unwrapped.Kind != ast.KindArrowFunction && unwrapped.Kind != ast.KindFunctionExpression {
		return false
	}
	parameters := unwrapped.Parameters()
	if len(parameters) == 0 || parameters[0].Name().Kind != ast.KindIdentifier {
		return false
	}
	body := unwrapped.Body()
	if body == nil {
		return false
	}
	if body.Kind == ast.KindBlock {
		statements := body.AsBlock().Statements.Nodes
		if len(statements) != 1 || statements[0].Kind != ast.KindReturnStatement {
			return false
		}
		body = statements[0].AsReturnStatement().Expression
	}
	if body == nil {
		return false
	}
	body = ast.SkipParentheses(body)
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(parameters[0].Name())
	return body.Kind == ast.KindIdentifier &&
		symbol != nil &&
		ruleContext.TypeChecker.GetSymbolAtLocation(body) == symbol &&
		!correctnessNoCallerDataMutationIsReassigned(ruleContext, symbol)
}

// correctnessNoCallerDataMutationParameterOf returns the parameter a symbol is declared by, directly or
// through a destructuring pattern, or nil.
func correctnessNoCallerDataMutationParameterOf(ruleContext rule.Context, symbol *ast.Symbol) *ast.Node {
	for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, symbol) {
		switch declaration.Kind {
		case ast.KindParameter:
			return declaration
		case ast.KindBindingElement:
			ancestor := declaration.Parent
			for ancestor != nil && (ancestor.Kind == ast.KindObjectBindingPattern ||
				ancestor.Kind == ast.KindArrayBindingPattern || ancestor.Kind == ast.KindBindingElement) {
				ancestor = ancestor.Parent
			}
			if ancestor != nil && ancestor.Kind == ast.KindParameter {
				return ancestor
			}
		}
	}
	return nil
}

// correctnessNoCallerDataMutationIsCallback says whether a function is a function expression or arrow
// handed straight to a call or `new`. An immediately invoked one counts too: its argument is written
// at the same place, as visible as a callback's. So does a trap of a `Proxy`, which the language calls.
func correctnessNoCallerDataMutationIsCallback(ruleContext rule.Context, function *ast.Node) bool {
	if callerDataMutationIsTrap(ruleContext.Program, ruleContext.TypeChecker, function) {
		return true
	}
	if function.Kind != ast.KindFunctionExpression && function.Kind != ast.KindArrowFunction {
		return false
	}
	outer := function.Parent
	for outer != nil && outer.Kind == ast.KindParenthesizedExpression {
		outer = outer.Parent
	}
	return outer != nil && (outer.Kind == ast.KindCallExpression || outer.Kind == ast.KindNewExpression)
}

// correctnessNoCallerDataMutationIsReassigned says whether anything writes a variable or a parameter after it's
// declared.
func correctnessNoCallerDataMutationIsReassigned(ruleContext rule.Context, symbol *ast.Symbol) bool {
	return len(correctnessNoCallerDataMutationWritesTo(ruleContext, symbol, "")) != 0
}

// callerDataMutationAnyKey is what a write by a key in brackets is kept under, which no property is written as.
const callerDataMutationAnyKey = "[]"

// correctnessNoCallerDataMutationIsPropertyWritten says whether a variable's property is given another value,
// `copy.address = { ...copy.address }` or `Object.assign(copy, { address: { ...copy.address } })`
// (callerDataMutationWrite.gives), after which a copy no longer shares the one it was made with. Where in the
// function that stands isn't asked. For a change in a member that no property names, a table's or a list's, it's
// whether any is given by a key in brackets, `copy[id] = { ...copy[id] }`, and which one isn't asked either.
func correctnessNoCallerDataMutationIsPropertyWritten(
	ruleContext rule.Context,
	symbol *ast.Symbol,
	depth int,
	property string,
) bool {
	if property == "" && depth > 0 {
		return len(correctnessNoCallerDataMutationWritesTo(ruleContext, symbol, callerDataMutationAnyKey)) != 0
	}
	return property != "" && len(correctnessNoCallerDataMutationWritesTo(ruleContext, symbol, property)) != 0
}

// correctnessNoCallerDataMutationWritten is a name that is written, or a name whose property is given a value
// (callerDataMutationWrite.gives). property is empty for the name itself, and callerDataMutationAnyKey for one given by
// a key in brackets.
type correctnessNoCallerDataMutationWritten struct {
	name     string
	property string
}

// correctnessNoCallerDataMutationGiven is one place a variable, or a property of it, is given a value: the mention of
// the variable there, the value, nil where a pattern, a loop's head or `??=` doesn't show it, and the assignment, the
// call or the loop that gives it.
type correctnessNoCallerDataMutationGiven struct {
	name  *ast.Node
	value *ast.Node
	by    *ast.Node
}

// correctnessNoCallerDataMutationWritesTo is every place that writes a variable or a parameter, or that gives property
// of it a value where one is named, in the order they stand. The file's are found in one walk, on the first ask: a
// long function asks about each of its names, and a walk for each would cost its length squared.
func correctnessNoCallerDataMutationWritesTo(
	ruleContext rule.Context,
	symbol *ast.Symbol,
	property string,
) []correctnessNoCallerDataMutationGiven {
	inFile := rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/written-names",
		func() map[correctnessNoCallerDataMutationWritten][]correctnessNoCallerDataMutationGiven {
			names := map[correctnessNoCallerDataMutationWritten][]correctnessNoCallerDataMutationGiven{}
			add := func(name *ast.Node, property string, value *ast.Node, by *ast.Node) {
				written := correctnessNoCallerDataMutationWritten{name.Text(), property}
				names[written] = append(names[written], correctnessNoCallerDataMutationGiven{name, value, by})
			}
			var visit ast.Visitor
			visit = func(node *ast.Node) bool {
				if node.Kind == ast.KindIdentifier && reference.WritesToBinding(node) {
					add(node, "", type_checking.AssignedValue(node), type_checking.WriteOf(node))
				}
				if write, isWritten := callerDataMutationWriteAt(node); isWritten {
					holder := ast.SkipParentheses(write.holder)
					if gifts := write.gives(); holder.Kind == ast.KindIdentifier && len(gifts) != 0 &&
						write.isMade(ruleContext) {
						by := node
						if write.method == nil {
							by = type_checking.WriteOf(node)
						}
						for _, gift := range gifts {
							add(holder, gift.property, gift.value, by)
						}
					}
				}
				return node.ForEachChild(visit)
			}
			ruleContext.SourceFile.AsNode().ForEachChild(visit)
			return names
		})
	// Which variable each write of one spelling is to is asked once for all of them, since many variables may share it.
	variables := rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/written-variables",
		func() map[correctnessNoCallerDataMutationWritten]map[*ast.Symbol][]correctnessNoCallerDataMutationGiven {
			return map[correctnessNoCallerDataMutationWritten]map[*ast.Symbol][]correctnessNoCallerDataMutationGiven{}
		})
	written := correctnessNoCallerDataMutationWritten{symbol.Name(), property}
	givens := inFile[written]
	if len(givens) == 0 {
		return nil
	}
	bySymbol, isKnown := variables[written]
	if !isKnown {
		bySymbol = map[*ast.Symbol][]correctnessNoCallerDataMutationGiven{}
		for _, given := range givens {
			variable := reference.ReadSymbol(ruleContext.TypeChecker, given.name)
			bySymbol[variable] = append(bySymbol[variable], given)
		}
		variables[written] = bySymbol
	}
	return bySymbol[symbol]
}

// correctnessNoCallerDataMutationWritesData says whether a written access lands in data project code
// declares: a property declared in a source file and not a setter, or an element of an array, a tuple,
// a `Record` or its kin, or a type a source file declares.
func correctnessNoCallerDataMutationWritesData(ruleContext rule.Context, target *ast.Node) bool {
	written := target
	for {
		written = ast.SkipParentheses(written)
		if written.Kind != ast.KindNonNullExpression {
			break
		}
		written = written.AsNonNullExpression().Expression
	}
	var key *ast.Node
	var receiver *ast.Node
	switch written.Kind {
	case ast.KindPropertyAccessExpression:
		access := written.AsPropertyAccessExpression()
		key = access.Name()
		receiver = access.Expression
	case ast.KindElementAccessExpression:
		access := written.AsElementAccessExpression()
		key = access.ArgumentExpression
		receiver = access.Expression
	case ast.KindCallExpression:
		// A selected element can itself be a collection. Origin has already checked the
		// default-library array contract and every intervening host/project boundary.
		return len(correctnessNoCallerDataMutationReach(ruleContext, written, 0)) != 0
	default:
		return false
	}
	// Only a name or a literal key names a property. `buffer[offset]` asked about `offset` answers with
	// the variable, which a source file declares, and would make every element write look like data.
	if written.Kind == ast.KindPropertyAccessExpression || ast.IsStringOrNumericLiteralLike(key) {
		if symbol := ruleContext.TypeChecker.GetSymbolAtLocation(key); symbol != nil && len(symbol.Declarations()) > 0 {
			return correctnessNoCallerDataMutationIsDataProperty(ruleContext.TypeChecker, symbol)
		}
	}
	return correctnessNoCallerDataMutationHoldsData(ruleContext, receiver)
}

// correctnessNoCallerDataMutationIsDataProperty says whether a declared property is data of the project's: one a
// source file declares, and no setter, whose code the project wrote to be run that way. One that the project adds to a
// library's own interface isn't:
//
//	declare global { namespace Express { interface Request { user?: UserType } } }
//
// The object is the library's, and the library knows nothing of `user`. It's there for the project to pass something
// along in, `request.user = user`, and nobody else has it to lose.
func correctnessNoCallerDataMutationIsDataProperty(typeChecker *checker.Checker, property *ast.Symbol) bool {
	return property.Flags()&ast.SymbolFlagsSetAccessor == 0 && rule.IsDeclaredInASourceFile(property) &&
		!slices.ContainsFunc(property.Declarations(), func(declaration *ast.Node) bool {
			owner := declaration.Parent
			return owner != nil && owner.Kind == ast.KindInterfaceDeclaration &&
				rule.IsDeclaredInADeclarationFile(typeChecker.GetSymbolAtLocation(owner.Name()))
		})
}

// correctnessNoCallerDataMutationHoldsData says whether what is written in a receiver with no declared property for it
// is data. The receiver's type decides, and only for a receiver that is itself the caller's data: the parameter, or a
// property of it that passes correctnessNoCallerDataMutationWritesData. `element.dataset['x']` is a Record the host
// declares.
func correctnessNoCallerDataMutationHoldsData(ruleContext rule.Context, receiver *ast.Node) bool {
	owner := receiver
	for {
		owner = ast.SkipParentheses(owner)
		if owner.Kind != ast.KindNonNullExpression {
			break
		}
		owner = owner.AsNonNullExpression().Expression
	}
	if owner.Kind == ast.KindCallExpression || owner.Kind == ast.KindArrayLiteralExpression {
		// The way back from a list may come to a property that is asked about here in its turn. A list made of itself,
		// `rows = [...first, ...rows][0].rows`, would ask without end.
		underWay := rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/holders-under-way",
			func() map[*ast.Node]bool { return map[*ast.Node]bool{} })
		if underWay[owner] {
			return false
		}
		underWay[owner] = true
		defer delete(underWay, owner)
		if len(correctnessNoCallerDataMutationReach(ruleContext, owner, 1)) == 0 {
			return false
		}
	} else if owner.Kind != ast.KindIdentifier && !correctnessNoCallerDataMutationWritesData(ruleContext, owner) {
		return false
	}
	return correctnessNoCallerDataMutationIsDataHolder(ruleContext, ruleContext.TypeChecker.GetTypeAtLocation(receiver))
}

// correctnessNoCallerDataMutationIsDataHolder says whether a member that a type declares no property for is data by the
// type alone: one of an array or a tuple, of a `Record` or its kin, or of a type a source file declares.
func correctnessNoCallerDataMutationIsDataHolder(ruleContext rule.Context, given *checker.Type) bool {
	if given == nil {
		return false
	}
	holder := checker.CheckerGetApparentType(ruleContext.TypeChecker, given)
	if checker.CheckerIsArrayOrTupleType(ruleContext.TypeChecker, holder) {
		return true
	}
	if alias := checker.AliasOfType(holder); alias != nil && alias.Symbol() != nil &&
		correctnessNoCallerDataMutationDataShapes[alias.Symbol().Name()] &&
		rule.IsSymbolFromDefaultLibrary(ruleContext.Program, alias.Symbol()) {
		return true
	}
	return rule.IsDeclaredInASourceFile(checker.SymbolOfType(holder))
}

// correctnessNoCallerDataMutationIsWriter says whether a method name resolves to one of writers, the default library's
// own by the interface or the namespace that declares them, with every declaration there.
func correctnessNoCallerDataMutationIsWriter(
	ruleContext rule.Context,
	name *ast.Node,
	writers map[string]map[string]bool,
) bool {
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(name)
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		owner := declaration.Parent
		if owner != nil && owner.Kind == ast.KindModuleBlock {
			owner = owner.Parent
		}
		if owner == nil || owner.Name() == nil ||
			owner.Kind != ast.KindInterfaceDeclaration && owner.Kind != ast.KindModuleDeclaration {
			return false
		}
		if !writers[owner.Name().Text()][name.Text()] {
			return false
		}
		file := ast.GetSourceFileOfNode(declaration)
		if file == nil || !rule.IsSourceFileDefaultLibrary(ruleContext.Program, file) {
			return false
		}
	}
	return true
}

// correctnessNoCallerDataMutationProcessStateOf says whether a parameter is declared as process state:
// its own annotation names ProcessStateType, directly or through one non-generic alias whose body does
// (type_checking.ContractMarkers.Annotates). The marker is read from the parameter's annotation as
// written, since the checker's type has erased it. Exact on purpose, so a union, a mapped or wrapped
// type, an array and a subtype each fail it, and a name destructured from a parameter is no parameter
// the marker is written on.
//
// It answers with the note key the exemption is counted under: the marked annotation, or the alias it
// was declared through, and the file declaring it, so --coverage can say which type exempted how many
// writes.
func correctnessNoCallerDataMutationProcessStateOf(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	parameter *ast.Symbol,
) (string, bool) {
	declaration := parameter.ValueDeclaration()
	if declaration == nil || declaration.Kind != ast.KindParameter {
		return "", false
	}
	marked, through := markers.Annotates(declaration.Type(), type_checking.ProcessStateMarker)
	if !marked {
		return "", false
	}
	if through != nil {
		return through.Name().Text() + " in " + ast.GetSourceFileOfNode(through).FileName().AsString(), true
	}
	// The parameter is one of the function judged, so its annotation is written in the judged file.
	annotated := ruleContext.SourceFile.Text()[declaration.Type().Pos():declaration.Type().End()]
	return text.TrimWhitespace(annotated) + " in " + ruleContext.SourceFile.FileName().AsString(), true
}

// correctnessNoCallerDataMutationInstalledAccessorOf says whether a property is assigned through an
// accessor its decorator installs: one of the property's declarations carries a decorator that resolves,
// through any import alias, to a function declaration whose return type is marked InstallsAccessorType,
// read from the annotation as written.
//
// It answers with the note key the exemption is counted under: the decorator's name and the file
// declaring it.
func correctnessNoCallerDataMutationInstalledAccessorOf(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	property *ast.Symbol,
) (string, bool) {
	typeChecker := ruleContext.TypeChecker
	for _, declaration := range property.Declarations() {
		if declaration.Kind != ast.KindPropertyDeclaration || declaration.Modifiers() == nil {
			continue
		}
		for _, modifier := range declaration.Modifiers().Nodes {
			if modifier.Kind != ast.KindDecorator {
				continue
			}
			decorator := ast.SkipParentheses(modifier.AsDecorator().Expression)
			if decorator.Kind == ast.KindCallExpression {
				decorator = ast.SkipParentheses(decorator.AsCallExpression().Expression)
			}
			if decorator.Kind == ast.KindPropertyAccessExpression {
				decorator = decorator.AsPropertyAccessExpression().Name()
			}
			if decorator.Kind != ast.KindIdentifier {
				continue
			}
			symbol := typeChecker.GetSymbolAtLocation(decorator)
			if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
				symbol = checker.SkipAlias(symbol, typeChecker)
			}
			if symbol == nil {
				continue
			}
			for _, function := range symbol.Declarations() {
				if function.Kind != ast.KindFunctionDeclaration {
					continue
				}
				if marked, _ := markers.Annotates(function.Type(), type_checking.InstallsAccessorMarker); marked {
					return symbol.Name() + " in " + ast.GetSourceFileOfNode(function).FileName().AsString(), true
				}
			}
		}
	}
	return "", false
}

// correctnessNoCallerDataMutationOutParameterOf says whether a parameter is an out-parameter by
// contract: its function, or a method its method overrides or implements, declares the parameter at its
// position one, annotating the parameter there MutatedType, directly or through one non-generic alias
// whose body is (type_checking.ContractMarkers.Annotates), read from the annotation as written.
//
// It answers with the note key the exemption is counted under, the contract's method or function and
// parameter and the file declaring them, so --coverage can say which contract excused how many writes.
func correctnessNoCallerDataMutationOutParameterOf(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	parameter *ast.Symbol,
) (string, bool) {
	declaration := correctnessNoCallerDataMutationParameterOf(ruleContext, parameter)
	if declaration == nil || declaration.Parent == nil {
		return "", false
	}
	function := declaration.Parent
	// The declarations that can make the parameter an out-parameter. Any function speaks for its own
	// parameters, however it's written, and only a method overrides another.
	contracts := []*ast.Node{function}
	if function.Kind == ast.KindMethodDeclaration {
		contracts = append(contracts, type_checking.OverriddenMethods(ruleContext.TypeChecker, function)...)
	}
	position := slices.Index(function.Parameters(), declaration)
	for _, contract := range contracts {
		parameters := contract.Parameters()
		if position < 0 || position >= len(parameters) {
			continue
		}
		if marked, _ := markers.Annotates(parameters[position].Type(), type_checking.MutatedMarker); marked {
			file := ast.GetSourceFileOfNode(contract)
			named := rule.TokenSpelling(parameters[position].Name())
			return correctnessNoCallerDataMutationContractKey(contract, named, file), true
		}
	}
	return "", false
}

// correctnessNoCallerDataMutationContractKey is the note key an out-parameter's exemption is counted
// under: the contract's class or interface, its method or function, the parameter as named there, and
// the file declaring it. Each name is as it's written, since a method's may stand in brackets,
// `[Symbol.dispose]`, and has no text of its own then.
func correctnessNoCallerDataMutationContractKey(contract *ast.Node, parameter string, file *ast.SourceFile) string {
	// `export default function(into)` declares no name, and is counted under the name it is imported
	// by. So is a callback written in place, which has none at all.
	owner, name := "", "default"
	// An arrow and a function expression go by the name of the variable or the property that holds them, and
	// a constructor by its class's.
	holder := ast.WalkUpParenthesizedExpressions(contract.Parent)
	isNamedByHolder := ast.IsFunctionExpressionOrArrowFunction(contract) || contract.Kind == ast.KindConstructor
	switch {
	case isNamedByHolder && holder.Name() != nil:
		name = rule.TokenSpelling(holder.Name())
	case contract.Name() != nil:
		name = rule.TokenSpelling(contract.Name())
		if holder.Name() != nil {
			owner = rule.TokenSpelling(holder.Name()) + "."
		}
	}
	return owner + name + "(" + parameter + ") in " + file.FileName().AsString()
}
