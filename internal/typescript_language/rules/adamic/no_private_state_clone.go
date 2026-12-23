package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/typescript/no-private-state-clone.json`.
var (
	privateStateCloneText = policy.MessageOf("adamic/no-private-state-clone", "privateStateClone")
	privateStateQueueText = policy.MessageOf("adamic/no-private-state-clone", "privateStateQueue")
)

// privateStateSinkKind is how a sink takes the value it clones, which says which argument holds it.
type privateStateSinkKind int

const (
	// privateStateSinkFirst clones its first argument: structuredClone, postMessage, IndexedDB's put and add.
	privateStateSinkFirst privateStateSinkKind = iota

	// privateStateSinkStorage clones a Durable Object put's value: its second argument after a key, or the record
	// of entries that is its first.
	privateStateSinkStorage

	// privateStateSinkQueueSend clones a Queue send's body, its first argument, unless its options, the second,
	// name a JSON or text content type.
	privateStateSinkQueueSend

	// privateStateSinkQueueBatch clones each body of a Queue sendBatch's messages, unless that message names a JSON or
	// text content type.
	privateStateSinkQueueBatch
)

// privateStateLibrarySinks are the default library's structured clones, by the name privateStateLibraryCallee gives
// a callee: a global function's own name, or a member's after its interface's.
var privateStateLibrarySinks = map[string]privateStateSinkKind{
	"structuredClone": privateStateSinkFirst,
	"WindowOrWorkerGlobalScope.structuredClone": privateStateSinkFirst,
	"postMessage":                  privateStateSinkFirst,
	"Worker.postMessage":           privateStateSinkFirst,
	"MessagePort.postMessage":      privateStateSinkFirst,
	"BroadcastChannel.postMessage": privateStateSinkFirst,
	"Window.postMessage":           privateStateSinkFirst,
	"IDBObjectStore.put":           privateStateSinkFirst,
	"IDBObjectStore.add":           privateStateSinkFirst,
}

// privateStatePackageSinks are the installed packages' structured clones, by package and then by the name
// rule.PackageDeclarationOf gives the call's resolved declaration.
var privateStatePackageSinks = map[string]map[string]privateStateSinkKind{
	"@cloudflare/workers-types": {
		"structuredClone":                          privateStateSinkFirst,
		"ServiceWorkerGlobalScope.structuredClone": privateStateSinkFirst,
		"MessagePort.postMessage":                  privateStateSinkFirst,
		"DurableObjectStorage.put":                 privateStateSinkStorage,
		"DurableObjectTransaction.put":             privateStateSinkStorage,
		"Queue.send":                               privateStateSinkQueueSend,
		"Queue.sendBatch":                          privateStateSinkQueueBatch,
	},
	"@types/node": {
		"global.structuredClone":       privateStateSinkFirst,
		"Worker.postMessage":           privateStateSinkFirst,
		"MessagePort.postMessage":      privateStateSinkFirst,
		"BroadcastChannel.postMessage": privateStateSinkFirst,
	},
}

// privateStateSinkNames are the names a sink's callee is written with. Only a call whose callee is written with one
// reaches the checker, since every call in the file comes through the listener and resolving each costs more than the
// rest of the rule.
var privateStateSinkNames = []string{"structuredClone", "postMessage", "put", "add", "send", "sendBatch"}

/*
 * NoPrivateStateClone reports a value whose type holds an instance of a class with ECMAScript private fields, where
 * the value reaches a structured clone (the time-classes design, #vyyq335, "Cohere rules", child 5).
 *
 *     invalid: structuredClone(instant)                         an Instant keeps its moment in `#nanoseconds`
 *     invalid: port.postMessage({ startedAt: instant })         nested in an object
 *     invalid: this.storage.put('expiry', [instant])            in an array
 *     invalid: queue.send({ at: instant })                      a v8 body by default
 *     valid:   structuredClone(instant.toJSON())                its text
 *     valid:   queue.send({ at: instant }, { contentType: 'json' })
 *     valid:   structuredClone(new Date())                      lib's Date, Map and Error clone whole
 *
 * # Why it exists
 *
 * A structured clone keeps an object's own enumerable properties and nothing else. A class keeping its state in
 * private fields, `#nanoseconds`, loses all of it: an Instant arrives as `{}`, with no error at the clone or where the
 * copy is read. So every boundary a time value crosses is text through its schema, or this rule refuses it. The rule is
 * general, guarding every class with private state, not only time's.
 *
 * # The sinks
 *
 * Each is resolved by its declaration, never by the name written at the call:
 *
 *   - The default library's own, by the callee's symbol (privateStateLibraryCallee): the global `structuredClone` and
 *     `WindowOrWorkerGlobalScope.structuredClone`; `postMessage` on Worker, MessagePort, BroadcastChannel and Window,
 *     and the global `postMessage` a window or a worker's scope declares; IndexedDB's `IDBObjectStore` `put` and
 *     `add`. A program's own function named `structuredClone`, or its class with a `put`, is none of them.
 *   - An installed package's, by the call's resolved declaration (rule.PackageDeclarationOf): from
 *     @cloudflare/workers-types, its global `structuredClone`, MessagePort's `postMessage`, DurableObjectStorage's
 *     `put` and a transaction's, and a Queue's `send` and `sendBatch`; from @types/node, its global `structuredClone`
 *     and worker_threads' Worker, MessagePort and BroadcastChannel `postMessage`.
 *
 * A package whose types don't resolve in a program leaves its sinks unrecognized, and they are not reported: the rule
 * fails open there.
 *
 * A Durable Object `put` clones its value, the argument after a string key, or each value of the record of entries
 * that is its first. A Queue's body is a v8 structured clone by default, so `send` is reported unless its options name
 * `contentType: 'json'` or `'text'`, and `sendBatch` unless each message does. The content type is read from the
 * options' type, so only a literal `'json'` or `'text'` counts: options typed `QueueSendOptions`, or a content type
 * held in a `string`, can't be read, and are reported.
 *
 * # What "holds" means
 *
 * The class instance at any depth of the value's type (privateStateWalk): the type itself, a property, an index
 * signature's value, an array or tuple element, a union or intersection member, a type parameter's constraint, a Map or
 * Set's type arguments, and a promise's value. Methods and accessors are not walked, since a clone copies neither, and
 * neither is a function's type, which a clone refuses outright. A default library's interface or class is walked
 * through its type arguments alone, never its properties: lib can name a program's class only through a type
 * argument, an array's element, a Map's key and value, a promise's value, and a platform value such as a Date is
 * cloned as the platform defines, so a property the program adds to it by merging never travels. A mapped type lib
 * declares, a Record or a Partial, is the program's own shape, and is walked like any other. The walk stops at
 * privateStateWalkDepth and at a type it is already inside, and keeps its answer per type for the file.
 *
 * A class with private fields is one whose instance type has a property declared as a `#` field, its own or one it
 * inherits, so a subclass of such a class holds one. A field that is an auto-accessor, `accessor #at`, holds state and
 * counts. A class whose `#` members are methods or accessors alone has no private state to lose and isn't covered. A
 * package's declaration file writes one `#private` field for a class with any private member, which can't say which
 * kind, so such a class counts. TypeScript's `private` keyword is a public property at run time, and a clone keeps it.
 *
 * # What it can't judge
 *
 * A value typed `any` or `unknown`, or a type parameter with no constraint, holds nothing the rule can see, so it is
 * left alone. The same is true past privateStateWalkDepth.
 *
 * # No fix
 *
 * The way out is a choice: write the value as its schema's text before the clone, the class's `toJSON()` output or
 * `Json.encode`, and read it back through the schema; for a queue, send with `contentType: 'json'`.
 */
