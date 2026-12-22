package adamic

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
	"github.com/system-inc/cohere/policy"
)

// noUncheckedCastText is the rule's message, whose wording lives in
// `policy/messages/typescript/no-unchecked-cast.json`.
var noUncheckedCastText = policy.MessageOf("adamic/no-unchecked-cast", "uncheckedCast")

// noUncheckedCastUnderTscText is uncheckedCast when no runtime check is emitted, from the same file: the
// default's last sentence, that Adamic checks a union downcast, is false on tsc and points at the wrong fix.
var noUncheckedCastUnderTscText = policy.MessageOf("adamic/no-unchecked-cast", "uncheckedCastUnderTsc")

// noUncheckedDowncastText is the message for a union downcast when no runtime check is emitted, from the same file.
var noUncheckedDowncastText = policy.MessageOf("adamic/no-unchecked-cast", "uncheckedDowncast")

// brandMintOutsideItsModuleText is the message for a mint of a primitive's brand outside the module that declares
// it, from the same file, naming that module.
var brandMintOutsideItsModuleText = policy.MessageOf("adamic/no-unchecked-cast", "brandMintOutsideItsModule")

// brandKeyDeclaredInManyModulesText is the message for a mint of a brand whose phantom key a module other than its
// own declares too, from the same file, naming the key and every file that declares it.
var brandKeyDeclaredInManyModulesText = policy.MessageOf("adamic/no-unchecked-cast", "brandKeyDeclaredInManyModules")

// brandKeyMintedOutsideItsOwnerText is the message for a mint of a mapped brand that adds a key another module owns,
// from the same file, naming the key and that module.
var brandKeyMintedOutsideItsOwnerText = policy.MessageOf("adamic/no-unchecked-cast", "brandKeyMintedOutsideItsOwner")

// brandKeyOwnedByManyModulesText is the message for a mint of a mapped brand that adds a key whose owning aliases sit
// in more than one module, from the same file, naming the key and those modules.
var brandKeyOwnedByManyModulesText = policy.MessageOf("adamic/no-unchecked-cast", "brandKeyOwnedByManyModules")

// brandTypeSharesItsKeyText is the message on an alias owning a mapped brand's key that an alias in another module
// owns too, from the same file, naming the key and every module owning it.
var brandTypeSharesItsKeyText = policy.MessageOf("adamic/no-unchecked-cast", "brandTypeSharesItsKey")

// uncheckedCastText is the message for a cast nothing could check, chosen from the option here and nowhere
// else: Adamic's names the union downcast it checks as the way out, and tsc's names a type guard instead.
func uncheckedCastText(settings NoUncheckedCastOptions) policy.MessageHandle {
	if settings.RuntimeChecksEmitted {
		return noUncheckedCastText
	}
	return noUncheckedCastUnderTscText
}

// NoUncheckedCastOptions says whether the program's compiler backs a union downcast with a runtime check.
type NoUncheckedCastOptions struct {
	// RuntimeChecksEmitted is true for a program Adamic compiles, which checks a union downcast at runtime
	// and panics when it fails, and false for one that runs on tsc, which emits nothing for a cast, so every
	// union downcast is as unchecked as any other narrowing. True when absent: Adamic's meaning.
	RuntimeChecksEmitted bool `json:"runtimeChecksEmitted"`
}

// DefaultNoUncheckedCastOptions is the rule's meaning with nothing configured: Adamic's, where a union
// downcast is checked.
func DefaultNoUncheckedCastOptions() NoUncheckedCastOptions {
	return NoUncheckedCastOptions{RuntimeChecksEmitted: true}
}

// DecodeNoUncheckedCastOptions reads the rule's options over its defaults. Hand-rolled rather than
// rule.DecodeOptionsInto, which would decode an absent runtimeChecksEmitted to false and turn a bare
// severity into the strict reading.
func DecodeNoUncheckedCastOptions(raw []byte) (NoUncheckedCastOptions, error) {
	options := DefaultNoUncheckedCastOptions()
	if len(raw) == 0 {
		return options, nil
	}
	if unmarshalOptionsError := rule.UnmarshalOptions(raw, &options); unmarshalOptionsError != nil {
		return options, unmarshalOptionsError
	}
	return options, nil
}

// CheckedDowncastNote is the note a cast Adamic compiles to a runtime check records: counted under
// --coverage, never a finding, so readiness does not fail on it.
const CheckedDowncastNote = "checked downcast"

