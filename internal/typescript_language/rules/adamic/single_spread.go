package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/doc_tags"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
	"github.com/system-inc/cohere/policy"
)

// exactContractTagName is the doc tag the exact contract would be written with, `@exact`, which names its parameter as
// text where the ExactType marker sits in the type. It declares nothing, and adamic/single-spread refuses it wherever a
// doc comment carries it. adamic/no-hidden-key-write reads it nowhere and leaves it to this rule, so one tag is one
// finding.
const exactContractTagName = "exact"

// singleSpreadName is the rule's name for what its own value can't name: exactHeldGuards, which SingleSpread's
// Guards holds, so reading SingleSpread.Name there would be an initialization cycle. The registry reads the Name
// field as written, so it stays a literal, and TestSingleSpreadNameIsOneName holds the two equal.
const singleSpreadName = "adamic/single-spread"

// spreadTrust is whether a reported spread would pass with the trust in exact values held, and what withdrew it: a
// guard off for some linted file, or one that only warns there.
type spreadTrust int

const (
	spreadTrustHeld spreadTrust = iota
	spreadTrustWithdrawn
	spreadTrustWarned
)

// The rule's messages, whose wording lives in `policy/messages/typescript/single-spread.json`, and each one's ways of
// saying whether the trust in an exact value held (spreadTrust): nothing, or why it was withdrawn, a guard off
// somewhere or only a warning there.
var (
	singleSpreadText    = policy.MessageOf(singleSpreadName, "laterSpread")
	hiddenUndefinedText = policy.MessageOf(singleSpreadName, "hiddenUndefined")
	contractTagText     = policy.MessageOf(singleSpreadName, "contractTag")

	singleSpreadTrust = map[string]map[spreadTrust]policy.MessageOption{
		"laterSpread": {
			spreadTrustHeld:      singleSpreadText.Option("trust", "held"),
			spreadTrustWithdrawn: singleSpreadText.Option("trust", "withdrawn"),
			spreadTrustWarned:    singleSpreadText.Option("trust", "warned"),
		},
		"hiddenUndefined": {
			spreadTrustHeld:      hiddenUndefinedText.Option("trust", "held"),
			spreadTrustWithdrawn: hiddenUndefinedText.Option("trust", "withdrawn"),
			spreadTrustWarned:    hiddenUndefinedText.Option("trust", "warned"),
		},
	}
)

