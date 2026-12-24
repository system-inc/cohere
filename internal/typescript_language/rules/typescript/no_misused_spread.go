package typescript

import (
	"fmt"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// NoMisusedSpreadOptions is the rule's option surface, matching upstream's schema.
//
// One key, `allow`, carrying the same heterogeneous array of strings and specifier objects that
// prefer-promise-reject-errors takes, which is why the decoder is hand-written and shares that
// rule's wire type. An empty allow list is the default and is also the correct zero value, so a rule
// handed nil options behaves correctly without any fallback.
type NoMisusedSpreadOptions struct {
	Allow       []type_checking.TypeOrValueSpecifier
	AllowInline []string
}

// noMisusedSpreadHeadersDescription answers for a Headers and for what fetch takes as headers, which may be one, a list
// of pairs or a plain record. A new Headers takes each of them.
const noMisusedSpreadHeadersDescription = "This may be a `Headers`, and a spread copies none of its entries. Make a " +
	"`new Headers(...)` from it, which takes a record and a list of pairs too, and set what you add on that."

// NoMisusedSpread flags a spread whose argument is a value that spreading silently mishandles.
//
//	valid:   const a = [...[1, 2]]
//	valid:   const a = { ...{ x: 1 } }
//	valid:   declare const m: Map<string, number>; const a = Object.fromEntries(m)
//	valid:   const a = [...'string']  (upstream reports this; cohere does not, see below)
//	invalid: declare const m: Map<string, number>; const a = { ...m }
//	invalid: declare const p: Promise<{ a: 1 }>; const a = { ...p }
//	invalid: declare const arr: number[]; const a = { ...arr }
//
// Every finding here is a case where the language does something defensible and almost never what
// the author meant. Spreading a Map into an object produces `{}`, because a Map's entries live in
// internal slots rather than in own properties. Spreading an array into an object produces
// `{0: ..., 1: ...}`. Spreading a Promise produces its own properties, which are none. Spreading a
// class instance drops the prototype, so every method disappears.
//
// # The string branch upstream has and this rule does not
//
// Upstream also reports a string spread into an array or a call (`noStringSpread`), because spread
// yields Unicode code points and so splits a family emoji or a combining sequence that a reader
// sees as one glyph, and it asks for `Intl.Segmenter`. Cohere drops that branch on purpose, by
// Kirk's ruling of 2026-10-01. Whether a string should be walked by code point or by grapheme is
// intent the rule cannot see, and spread is the correct code-point iteration (it is what
// `.split("")`, which the upstream message lumps it with, gets wrong). Every string spread ahra
// had wanted code points on purpose, and upstream's only repair, `Array.from(text)`, is the same
// iteration under another name, which launders the finding rather than fixing anything. A finding
// whose fix is a synonym is a false positive. That arm was the rule's only interest in a spread
// element, so the rule now listens to object spreads and JSX spread attributes alone, and the
// divergence is recorded in no_misused_spread.md and as gate-side entries in the differential's
// acknowledged list.
//
// # The object cascade
//
// A spread in an object, or a JSX attribute, which is the same operation with different syntax, is
// wrong in eight ways, and the order they are asked in is the rule rather than an implementation
// detail. The cascade is: promise, function without properties, Map, array, iterable, class
// instance, class declaration. Each arm returns, so the first match wins and nothing reports twice.
//
// The ordering is load-bearing in both directions. A Map is iterable, so asking `isIterable` first
// would report every Map with the iterable message and lose the `Object.fromEntries` suggestion
// entirely. An array is iterable too, and a class instance may be. Reversing any adjacent pair
// changes which message a real input gets, and the corpus pins several of those pairs directly.
//
// # The iterable arm's string exclusion
//
// `isIterable` excludes strings, and upstream says why at the line: TypeScript already errors on
// spreading a string into an object, so reporting it here would double up on a diagnostic the
// compiler gives. Upstream's array-and-call arm did not share the exclusion, but that arm is gone
// here (see above), so a string is now silent everywhere this rule looks.
//
// # A library's own objects
//
// The default library declares Request, URL and most of the platform's objects as an interface beside a
// `declare var` with a `new`, so each is an instance to this rule by its declaration. Three kinds of copy of one are
// where cohere is quiet and upstream reports, since nothing is lost that the author missed:
//
//   - one that keeps its members on the object itself (noMisusedSpreadKeepsItsMembers);
//   - a type whose iterator is optional, as `Partial<CSSStyleDeclaration>` is, which describes options;
//   - an Error in a literal that writes `name` and `message` too, and an AggregateError in one that also writes
//     `errors` (noMisusedSpreadIsErrorCopiedByHand).
//
// The rest are told what a spread leaves out and what to write in its place, by the type's name
// (noMisusedSpreadInstanceMessage).
//
// # Where a finding points
//
// At the whole spread element, including the three dots, rather than at its argument. That is what
// makes `[...str]` report `...str` and not `str`. Upstream's recorded columns pin it and the
// fixtures assert the span rather than only the id.
//
// # The two suggestions
//
// A Promise gets `addAwait`, which is precedence-sensitive: `...promise` becomes `...await promise`,
// while `...(promise || {})` becomes `...(await (promise || {}))` because `await` binds tighter than
// `||` and inserting the keyword alone would change what is awaited. The shelf already answers the
// precedence question through `IsHigherPrecedenceThanAwait`, so this is a two-branch decision rather
// than a port of upstream's general fixer.
//
// A Map gets `replaceMapSpreadInObject`, which rewrites the spread into `Object.fromEntries(...)`.
// It has two forms and the difference is real: when the spread is the object's only property, the
// whole object literal is replaced, so `{ ...map }` becomes `Object.fromEntries(map)` rather than
// `{ ...Object.fromEntries(map) }`, which would still be wrong. With any sibling property, only the
// spread's argument is wrapped.
//
// Both are suggestions rather than fixes, and upstream declares no `fixable` at all. That is right:
// awaiting a value changes when the surrounding code runs, and rewriting a Map spread changes the
// shape of the result. Neither is a repair the fix pass may apply unattended.
//
// # What upstream's general fixer does that this does not, and why the corpus permits it
//
// Upstream builds the Map suggestion through `getWrappingFixer`, a 276-line general utility that
// re-prints the inner node, parenthesizes it when its precedence is weak, parenthesizes the result
// when the parent's precedence is weak, and inserts a leading semicolon when the previous statement
// lacks one. Only the first of those three can fire here, because the node being replaced is always
// an object literal or a JSX attribute value, neither of which is a weak-precedence parent and
// neither of which can begin a statement that needs a guarding semicolon.
//
// So the narrow version is written directly and the reason is recorded rather than left implicit. It
// reproduces all 21 of upstream's recorded suggestion outputs, including the two that exercise the
// precedence branch: `{ ...(map) }` loses the redundant parentheses because the inner node is read
// through `SkipParentheses`, and `{ ...(map, map) }` keeps them because a comma expression has weak
// precedence and would otherwise change meaning.
var NoMisusedSpread = rule.Rule[NoMisusedSpreadOptions]{
	Name: "@typescript-eslint/no-misused-spread",

	// Every arm asks the checker what the spread argument is. None of it is answerable from syntax.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,

	// Compiler options and the default library, through type_checking's builtin and specifier helpers, and whether
	// a declaration's file is a package's (noMisusedSpreadIsOwnSource).
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,

	Run: func(ruleContext rule.Context, options rule.Given[NoMisusedSpreadOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil {
			return nil
		}

		settings, _ := options.Read()

		allowed := func(subjectType *checker.Type) bool {
			return type_checking.TypeMatchesSomeSpecifier(
				subjectType,
				settings.Allow,
				settings.AllowInline,
				ruleContext.Program,
			)
		}

		// checkObjectSpread is the cascade. Every arm returns, so the first match wins.
		checkObjectSpread := func(spread *ast.Node, argument *ast.Node) {
			argumentType := type_checking.GetConstrainedTypeAtLocation(ruleContext.TypeChecker, argument)
			if argumentType == nil || allowed(argumentType) {
				return
			}

			if noMisusedSpreadIsTypeRecurser(argumentType, func(subjectType *checker.Type) bool {
				return type_checking.IsPromiseLike(ruleContext.Program, ruleContext.TypeChecker, subjectType)
			}) {
				ruleContext.ReportNodeWithSuggestions(spread, buildNoPromiseSpreadInObjectMessage(),
					noMisusedSpreadAwaitSuggestion(ruleContext, argument))
				return
			}

			if noMisusedSpreadIsFunctionWithoutProperties(ruleContext.TypeChecker, argumentType) {
				ruleContext.ReportNode(spread, buildNoFunctionSpreadInObjectMessage())
				return
			}

			if noMisusedSpreadIsMap(ruleContext, argumentType) {
				ruleContext.ReportNodeWithSuggestions(spread, buildNoMapSpreadInObjectMessage(),
					noMisusedSpreadMapSuggestions(ruleContext, spread, argument, argumentType)...)
				return
			}

			if noMisusedSpreadIsArray(ruleContext.TypeChecker, argumentType) {
				message := buildNoArraySpreadInObjectMessage()
				if noMisusedSpreadHoldsHeaders(ruleContext, argumentType) {
					message.Description = noMisusedSpreadHeadersDescription
				}
				ruleContext.ReportNode(spread, message)
				return
			}

			// The string exclusion is upstream's and it is not an optimisation: TypeScript already
			// errors on spreading a string into an object, so reporting here would double a
			// diagnostic the compiler already gives.
			if noMisusedSpreadIsIterable(ruleContext.TypeChecker, argumentType) &&
				!noMisusedSpreadIsString(argumentType) {
				message := buildNoIterableSpreadInObjectMessage()
				if noMisusedSpreadHoldsHeaders(ruleContext, argumentType) {
					message.Description = noMisusedSpreadHeadersDescription
				}
				ruleContext.ReportNode(spread, message)
				return
			}

			// An instance whose copy is complete is not reported, and is not handed on either: an
			// instance's symbol has the class as its value declaration, so the declaration arm below
			// would otherwise report it under the wrong message. See noMisusedSpreadCopiesCompletely.
			if noMisusedSpreadIsTypeRecurser(argumentType, func(part *checker.Type) bool {
				return noMisusedSpreadLosesMembers(ruleContext, spread, part)
			}) {
				ruleContext.ReportNode(spread, noMisusedSpreadInstanceMessage(ruleContext, spread, argumentType))
				return
			}

			if noMisusedSpreadIsTypeRecurser(argumentType, func(part *checker.Type) bool {
				return !noMisusedSpreadIsClassInstance(ruleContext.TypeChecker, part) &&
					noMisusedSpreadIsClassDeclaration(part)
			}) {
				ruleContext.ReportNode(spread, buildNoClassDeclarationSpreadInObjectMessage())
			}
		}

		return rule.Listeners{
			// Upstream writes four selectors; two of them (`ArrayExpression > SpreadElement` and
			// `CallExpression > SpreadElement`) fed only the string branch dropped above, so a
			// KindSpreadElement has no listener here. The remaining two are the object spread and
			// the JSX spread attribute. Our parser gives an object spread its own kind, a
			// KindSpreadAssignment, which is why there is no `if parent is ObjectExpression`.
			ast.KindSpreadAssignment: func(node *ast.Node) {
				argument := node.AsSpreadAssignment().Expression
				if argument == nil {
					return
				}
				checkObjectSpread(node, argument)
			},

			ast.KindJsxSpreadAttribute: func(node *ast.Node) {
				argument := node.AsJsxSpreadAttribute().Expression
				if argument == nil {
					return
				}
				checkObjectSpread(node, argument)
			},
		}
	},
}

// noMisusedSpreadIsTypeRecurser answers upstream's helper of the same name: does any constituent of
// a union or an intersection satisfy the predicate.
//
// Every type question in this rule goes through it, so a `Map<string, number> | number[]` is judged
// by whichever arm its first matching constituent belongs to rather than being declined for not
// being uniformly one thing.
func noMisusedSpreadIsTypeRecurser(subjectType *checker.Type, predicate func(*checker.Type) bool) bool {
	if type_checking.IsUnionType(subjectType) || type_checking.IsIntersectionType(subjectType) {
		for _, part := range subjectType.Types() {
			if noMisusedSpreadIsTypeRecurser(part, predicate) {
				return true
			}
		}
		return false
	}
	return predicate(subjectType)
}

func noMisusedSpreadIsString(subjectType *checker.Type) bool {
	return noMisusedSpreadIsTypeRecurser(subjectType, func(part *checker.Type) bool {
		return type_checking.IsTypeFlagSet(part, checker.TypeFlagsStringLike)
	})
}

func noMisusedSpreadIsArray(typeChecker *checker.Checker, subjectType *checker.Type) bool {
	return noMisusedSpreadIsTypeRecurser(subjectType, func(part *checker.Type) bool {
		return checker.CheckerIsArrayType(typeChecker, part) || checker.IsTupleType(part)
	})
}

// noMisusedSpreadIsFunctionWithoutProperties is the arm that spares a callable carrying data.
//
// The property count is what makes it narrow: a plain function spread into an object contributes
// nothing, which is almost certainly a forgotten call, while a function with properties attached is
// a namespace object and spreading it is meaningful. Upstream reports only the former.
func noMisusedSpreadIsFunctionWithoutProperties(typeChecker *checker.Checker, subjectType *checker.Type) bool {
	return noMisusedSpreadIsTypeRecurser(subjectType, func(part *checker.Type) bool {
		return len(type_checking.GetCallSignatures(typeChecker, part)) > 0 &&
			len(checker.CheckerGetPropertiesOfType(typeChecker, part)) == 0
	})
}

// noMisusedSpreadIsIterable is whether a value of the type can be iterated. One whose iterator is optional is a set of
// options for something that can be, `Partial<CSSStyleDeclaration>` say, and spreading it is how it is used.
func noMisusedSpreadIsIterable(typeChecker *checker.Checker, subjectType *checker.Type) bool {
	return noMisusedSpreadIsTypeRecurser(subjectType, func(part *checker.Type) bool {
		iterator := type_checking.GetWellKnownSymbolPropertyOfType(part, "iterator", typeChecker)
		return iterator != nil && iterator.Flags()&ast.SymbolFlagsOptional == 0
	})
}

func noMisusedSpreadIsMap(ruleContext rule.Context, subjectType *checker.Type) bool {
	return noMisusedSpreadIsTypeRecurser(subjectType, func(part *checker.Type) bool {
		return type_checking.IsBuiltinSymbolLike(
			ruleContext.Program,
			ruleContext.TypeChecker,
			part,
			"Map",
			"ReadonlyMap",
			"WeakMap",
		)
	})
}

// noMisusedSpreadIsClassInstance separates an instance from the class itself.
//
// The two tests are opposite ends of the same question and both are needed. A type with its own
// construct signature is the class, not an instance, so it is declined here and picked up by the
// class-declaration arm below. A type whose symbol resolves, at one of its declarations, to
// something with a construct signature is an instance of that class.
func noMisusedSpreadIsClassInstance(typeChecker *checker.Checker, subjectType *checker.Type) bool {
	return noMisusedSpreadIsTypeRecurser(subjectType, func(part *checker.Type) bool {
		if len(type_checking.GetConstructSignatures(typeChecker, part)) > 0 {
			return false
		}

		symbol := checker.SymbolOfType(part)
		if symbol == nil {
			return false
		}

		// Every declaration is asked, matching upstream's `some` over `getDeclarations()`, and the
		// loop is inert here rather than load-bearing. Restricting it to the first declaration
		// survives the whole suite, and that verdict is correct.
		//
		// The reason is that `GetTypeOfSymbolAtLocation` resolves the merged symbol's type at
		// whichever declaration it is handed, so every entry answers the same question. Probed
		// directly over three merged shapes, printing the construct-signature count per declaration:
		//
		//	interface A {} then class A {}                [0] interface: 1   [1] class: 1
		//	class A {} then interface A {}                [0] class: 1       [1] interface: 1
		//	interface B, interface B, then class B {}     [0] 1  [1] 1  [2] 1
		//
		// So the first declaration already carries the constructor in every ordering, and no input
		// can distinguish the loop from an index. The standing advice never to index [0] still
		// holds and is why the loop is written rather than an index: the equivalence rests on this
		// particular accessor resolving through the merged symbol, and a future change to ask a
		// per-declaration question instead would make the loop live again with no test to notice.
		for _, declaration := range symbol.Declarations() {
			declaredType := typeChecker.GetTypeOfSymbolAtLocation(symbol, declaration)
			if declaredType == nil {
				continue
			}
			if len(type_checking.GetConstructSignatures(typeChecker, declaredType)) > 0 {
				return true
			}
		}
		return false
	})
}

// noMisusedSpreadIsClassDeclaration answers whether the type is a class rather than an instance.
//
// Two ways to be one. An instantiation expression type, which is what `Foo<string>` produces when
// `Foo` is a generic class referenced without `new`, carries an object flag saying so. Otherwise the
// symbol's value declaration is literally a class declaration or a class expression.
func noMisusedSpreadIsClassDeclaration(subjectType *checker.Type) bool {
	return noMisusedSpreadIsTypeRecurser(subjectType, func(part *checker.Type) bool {
		if type_checking.IsObjectType(part) &&
			checker.ObjectFlagsOfType(part)&checker.ObjectFlagsInstantiationExpressionType != 0 {
			return true
		}

		symbol := checker.SymbolOfType(part)
		if symbol == nil || symbol.ValueDeclaration() == nil {
			return false
		}
		switch symbol.ValueDeclaration().Kind {
		case ast.KindClassDeclaration, ast.KindClassExpression:
			return true
		}
		return false
	})
}

// noMisusedSpreadCopiesCompletely says whether spreading an instance of this class loses nothing, so
// the class-instance arm has no harm to report. Cohere departs from upstream here, by @system_cohere's
// ruling of 2026-10-03 on api's decorated GraphQL and Serializable data classes (#ynneze5).
//
// The arm's harm is the prototype the copy drops. A class with nothing on its prototype loses
// nothing, and a spread of one is the ordinary way to build a new object from it. So an instance is
// exempt only when every one of these holds for its class and every base class in its chain:
//
//   - Every declaration of the symbol is a class written in the program's own source, not ambient
//     (`declare class`) and not in a package or a declaration file. Only then is the prototype ours to
//     read. An interface merged into the class can declare methods a mixin installs, so it disqualifies.
//   - No instance method, no get or set accessor, and no auto-accessor (`accessor x`), since each lives
//     on the prototype. Static members live on the constructor, which an instance never carried.
//   - No `#private` member, since a spread copies only public own properties.
//   - Every decorator anywhere on the class resolves to a declaration in the program's own source.
//
// The remaining trust is the last clause's: one of our own decorators could install a prototype
// accessor at runtime, which no type shows, and the copy would then silently lack it. Base's and
// api's decorators register metadata and define nothing on the prototype, and a third-party
// decorator, MobX's @observable or Lit's @property, stays outside the exemption entirely.
//
// A union exempts only when every class instance in it is exempt, because the caller's recurser
// reports on the first constituent that is not.
func noMisusedSpreadCopiesCompletely(ruleContext rule.Context, subjectType *checker.Type) bool {
	symbol := checker.SymbolOfType(subjectType)
	if symbol == nil {
		return false
	}
	seen := map[*ast.Symbol]bool{}
	for symbol != nil {
		if seen[symbol] || !noMisusedSpreadClassLosesNothing(ruleContext, symbol) {
			return false
		}
		seen[symbol] = true

		declared := checker.CheckerGetDeclaredTypeOfSymbol(ruleContext.TypeChecker, symbol)
		if declared == nil {
			return false
		}
		bases := checker.CheckerGetBaseTypes(ruleContext.TypeChecker, declared)
		switch len(bases) {
		case 0:
			return true
		case 1:
			// A base that is not a class (a mixin's intersection, an interface) has no class
			// declaration to read, so the next pass refuses it.
			symbol = checker.SymbolOfType(bases[0])
		default:
			return false
		}
	}
	return false
}

// noMisusedSpreadLibraryGlobal is the name of the global a library declares that subjectType is the type of, and "" for
// any other type. A module's own `Request` is another symbol, and a script's own global has no library's declaration.
func noMisusedSpreadLibraryGlobal(ruleContext rule.Context, subjectType *checker.Type) string {
	symbol := checker.SymbolOfType(subjectType)
	if symbol == nil || checker.GlobalsOfChecker(ruleContext.TypeChecker).Get(symbol.Name()) != symbol ||
		!rule.IsDeclaredByLibrary(ruleContext.Program, symbol) {
		return ""
	}
	return symbol.Name()
}

// noMisusedSpreadLosesMembers is whether subjectType is an instance whose copy by spread lacks something its author may
// not have seen to.
func noMisusedSpreadLosesMembers(ruleContext rule.Context, spread *ast.Node, subjectType *checker.Type) bool {
	return noMisusedSpreadIsClassInstance(ruleContext.TypeChecker, subjectType) &&
		!noMisusedSpreadCopiesCompletely(ruleContext, subjectType) &&
		!noMisusedSpreadKeepsItsMembers(ruleContext, spread, subjectType) &&
		!noMisusedSpreadIsErrorCopiedByHand(ruleContext, spread, subjectType)
}

// noMisusedSpreadWrittenNames is each name the literal around a spread writes for itself, and none around a JSX spread.
func noMisusedSpreadWrittenNames(spread *ast.Node) map[string]bool {
	written := map[string]bool{}
	if spread.Parent == nil || !ast.IsObjectLiteralExpression(spread.Parent) {
		return written
	}
	for _, member := range spread.Parent.AsObjectLiteralExpression().Properties.Nodes {
		if member.Name() != nil {
			written[ast.GetPropertyNameForPropertyNameNode(member.Name())] = true
		}
	}
	return written
}

// noMisusedSpreadOwnMembers are the library's globals whose instances keep their members on the object itself, so a
// spread copies them: `{ ...element.dataset }`, and a test's `{ ...window.location, assign: stub }`. A copy of a Window
// lacks only the methods it has from EventTarget.
//
// They are listed because no declaration says it. A string index signature, which the first two have, is on a form too,
// whose copy holds none of its fields. Chrome, Firefox and jsdom agree on these four. The two browsers disagree on a
// CSSStyleDeclaration and a form's elements, whose copies are empty in Firefox, so those are reported.
var noMisusedSpreadOwnMembers = []string{"DOMStringMap", "Storage", "Location", "Window"}

func noMisusedSpreadKeepsItsMembers(ruleContext rule.Context, spread *ast.Node, subjectType *checker.Type) bool {
	name := noMisusedSpreadLibraryGlobal(ruleContext, subjectType)
	return slices.Contains(noMisusedSpreadOwnMembers, name) &&
		(name != "Storage" || len(noMisusedSpreadStorageMisses(ruleContext, spread, subjectType)) == 0)
}

// noMisusedSpreadStorageMisses is what a stand-in for a Storage lacks, `{ ...localStorage, setItem: refuse }` its
// `getItem` among them, in the order of their names. A spread copies the stored items, which is all most copies want.
// One that writes a member of Storage's own is to be used as one, and has only the members it writes. None for any
// other copy.
func noMisusedSpreadStorageMisses(ruleContext rule.Context, spread *ast.Node, storage *checker.Type) []string {
	written := noMisusedSpreadWrittenNames(spread)
	isStandIn := false
	var missing []string
	for _, member := range checker.CheckerGetPropertiesOfType(ruleContext.TypeChecker, storage) {
		if written[member.Name()] {
			isStandIn = true
		} else {
			missing = append(missing, member.Name())
		}
	}
	if !isStandIn {
		return nil
	}
	slices.Sort(missing)
	return missing
}

// noMisusedSpreadErrorMembers is what a copy of one of the library's errors has to be given by name, since a spread
// leaves it out: its message, its name, by which code tells one kind of failure from another, and what its own type
// says it holds besides.
func noMisusedSpreadErrorMembers(name string) []string {
	switch name {
	case "AggregateError":
		return []string{"errors", "message", "name"}
	case "SuppressedError":
		return []string{"error", "suppressed", "message", "name"}
	}
	return []string{"message", "name"}
}

// noMisusedSpreadIsErrorCopiedByHand is whether subjectType is one of the library's errors, spread into a literal that
// writes each member noMisusedSpreadErrorMembers names, `{ ...error, name: error.name, message: error.message }`. Its
// author has seen to what a spread leaves out. A class of the program's that extends Error is judged as any class is,
// since it may hold methods of its own.
func noMisusedSpreadIsErrorCopiedByHand(
	ruleContext rule.Context,
	spread *ast.Node,
	subjectType *checker.Type,
) bool {
	name := noMisusedSpreadLibraryGlobal(ruleContext, subjectType)
	if name == "" || !type_checking.IsErrorLike(ruleContext.Program, ruleContext.TypeChecker, subjectType) {
		return false
	}
	written := noMisusedSpreadWrittenNames(spread)
	return !slices.ContainsFunc(noMisusedSpreadErrorMembers(name), func(member string) bool { return !written[member] })
}

// noMisusedSpreadHoldsHeaders is whether a value of the type may be a library's Headers, alone or in a union, as
// fetch's own `headers` option is. @types/node takes that one from a package's class and not from the global, so any
// library's counts. It decides what a finding says and never whether there is one.
func noMisusedSpreadHoldsHeaders(ruleContext rule.Context, subjectType *checker.Type) bool {
	return noMisusedSpreadIsTypeRecurser(subjectType, func(part *checker.Type) bool {
		symbol := checker.SymbolOfType(part)
		return symbol != nil && symbol.Name() == "Headers" && rule.IsDeclaredByLibrary(ruleContext.Program, symbol)
	})
}

// noMisusedSpreadInstanceMessage says what a spread of an instance leaves out. For a library's global it names the type
// and what to write, and any other instance is told about its class. A global a library declares as a class, as
// workers-types does some, is told about its class too, since its instances may keep data on themselves, and so is a
// value typed `Object`, which may be anything.
func noMisusedSpreadInstanceMessage(
	ruleContext rule.Context,
	spread *ast.Node,
	subjectType *checker.Type,
) rule.Message {
	message := buildNoClassInstanceSpreadInObjectMessage()
	noMisusedSpreadIsTypeRecurser(subjectType, func(part *checker.Type) bool {
		name := noMisusedSpreadLibraryGlobal(ruleContext, part)
		if name == "" || name == "Object" || !noMisusedSpreadLosesMembers(ruleContext, spread, part) ||
			slices.ContainsFunc(checker.SymbolOfType(part).Declarations(), ast.IsClassLike) {
			return false
		}
		switch {
		case type_checking.IsErrorLike(ruleContext.Program, ruleContext.TypeChecker, part):
			message.Description = fmt.Sprintf("A spread leaves out what `%s` holds of its own. Copy %s by name, "+
				"and `stack` where the new object needs it.",
				name, noMisusedSpreadListed("and", noMisusedSpreadErrorMembers(name)))
		case name == "Storage":
			message.Description = fmt.Sprintf("A spread of a `Storage` copies the stored items and none of its "+
				"members, so this object has no %s. Write each of them too.",
				noMisusedSpreadListed("or", noMisusedSpreadStorageMisses(ruleContext, spread, part)))
		case name == "Request":
			// Reading a Request's members one by one doesn't make another: its body needs a `duplex` beside it.
			message.Description = "A spread copies almost nothing of a `Request`, which keeps its members on its " +
				"prototype. `new Request(request, { ... })` makes another with the changes it is given. For " +
				"anything but another request, read each member it needs by name."
		default:
			message.Description = fmt.Sprintf("A spread copies almost nothing of `%s`, which keeps its members on its "+
				"prototype. Read each member the new object needs by name.", name)
		}
		return true
	})
	return message
}

// noMisusedSpreadListed is names as a sentence lists them, each in backticks and the last after conjunction.
func noMisusedSpreadListed(conjunction string, names []string) string {
	quoted := make([]string, len(names))
	for index, name := range names {
		quoted[index] = "`" + name + "`"
	}
	if len(quoted) < 2 {
		return strings.Join(quoted, "")
	}
	return strings.Join(quoted[:len(quoted)-1], ", ") + " " + conjunction + " " + quoted[len(quoted)-1]
}

// noMisusedSpreadClassLosesNothing is one link of the chain: the symbol's own declarations.
func noMisusedSpreadClassLosesNothing(ruleContext rule.Context, symbol *ast.Symbol) bool {
	if len(symbol.Declarations()) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if !ast.IsClassLike(declaration) || !noMisusedSpreadIsOwnSource(ruleContext.Program, declaration) {
			return false
		}
		for _, member := range declaration.Members() {
			if ast.IsStatic(member) {
				continue
			}
			if ast.IsMethodDeclaration(member) || ast.IsGetAccessorDeclaration(member) ||
				ast.IsSetAccessorDeclaration(member) || ast.IsAutoAccessorPropertyDeclaration(member) ||
				ast.IsPrivateIdentifierClassElementDeclaration(member) {
				return false
			}
		}
		if !noMisusedSpreadDecoratorsAreOwnSource(ruleContext, declaration) {
			return false
		}
	}
	return true
}

// noMisusedSpreadDecoratorsAreOwnSource asks every decorator the class can carry: its own, each
// member's, and each constructor parameter's. Those are the only places one can sit on a class whose
// members are all fields, and reading them never enters a function body, which the rule's Shapes
// reach promises not to do.
func noMisusedSpreadDecoratorsAreOwnSource(ruleContext rule.Context, classNode *ast.Node) bool {
	holders := []*ast.Node{classNode}
	for _, member := range classNode.Members() {
		holders = append(holders, member)
		if ast.IsConstructorDeclaration(member) {
			holders = append(holders, member.Parameters()...)
		}
	}
	for _, holder := range holders {
		modifiers := holder.Modifiers()
		if modifiers == nil {
			continue
		}
		for _, modifier := range modifiers.Nodes {
			if ast.IsDecorator(modifier) &&
				!noMisusedSpreadDecoratorIsOwnSource(ruleContext, modifier.AsDecorator().Expression) {
				return false
			}
		}
	}
	return true
}

// noMisusedSpreadDecoratorIsOwnSource resolves `@Name`, `@Name(...)`, `@namespace.Name` and
// `@namespace.Name(...)` through any import alias to the declarations of the function applied.
func noMisusedSpreadDecoratorIsOwnSource(ruleContext rule.Context, expression *ast.Node) bool {
	target := ast.SkipParentheses(expression)
	if ast.IsCallExpression(target) {
		target = ast.SkipParentheses(target.AsCallExpression().Expression)
	}
	if ast.IsPropertyAccessExpression(target) {
		target = target.AsPropertyAccessExpression().Name()
	}
	if !ast.IsIdentifier(target) {
		return false
	}
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(target)
	if symbol == nil {
		return false
	}
	symbol = checker.SkipAlias(symbol, ruleContext.TypeChecker)
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if !noMisusedSpreadIsOwnSource(ruleContext.Program, declaration) {
			return false
		}
	}
	return true
}