/*
 * NoUncheckedCast reports a cast the runtime could not check (#drbrp8c).
 *
 *     invalid: load() as User                  unknown to an interface: no tag to confirm it
 *     invalid: value as unknown as User        the outer cast is the unchecked one
 *     invalid: JSON.parse(text) as User        any, cast to anything, is a guess
 *     valid:   shape as Circle                 a union member with a discriminant: a checked downcast
 *     valid:   dog as Animal                   an upcast; invariant-mutable judges what it widens
 *     valid:   [1, 2] as const
 *     valid:   text as unknown as EmailAddressType   a brand's mint, in the module that declares the brand
 *
 * # What is allowed, and what Adamic does with it
 *
 * - `as const`, and a cast to the same type.
 * - An upcast: the source is assignable to the target. Nothing is claimed that tsc did not prove, and
 *   flow.Walker offers it to invariant-mutable, nominal-class and no-optional-widening as a site.
 * - A checked downcast: the source is a union, the target keeps some of its members, and the runtime can
 *   tell every kept member from every dropped one, by a property whose unit literal differs between them,
 *   by typeof, or by instanceof. Adamic compiles it to a check that panics (adamic docs/0.1.md, decision
 *   5), so it is no hole. It is counted as a note, CheckedDowncastNote, and not reported.
 * - A brand mint in the module that declares the brand: `text as unknown as EmailAddressType`, where
 *   EmailAddressType is `string & { readonly __emailAddress: undefined }` declared in the same file. Recognized
 *   by Adamic's predicate (brandMintOf), admitted only over a primitive base, and named in the run's account
 *   (rule.Context.BrandMinted), so a program can count its mints. The same mint in any other file is reported,
 *   naming the module that may mint it (#gvecn08, ruled on #c9cnbv3). So is a mint whose phantom key another
 *   module declares too, since a brand is structural (phantomKeyIndex), which makes the verdict read every file
 *   and keys it on the program fingerprint. A mint checks nothing on Adamic or on tsc alike, so
 *   runtimeChecksEmitted leaves it as it is. A brand written once for a union of keys,
 *   `Base & { readonly [Key in Validation]: undefined }`, is minted the same way (mappedPhantomBrand,
 *   #x4mtxmv), each key in the module exporting the alias naming it with no smaller alias's keys inside its own, as
 *   `export type EmailAddressType = ValidatedType<string, 'EmailAddress'>`, and a key no alias names in the
 *   mapped alias's own module (brandKeyOwners, #9crvbxd). A cast mints only the keys its source doesn't
 *   already carry, so a nested format is made from its parent's value. A key two modules own is minted in
 *   neither, and each alias owning it is reported, so the ownership, read from every file, keys the verdict
 *   on the program fingerprint too. A brand whose phantom members sit inside a mark keyed by a symbol only its
 *   module names, `Base & { readonly [validated]: { readonly [Key in Validation]: undefined } }`, is minted
 *   and owned the same way by the literals inside the mark (markedBrand, #dbm1b37), by a plain cast as well as
 *   through unknown, and over object fields too, when every field is readonly and the value is lib's
 *   `Object.freeze` of them: `Object.freeze(fields) as CalendarDateType`. A spread copies a mark with its
 *   fields open to change, so every other making of a marked value is adamic/no-mark-construction's to report.
 * - A pattern-guarded cast, or decoder, by Adamic's ruling on #97kzdhp (`Adamic.md#narrowing.pattern-proves-template`):
 *   `stampPattern.test(value) ? (value as StampType) : undefined`, where StampType is a template literal type of
 *   `${number}` placeholders and every string the anchored literal pattern matches is one tsc reads as it
 *   (patternProof, templatePatternRefusal). It trusts lib's RegExp `test` to answer, and holds only beside
 *   adamic/no-instanceof-redefinition, which reports each write to `RegExp.prototype.test` or to a pattern's `test`
 *   (patternRegExpTest). Only the true side is proven, so `value is StampType`
 *   over the same test stays refused by adamic/no-type-predicate. It is counted as a note, PatternProvenCastNote,
 *   under either setting, since the test runs on tsc as on Adamic. A cast in the true arm of a test that doesn't
 *   prove it reports patternDoesNotProve, naming why.
 *
 * # runtimeChecksEmitted
 *
 * The checked downcast is checked only where a compiler emits the check. tsc emits none, so in a project
 * that runs on tsc `value as string`, where value is `string | true`, is as unchecked as `load() as User`.
 * With `runtimeChecksEmitted: false` the rule says so: every checked downcast is reported, with a message
 * naming the type guard to write instead (#mdccedj). Measured on ahra, www-phi-health, api-phi-health and
 * www-ahra-ai, typescript-eslint's no-unsafe-type-assertion reported 71 such sites this rule passed, and
 * 28 of them were real bugs. Absent, it is true, and the rule reads as it always has.
 *
 * Everything else is reported, `as unknown as T` and `as NonNullable<T>` included. A source typed `any`
 * is assignable to every target, so it is caught before the upcast test: the cast is the only claim the
 * value's type ever gets.
 *
 * The checked forms are this rule's judgment for now. #bw3xg7c decides Adamic's escape hatches against
 * the readiness survey's counts, and may widen or narrow them; checkedDowncast is the one place to change.
 *
 * # No fix
 *
 * The repair is where the value comes from, which the cast hides.
 */