/*
 * SingleSpread allows an object literal one spread of a value as its first member (#drbrp8c), and a spread of a
 * value after anything else only when its type declares everything written before it and no `undefined` is lost
 * (#ac555w4 for a spread after fields, amended for a later spread on #wp47bdd).
 *
 *     invalid: { ...a, ...b }                 b's type lacks a's x, so b may carry an x of any type, copied over a's
 *     invalid: { x: 1, ...b }                 the same, over the field, when b's type does not declare x
 *     valid:   { ...tree, left: newLeft }     fields after the spread always win
 *     valid:   { ...base, ...(flag ? { a: 1 } : {}) }   a literal carries exactly its type's keys
 *     valid:   style={{ margin: 0, ...style }}   style declares margin, and the prop's type makes it optional
 *     valid:   const style: CSSProperties = { ...defaultStyle, ...callerStyle }   both typed CSSProperties
 *
 * # The hole
 *
 * A value's type lists the properties it promises, not every property it has: `{ y: number }` may be a
 * value with an `x: string` that width subtyping let through. A spread copies what the value has. So a
 * spread after anything else can overwrite a property with one its type never mentioned, and the result's
 * type still says what the earlier member said: `merged.x` typed `number` holds a string (probes h06 and
 * h07 on #drbrp8c, `merged.x.toFixed is not a function` on Node). One leading spread followed by fields is
 * safe, because a field always overwrites (h08). Adamic 0.1 allows exactly that form; its native objects
 * hold only their type's fields, so beyond the type hole the two backends would also disagree.
 *
 * # A later spread (Adamic.md#shapes.spread-after-fields, Adamic.md#shapes.single-spread)
 *
 * `{ x: 1, ...b }` and `{ ...a, ...b }`, a spread of a value after fields or after other spreads, are accepted
 * when two conditions hold for each such b, each closing one hole:
 *
 *  1. b's type declares every key written before it (spreadWrites): each field's name, and every key and index
 *     signature an earlier spread operand's type declares, read by the checker in each member of a union, since
 *     a value of the union is a value of one of them. Assignability checks every declared property, so a
 *     declared key's value has its declared type, and width subtyping can hide only undeclared ones. An earlier
 *     index signature writes any key of its key type, so b's type must have an index signature that applies to
 *     that key type too. A field with a computed name, or an earlier spread of `any`, `unknown` or a type that
 *     is or holds a type parameter, writes keys no type can be shown to declare, so no later spread of a value
 *     is accepted after it. For b's union, every member must declare each key; a `null` or `undefined` member
 *     copies nothing and is passed over. For an intersection, one member declaring it is enough, since the value
 *     is a value of each member.
 *  2. No `undefined` is lost. Without exactOptionalPropertyTypes an optional key may be present and
 *     `undefined`, and tsc types `{ x: 1, ...b }` with `x: number` though b.x may overwrite it with
 *     `undefined`. So either that option is on, or the literal is written straight into a slot with a
 *     declared, non-generic type in which every key the spread can overwrite is optional and admits
 *     `undefined`: an annotated variable or class property, an argument of a non-generic signature (a JSX
 *     attribute's declared prop type counts), a property of an object literal that is itself in such a slot,
 *     or the return of a function with a declared return type. The literal is then held only as that type,
 *     and nothing reads the narrower one tsc gave it. A literal bound unannotated, or passed where tsc
 *     infers a type parameter from it, keeps its own type, and the lost `undefined` leaks; those stay
 *     reported, as does a slot whose type is or holds a type parameter.
 *
 * Parentheses around the literal are passed through, since they change neither its type nor its slot. A
 * literal under `as`, `as const` or `satisfies` is not written straight into a slot: `as` compares loosely
 * rather than assigns, and `as const` and `satisfies` keep the literal at its own type, which is the type
 * that lost the `undefined`. Fields after the spread are fine, as after a leading spread. Each later spread of
 * a value is judged on its own, against everything written before it, so in `{ margin: '0', ...style, ...padded }`
 * the spread of padded, whose type lacks margin, is reported and the spread of style is not.
 *
 * # What is exempt
 *
 * A spread of an object literal, or of a conditional whose branches are object literals, carries exactly
 * the keys its type names, so it overwrites nothing unexpected. It is not reported, and it counts as a
 * field: a spread after it can still overwrite what it wrote.
 *
 * # A spread of an exact const (Adamic.md#shapes.exact-const-spread)
 *
 * An exact const, or a readonly member path into one (exactConst, which says what counts), carries exactly
 * the keys its type names, as a literal does, so its spread is exempt and counts as a field the same way.
 * A spread of one is accepted wherever it stands, and what it writes, as its type says, is written before
 * whatever follows it. `{ ...base, ...First, ...Second }` is accepted for any base; `{ ...base, ...other,
 * ...First }` reports `...other` alone when other's type doesn't declare base's keys.
 *
 * That holds only while nothing gives the const a key its type hides, and three rules keep it so:
 * adamic/no-optional-widening, which refuses an exact source a view through which a key it lacks can be
 * written, adamic/no-hidden-key-write, which refuses a library call that writes such a key, and
 * adamic/invariant-mutable, which refuses a writable view over a readonly member through which a member path's
 * value could be swapped for one hiding keys (Adamic's ruling on #wj299b1). Any file that reaches the const can
 * add one, so the trust is the whole program's: an exact const is trusted only where the configuration turns all
 * three on for every file the program lints (trustsExactConsts, which adamic/no-type-predicate shares for
 * `Object.hasOwn`), nowhere less severe than this rule is in the spread's file, and otherwise its spread is reported
 * as any value's is. A repository that turns any of them off or down to a warning anywhere, by an override for some of
 * its files, gets no trust until that override goes, in any file this rule is more severe in.
 *
 * A disable directive on one of their findings doesn't take the trust back. The settings still say the rule
 * is on, and a stated suppression is the consumer's call, as for the trust in `instanceof` (#k4q0q9b).
 *
 * A withdrawn trust says so (#pcdwwnr). A spread the rule would accept with the trust held is reported with a
 * sentence naming the guard some linted file turns off or only warns with, the first such file in path order, and the
 * override that does it, so a count that grew after one override for one file reads as what it is. Every other finding
 * reads as it does with the trust held, and `--verbose` lists each withdrawn trust once (rule.Traits.Guards).
 *
 * The answer is read from the settings, never from the files a run walks. The findings cache's key holds each guard's
 * weakest severity over the linted files of every repository of the program, with the first file that has it and the
 * override or nested settings file that says so there (findingsCacheKey in internal/driver/run_cache.go, #r1wsj43). So
 * turning any guard off or down anywhere, moving where it is, or adding a file where one is runs this rule again on
 * every file, and the file and override a finding names are current.
 *
 * exactConst reads an imported const's initializer in the file that declares it, which that file's shape holds.
 *
 * # A spread of a value an exact contract holds (#tyf8b6f, Adamic's ruling on #xvatt4g)
 *
 * A parameter whose own annotation is the ExactType marker, `shape: ExactType<Shape>` (exact_marker.go), a readonly
 * field assigned only exact values, a const holding one, and a conditional of them carry exactly the keys their type
 * names too (exactHeld), so their spread is exempt the same way: mergedShapeOf's `{ ...shape, ...additional }`, both
 * parameters marked, passes. That holds only if every way into the body passes an exact value, so this rule checks
 * the contract too, at every call and at every way to reach a marked body without one, each refused where the marker
 * would be lost (exact_parameter.go says what each is, and Adamic.md#shapes.exact-contract-views why). The contract
 * lives here because this rule's trust is all it serves, and Adamic's list of rule names is closed. The trust needs
 * exactHeldGuards on for every linted file: the exact-const trust's two, nominal-class, invariant-mutable, which
 * refuses a writable view of a held field or a marked property, and this rule itself, since a file it is off for can
 * call a marked function with anything. The guards are asked only when a spread is of such a value, and a withdrawn
 * trust names its guard as the exact-const trust does.
 *
 * A readonly property signature marked `ExactType<Shape>` widens the contract to a type (exact_property.go,
 * #thx4gr8): a read of the property through the type is held exact, and so every value that acquires the type, by a
 * literal, a return, an argument, an initializer, an assignment, a widening or a type argument's binding, is held to
 * give it an exact value, and an assertion into the type, a marker on a writable property and a class implementing the
 * type without holding its field exact are refused here too.
 *
 * # The `@exact` tag (#6bjfem3)
 *
 * A doc tag, `@exact <parameter>` or a bare `@exact` on a property, says the same contract as text, invisible to
 * TypeScript, and a renamed parameter would turn it off silently. It declares nothing: no body trusts it and no call
 * is checked by it. This rule reports it (`contractTag`) wherever a doc comment in the file carries it, on any
 * declaration or statement, with a message naming the marker, whatever the program holds. A mention in backticks or
 * in a string, such as the `'@exact'` import alias, is no tag, since the JSDoc parser reads none of them as one.
 *
 * Each of the contract's findings lands where the call, the use, the heritage clause or the override is written, in a
 * file whose import closure holds the marked declaration, so no verdict reads a file outside its closure. The one
 * read beyond it is whether the program holds a marker at all, which spares a program with none every check of the
 * contract but a field's override (programHoldsExactContract); it is ReadsOtherFiles, keyed by
 * exactContractFingerprint. A field's writes are read in its class's constructor, which the class's file's shape holds.
 *
 * JSX spread attributes have the same hole and are left out: JSX is no part of Adamic 0.1.
 *
 * # No fix
 *
 * The repair is a different construction of the object, and only the author knows which keys it needs.
 */
