package adamic

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/no-optional-widening.json`: a hidden key
// read through the view, and, for an exact source, a key written through it.
var (
	noOptionalWideningText = policy.MessageOf("adamic/no-optional-widening", "optionalWidening")
	exactWideningText      = policy.MessageOf("adamic/no-optional-widening", "exactWidening")
	exactIndexWideningText = policy.MessageOf("adamic/no-optional-widening", "exactIndexWidening")
)

/*
 * NoOptionalWidening reports a value seen as a type with an optional property its own type does not
 * declare (#drbrp8c).
 *
 *     invalid: const wide: { x: number; y?: number } = narrow;           narrow: { x: number }
 *     invalid: const wide: { x: number; y?: number } = point;            const point = { x: 1 }
 *     valid:   const wide: { x: number; y?: number } = { x: 1 };         a literal has exactly its keys
 *     valid:   const wide: { x: number; readonly y?: number } = point;   const point = { x: 1 }
 *
 * # The hole
 *
 * Width subtyping lets `{ x: 1, y: 'surprise' }` be seen as `{ x: number }`, which drops `y` from the
 * type and not from the value. tsc then lets `{ x: number }` be seen as `{ x: number; y?: number }`,
 * because an optional property may be absent, and `y` is typed `number | undefined` while holding a
 * string (probe h05 on #drbrp8c: `(wide.y ?? 0).toFixed is not a function` on Node). The first step is
 * everywhere and harmless alone; the second is where the type starts lying, so this rule reports it.
 *
 * # What is exempt
 *
 * A fresh literal carries exactly its keys, and nobody else holds it. A class instance target is
 * nominal-class's.
 *
 * # An exact source (Adamic.md#shapes.optional-widening, amended on #m9vy9pw)
 *
 * An exact const, or a readonly member path into one (exactConst), also carries exactly the keys its type
 * names, so a key it lacks is truly absent and no read through the view misdescribes it. But other names
 * hold the same value, and they trust its key set: a write through the view, `wide.y = 'x'`, gives it a key
 * every other name hides, which single-spread's trust in an exact const's spread rests on never happening.
 * So an exact source may widen to a target whose every optional key it lacks is `readonly`, and is
 * reported when one is writable (exactWidening). A writable index signature in the target is a writable
 * optional key it lacks too, which closes `Record<string, unknown>` (exactIndexWidening). A parameter is
 * a relation position like any other. The amendment holds at the site's top, the value exactConst
 * judged; what it holds is judged as any other source's parts.
 *
 * A parameter of a default-library function that only reads it, Object.values among them, counts as a
 * readonly view for those two reports (amended ruling (a)): the consumer can't make lib's parameter readonly,
 * and the call keeps no view to write through. The list, why each entry only reads, and how a callee is
 * resolved to lib's own declaration rather than matched by name are in readonly_view_function.go.
 * optionalWidening, an inexact source, is judged at those parameters as anywhere else.
 *
 * exactConst reads an imported const's initializer in its own file, so the rule stays on
 * TypeReachContents.
 *
 * # A key typed `unknown` (#835xbe4)
 *
 * Every value is an `unknown`, so a missing optional key typed exactly `unknown` can't misdescribe what a
 * source hides, and it is skipped. Not for an exact source, nor anywhere in what one holds: a write through
 * `loose: { url?: unknown }` gives an exact value a key that a later `readonly url?: string` view, admitted
 * above, then reads as a string. There the readonly rule holds, `unknown` included. A key holding `any` stays
 * reported: a hidden value read as `any` flows unchecked wherever it is assigned, and a third party's `any`
 * is the consumer's to accept in its own settings.
 *
 * # A key the source's index signature types (#wpgc9jy)
 *
 * The hole is a value the source holds under a key its type doesn't name, read through the target's optional key
 * at a type that misdescribes it. A source with an index signature names every key it applies to: `Record<string,
 * string>` types whatever it holds under `'en-US'` as a string, so seen as Next's `Languages<string>`, whose
 * `'en-US'?: string` it lacks, no hidden value can be read at another type. A missing optional key is skipped when
 * the source's own index signature applies to the key's name, as the checker decides it (getApplicableIndexInfo,
 * a symbol-named key asked as a symbol), and the signature's value type is assignable to the key's type. The
 * source's signature, never the target's: the target's says what the view accepts, not what the value holds. A
 * source with no signature for the name, `${number}` against `'en-US'`, or one whose value type the key does not
 * accept, `Record<string, number>` or `Record<string, unknown>` against a string key, stays reported.
 *
 * # Noise, measured before it counts
 *
 * Expected to be the noisiest of the set: an options bag declared narrowly and passed to a wide options
 * type (`fetch(url, init)`, `init: { method: string }`) reports once per such call. That is the hole,
 * faithfully. Per #drbrp8c's ruling, the hundred measures it before it counts toward readiness.
 *
 * # No fix
 *
 * The repair is a type or a construction only the author can choose.
 */
var NoOptionalWidening = rule.Rule[rule.NoOptions]{
	Name: "adamic/no-optional-widening",
	// The checker resolves a callee to the default library's own function (isReadonlyViewArgument), and the
	// compiler options' `lib` with the library read answer whether a declaration is lib's.
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
			return nil
		}
		typeChecker := ruleContext.TypeChecker
		walker := flow.WalkerFor(ruleContext)
		// The judge, what it reads and what it reports are made once per file and set at each site, not a
		// closure per site (#m6tyg79).
		var exactAtTop bool
		var readonlyView bool
		var missing *ast.Symbol
		var writableIndex *checker.IndexInfo
		judge := func(pair flow.Pair) (bool, bool) {
			if flow.IsClassInstance(pair.Target) {
				return false, false
			}
			if pair.Target.Flags()&checker.TypeFlagsObject == 0 ||
				pair.Source.Flags()&(checker.TypeFlagsUnion|checker.TypeFlagsAny) != 0 {
				return false, true
			}
			// A tuple's optional element is a position its fixed length rules out: tsc refuses `[number]`
			// as `[]`, so a value typed `[]` holds no element 0 (probe t6 on #drbrp8c). A function's optional
			// members stay judged, since Object.assign can hand a function any of them (probe t5).
			if flow.IsArrayLike(typeChecker, pair.Target) {
				return false, true
			}
			apparent := checker.CheckerGetApparentType(typeChecker, pair.Source)
			if apparent == nil || apparent.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 {
				return false, true
			}
			exact := exactAtTop && len(pair.Path) == 0
			for _, property := range checker.CheckerGetPropertiesOfType(typeChecker, pair.Target) {
				if property.Flags()&ast.SymbolFlagsOptional == 0 ||
					checker.CheckerGetPropertyOfType(typeChecker, apparent, property.Name()) != nil {
					continue
				}
				// An exact source's missing key is absent, and a readonly view can't write it.
				if exact && (readonlyView || checker.CheckerIsReadonlySymbol(typeChecker, property)) {
					continue
				}
				// A key typed `unknown` reads every hidden value truly. Not anywhere under an exact source,
				// whose parts a member path can reach as exact in turn, so a write there is the hole.
				if !exactAtTop &&
					checker.CheckerGetTypeOfSymbol(typeChecker, property).Flags()&checker.TypeFlagsUnknown != 0 {
					continue
				}
				// The source's own index signature already types whatever it holds under this key's name.
				if sourceIndexTypesKey(typeChecker, apparent, property) {
					continue
				}
				missing = property
				return true, false
			}
			if exact && !readonlyView {
				for _, index := range typeChecker.GetIndexInfosOfType(pair.Target) {
					if !index.IsReadonly() {
						writableIndex = index
						return true, false
					}
				}
			}
			return false, true
		}
		return walker.Listeners(func(site flow.Site) {
			if site.Spread || site.Method {
				// A spread into a literal and a literal's method are invariant-mutable's; see flow.Site.
				return
			}
			if site.Fresh {
				return
			}
			exactAtTop, missing, writableIndex = exactConst(typeChecker, site.Node), nil, nil
			readonlyView = exactAtTop && isReadonlyViewArgument(typeChecker, ruleContext.Program, site.Node)
			found, wrong := walker.Walk(site, judge)
			if !wrong {
				return
			}
			slot := slotText(ruleContext.SourceFile, site.Node, found.Path)
			source := type_checking.StableTypeText(typeChecker, found.Source)
			target := type_checking.StableTypeText(typeChecker, found.Target)
			if writableIndex != nil {
				ruleContext.ReportNode(site.Node, rule.Message{
					Id: "exactIndexWidening",
					Description: exactIndexWideningText.Render(map[string]string{
						"slot":    slot,
						"source":  source,
						"target":  target,
						"keyType": type_checking.StableTypeText(typeChecker, writableIndex.KeyType()),
					}),
				})
				return
			}
			property := type_checking.StablePropertyName(missing.Name())
			if exactAtTop && len(found.Path) == 0 {
				ruleContext.ReportNode(site.Node, rule.Message{
					Id: "exactWidening",
					Description: exactWideningText.Render(map[string]string{
						"slot":     slot,
						"source":   source,
						"target":   target,
						"property": property,
					}),
				})
				return
			}
			ruleContext.ReportNode(site.Node, rule.Message{
				Id: "optionalWidening",
				Description: noOptionalWideningText.Render(map[string]string{
					"slot":     slot,
					"source":   source,
					"target":   target,
					"property": property,
					"propertyType": type_checking.StableTypeText(
						typeChecker,
						checker.CheckerGetTypeOfSymbol(typeChecker, missing),
					),
				}),
			})
		})
	},
}

// sourceIndexTypesKey reports whether source, a source's apparent type, has an index signature that applies to
// property's name and whose value type property's type accepts (see "A key the source's index signature types").
func sourceIndexTypesKey(typeChecker *checker.Checker, source *checker.Type, property *ast.Symbol) bool {
	keyType := typeChecker.GetStringLiteralType(property.Name())
	if strings.HasPrefix(property.Name(), ast.InternalSymbolNamePrefix+"@") {
		keyType = typeChecker.GetESSymbolType()
	}
	index := checker.CheckerGetApplicableIndexInfo(typeChecker, source, keyType)
	return index != nil && checker.CheckerIsTypeAssignableTo(typeChecker, index.ValueType(),
		checker.CheckerGetTypeOfSymbol(typeChecker, property))
}