var NoUncheckedCast = rule.Rule[NoUncheckedCastOptions]{
	Name:             "adamic/no-unchecked-cast",
	NeedsTypeChecker: true,
	// A mint's verdict reads which files declare its phantom keys, every file the program holds
	// (phantomKeysOf), and the fingerprint keys its findings on exactly that, named from the current directory.
	// Reading every file's bodies is what no shape covers, so the rule is keyed on its closure's contents beside
	// the fingerprint, as every rule with a program fingerprint and the checker is. A pattern proof asks whether a
	// test calls the default library's RegExp method (patternTestRefusal). The fingerprint follows the imports of
	// each file holding a phantom-shaped mapped alias, or an alias that may own one's keys (import_closure), the file
	// it is handed among them, and those aliases are found by resolving other files' imports (brandOwnerCandidates).
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution |
		rule.ReadsOtherFiles,
	ProgramFingerprint: noUncheckedCastFingerprint,

	Run: func(ruleContext rule.Context, options rule.Given[NoUncheckedCastOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
			return nil
		}
		settings, configured := options.Read()
		if !configured {
			settings = DefaultNoUncheckedCastOptions()
		}
		typeChecker := ruleContext.TypeChecker
		report := func(node *ast.Node, text policy.MessageHandle, source *checker.Type, target *checker.Type) {
			ruleContext.ReportNode(node, rule.Message{
				Id: text.Id,
				Description: text.Render(map[string]string{
					"source": typeChecker.TypeToString(source),
					"target": typeChecker.TypeToString(target),
				}),
			})
		}
		judge := func(node *ast.Node) {
			typeNode := node.Type()
			if typeNode == nil || ast.IsConstTypeReference(typeNode) {
				return
			}
			source := typeChecker.GetTypeAtLocation(node.Expression())
			target := checker.CheckerGetTypeFromTypeNode(typeChecker, typeNode)
			if source == nil || target == nil || source == target {
				return
			}
			// A primitive's brand is minted in the one module that declares it, and only there, and so is a marked
			// brand over frozen readonly fields; any other object's brand, or one no single module declares, keeps
			// the refusal every unchecked cast gets below.
			if mint, minted := brandMintOf(typeChecker, node, target); minted && ruleContext.Program != nil &&
				(mint.overPrimitive() || overFrozenFields(typeChecker, ruleContext.Program, mint)) {
				if module := mint.declaringModule(); module != nil &&
					judgeBrandMint(ruleContext, node, target, mint, module) {
					return
				}
			}
			// An `any` anywhere in the source (`any`, `any[]`, `Promise<any>`) is assignable to everything, so
			// the upcast test would pass it: the cast is the only claim the value's type gets, and nothing
			// checks it. The consumers showed `result.rows as RowType[]` on an `any[]` passing every rule.
			if !type_checking.CanBeUnsafeAssignment(typeChecker, source) {
				// A fresh object literal's type carries its freshness, and tsc refuses a fresh literal with a key
				// its target lacks, so `{ ...init, duplex: 'half' } as RequestInit` would read as no upcast.
				// Dropping a key the target does not declare is width subtyping, which Adamic's relation
				// accepts (adamic docs/rulings.md:14), so the literal is widened first, as typescript-eslint's
				// no-unsafe-type-assertion widens it. A shared key of the wrong type still fails.
				assignableSource := source
				if type_checking.IsObjectType(source) &&
					checker.ObjectFlagsOfType(source)&checker.ObjectFlagsObjectLiteral != 0 {
					assignableSource = checker.CheckerGetWidenedType(typeChecker, source)
				}
				if checker.CheckerIsTypeAssignableTo(typeChecker, assignableSource, target) {
					return
				}
				if checkedDowncast(typeChecker, source, target) {
					if settings.RuntimeChecksEmitted {
						ruleContext.Note(CheckedDowncastNote)
						return
					}
					report(node, noUncheckedDowncastText, source, target)
					return
				}
				// A pattern test proves its true side on Adamic and on tsc alike, since the test itself runs, so
				// runtimeChecksEmitted leaves it as it is.
				cast := patternCast{
					typeChecker: typeChecker,
					sourceFile:  ruleContext.SourceFile,
					source:      source,
					target:      target,
				}
				if tested, reason := patternProof(cast, ruleContext.Program, node); tested {
					if reason == "" {
						ruleContext.Note(PatternProvenCastNote)
						return
					}
					ruleContext.ReportNode(node, rule.Message{
						Id: patternDoesNotProveText.Id,
						Description: patternDoesNotProveText.Render(map[string]string{
							"source": typeChecker.TypeToString(source),
							"target": typeChecker.TypeToString(target),
							"reason": reason,
						}),
					})
					return
				}
			} else if target.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0 ||
				type_checking.IsTypeUnknownArrayType(target, typeChecker) {
				// Only an any or unknown at the target's top passes: one held below it, as `BaseModule<any>[]`
				// or `GraphQLObjectType<any, any, any>`, is still reported, since Adamic refuses explicit any at
				// every position, type arguments included (adamic docs/rulings.md:39).
				return
			}
			report(node, uncheckedCastText(settings), source, target)
		}
		return rule.Listeners{
			ast.KindAsExpression:            judge,
			ast.KindTypeAssertionExpression: judge,
			ast.KindTypeAliasDeclaration: func(node *ast.Node) {
				if ruleContext.Program != nil {
					reportSharedBrandKeys(ruleContext, node)
				}
			},
		}
	},
}