var SingleSpread = rule.Rule[rule.NoOptions]{
	Name:             "adamic/single-spread",
	NeedsTypeChecker: true,
	// The default library answers whether a member of a marked function is lib's `call`, `apply` or `bind`, and every
	// file whether the program holds an ExactType marker at all (programHoldsExactContract), which the fingerprint
	// carries. The fingerprint also follows the imports of each file that may declare a holder, the file the rule was
	// handed among them (exactHolderFingerprint).
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution |
		rule.ReadsOtherFiles,
	ProgramFingerprint: exactContractFingerprint,
	TypeReach:          rule.TypeReachShapes,
	Guards:             exactHeldGuards,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		typeChecker := ruleContext.TypeChecker
		// With exactOptionalPropertyTypes an optional key is absent or holds its type, so no spread hides an
		// `undefined` and condition 1 alone accepts a spread after fields.
		exactOptionalPropertyTypes := ruleContext.Program != nil &&
			ruleContext.Program.Options().ExactOptionalPropertyTypes.IsTrue()
		// An exact const is trusted only while the rules that keep it exact are as severe as this one everywhere.
		trust := trustsExactConsts(ruleContext)
		// Whether every class is nominal, which a call to a method declaring its result exact reads its receiver by.
		nominalClasses := exactNominalClasses(ruleContext)
		// A value an ExactType contract holds is trusted only while its five guards are. The guards are asked only
		// when a spread is of such a value, so a file spreading none asks nothing beyond the exact-const trust.
		var heldTrust *exactConstTrust
		heldTrusted := func() exactConstTrust {
			if heldTrust == nil {
				asked := trustsUnder(ruleContext, exactHeldGuards)
				heldTrust = &asked
			}
			return *heldTrust
		}
		// carriesUnderTrust is a spread operand that carries exactly the keys its type names: a literal, or an exact
		// const or a held value whose trust holds. carriesWithTrust is the same with every trust held.
		carriesUnderTrust := func(expression *ast.Node) bool {
			if spreadsALiteral(expression) {
				return true
			}
			if typeChecker == nil {
				return false
			}
			if trust.held && exactConst(typeChecker, expression) {
				return true
			}
			return exactHeld(typeChecker, nominalClasses, expression) && heldTrusted().held
		}
		carriesWithTrust := func(expression *ast.Node) bool {
			// Every trust held has adamic/nominal-class on, so every class is nominal.
			return spreadsALiteral(expression) ||
				(typeChecker != nil && exactHeld(typeChecker, func() bool { return true }, expression))
		}
		listeners := rule.Listeners{}
		if typeChecker != nil {
			listeners = exactParameterListeners(ruleContext, ruleContext.Program,
				ruleContext.Program != nil && programHoldsExactContract(ruleContext.Program))
		}
		// The `@exact` tag declares nothing, so it is refused wherever a doc comment carries it, whatever the program
		// holds, rather than left to look like it does.
		listeners[ast.KindSourceFile] = func(node *ast.Node) {
			for _, tag := range doc_tags.InFile(ruleContext.SourceFile, exactContractTagName) {
				ruleContext.ReportNode(tag, rule.Message{
					Id:          contractTagText.Id,
					Description: contractTagText.Render(nil),
				})
			}
		}
		listeners[ast.KindObjectLiteralExpression] = func(node *ast.Node) {
			// `({ x, ...rest } = point)` is a pattern: its rest collects, it copies over nothing.
			if flow.IsDestructuringTarget(node) {
				return
			}
			reported := singleSpreadVerdicts(typeChecker, exactOptionalPropertyTypes, node, carriesUnderTrust)
			// spared is each reported spread a held trust would accept, which says why the trust is withdrawn.
			spared := map[*ast.Node]bool{}
			if len(reported) > 0 && (trust.withdrawn() || (heldTrust != nil && heldTrust.withdrawn())) {
				for _, verdict := range reported {
					spared[verdict.member] = true
				}
				for _, verdict := range singleSpreadVerdicts(typeChecker, exactOptionalPropertyTypes, node,
					carriesWithTrust) {
					delete(spared, verdict.member)
				}
			}
			for _, verdict := range reported {
				handle := singleSpreadText
				values := map[string]string{"what": verdict.what}
				if verdict.id == "hiddenUndefined" {
					handle, values = hiddenUndefinedText, map[string]string{}
				}
				held := spreadTrustHeld
				if spared[verdict.member] {
					// A spread of an exact const is spared by the exact-const trust, any other by the held one, whose
					// guards begin with the exact-const trust's.
					withdrawn, trusted := trust, "exact consts"
					if !exactConst(typeChecker, verdict.member.Expression()) {
						withdrawn, trusted = heldTrusted(), "`ExactType` contracts"
					}
					values["guard"], values["where"], values["trusted"] = withdrawn.guard, withdrawn.weakened.Where(),
						trusted
					held = spreadTrustWithdrawn
					if withdrawn.weakened.Warns {
						held = spreadTrustWarned
					}
				}
				ruleContext.ReportNode(verdict.member, rule.Message{
					Id:          verdict.id,
					Description: handle.Render(values, singleSpreadTrust[verdict.id][held]),
				})
			}
		}
		return listeners
	},
}