// noMisusedSpreadIsOwnSource is a declaration whose implementation the program's own source holds:
// not ambient (`declare class`, `declare function`, anything in a declaration file or a `declare`
// block), and not in a package's file, one the compiler found by searching node_modules, by the program's answer
// rather than the file's path (#cqzwpnc).
func noMisusedSpreadIsOwnSource(program rule.Program, declaration *ast.Node) bool {
	sourceFile := ast.GetSourceFileOfNode(declaration)
	return sourceFile != nil && !sourceFile.IsDeclarationFile && declaration.Flags&ast.NodeFlagsAmbient == 0 &&
		program != nil && !program.IsSourceFileFromExternalLibrary(sourceFile)
}

// noMisusedSpreadAwaitSuggestion offers `await` before the spread argument.
//
// Two branches and the precedence question decides between them. A high-precedence argument takes
// the keyword directly, so `...promise` becomes `...await promise`. A low-precedence one has to be
// parenthesized, because `await a || b` parses as `(await a) || b` and would await the wrong thing:
// `...(promise || {})` becomes `...(await (promise || {}))`.
//
// The shelf's `IsHigherPrecedenceThanAwait` answers this, comparing the node's expression precedence
// against the await operator's. Upstream asks the identical question of its own tree.
func noMisusedSpreadAwaitSuggestion(ruleContext rule.Context, argument *ast.Node) rule.Suggestion {
	// The precedence question is asked of the node inside any parentheses, not of the parenthesized
	// expression, and that is a substrate difference rather than a refinement. ESTree has no
	// parenthesis node, so upstream asks this of the `||` or the conditional directly. Ours wraps
	// them, and a parenthesized expression is high precedence, so asking the outer node takes the
	// keyword-only branch for every input and produces `...await (promise || {})` where upstream
	// produces `...(await (promise || {}))`.
	//
	// Measured on the two corpus cases that carry the low-precedence shape, printing both kinds:
	// the argument is KindParenthesizedExpression answering true, and the inner node is
	// KindBinaryExpression or KindConditionalExpression answering false. A parenthesized identifier
	// still answers true from the inside, which is why the skip is the right correction rather than
	// simply inverting the branch.
	inner := argument
	if unwrapped := ast.SkipParentheses(argument); unwrapped != nil {
		inner = unwrapped
	}

	if type_checking.IsHigherPrecedenceThanAwait(inner) {
		return rule.Suggestion{
			Message: buildAddAwaitMessage(),
			Fixes:   []rule.Fix{ruleContext.InsertBefore(argument, "await ")},
		}
	}
	// The wrap goes around the inner node rather than around the argument, for the same substrate
	// reason. Upstream's `node` here is the unparenthesized expression, so when the source already
	// spells `(promise || {})` the parentheses it inserts land inside the existing pair and the
	// result reads `(await (promise || {}))`. Wrapping our argument instead, which includes those
	// parentheses, doubles them into `await ((promise || {}))`, which is valid and is not what
	// upstream writes. Both corpus rows assert the exact text, which is what caught it.
	return rule.Suggestion{
		Message: buildAddAwaitMessage(),
		Fixes: []rule.Fix{
			ruleContext.InsertBefore(inner, "await ("),
			ruleContext.InsertAfter(inner, ")"),
		},
	}
}