// reportSharedBrandKeys reports alias for each mapped brand key it owns that an alias in another module owns too: such
// a key is minted nowhere, and naming each owner is how the program learns which one to keep.
func reportSharedBrandKeys(ruleContext rule.Context, alias *ast.Node) {
	// Only an alias at a module's top, written as a reference, may own a key (brandOwnerCandidates).
	if alias.Parent != ruleContext.SourceFile.AsNode() || alias.Type() == nil ||
		alias.Type().Kind != ast.KindTypeReference {
		return
	}
	keys, files := brandKeyOwnersOf(ruleContext.Program, ruleContext.TypeChecker).sharedKeys(alias)
	for _, key := range keys {
		modules := make([]string, 0, len(files[key]))
		for _, file := range files[key] {
			modules = append(modules, modulePathFrom(ruleContext.SourceFile, file))
		}
		ruleContext.ReportNode(alias.Name(), rule.Message{
			Id: brandTypeSharesItsKeyText.Id,
			Description: brandTypeSharesItsKeyText.Render(map[string]string{
				"alias":   alias.Name().Text(),
				"key":     key,
				"modules": strings.Join(modules, ", "),
			}),
		})
	}
}

// judgeBrandMint admits a recognized mint of a primitive's brand, declared whole in module, when the key seal holds
// and the mint is module's own, and names it in the run's account. A key declared in another module refuses it
// first, naming every file that declares the key, since no one module seals it; a mint in any other file is refused
// naming the module that may make it, and a mapped brand's mint is judged key by key (judgeMappedBrandMint). It
// returns false, judging nothing, for a written-out mint of a key a mapped phantom type in its own module admits:
// that is no mint of the mapped brand, and the cast keeps the plain refusal.
func judgeBrandMint(
	ruleContext rule.Context,
	node *ast.Node,
	target *checker.Type,
	mint brandMint,
	module *ast.SourceFile,
) bool {
	typeChecker := ruleContext.TypeChecker
	index := phantomKeysOf(ruleContext.Program)
	for _, key := range mint.keys {
		files, admittedByMapped := index.declaringFiles(typeChecker, key)
		// A mint's own declaration is always among them: a written member's own file, or the mapped alias's, which
		// admits every key its brand has (mappedPhantomBrand).
		ownOnly := !slices.ContainsFunc(files, func(file string) bool { return file != module.FileName().AsString() })
		if ownOnly && mint.mapped == nil && admittedByMapped {
			return false
		}
		if ownOnly {
			continue
		}
		modules := make([]string, 0, len(files))
		for _, file := range files {
			modules = append(modules, modulePathFrom(ruleContext.SourceFile, file))
		}
		ruleContext.ReportNode(node, rule.Message{
			Id: brandKeyDeclaredInManyModulesText.Id,
			Description: brandKeyDeclaredInManyModulesText.Render(map[string]string{
				"source":  typeChecker.TypeToString(mint.value),
				"target":  typeChecker.TypeToString(target),
				"key":     key,
				"modules": strings.Join(modules, ", "),
			}),
		})
		return true
	}
	if mint.mapped != nil {
		judgeMappedBrandMint(ruleContext, node, target, mint, module)
		return true
	}
	if module != ruleContext.SourceFile {
		reportBrandMintOutsideItsModule(ruleContext, node, target, mint, module)
		return true
	}
	ruleContext.BrandMinted(node, typeChecker.TypeToString(target))
	return true
}