// singleSpreadVerdict is one spread the rule reports: the member, its message id, and for `laterSpread` what it
// follows.
type singleSpreadVerdict struct {
	member *ast.Node
	id     string
	what   string
}

// singleSpreadVerdicts is every spread of the literal the rule reports, in order, with carriesExactKeys saying which
// spreads carry exactly their type's keys. Without a checker neither condition of a later spread can be shown, so it
// is reported.
func singleSpreadVerdicts(
	typeChecker *checker.Checker,
	exactOptionalPropertyTypes bool,
	node *ast.Node,
	carriesExactKeys func(expression *ast.Node) bool,
) []singleSpreadVerdict {
	var verdicts []singleSpreadVerdict
	// written is what the members so far can write, which a later spread of a value must declare.
	var written spreadWrites
	before := ""
	for _, member := range node.AsObjectLiteralExpression().Properties.Nodes {
		if member.Kind != ast.KindSpreadAssignment {
			if before == "" {
				before = "a field"
			}
			written.field(member)
			continue
		}
		expression := member.Expression()
		switch {
		case spreadsALiteral(expression):
			if before == "" {
				before = "a spread object literal"
			}
		case carriesExactKeys(expression):
			if before == "" {
				before = "a spread of an exact const"
			}
		case before == "":
			before = "another spread"
		default:
			messageId := "laterSpread"
			if typeChecker != nil {
				messageId = judgeLaterSpread(typeChecker, exactOptionalPropertyTypes, node, expression, written)
			}
			if messageId != "" {
				verdicts = append(verdicts, singleSpreadVerdict{member: member, id: messageId, what: before})
			}
		}
		if typeChecker != nil {
			written.spread(typeChecker, expression)
		}
	}
	return verdicts
}