// noMisusedSpreadMapSuggestions offers the `Object.fromEntries` rewrite.
//
// Two shapes. When the spread is the object's only property the whole literal is replaced, because
// `{ ...Object.fromEntries(map) }` would still be an object built by spreading. With any sibling the
// argument alone is wrapped, so the other properties survive.
//
// Returns nothing when the type is a union with a non-Map constituent, matching upstream: the
// rewrite is only sound if every constituent is a Map, and the finding is still reported without it.
func noMisusedSpreadMapSuggestions(
	ruleContext rule.Context,
	spread *ast.Node,
	argument *ast.Node,
	argumentType *checker.Type,
) []rule.Suggestion {
	for part := range type_checking.UnionTypePartsSequence(argumentType) {
		if !noMisusedSpreadIsMap(ruleContext, part) {
			return nil
		}
	}

	// The argument is read through the parentheses so that `{ ...(map) }` rewrites to
	// `Object.fromEntries(map)` rather than `Object.fromEntries((map))`. Upstream reaches the same
	// text because its tree has no parenthesis node to read.
	inner := argument
	if unwrapped := ast.SkipParentheses(argument); unwrapped != nil {
		inner = unwrapped
	}
	innerRange := rule.TokenRange(ruleContext.SourceFile, inner)
	innerText := ruleContext.SourceFile.Text()[innerRange.Pos():innerRange.End()]

	// A weak-precedence inner node keeps its parentheses, because `Object.fromEntries(map, map)`
	// would pass two arguments where the comma expression meant one. Upstream's general fixer makes
	// the same decision through the same predicate.
	if !type_checking.IsStrongPrecedenceNode(inner) {
		innerText = "(" + innerText + ")"
	}

	replacement := "Object.fromEntries(" + innerText + ")"

	// The sole-property case replaces the whole object literal. Only an object literal can be
	// replaced this way: a JSX attribute has no equivalent, so it always takes the argument form,
	// which is what upstream's parent test amounts to here.
	if parent := spread.Parent; parent != nil && ast.IsObjectLiteralExpression(parent) &&
		len(parent.AsObjectLiteralExpression().Properties.Nodes) == 1 {
		return []rule.Suggestion{{
			Message: buildReplaceMapSpreadInObjectMessage(),
			Fixes:   []rule.Fix{rule.ReplaceRange(rule.TokenRange(ruleContext.SourceFile, parent), replacement)},
		}}
	}

	// The span is the inner node, so existing parentheses around the argument survive the rewrite:
	// `{ ...(map), other: 1 }` becomes `{ ...(Object.fromEntries(map)), other: 1 }`. That reads like
	// a defect and it is upstream's behaviour, measured rather than assumed. Upstream replaces the
	// node its own tree hands it, which is the unparenthesized expression, so the parentheses are
	// simply outside the range it touches.
	//
	// This port originally replaced the whole argument including the parentheses, which produces the
	// tidier `{ ...Object.fromEntries(map), other: 1 }`. Every imported fixture stayed green over
	// that, because the corpus writes a parenthesized argument only in the sole-property shape, where
	// the whole object literal is replaced and this branch never runs. Found by mutation and settled
	// by driving the installed rule on three parenthesized-with-sibling inputs, all of which keep the
	// parentheses. Tidying is not fidelity, so upstream's answer is reproduced and pinned below.
	return []rule.Suggestion{{
		Message: buildReplaceMapSpreadInObjectMessage(),
		Fixes:   []rule.Fix{rule.ReplaceRange(rule.TokenRange(ruleContext.SourceFile, inner), replacement)},
	}}
}