// judgeMappedBrandMint admits a recognized mint of a mapped brand, whose alias module declares, when the cast's file
// owns every key the cast adds, and names it in the run's account (brandKeyOwners). A key the source already carries
// is no key it adds, so a cast adding none mints nothing and is admitted unnamed. An added key with owners in two
// modules refuses it, one another module owns refuses it naming that module, and one no alias owns refuses it outside
// module, the mapped alias's own.
func judgeMappedBrandMint(
	ruleContext rule.Context,
	node *ast.Node,
	target *checker.Type,
	mint brandMint,
	module *ast.SourceFile,
) {
	typeChecker := ruleContext.TypeChecker
	ownership := brandKeyOwnersOf(ruleContext.Program, typeChecker)
	carried := carriedMappedKeys(typeChecker, mint.value, mint.mapped)
	added := false
	for _, key := range mint.keys {
		if slices.Contains(carried, key) {
			continue
		}
		added = true
		owners := ownership.owningFiles(mint.mapped, key)
		switch {
		case len(owners) > 1:
			modules := make([]string, 0, len(owners))
			for _, file := range owners {
				modules = append(modules, modulePathFrom(ruleContext.SourceFile, file))
			}
			ruleContext.ReportNode(node, rule.Message{
				Id: brandKeyOwnedByManyModulesText.Id,
				Description: brandKeyOwnedByManyModulesText.Render(map[string]string{
					"source":  typeChecker.TypeToString(mint.value),
					"target":  typeChecker.TypeToString(target),
					"key":     key,
					"modules": strings.Join(modules, ", "),
				}),
			})
			return
		case len(owners) == 1 && owners[0] != ruleContext.SourceFile.FileName().AsString():
			ruleContext.ReportNode(node, rule.Message{
				Id: brandKeyMintedOutsideItsOwnerText.Id,
				Description: brandKeyMintedOutsideItsOwnerText.Render(map[string]string{
					"source": typeChecker.TypeToString(mint.value),
					"target": typeChecker.TypeToString(target),
					"key":    key,
					"module": modulePathFrom(ruleContext.SourceFile, owners[0]),
				}),
			})
			return
		case len(owners) == 0 && module != ruleContext.SourceFile:
			reportBrandMintOutsideItsModule(ruleContext, node, target, mint, module)
			return
		}
	}
	if added {
		ruleContext.BrandMinted(node, typeChecker.TypeToString(target))
	}
}

// reportBrandMintOutsideItsModule refuses mint at node, made outside module, the one that may make it, naming that.
func reportBrandMintOutsideItsModule(
	ruleContext rule.Context,
	node *ast.Node,
	target *checker.Type,
	mint brandMint,
	module *ast.SourceFile,
) {
	ruleContext.ReportNode(node, rule.Message{
		Id: brandMintOutsideItsModuleText.Id,
		Description: brandMintOutsideItsModuleText.Render(map[string]string{
			"source": ruleContext.TypeChecker.TypeToString(mint.value),
			"target": ruleContext.TypeChecker.TypeToString(target),
			"module": modulePathFrom(ruleContext.SourceFile, module.FileName().AsString()),
		}),
	})
}