// spreadsALiteral is an object literal, or a conditional whose branches both are, through parentheses.
func spreadsALiteral(expression *ast.Node) bool {
	unwrapped := ast.SkipParentheses(expression)
	switch unwrapped.Kind {
	case ast.KindObjectLiteralExpression:
		return true
	case ast.KindConditionalExpression:
		conditional := unwrapped.AsConditionalExpression()
		return spreadsALiteral(conditional.WhenTrue) && spreadsALiteral(conditional.WhenFalse)
	}
	return false
}

// judgeLaterSpread is "" when a spread of a value after other members meets both conditions of
// Adamic.md#shapes.single-spread (#ac555w4, amended for a later spread on #wp47bdd), and otherwise the id of the
// finding for the first it fails: `laterSpread` when its type does not declare everything written before it,
// `hiddenUndefined` when an overwritten key's `undefined` can be lost.
func judgeLaterSpread(
	typeChecker *checker.Checker,
	exactOptionalPropertyTypes bool,
	literal *ast.Node,
	expression *ast.Node,
	written spreadWrites,
) string {
	if written.anything || !declaresEveryKey(typeChecker, typeChecker.GetTypeAtLocation(expression), written) {
		return "laterSpread"
	}
	if exactOptionalPropertyTypes {
		return ""
	}
	if !writtenIntoDeclaredSlot(typeChecker, literal) || !slotKeepsUndefined(typeChecker, literal, written.keys) {
		return "hiddenUndefined"
	}
	return ""
}

// declaresEveryKey is condition 1: the spread's type declares each key written before it, and has an index
// signature that applies to each earlier index signature's key type, in every member of a union. A `null` or
// `undefined` member copies nothing, so it is passed over. An intersection answers through GetPropertyOfType, which
// finds a key any member declares, and that is enough: the value is a value of that member too. `any` and `unknown`
// declare nothing.
func declaresEveryKey(typeChecker *checker.Checker, spreadType *checker.Type, written spreadWrites) bool {
	for part := range type_checking.UnionTypePartsSequence(spreadType) {
		if part.Flags()&checker.TypeFlagsNullable != 0 {
			continue
		}
		if part.Flags()&checker.TypeFlagsAnyOrUnknown != 0 {
			return false
		}
		for _, key := range written.keys {
			if typeChecker.GetPropertyOfType(part, key) == nil {
				return false
			}
		}
		// An earlier index signature writes any key of its key type, and a key this type leaves undeclared can be
		// one it holds hidden.
		for _, index := range written.indexes {
			if checker.CheckerGetApplicableIndexInfo(typeChecker, part, index.KeyType()) == nil {
				return false
			}
		}
	}
	return true
}