func buildNoArraySpreadInObjectMessage() rule.Message {
	return rule.Message{
		Id:          "noArraySpreadInObject",
		Description: "Using the spread operator on an array in an object will result in a list of indices.",
	}
}

func buildNoClassDeclarationSpreadInObjectMessage() rule.Message {
	return rule.Message{
		Id: "noClassDeclarationSpreadInObject",
		Description: "Using the spread operator on class declarations will spread only their static properties, " +
			"and will lose their class prototype.",
	}
}

func buildNoClassInstanceSpreadInObjectMessage() rule.Message {
	return rule.Message{
		Id:          "noClassInstanceSpreadInObject",
		Description: "Using the spread operator on class instances will lose their class prototype.",
	}
}

func buildNoFunctionSpreadInObjectMessage() rule.Message {
	return rule.Message{
		Id: "noFunctionSpreadInObject",
		Description: "Using the spread operator on a function without additional properties can cause " +
			"unexpected behavior. Did you forget to call the function?",
	}
}

func buildNoIterableSpreadInObjectMessage() rule.Message {
	return rule.Message{
		Id:          "noIterableSpreadInObject",
		Description: "Using the spread operator on an Iterable in an object can cause unexpected behavior.",
	}
}

func buildNoMapSpreadInObjectMessage() rule.Message {
	return rule.Message{
		Id: "noMapSpreadInObject",
		Description: "Using the spread operator on a Map in an object will result in an empty object. " +
			"Did you mean to use `Object.fromEntries(map)` instead?",
	}
}

