package adamic

import (
	"crypto/sha256"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
	"github.com/system-inc/cohere/policy"
)

// noOptionalWideningName is the rule's name for what its own value can't name: exactConstGuards, which
// NoOptionalWidening's Guards holds, so reading NoOptionalWidening.Name there would be an initialization cycle. The
// registry reads the Name field as written, so it stays a literal, and TestNoOptionalWideningNameIsOneName holds the
// two equal.
const noOptionalWideningName = "adamic/no-optional-widening"

// The rule's messages, whose wording lives in `policy/messages/typescript/no-optional-widening.json`: a hidden key
// read through the view, and, for an exact source, a key written through it.
var (
	noOptionalWideningText = policy.MessageOf(noOptionalWideningName, "optionalWidening")
	exactWideningText      = policy.MessageOf(noOptionalWideningName, "exactWidening")
	exactIndexWideningText = policy.MessageOf(noOptionalWideningName, "exactIndexWidening")
)

// NoOptionalWideningOptions are the dependency members the rule leaves unjudged when they are missing.
type NoOptionalWideningOptions struct {
	// UncheckedMembers names each optional member by its package, version and declaration, the reason for it
	// written beside the option where it is set.
	UncheckedMembers []PackageAllowance `json:"uncheckedMembers"`
}

// DecodeNoOptionalWideningOptions reads the rule's one option element, refusing an unknown key and an entry missing
// its package, version or declaration (checkPackageAllowances).
func DecodeNoOptionalWideningOptions(raw []byte) (NoOptionalWideningOptions, error) {
	var options NoOptionalWideningOptions
	if len(raw) == 0 {
		return options, nil
	}
	if unmarshalOptionsError := rule.UnmarshalOptions(raw, &options); unmarshalOptionsError != nil {
		return options, unmarshalOptionsError
	}
	return options, checkPackageAllowances("uncheckedMembers", options.UncheckedMembers)
}

