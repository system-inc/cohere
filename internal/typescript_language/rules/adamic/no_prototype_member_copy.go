package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/typescript/no-prototype-member-copy.json`.
var (
	prototypeMethodCopyText   = policy.MessageOf("adamic/no-prototype-member-copy", "prototypeMethod")
	prototypeAccessorCopyText = policy.MessageOf("adamic/no-prototype-member-copy", "prototypeAccessor")
)

/*
 * NoPrototypeMemberCopy reports a copy of a value's own properties whose source isn't proven plain while its type
 * claims a member a class's prototype could supply (Adamic's ruling on #bhn8acw, under the time classes' cohere rules,
 * #dd4we7t).
 *
 *     invalid: const seen: MomentLikeInterface = new Moment(1); { ...seen }     next is Moment's prototype method
 *     invalid: const data: Data = new Getter(); { ...data }                    Getter's `get x()` holds x
 *     invalid: Object.assign({}, seen)
 *     invalid: const { ...rest } = seen
 *     valid:   const data: Data = { x: 1 }; { ...data }                         a literal's members are its own
 *     valid:   { ...moment }                                                    a class's own type: no-misused-spread's
 *
 * # Why it exists
 *
 * A spread, `Object.assign` and a rest copy take exactly a value's own enumerable properties. A class's methods and
 * accessors live on its prototype, so a copy of an instance has none of them, and a copy of a Moment seen through an
 * interface declaring `next()` throws at `copy.next()`, though tsc accepts both lines. tsc types a copy of a class's
 * own instance type truthfully, dropping the class's methods and accessors from it, so the hole is a type that admits
 * an instance while declaring a member the instance holds on its prototype.
 *
 * # What it reports
 *
 * Three copies: an object literal's spread of a value, a call to lib's `Object.assign` (resolved by its default-library
 * declaration) for each source after the target, and a rest element of an object binding pattern, `const { a, ...rest }
 * = v`, or an object literal destructuring target written as an assignment's left side, `({ ...rest } = v)`. A rest
 * copies every member but those named before it, so those are not judged. The source type is read in each member of a
 * union, `null` and `undefined` passed over, and a type parameter at its base constraint. A member is judged when tsc
 * keeps it in a copy's type: a method or accessor a class declares is dropped by tsc already, so it is not.
 *
 *  1. A callable member, a method signature or a property whose type, in any union member, has a call signature, is
 *     reported from the type alone (`prototypeMethod`): any class can supply one from its prototype, an installed
 *     package's included.
 *  2. A data member is reported (`prototypeAccessor`) when some class the checker can see holds an accessor of its
 *     name, in its own body or up its base chain, and that class's instance type, at its type parameters' constraints,
 *     is assignable to the source type. The classes are every class of the program, declaration files and installed
 *     packages included (accessor_class_index.go), read once per program.
 *
 * One finding per copy, naming the first member in the source type's order that would be lost, and the class whose
 * accessor would lose it.
 *
 * # A plain origin
 *
 * A source proven plain is not reported, whatever its type (plainOrigin, prototype_member_copies.go): an object
 * literal with no `__proto__: value` member, whose methods and getters are its own enumerable properties, a spread or
 * rest copy, which is such a literal or binds one, and a call to lib's `Object.fromEntries` or a `structuredClone`
 * (lib's, or an installed package's global), whose result has only own data properties. The origin is followed past
 * parentheses, `as`, `satisfies` and `!`, through a `const` binding to its initializer, annotated or not, across an
 * import too, through a conditional both of whose branches are plain, and through a call to a function declaration,
 * or an arrow or function expression a `const` binds, whose every return is plain. A method is not followed, since a
 * subclass can override it, nor an async function or a generator, which return no such object.
 *
 * # Not this rule's
 *
 * A source whose type is a class's own instance type: tsc drops the class's methods and accessors from the copy's type,
 * so the copy is typed truthfully, and @typescript-eslint/no-misused-spread reports the spread. A source typed `any` or
 * `unknown`, which declares nothing: upstream's rules report those. JSX spread attributes, which are no part of Adamic
 * 0.1, as adamic/single-spread leaves them.
 *
 * # What it can't judge
 *
 * A member an index signature types, which no name declares. A class's accessor a declaration file writes as a plain
 * property, as TypeScript before 3.6 emitted getters, and a lib value declared as an interface and a `declare var` with
 * its accessors as properties, as lib declares Map's `size`. A spread argument of `Object.assign`, whose sources the
 * rule does not place, and a destructuring assignment nested inside another pattern.
 *
 * # No fix
 *
 * The way out is a choice: build the copy from the members by name, or keep the instance.
 */
var NoPrototypeMemberCopy = rule.Rule[rule.NoOptions]{
	Name: "adamic/no-prototype-member-copy",
	// The checker types every source and resolves lib's `Object.assign`, `Object.fromEntries` and `structuredClone`,
	// whose default-library declarations the compiler options' `lib` answers, and an installed package's
	// `structuredClone` by the module resolution. The accessor classes are read from every file of the program, which
	// the fingerprint names.
	NeedsTypeChecker: true,
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution |
		rule.ReadsOtherFiles,
	ProgramFingerprint: prototypeMemberCopyFingerprint,
	// Contents, the default, said here because the origin walk reads an imported const's initializer and an imported
	// function's returns in the file that declares them.
	TypeReach: rule.TypeReachContents,

	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
			return nil
		}
		copies := newPrototypeMemberCopies(ruleContext.TypeChecker, ruleContext.Program)
		report := func(node *ast.Node, copyKind string, lost prototypeMemberLoss) {
			text, values := prototypeMethodCopyText, map[string]string{"copy": copyKind, "member": lost.member}
			if lost.class != "" {
				text, values["class"] = prototypeAccessorCopyText, lost.class
			}
			ruleContext.ReportNode(node, rule.Message{Id: text.Id, Description: text.Render(values)})
		}
		return rule.Listeners{
			ast.KindObjectLiteralExpression: func(node *ast.Node) {
				if flow.IsDestructuringTarget(node) {
					copies.judgeAssignedRest(node, report)
					return
				}
				for _, member := range node.AsObjectLiteralExpression().Properties.Nodes {
					if member.Kind != ast.KindSpreadAssignment {
						continue
					}
					if lost, found := copies.lostFrom(member.Expression(), nil); found {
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
				var origin *ast.Node
				if node.Parent != nil && node.Parent.Kind == ast.KindVariableDeclaration {
					origin = node.Parent.AsVariableDeclaration().Initializer
				}
				if lost, found := copies.lostFromType(sourceType, origin, named); found {
					report(rest, "rest copy", lost)
				}
			},
			ast.KindCallExpression: func(node *ast.Node) {
				if libraryFunction(copies.typeChecker, copies.program, node.Expression(),
					[]string{"assign"}) != "ObjectConstructor.assign" {
					return
				}
				arguments := node.Arguments()
				for index, argument := range arguments {
					if index == 0 || argument.Kind == ast.KindSpreadElement {
						continue
					}
					if lost, found := copies.lostFrom(argument, nil); found {
						report(argument, "`Object.assign`", lost)
					}
				}
			},
		}
	},
}