func buildNoPromiseSpreadInObjectMessage() rule.Message {
	return rule.Message{
		Id: "noPromiseSpreadInObject",
		Description: "Using the spread operator on Promise in an object can cause unexpected behavior. " +
			"Did you forget to await the promise?",
	}
}

func buildAddAwaitMessage() rule.Message {
	return rule.Message{
		Id:          "addAwait",
		Description: "Add `await`.",
	}
}

func buildReplaceMapSpreadInObjectMessage() rule.Message {
	return rule.Message{
		Id:          "replaceMapSpreadInObject",
		Description: "Use `Object.fromEntries()` on the Map.",
	}
}

// noMisusedSpreadRawOptions is the wire shape. One key, carrying the same heterogeneous allow list
// prefer-promise-reject-errors takes, so the entry type is shared rather than restated: upstream
// builds both schemas from the same `readonlynessOptionsSchema.properties.allow`, and two copies of
// a hand-written `UnmarshalJSON` would be two places for the wire format to drift.
type noMisusedSpreadRawOptions struct {
	Allow []preferPromiseRejectErrorsRawSpecifier `json:"allow"`
}

// DecodeNoMisusedSpreadOptions maps upstream's JSON onto the struct the rule reads.
//
// Hand-written rather than `rule.DecodeOptionsInto` for the same reason as its sibling: `allow`
// arrives as one array mixing bare strings with specifier objects and leaves as two typed fields,
// which no struct tag expresses.
//
// The empty allow list is both the default and the correct zero value, so unlike restrict-plus-
// operands there is no default to restore on nil: a rule handed nil options allows nothing, which is
// exactly upstream's `defaultOptions`.
func DecodeNoMisusedSpreadOptions(raw []byte) (NoMisusedSpreadOptions, error) {
	decoded, decodeOptionsError := rule.DecodeOptionsInto[noMisusedSpreadRawOptions]()(raw)
	if decodeOptionsError != nil {
		return NoMisusedSpreadOptions{}, decodeOptionsError
	}

	var options NoMisusedSpreadOptions
	for _, entry := range decoded.Allow {
		if entry.inline != "" {
			options.AllowInline = append(options.AllowInline, entry.inline)
			continue
		}

		specifier := type_checking.TypeOrValueSpecifier{Name: entry.Name, Path: entry.Path, Package: entry.Package}
		switch entry.From {
		case "file":
			specifier.From = type_checking.TypeOrValueSpecifierFromFile
		case "lib":
			specifier.From = type_checking.TypeOrValueSpecifierFromLib
		case "package":
			specifier.From = type_checking.TypeOrValueSpecifierFromPackage
		default:
			continue
		}
		options.Allow = append(options.Allow, specifier)
	}

	return options, nil
}