// noOptionalWideningFingerprint is the installed versions of the packages uncheckedMembers names
// (packageAllowancesFingerprint), which the verdict reads beyond the file's import closure.
func noOptionalWideningFingerprint(
	program rule.Program,
	options rule.Given[NoOptionalWideningOptions],
) [sha256.Size]byte {
	settings, _ := options.Read()
	return packageAllowancesFingerprint(program, settings.UncheckedMembers)
}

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
 * A fresh literal carries exactly its keys, and nobody else holds it.
 *
 * A class instance target is nominal-class's while that rule is on for the file and at least as severe there. A value
 * that is no instance, `wide` seen as `class Options { x = 1; y?: number }`, and an instance with other type arguments,
 * `Box<{ x: number }>` as a `Box<{ x: number; y?: number }>`, are both its to report. Where it's off nobody else would,
 * and where it only warns its warning would stand in for this rule's error, so there this rule judges the class as any
 * object (classSites, #pkjhz78). It does too where nominal-class finds nothing wrong at the site, as in a union whose
 * other member only this rule reports: an object without `currency`, given to a parameter typed `Money | MoneyInit`,
 * whatever that rule's severity. A subclass seen as its base, which nominal-class accepts, isn't gone into at any
 * severity, as invariant-mutable has it, so turning that rule off adds no finding there.
 *
 * A `declare readonly` field that nothing creates, an injection token's `declare readonly type?: Value`, holds no value
 * to misdescribe, so the walk passes it by (flow.Walker's isNeverCreated). A `#` field the class only ever adds to and
 * never hands out runs right and is reported all the same, as nominal-class and invariant-mutable report it: proving
 * that nothing leaves would mean reading every use in the class.
 *
 * # A key the source's index signature types (#wpgc9jy)
 *
 * The hole is a value the source holds under a key its type doesn't name, read through the target's optional key
 * at a type that misdescribes it. A source with an index signature names every key it applies to: `Record<string,
 * string>` types whatever it holds under `'en-US'` as a string, so seen as Next's `Languages<string>`, whose
 * `'en-US'?: string` it lacks, no hidden value can be read at another type. A missing optional key is skipped when
 * the source's own index signature applies to the key's name, as the checker decides it (getApplicableIndexInfo,
 * a symbol-named key asked as a symbol), and types it as the key does, as Adamic ruled (sourceIndexTypesKey): the
 * signature's value type assignable to the key's type for a readonly key, and both ways for a writable one, whose
 * writes the index's readers then read, through a signature that is itself writable. The source's signature, never
 * the target's: the target's says what the view accepts, not what the value holds. A source with no signature for
 * the name, `${number}` against `'en-US'`, one whose value type the key does not accept, `Record<string, number>`
 * against a string key, or a writable key wider than the value type, stays reported, and so does a key that is or
 * holds `any`, either way, since `any` passes both directions vacuously. A site left clean this way
 * notes SourceIndexNote, so a census can list each one.
 *
 * # An async return (#12qds7t)
 *
 * A return in an async function hands the caller the returned value through the promise, so it is judged as the
 * sync form is: the returned value's awaited type against the awaited type of the annotation, read by the checker
 * (flow.ListenOptions.AwaitedReturns). `async (): Promise<{ x: number; y?: number }> => narrow` hides narrow's
 * undeclared keys behind an optional y as `(): { x: number; y?: number } => narrow` does.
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
 * a relation position like any other.
 *
 * A part of an exact source is exact where the member path naming it would be (Adamic's ruling on #wj299b1,
 * exactPartOf): every member on the way a readonly one, from `as const` or a readonly type, holding an object
 * literal written in place, past `satisfies` and `as const` and never a cast, or an exact value it names. Such a part
 * widens as the top does, only to readonly optional keys. A writable member on the way can be swapped, `First.inner
 * = hidden`, with no widening at the write, for a value hiding a key a readonly view then reads, so what it holds is
 * judged as any other source's parts. A source that is readonly itself admits nothing more: `as const` is a type, and
 * a write through a writable optional key of the view still lands on the value.
 *
 * A readonly member holds only while nothing views it as writable, which adamic/invariant-mutable refuses
 * (readonlyMadeWritable): `const view: { inner: Inner } = First; view.inner = hidden` swaps it as surely as a writable
 * member would. So a part, and a member path or a binding of one at the site's top (exactThroughMember), is trusted
 * only under the exact-const trust (trustsExactConsts), with this rule, adamic/no-hidden-key-write and
 * adamic/invariant-mutable on for every file the program lints and nowhere less severe than this rule is here, and a
 * repository that turns one off or down anywhere has each judged as any other source. A const named directly keeps its
 * amendment either way, since no member holds it.
 *
 * A listed library function's readonly view, below, counts at an exact part as at the top. No entry's parameter is
 * reached through a member's step today, so no row pins that choice.
 *
 * An element of a readonly tuple, and a value a container holds, are not trusted yet: an array literal and a `new
 * Map` are no exact value, so the walk's element and type-argument steps never follow a part exactPartOf holds exact,
 * and any part past them is judged as any other source's. It is a gap, for Adamic only if someone needs it.
 *
 * A parameter of a default-library function that only reads it, Object.values among them, counts as a
 * readonly view for those two reports (amended ruling (a)): the consumer can't make lib's parameter readonly,
 * and the call keeps no view to write through. The list, why each entry only reads, and how a callee is
 * resolved to lib's own declaration rather than matched by name are in readonly_view_function.go.
 * optionalWidening, an inexact source, is judged at those parameters as anywhere else.
 *
 * exactConst reads an imported const's initializer in its own file, by its nodes, which that file's shape holds.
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
 * # uncheckedMembers
 *
 * A dependency can declare an optional member that no value of ours is meant to carry and that only the
 * dependency reads, by an optional call or not at all: drizzle-orm 0.45.4's `SQLWrapper.shouldOmitSQLParens`,
 * which its SQL class leaves off, and @types/react's `propTypes`, which React 19 ignores on a function component.
 * The option names such a member as a package allowance (package_allowance.go), `{ "package": "drizzle-orm",
 * "version": "0.45.4", "declaration": "SQLWrapper.shouldOmitSQLParens" }`, and a missing optional key whose
 * declaration it names is passed over, for an exact source as for any other. Every other missing key at the same
 * pair is judged as before, so a widening is left alone only when the named members are all it adds. The version
 * is read from the package's own package.json where it is installed, and the findings are keyed on it, so the next
 * release reports until someone looks at it again. A member of the program's own, or of another package, with the
 * same name is judged as any other.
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
var NoOptionalWidening = rule.Rule[NoOptionalWideningOptions]{
	Name: "adamic/no-optional-widening",
	// The checker resolves a callee to the default library's own function (isReadonlyViewArgument), and the
	// compiler options' `lib` with the library read answer whether a declaration is lib's. An unchecked member's
	// declaration is named from a file the compiler found by searching node_modules, and its package's version is
	// read from that package's package.json, which no import closure holds, so the findings are keyed on the
	// versions (packageAllowancesFingerprint).
	NeedsTypeChecker: true,
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution |
		rule.ReadsOtherFiles,
	ProgramFingerprint: noOptionalWideningFingerprint,
	TypeReach:          rule.TypeReachShapes,
	// A part of an exact source is trusted only while the exact-const trust's guards are as severe everywhere, and a
	// class instance is left to nominal-class only where that rule is on for the file and as severe there.
	Guards: append(slices.Clone(exactConstGuards), classSitesGuard),

	Run: func(ruleContext rule.Context, options rule.Given[NoOptionalWideningOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
			return nil
		}
		typeChecker := ruleContext.TypeChecker
		walker := flow.WalkerFor(ruleContext)
		sites := classSitesOf(ruleContext, walker, noOptionalWideningName, flow.WalkOptions{})
		settings, _ := options.Read()
		// unchecked is whether a missing optional key is one the options name, asked only of a missing one.
		unchecked := func(property *ast.Symbol) bool {
			if len(settings.UncheckedMembers) == 0 {
				return false
			}
			declared, found := rule.PackageDeclarationOfSymbol(ruleContext.Program, property)
			return found && allowsDeclaration(ruleContext.Program, settings.UncheckedMembers, declared)
		}
		// The judge, what it reads and what it reports are made once per file and set at each site, not a
		// closure per site (#m6tyg79).
		var exactAtTop bool
		var readonlyView bool
		// exactSource is the site's source type, which an exact source's parts are read from (exactPartOf), and
		// exactMissing whether the part missing a key was exact.
		var exactSource *checker.Type
		var exactMissing bool
		var missing *ast.Symbol
		var writableIndex *checker.IndexInfo
		// indexTyped is whether the site's walk passed over a key only because the source's index signature typed it,
		// which a site left clean notes (SourceIndexNote).
		var indexTyped bool
		// partsTrusted is the exact-const trust, asked once and only when a walk first reaches a part exactPartOf
		// holds exact, so a file with none asks nothing of the guards.
		var partsTrust *exactConstTrust
		partsTrusted := func() bool {
			if partsTrust == nil {
				asked := trustsExactConsts(ruleContext)
				partsTrust = &asked
			}
			return partsTrust.held
		}
		// widens is the judge of one pair, whatever class it holds. It leaves what it finds in missing and
		// exactMissing, or in writableIndex.
		widens := func(pair flow.Pair) (bool, bool) {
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
			// A part of an exact source is exact where its member path would be, through readonly members alone, and
			// while the exact-const trust holds (#wj299b1).
			exact := exactAtTop && (len(pair.Path) == 0 ||
				exactPartOf(typeChecker, exactSource, pair.Path) && partsTrusted())
			for _, property := range checker.CheckerGetPropertiesOfType(typeChecker, pair.Target) {
				if property.Flags()&ast.SymbolFlagsOptional == 0 ||
					checker.CheckerGetPropertyOfType(typeChecker, apparent, property.Name()) != nil {
					continue
				}
				// A dependency's member the options name, at the version installed.
				if unchecked(property) {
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
				if sourceIndexTypesKey(typeChecker, ruleContext.Program, apparent, property) {
					indexTyped = true
					continue
				}
				missing, exactMissing = property, exact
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
		judge := func(pair flow.Pair) (bool, bool) {
			if !sites.goesInto(pair) {
				return false, false
			}
			return widens(pair)
		}
		return walker.ListenersWith(flow.ListenOptions{AwaitedReturns: true}, func(site flow.Site) {
			if site.Spread || site.Method {
				// A spread into a literal and a literal's method are invariant-mutable's; see flow.Site.
				return
			}
			if site.Fresh {
				return
			}
			// A member path, or a binding of one, is exact only while its readonly members are kept so.
			exactAtTop = exactConst(typeChecker, site.Node) &&
				(!exactThroughMember(typeChecker, site.Node) || partsTrusted())
			exactSource = site.Source
			readonlyView = exactAtTop && isReadonlyViewArgument(typeChecker, ruleContext.Program, site.Node)
			indexTyped = false
			found, wrong := sites.walk(site, judge)
			if !wrong {
				if indexTyped {
					ruleContext.Note(SourceIndexNote)
				}
				return
			}
			// Asked again of the pair found, since the walk may have judged others after it: a union whose every
			// member is wrong is reported by its first.
			missing, exactMissing, writableIndex = nil, false, nil
			widens(found)
			slot := slotText(ruleContext, site.Node, found.Path)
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
			if exactMissing {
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
