package adamic

import (
	"crypto/sha256"
	"slices"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/typescript/no-prototype-member-copy.json`.
var (
	prototypeMethodCopyText   = policy.MessageOf("adamic/no-prototype-member-copy", "prototypeMethod")
	prototypeAccessorCopyText = policy.MessageOf("adamic/no-prototype-member-copy", "prototypeAccessor")
	// prototypeMethodOfClass names the class whose method is lost, and prototypeMethodOfAnyClass none, for a type of
	// the default library's.
	prototypeMethodOfClass    = prototypeMethodCopyText.Option("holder", "namedClass")
	prototypeMethodOfAnyClass = prototypeMethodCopyText.Option("holder", "anyClass")
)

/*
 * NoPrototypeMemberCopy reports a copy of a value's own properties whose source isn't proven plain while its type
 * claims a member a class's prototype could supply (Adamic's rulings on #bhn8acw, under the time classes' cohere rules,
 * #dd4we7t).
 *
 *     invalid: const seen: MomentLikeInterface = new Moment(1); { ...seen }     next is Moment's prototype method
 *     invalid: const data: Data = new Getter(); { ...data }                    Getter's `get x()` holds x
 *     invalid: Object.assign({}, seen)
 *     invalid: const { ...rest } = seen
 *     invalid: <div {...seen} />
 *     valid:   const data: Data = { x: 1 }; { ...data }                         a literal's members are its own
 *     valid:   { ...moment }                                                    a class's own type: no-misused-spread's
 *
 * # Why it exists
 *
 * A spread, `Object.assign`, a rest copy and a JSX spread take exactly a value's own enumerable properties. A class's
 * methods and accessors live on its prototype, so a copy of an instance has none of them, and a copy of a Moment seen
 * through an interface declaring `next()` throws at `copy.next()`, though tsc accepts both lines. tsc types a copy of
 * a class's own instance type truthfully, dropping the class's methods and accessors from it, so the hole is a type
 * that admits an instance while declaring a member the instance holds on its prototype.
 *
 * # What it reports
 *
 * Four copies: an object literal's spread of a value, a call to lib's `Object.assign` (resolved by its
 * default-library declaration) for each source after the target, a rest element of an object binding pattern,
 * `const { a, ...rest } = v`, or of an object literal destructuring target written as an assignment's left side,
 * `({ ...rest } = v)`, and a JSX spread attribute, `<C {...v} />`, since React's runtime builds props from the value's
 * own enumerable keys. A rest copies every member but those named before it, so those are not judged. Nor is a member
 * the same object literal names after the spread, `{ ...built, weight: 3 }`, which is the copy's own: a property, a
 * shorthand, a method, an accessor, or a computed key whose type is one literal. So is a prop an attribute of a plain
 * name gives after a JSX spread, `<C {...built} weight={3} />` or a bare `<C {...built} open />`. A name before the
 * spread, a later spread, a key of any wider type, `__proto__: value`, which writes no own key, a JSX `key`, which
 * React takes for itself, and children written between an element's tags leave it judged. The source type is read in
 * each member of a union, `null` and `undefined` passed over, and a type parameter at its base constraint. A member is
 * judged when tsc keeps it in a copy's type: a method or accessor a class declares is dropped by tsc already, so it is
 * not.
 *
 *  1. A callable member, a method signature or a property whose type, in any union member, has a call signature, is
 *     reported (`prototypeMethod`) when some class the checker can see holds a method of its name and can be the
 *     source, asked as 2 asks of an accessor. One held by an accessor is reported as 2 is. A callable member the
 *     default library declares is reported from the type alone: a Map or a Date is an interface to the checker, so no
 *     class is ever seen behind one.
 *  2. A data member is reported (`prototypeAccessor`) when some class the checker can see holds an accessor of its
 *     name, in its own body or up its base chain, a value of it can reach the source type, and its instance type, at
 *     its type parameters' constraints, is assignable to the source type. The classes are every class of the program,
 *     declaration files and installed packages included (accessor_class_index.go). A program's class reaches the type
 *     only by a road a site of the program writes, a narrowing from `unknown`, `object` or `{}` reaching it for every
 *     class (flow_admissions.go); a package's also when its package or one it depends on declares the type, or its
 *     manifest can't be read (package_reach.go). The default library is no package's dependency: a package's class
 *     reaches one of its types by a site, or where the program takes a value of that type from the package, or from
 *     one depending on it, `defaults(): ResponseInit` returning a class of its own (package_handover.go).
 *
 * One finding per copy, naming one member that would be lost: a callable member before a data member, and the first of
 * its kind in the source type's order. For a data member it names the class whose accessor would lose it. A union
 * is read one type at a time, and the first type with a loss gives the finding.
 *
 * # What the element of a JSX spread takes
 *
 * A JSX spread isn't judged for a callable member the element's own props take: they have a member of that name, and
 * every declaration of the spread's member is one of that member's. So `<Notice {...properties.noticeProperties} />` of
 * a `ComponentProps<typeof Notice>` is not reported, whoever declared each callback. The way out would be a list of
 * every callback by name, some 200 for a `div`, and the next one the component gains would be missing from it in
 * silence, which is the harm this rule is for. A callable member the element doesn't take is reported, as is one of the
 * same name declared elsewhere. An element whose props can't be read or are `any` takes nothing, nor does one whose
 * function leaves its props to a type parameter of its own take more than the parameter's constraint has. A data member
 * is judged as in any other copy, and an object literal's spread, a rest and an `Object.assign` leave nothing out.
 *
 * What this misses is a class that holds such a member on its prototype, seen as the element's props and handed to it
 * whole. With `class Controller implements TableProps { onSort() {} }` and `const controller: TableProps = new
 * Controller()`, `<Table {...controller} />` renders with no `onSort`, and nothing is reported. A getter that returns
 * the callback is missed the same way.
 *
 * # A plain origin
 *
 * A source proven plain is not reported, whatever its type (plainOrigin, prototype_member_copies.go):
 *
 *   - an object literal with no `__proto__: value` member, whose methods and getters are its own enumerable properties;
 *   - a spread or rest copy, which is such a literal or binds one: a const's rest, or a parameter's rest nothing
 *     writes;
 *   - a call to lib's `Object.getOwnPropertyDescriptor`, `getOwnPropertyDescriptors`, `fromEntries` or `groupBy`, whose
 *     result has only own properties;
 *   - a `structuredClone` (lib's, or an installed package's global) whose own type has no method lib declares. A clone
 *     of a Map is a Map, so a copy of one is judged like any other, a program's class that extends Map among them. It
 *     is never an instance of one of the program's own classes, so none is named: `structuredClone(data)` of a class
 *     with a getter has lost the getter already, at the clone and not at its copy;
 *   - a function's first parameter, its props, when every reference renders it: a JSX tag name, the component given to
 *     React's `memo`, `forwardRef` or `lazy` or to Motion's `motion.create` whose result is used the same way, an
 *     import, an export or a type's `typeof`, at least one of them rendering it and none calling it
 *     (plain_references.go, flow_reading_uses.go). One taken out of a namespace by a pattern, `const { Card } = UI`, or
 *     exported as the default under a cast is used otherwise, since what it is used for from there isn't followed. One
 *     a condition may pick, `asChild ? Slot : 'div'`, or either side of `??` or `||`, is used as the condition's value
 *     is: every use of `const Element = asChild ? Slot : 'div'` is Slot's too. Never a field of the props;
 *   - an element or field read of a const no other module sees, initialized by an object or array literal and only ever
 *     read, never written or passed: an element read when every element's initializer is plain, a field read when that
 *     field's is;
 *   - a parameter of a function that isn't exported, every reference to which is a direct call passing a plain
 *     argument there, or leaving it to a plain default, with a cycle back to it failing closed.
 *
 * The origin is followed past parentheses, `as`, `satisfies` and `!`, through a `const` binding to its initializer,
 * annotated or not, across an import too, through a conditional both of whose branches are plain, and through a call
 * to a function declaration, or an arrow or function expression a `const` binds, whose every return is plain. A method
 * is not followed, since a subclass can override it, nor an async function or a generator, which return no such
 * object. No installed package's function is trusted: one is admitted only by a named allowance, of which there are
 * none yet.
 *
 * # Not this rule's
 *
 * A source whose type is a class's own instance type: tsc drops the class's methods and accessors from the copy's type,
 * so the copy is typed truthfully, and @typescript-eslint/no-misused-spread reports the spread. A source typed `any` or
 * `unknown`, which declares nothing: upstream's rules report those.
 *
 * # What it can't judge
 *
 * A copy of an Error, which loses its `message`, an own property that isn't enumerable, and its `name`, which is on the
 * prototype. lib declares Error as an interface, so no class is seen to hold either by an accessor.
 *
 * A member an index signature types, which no name declares. A class's accessor a declaration file writes as a plain
 * property, as TypeScript before 3.6 emitted getters, and a lib value declared as an interface and a `declare var` with
 * its accessors as properties, as lib declares Map's `size`. A spread argument of `Object.assign`, whose sources the
 * rule does not place, and a destructuring assignment nested inside another pattern. A road through a property of a
 * value a site carries whole, `{ inner: Lazy }` into `{ inner: Style }`, which only a literal field's own site names. A
 * road through a tuple's element, `[Lazy]` into `[Style]`, and a narrowed name read inside a conditional rather than
 * written where the value goes. A package's class seen through a type its package declares and carried on to a type of
 * the program's own, handed to a method a program's class implements for the package, or taken from the package by a
 * destructuring assignment or by a read whose key is not written out. A package that calls a global with an instance of
 * its own class while the program has a function of its own in that global's place, `globalThis.fetch = stub`. A clone
 * of a platform object a package declares as a class, as workers-types does Blob and File, or of a DOMException: it
 * stays what it was, so spreading the clone loses its `size` or `name`. A clone of a Map seen as `{ size: number }`,
 * which shows none of Map's methods. A class that implements a component's props with real methods, handed to that
 * component whole, as said above. A component called through its module's namespace where nothing names it: the
 * namespace passed whole, `first(UI)` calling `parts.Card(held)` on its parameter, taken by a rest, or read by a key
 * that is not written out.
 *
 * # No fix
 *
 * The way out is a choice: build the copy from the members by name, or keep the instance.
 */
var NoPrototypeMemberCopy = rule.Rule[rule.NoOptions]{
	Name: "adamic/no-prototype-member-copy",
	// The checker types every source and resolves lib's `Object.assign`, `Object.fromEntries` and `structuredClone`,
	// whose default-library declarations the compiler options' `lib` answers, and an installed package's
	// `structuredClone`, classes and types by the module resolution. The index is read from every file of the program
	// (copyIndex), and what a file asks of it is kept with the file's findings.
	NeedsTypeChecker: true,
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution |
		rule.ReadsOtherFiles,
	ProgramFingerprint: prototypeMemberCopyFingerprint,
	// The origin walk reads an imported const's initializer and an imported function's returns in the file that
	// declares them, by their nodes, which a shape holds whole.
	TypeReach: rule.TypeReachShapes,
	AnswerKept: func(
		ruleContext rule.Context,
		_ rule.Given[rule.NoOptions],
		asked []byte,
	) ([sha256.Size]byte, bool) {
		return answerAgain(asked, newProgramCopyAnswers(ruleContext.Program, ruleContext.KeptParts,
			ruleContext.ReadEachFile, ruleContext.ComponentFingerprint))
	},

	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
			return nil
		}
		copies := newPrototypeMemberCopies(ruleContext.TypeChecker, newProgramCopyAnswers(ruleContext.Program,
			ruleContext.KeptParts, ruleContext.ReadEachFile, ruleContext.ComponentFingerprint))
		if ruleContext.KeptParts != nil {
			// Said of every file, one with no copy too, since a file that never says what it asked is judged on every
			// run.
			ruleContext.KeptParts.WhenJudged(ruleContext.SourceFile, copies.questions.kept)
		}
		report := func(node *ast.Node, copyKind string, lost prototypeMemberLoss) {
			// The compiler's own name for a member under a unique symbol holds the symbol's id, which moves each run.
			values := map[string]string{"copy": copyKind, "member": type_checking.StablePropertyName(lost.member)}
			if lost.class != "" {
				values["class"] = lost.class
			}
			text := prototypeMethodCopyText
			var description string
			switch {
			case !lost.isMethod:
				text = prototypeAccessorCopyText
				description = text.Render(values)
			case lost.class != "":
				description = text.Render(values, prototypeMethodOfClass)
			default:
				description = text.Render(values, prototypeMethodOfAnyClass)
			}
			ruleContext.ReportNode(node, rule.Message{Id: text.Id, Description: description})
		}
		return rule.Listeners{
			ast.KindObjectLiteralExpression: func(node *ast.Node) {
				if flow.IsDestructuringTarget(node) {
					copies.judgeAssignedRest(node, report)
					return
				}
				members := node.AsObjectLiteralExpression().Properties.Nodes
				for index, member := range members {
					if member.Kind != ast.KindSpreadAssignment {
						continue
					}
					written := copies.writtenKeys(members[index+1:])
					if lost, found := copies.lostFrom(member.Expression(), unjudgedMembers{named: written}); found {
						report(member, "spread", lost)
					}
				}
			},
			ast.KindObjectBindingPattern: func(node *ast.Node) {
				elements := node.AsBindingPattern().Elements.Nodes
				if len(elements) == 0 {
					return
				}
				rest := elements[len(elements)-1]
				if rest.AsBindingElement().DotDotDotToken == nil {
					return
				}
				named, known := restNamedBefore(elements[:len(elements)-1])
				if !known {
					named = nil
				}
				sourceType := copies.typeChecker.GetTypeAtLocation(node)
				// The value a top-level pattern copies is its declaration's: a variable's initializer, or the
				// parameter itself, whose origin is its function's references.
				var origin *ast.Node
				if node.Parent != nil && node.Parent.Kind == ast.KindVariableDeclaration {
					origin = node.Parent.AsVariableDeclaration().Initializer
				}
				if node.Parent != nil && node.Parent.Kind == ast.KindParameter {
					origin = node.Parent
				}
				if lost, found := copies.lostFromType(sourceType, origin, unjudgedMembers{named: named}); found {
					report(rest, "rest copy", lost)
				}
			},
			// React's runtime builds a component's props from the spread value's own enumerable keys, so a JSX spread
			// is a copy as an object literal's is, but it isn't judged for the callable members the element takes.
			ast.KindJsxSpreadAttribute: func(node *ast.Node) {
				attributes := node.Parent.AsJsxAttributes().Properties.Nodes
				unjudged := unjudgedMembers{
					named: copies.writtenKeys(attributes[slices.Index(attributes, node)+1:]),
					elementProperties: sync.OnceValue(func() *checker.Type {
						return copies.elementPropertiesOf(node)
					}),
				}
				if lost, found := copies.lostFrom(node.Expression(), unjudged); found {
					report(node, "JSX spread", lost)
				}
			},
			ast.KindCallExpression: func(node *ast.Node) {
				if libraryFunction(copies.typeChecker, ruleContext.Program, node.Expression(),
					[]string{"assign"}) != "ObjectConstructor.assign" {
					return
				}
				arguments := node.Arguments()
				for index, argument := range arguments {
					if index == 0 || argument.Kind == ast.KindSpreadElement {
						continue
					}
					if lost, found := copies.lostFrom(argument, unjudgedMembers{}); found {
						report(argument, "`Object.assign`", lost)
					}
				}
			},
		}
	},
}