// writtenIntoDeclaredSlot is whether the literal, through parentheses, is written straight into a slot
// with a declared type that tsc infers nothing from: an annotated variable or class property, an argument
// of a non-generic call or JSX element, a property of an object literal that is itself so written, or the
// return of a function with a declared return type. Anything else, `as`, `as const` and `satisfies`
// included, keeps the literal at its own type.
func writtenIntoDeclaredSlot(typeChecker *checker.Checker, literal *ast.Node) bool {
	expression := literal
	for expression.Parent.Kind == ast.KindParenthesizedExpression {
		expression = expression.Parent
	}
	parent := expression.Parent
	switch parent.Kind {
	case ast.KindVariableDeclaration, ast.KindPropertyDeclaration:
		return parent.Type() != nil && parent.Initializer() == expression
	case ast.KindCallExpression, ast.KindNewExpression:
		arguments := parent.Arguments()
		for _, argument := range arguments {
			if argument == expression {
				return !isGenericSignature(checker.CheckerGetResolvedSignature(
					typeChecker, parent, nil, checker.CheckModeNormal))
			}
		}
		return false
	case ast.KindJsxExpression:
		// A JSX element's props are the argument of its signature, an intrinsic element's included.
		attribute := parent.Parent
		if attribute.Kind != ast.KindJsxAttribute {
			return false
		}
		element := attribute.Parent.Parent
		return !isGenericSignature(checker.CheckerGetResolvedSignature(
			typeChecker, element, nil, checker.CheckModeNormal))
	case ast.KindPropertyAssignment:
		outer := parent.Parent
		return parent.Initializer() == expression && outer.Kind == ast.KindObjectLiteralExpression &&
			!flow.IsDestructuringTarget(outer) && writtenIntoDeclaredSlot(typeChecker, outer)
	case ast.KindReturnStatement:
		function := ast.GetContainingFunction(parent)
		return function != nil && function.Type() != nil
	case ast.KindArrowFunction:
		return parent.Body() == expression && parent.Type() != nil
	}
	return false
}

// isGenericSignature is a signature with type parameters of its own, or one instantiated from such a
// signature: a call's resolved signature has its type parameters erased once tsc has inferred them, and
// the signature it was instantiated from keeps them. A method of an instantiated generic type, `push` on a
// `Style[]`, has none of its own, so tsc infers nothing from its argument.
func isGenericSignature(signature *checker.Signature) bool {
	for current := signature; current != nil; current = current.Target() {
		if len(current.TypeParameters()) != 0 {
			return true
		}
	}
	return false
}

// slotKeepsUndefined is condition 2(b) on the slot's declared type, read as the literal's contextual type:
// in every member of it, `null` and `undefined` passed over, each key the spread can overwrite is declared
// optional and admits `undefined`. A member or key type that is or holds a type parameter refuses, since
// the slot's type then comes from what tsc infers.
//
// Optional is the whole test, because here optional implies admitting `undefined`: this runs only with
// exactOptionalPropertyTypes off, where tsc adds `undefined` to every optional property's type (an
// interface's, a mapped type's `?`, `Partial`, a JSDoc `[name]`), and without strictNullChecks `undefined`
// is assignable to every type. A required key that admits `undefined`, `margin: string | undefined`, is
// still refused: the slot then promises the key is present.
func slotKeepsUndefined(typeChecker *checker.Checker, literal *ast.Node, keys []string) bool {
	contextualType := checker.CheckerGetContextualType(typeChecker, literal, checker.ContextFlagsNone)
	if contextualType == nil {
		return false
	}
	for part := range type_checking.UnionTypePartsSequence(contextualType) {
		if part.Flags()&checker.TypeFlagsNullable != 0 {
			continue
		}
		if holdsTypeParameter(part) {
			return false
		}
		for _, key := range keys {
			property := typeChecker.GetPropertyOfType(part, key)
			if property == nil || property.Flags()&ast.SymbolFlagsOptional == 0 {
				return false
			}
			if holdsTypeParameter(typeChecker.GetTypeOfSymbol(property)) {
				return false
			}
		}
	}
	return true
}

// holdsTypeParameter is a type that is, or has a union or intersection member that is, a type parameter or
// a type built from one (an indexed access, a conditional, a mapped key).
func holdsTypeParameter(subjectType *checker.Type) bool {
	if subjectType.Flags()&checker.TypeFlagsInstantiable != 0 {
		return true
	}
	if subjectType.Flags()&checker.TypeFlagsUnionOrIntersection != 0 {
		for _, member := range subjectType.Types() {
			if holdsTypeParameter(member) {
				return true
			}
		}
	}
	return false
}
