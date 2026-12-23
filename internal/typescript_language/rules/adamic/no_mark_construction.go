package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/typescript/no-mark-construction.json`.
var (
	markConstructedByLiteralText = policy.MessageOf("adamic/no-mark-construction", "markConstructedByLiteral")
	markConstructedByCallText    = policy.MessageOf("adamic/no-mark-construction", "markConstructedByCall")
	markConstructedByNewText     = policy.MessageOf("adamic/no-mark-construction", "markConstructedByNew")
)

// markConstructionNames are the default library's functions that build an object the rule asks libraryFunction about.
var markConstructionNames = []string{"assign", "create"}

/*
 * NoMarkConstruction reports a value carrying a mark made by anything but the mark's mint (Adamic's rulings on
 * #dbm1b37, Dec 20: the construction rule at 13:46, held unchanged for the shared key at 14:02).
 *
 *     invalid: const later = { ...real, month: 13 };                    a spread copies the mark, and a field changes
 *     invalid: return Object.assign({}, real, { day: 99 });             into a CalendarDateType
 *     invalid: const made: CalendarDateType = Object.create(null);
 *     invalid: identity({ ...real, day: 99 });                          a type parameter keeps the mark
 *     invalid: const forged: CalendarDateType = new Forge();            a class whose instance carries the mark
 *     valid:   calendarDateFrom({ ...real, month: 13 })                 into a fields parameter, the mark is gone
 *     valid:   structuredClone(real)                                     a whole value holds its checked fields
 *     valid:   Object.freeze({ year, month, day }) as CalendarDateType   the mint: the literal carries no mark
 *
 * # Why it exists
 *
 * A mark is one member keyed by a symbol only Validated.ts declares, so no other module can write it, and
 * adamic/no-unchecked-cast admits the cast that puts it on only in the module owning the format's literal. But a
 * spread copies a member it can't name, and tsc accepts the copy with a field changed, so a marked object made by a
 * spread, by lib's `Object.assign`, or by lib's `Object.create` is a checked value nobody checked. A `new` is one too:
 * a module reads the key's type out of a marked type with `keyof`, declares a constant of it, and a class keyed by it
 * carries the mark with no literal. The mint's own literal carries no mark, since the cast puts it on, so no mint is
 * construction; a whole value passed on, or copied by `structuredClone`, holds the fields its mint checked.
 *
 * # What it reports
 *
 * An object literal, with or without a spread, a call of lib's own `Object.assign` or `Object.create`, resolved through
 * the checker (libraryFunction), and a `new`, when what it makes carries a mark (carriesMark) and where it goes keeps
 * it: the construction's contextual type is absent, is or holds a type parameter, or carries a mark itself, any union
 * member counting. Where the contextual type exists and carries none, a fields parameter or
 * `const fields: CalendarDateFieldsInterface = { ...real }`, the mark doesn't survive that place, and nothing is
 * reported. `Object.create` answers `any`, so it is judged by its prototype, and by its contextual type alone where
 * that carries a mark.
 *
 * A mark is a member keyed by a unique symbol written as a mark's key is (declaredMarkKey): one `declare const` typed
 * `unique symbol` with no initializer, exported or not, so a literal writing an exported key is still reported, and a
 * symbol with a value at run time is no mark. Its value is phantom: `undefined`, or an object of members typed
 * `undefined` (phantomMarkValue).
 *
 * # No fix
 *
 * The repair is the format's own function, which checks the fields and then marks them.
 */
var NoMarkConstruction = rule.Rule[rule.NoOptions]{
	Name: "adamic/no-mark-construction",
	// The checker resolves each callee to the default library's own function, and the compiler options' `lib` with
	// the library read answer whether a declaration is lib's.
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary,
	TypeReach:        rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil {
			return nil
		}
		return markConstructionListeners(ruleContext, ruleContext.Program)
	},
}

// markConstructionListeners is the listeners reporting every construction of a marked value in ruleContext's file.
func markConstructionListeners(ruleContext rule.Context, program rule.Program) rule.Listeners {
	typeChecker := ruleContext.TypeChecker
	report := func(node *ast.Node, text policy.MessageHandle, made *checker.Type, construction string) {
		values := map[string]string{"type": typeChecker.TypeToString(made)}
		if construction != "" {
			values["construction"] = construction
		}
		ruleContext.ReportNode(node, rule.Message{Id: text.Id, Description: text.Render(values)})
	}
	// keepsMark is whether node's value keeps a mark where it goes: nothing contextual says what it becomes, a type
	// parameter carries whatever it is handed, or the place itself carries a mark.
	keepsMark := func(node *ast.Node) bool {
		expected := checker.CheckerGetContextualType(typeChecker, node, checker.ContextFlagsNone)
		return expected == nil || holdsTypeParameter(expected) || carriesMark(typeChecker, expected)
	}
	judge := func(node *ast.Node, text policy.MessageHandle, construction string) {
		if made := typeChecker.GetTypeAtLocation(node); made != nil && carriesMark(typeChecker, made) &&
			keepsMark(node) {
			report(node, text, made, construction)
		}
	}
	return rule.Listeners{
		ast.KindObjectLiteralExpression: func(node *ast.Node) {
			judge(node, markConstructedByLiteralText, "")
		},
		ast.KindCallExpression: func(node *ast.Node) {
			if program == nil {
				return
			}
			switch libraryFunction(typeChecker, program, node.Expression(), markConstructionNames) {
			case "ObjectConstructor.assign":
				judge(node, markConstructedByCallText, "Object.assign")
			case "ObjectConstructor.create":
				if arguments := node.Arguments(); len(arguments) != 0 {
					if prototype := typeChecker.GetTypeAtLocation(arguments[0]); prototype != nil &&
						carriesMark(typeChecker, prototype) && keepsMark(node) {
						report(node, markConstructedByCallText, prototype, "Object.create")
						return
					}
				}
				expected := checker.CheckerGetContextualType(typeChecker, node, checker.ContextFlagsNone)
				if expected != nil && carriesMark(typeChecker, expected) {
					report(node, markConstructedByCallText, expected, "Object.create")
				}
			}
		},
		ast.KindNewExpression: func(node *ast.Node) {
			judge(node, markConstructedByNewText, "")
		},
	}
}

// carriesMark is whether a value of valueType carries a mark: a member keyed by a unique symbol written as a mark's
// key (declaredMarkKey), whose value is phantom (phantomMarkValue), read from the type whatever declares the member. A
// union carries one when any member does.
func carriesMark(typeChecker *checker.Checker, valueType *checker.Type) bool {
	if valueType.Flags()&checker.TypeFlagsUnion != 0 {
		for _, member := range valueType.Types() {
			if carriesMark(typeChecker, member) {
				return true
			}
		}
		return false
	}
	if valueType.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 {
		return false
	}
	for _, property := range checker.CheckerGetPropertiesOfType(typeChecker, valueType) {
		if checker.IsKnownSymbol(property) && markKeyed(typeChecker, property) &&
			phantomMarkValue(typeChecker, checker.CheckerGetTypeOfSymbol(typeChecker, property)) {
			return true
		}
	}
	return false
}

// markKeyed is whether property, keyed by a symbol, is keyed by a mark's key: some declaration of it names its key in
// brackets, and that name's type is a unique symbol declared as declaredMarkKey reads one. A member copied by a spread
// keeps the declaration it was copied from, so the mark it copies is read where it was written.
func markKeyed(typeChecker *checker.Checker, property *ast.Symbol) bool {
	for _, declaration := range property.Declarations() {
		name := declaration.Name()
		if name == nil || name.Kind != ast.KindComputedPropertyName {
			continue
		}
		keyType := typeChecker.GetTypeAtLocation(name.Expression())
		if keyType != nil && keyType.Flags()&checker.TypeFlagsUniqueESSymbol != 0 && keyType.Symbol() != nil &&
			declaredMarkKey(keyType.Symbol()) {
			return true
		}
	}
	return false
}

// phantomMarkValue is a mark member's value that holds nothing a read finds: undefined, or an object, or an
// intersection of them, with at least one member, every member phantom, and no signature or index entry.
func phantomMarkValue(typeChecker *checker.Checker, value *checker.Type) bool {
	if phantomField(value) {
		return true
	}
	if value.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 ||
		len(checker.CheckerGetSignaturesOfType(typeChecker, value, checker.SignatureKindCall)) != 0 ||
		len(checker.CheckerGetSignaturesOfType(typeChecker, value, checker.SignatureKindConstruct)) != 0 ||
		len(typeChecker.GetIndexInfosOfType(value)) != 0 {
		return false
	}
	properties := checker.CheckerGetPropertiesOfType(typeChecker, value)
	if len(properties) == 0 {
		return false
	}
	for _, property := range properties {
		if !phantomBrandMember(typeChecker, property) {
			return false
		}
	}
	return true
}