var NoPrivateStateClone = rule.Rule[rule.NoOptions]{
	Name: "adamic/no-private-state-clone",
	// The checker resolves each callee and types each value. The compiler options' `lib` with the library read answer
	// whether a declaration is lib's, and the module resolution whether it is an installed package's.
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	TypeReach:        rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
			return nil
		}
		walk := privateStateWalk{
			typeChecker: ruleContext.TypeChecker,
			program:     ruleContext.Program,
			answers:     map[*checker.Type]string{},
			inside:      map[*checker.Type]bool{},
		}
		return rule.Listeners{
			ast.KindCallExpression: func(node *ast.Node) {
				sink, kind, found := privateStateSink(ruleContext.TypeChecker, ruleContext.Program, node)
				if !found {
					return
				}
				arguments := node.Arguments()
				value := privateStateArgument(arguments, 0)
				if value == nil {
					return
				}
				text := privateStateCloneText
				var className string
				switch kind {
				case privateStateSinkFirst:
					className = walk.heldClassAt(value)
				case privateStateSinkStorage:
					// A string first is the key, and the value follows it. Anything else is the record of entries.
					if privateStateIsStringLike(ruleContext.TypeChecker.GetTypeAtLocation(value)) {
						value = privateStateArgument(arguments, 1)
					}
					if value != nil {
						className = walk.heldClassAt(value)
					}
				case privateStateSinkQueueSend:
					text = privateStateQueueText
					options := privateStateArgument(arguments, 1)
					if options == nil ||
						!walk.namesTextContentType(ruleContext.TypeChecker.GetTypeAtLocation(options)) {
						className = walk.heldClassAt(value)
					}
				case privateStateSinkQueueBatch:
					text = privateStateQueueText
					className = walk.heldClassInBatch(ruleContext.TypeChecker.GetTypeAtLocation(value))
				}
				if className != "" {
					ruleContext.ReportNode(value, rule.Message{
						Id:          text.Id,
						Description: text.Render(map[string]string{"class": className, "sink": sink}),
					})
				}
			},
		}
	},
}