// checkedDowncast is a cast from a union to some of its members that the runtime can check.
func checkedDowncast(typeChecker *checker.Checker, source *checker.Type, target *checker.Type) bool {
	if source.Flags()&checker.TypeFlagsUnion == 0 {
		return false
	}
	targetMembers := []*checker.Type{target}
	if target.Flags()&checker.TypeFlagsUnion != 0 {
		targetMembers = target.Types()
	}
	var kept []*checker.Type
	var dropped []*checker.Type
	for _, member := range source.Types() {
		if containsIdentical(typeChecker, targetMembers, member) {
			kept = append(kept, member)
		} else {
			dropped = append(dropped, member)
		}
	}
	// Every target member must be a source member, or the cast claims something the union never held.
	if len(kept) != len(targetMembers) || len(kept) == 0 {
		return false
	}
	for _, keep := range kept {
		for _, drop := range dropped {
			if !distinguishable(typeChecker, keep, drop) {
				return false
			}
		}
	}
	return true
}

func containsIdentical(typeChecker *checker.Checker, types []*checker.Type, wanted *checker.Type) bool {
	for _, candidate := range types {
		if candidate == wanted || checker.CheckerIsTypeIdenticalTo(typeChecker, candidate, wanted) {
			return true
		}
	}
	return false
}

// distinguishable is two union members a runtime check can tell apart: by typeof, by a property whose
// unit literal differs, or by instanceof a class one is and the other is not.
func distinguishable(typeChecker *checker.Checker, left *checker.Type, right *checker.Type) bool {
	if typeofClass(left) != typeofClass(right) {
		return true
	}
	if typeofClass(left) != "object" {
		// Two members of one primitive class: literals of it, told apart by ===.
		return isUnitLiteral(left) && isUnitLiteral(right)
	}
	if flow.IsClassInstance(left) && !flow.IsClassInstance(right) ||
		!flow.IsClassInstance(left) && flow.IsClassInstance(right) {
		return true
	}
	if flow.IsClassInstance(left) && flow.IsClassInstance(right) && classSymbol(left) != classSymbol(right) &&
		!derivesFrom(typeChecker, declaredClassType(typeChecker, left), classSymbol(right), map[*ast.Symbol]bool{}) &&
		!derivesFrom(typeChecker, declaredClassType(typeChecker, right), classSymbol(left), map[*ast.Symbol]bool{}) {
		return true
	}
	for _, property := range checker.CheckerGetPropertiesOfType(typeChecker, left) {
		other := checker.CheckerGetPropertyOfType(typeChecker, right, property.Name())
		if other == nil {
			continue
		}
		leftType := checker.CheckerGetTypeOfSymbol(typeChecker, property)
		rightType := checker.CheckerGetTypeOfSymbol(typeChecker, other)
		if isUnitLiteral(leftType) && isUnitLiteral(rightType) &&
			!checker.CheckerIsTypeIdenticalTo(typeChecker, leftType, rightType) {
			return true
		}
	}
	return false
}

// typeofClass is what `typeof` would say of a value of the type, with null told apart from object.
func typeofClass(valueType *checker.Type) string {
	flags := valueType.Flags()
	switch {
	case flags&checker.TypeFlagsStringLike != 0:
		return "string"
	case flags&checker.TypeFlagsNumberLike != 0:
		return "number"
	case flags&checker.TypeFlagsBooleanLike != 0:
		return "boolean"
	case flags&checker.TypeFlagsBigIntLike != 0:
		return "bigint"
	case flags&checker.TypeFlagsESSymbolLike != 0:
		return "symbol"
	case flags&(checker.TypeFlagsUndefined|checker.TypeFlagsVoid) != 0:
		return "undefined"
	case flags&checker.TypeFlagsNull != 0:
		return "null"
	}
	return "object"
}

func isUnitLiteral(valueType *checker.Type) bool {
	return valueType.Flags()&(checker.TypeFlagsStringLiteral|checker.TypeFlagsNumberLiteral|
		checker.TypeFlagsBooleanLiteral|checker.TypeFlagsEnumLiteral|checker.TypeFlagsUndefined|
		checker.TypeFlagsNull) != 0
}