// privateStateSink names the structured clone call is, with how it takes its value, and false for any other call.
// The default library's sinks are asked first, by the callee's symbol, then the installed packages', by the resolved
// signature's declaration.
func privateStateSink(
	typeChecker *checker.Checker,
	program rule.Program,
	call *ast.Node,
) (string, privateStateSinkKind, bool) {
	name := privateStateCalleeName(call.Expression())
	if name == nil || !slices.Contains(privateStateSinkNames, name.Text()) {
		return "", 0, false
	}
	if libraryName := privateStateLibraryCallee(typeChecker, program, name); libraryName != "" {
		if kind, isSink := privateStateLibrarySinks[libraryName]; isSink {
			return libraryName, kind, true
		}
	}
	declared, found := rule.PackageDeclarationOf(program, typeChecker.GetResolvedSignature(call))
	if !found {
		return "", 0, false
	}
	kind, isSink := privateStatePackageSinks[declared.Package][declared.Name]
	return declared.Name, kind, isSink
}

// privateStateCalleeName is the name a callee is written with, an identifier or a property access's name,
// `structuredClone` in `globalThis.structuredClone` too, and nil for any other callee. A key in brackets written as
// text is a name too.
func privateStateCalleeName(written *ast.Node) *ast.Node {
	callee := ast.SkipParentheses(written)
	var name *ast.Node
	switch callee.Kind {
	case ast.KindIdentifier:
		name = callee
	case ast.KindPropertyAccessExpression:
		name = callee.Name()
	case ast.KindElementAccessExpression:
		name = callee.AsElementAccessExpression().ArgumentExpression
	default:
		return nil
	}
	switch name.Kind {
	case ast.KindIdentifier, ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		return name
	}
	return nil
}

// privateStateLibraryCallee names the default library's function or member a callee's name resolves to, a global
// function by its own name and a member after its interface's, `MessagePort.postMessage`, and "" for a symbol with no
// declaration in a default library. A symbol merged from lib and a package, as a global `structuredClone` is in a
// program loading lib's dom beside @types/node, is lib's, whichever overload the call resolves to.
func privateStateLibraryCallee(typeChecker *checker.Checker, program rule.Program, name *ast.Node) string {
	symbol := typeChecker.GetSymbolAtLocation(name)
	if symbol == nil || !rule.IsSymbolFromDefaultLibrary(program, symbol) {
		return ""
	}
	if symbol.Parent() == nil {
		return symbol.Name()
	}
	return symbol.Parent().Name() + "." + symbol.Name()
}

// privateStateArgument is the call's argument at index, and nil past its end or at a spread, whose elements the rule
// does not place.
func privateStateArgument(arguments []*ast.Node, index int) *ast.Node {
	if index >= len(arguments) || arguments[index].Kind == ast.KindSpreadElement {
		return nil
	}
	return arguments[index]
}

// privateStateIsStringLike is whether a Durable Object put's first argument is its key, a string, rather than its
// record of entries.
func privateStateIsStringLike(valueType *checker.Type) bool {
	return valueType != nil && valueType.Flags()&checker.TypeFlagsStringLike != 0
}
