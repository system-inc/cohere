package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
	"github.com/system-inc/cohere/policy"
)

// The `@exact` contract's messages, beside the rule's others in `policy/messages/single-spread.json`.
var (
	inexactArgumentText        = policy.MessageOf(singleSpreadName, "inexactArgument")
	hiddenKeyArgumentText      = policy.MessageOf(singleSpreadName, "hiddenKeyArgument")
	spreadArgumentText         = policy.MessageOf(singleSpreadName, "spreadArgument")
	takenAsValueText           = policy.MessageOf(singleSpreadName, "takenAsValue")
	seenAsUntaggedText         = policy.MessageOf(singleSpreadName, "seenAsUntagged")
	untaggedBaseText           = policy.MessageOf(singleSpreadName, "untaggedBase")
	untaggedHeritageText       = policy.MessageOf(singleSpreadName, "untaggedHeritage")
	functionSeenAsUntaggedText = policy.MessageOf(singleSpreadName, "functionSeenAsUntagged")
	untaggedHereText           = policy.MessageOf(singleSpreadName, "untaggedHere")
	inexactFieldOverrideText   = policy.MessageOf(singleSpreadName, "inexactFieldOverride")
	decoratedExactText         = policy.MessageOf(singleSpreadName, "decoratedExact")
	unknownExactParameterText  = policy.MessageOf(singleSpreadName, "unknownExactParameter")

	// The `@exact` property's (exact_property.go).
	inexactPropertyText       = policy.MessageOf(singleSpreadName, "inexactProperty")
	hiddenKeyPropertyText     = policy.MessageOf(singleSpreadName, "hiddenKeyProperty")
	anyIntoExactPropertyText  = policy.MessageOf(singleSpreadName, "anyIntoExactProperty")
	castIntoExactPropertyText = policy.MessageOf(singleSpreadName, "castIntoExactProperty")
	writableExactPropertyText = policy.MessageOf(singleSpreadName, "writableExactProperty")
	inexactImplementationText = policy.MessageOf(singleSpreadName, "inexactImplementation")
	untaggedTypeArgumentText  = policy.MessageOf(singleSpreadName, "untaggedTypeArgument")

	// The marked readonly record's (exact_reading_marked_record.go), and on a property
	// (exact_reading_marked_record_property.go).
	inexactRecordArgumentText  = policy.MessageOf(singleSpreadName, "inexactRecordArgument")
	inexactRecordPropertyText  = policy.MessageOf(singleSpreadName, "inexactRecordProperty")
	exactRecordPropertyUseText = policy.MessageOf(singleSpreadName, "exactRecordPropertyUse")
)

// functionMembers are lib's members of a function that call it with arguments of their own choosing.
var functionMembers = []string{"apply", "bind", "call"}

// exactMember is a member of a type that some declaration of it tags `@exact`: its name, its symbol, and the
// positions any of its declarations tags.
type exactMember struct {
	name      string
	symbol    *ast.Symbol
	positions map[int]bool
}

// exactParameterListeners are what adamic/single-spread listens to for the `@exact` contract (exact_parameter.go):
// each call's arguments, each name of a tagged declaration that isn't a call, each declaration in a chain, and every
// slot the flow walker finds, for an instance seen as a type whose method isn't tagged and a value acquiring a tagged
// property (exact_property.go), with each assertion, type argument, property signature and implementing class the
// property's contract refuses, and each ExactType marker no condition lets count (exactMarkerJudge). In a program
// holding no `@exact` tag and no marker (tagged false, programHoldsExactContract) none of these can find anything, and
// only a field overriding one held exact is judged.
func exactParameterListeners(ruleContext rule.Context, program rule.Program, tagged bool) rule.Listeners {
	typeChecker := ruleContext.TypeChecker
	// Whether every class is nominal, which a call to a method declaring its result exact reads its receiver by.
	nominalClasses := exactNominalClasses(ruleContext)
	report := func(node *ast.Node, handle policy.MessageHandle, values map[string]string) {
		ruleContext.ReportNode(node, rule.Message{Id: handle.Id, Description: handle.Render(values)})
	}

	// judgeArgument reports a value reaching a tagged parameter that isn't exact, or whose type names a key the
	// parameter's leaves out.
	judgeArgument := func(value *ast.Node, slotType *checker.Type, parameter *ast.Node, carrier *ast.Node) {
		values := map[string]string{"parameter": parameter.Name().Text(), "callee": exactName(carrier)}
		if exactUndefined(typeChecker, value) {
			return
		}
		// A marked readonly record holds its values exact, so its argument is judged as the record's acquisition.
		if exactMarkedRecordParameter(typeChecker, parameter) != nil {
			if !exactMarkedRecordAcquired(typeChecker, nominalClasses, value, slotType) {
				report(value, inexactRecordArgumentText, values)
			}
			return
		}
		if !exactHeld(typeChecker, nominalClasses, value) {
			report(value, inexactArgumentText, values)
			return
		}
		if slotType == nil {
			return
		}
		valueType := typeChecker.GetTypeAtLocation(value)
		if !exactKeysFit(typeChecker, valueType, slotType) {
			values["source"] = typeChecker.TypeToString(valueType)
			values["target"] = typeChecker.TypeToString(slotType)
			report(value, hiddenKeyArgumentText, values)
		}
	}

	// judgeCall holds each argument at a tagged position to the contract. A callee of a union type is held to every
	// member's tags, since the value called may be any of them.
	judgeCall := func(call *ast.Node) {
		signature := typeChecker.GetResolvedSignature(call)
		if signature == nil {
			return
		}
		carriers := exactCarriersOfCall(typeChecker, call, signature)
		if len(carriers) == 0 {
			return
		}
		arguments := call.Arguments()
		spread := slices.IndexFunc(arguments, func(argument *ast.Node) bool {
			return argument.Kind == ast.KindSpreadElement
		})
		parameters := signature.Parameters()
		for _, carrier := range carriers {
			tagging := exactTagsOf(typeChecker, carrier)
			for _, position := range taggedPositions(tagging.tagged) {
				if spread >= 0 && position >= spread {
					report(arguments[spread], spreadArgumentText, map[string]string{"callee": exactName(carrier)})
					return
				}
				if position >= len(arguments) {
					continue
				}
				var slotType *checker.Type
				if position < len(parameters) && !(signature.HasRestParameter() && position >= len(parameters)-1) {
					slotType = checker.CheckerGetTypeOfSymbol(typeChecker, parameters[position])
				}
				judgeArgument(arguments[position], slotType, tagging.tagged[position], carrier)
			}
		}
	}

	// judgeTaken reports a name of a tagged declaration in any use but those exactUseAllowed admits. Every name in
	// the file comes through here, so each symbol's answer is read once (taggedBySymbol, whose value says a class).
	taggedBySymbol := map[*ast.Symbol]*bool{}
	judgeTaken := func(reference *ast.Node, symbol *ast.Symbol) {
		if symbol == nil {
			return
		}
		class, read := taggedBySymbol[symbol]
		if !read {
			if tagged, isClass := exactTaggedSymbol(typeChecker, symbol); tagged {
				class = &isClass
			}
			taggedBySymbol[symbol] = class
		}
		if class == nil || exactUseAllowed(typeChecker, program, reference, *class) {
			return
		}
		// A slot whose own declaration tags the same parameters keeps the contract: a call through it is checked
		// (Adamic.md#shapes.exact-contract-views, road 2).
		resolved := checker.SkipAlias(symbol, typeChecker)
		if exactSlotKeepsTags(typeChecker, reference, resolved, *class) {
			return
		}
		report(reference, takenAsValueText, map[string]string{"name": resolved.Name()})
	}
	// referencesTagged is whether a site's value is a name of a tagged declaration, whose use judgeTaken rules on.
	referencesTagged := func(node *ast.Node) bool {
		expression := ast.SkipParentheses(node)
		var name *ast.Node
		switch expression.Kind {
		case ast.KindIdentifier:
			name = expression
		case ast.KindPropertyAccessExpression:
			name = expression.AsPropertyAccessExpression().Name()
		case ast.KindElementAccessExpression:
			name = expression.AsElementAccessExpression().ArgumentExpression
		}
		if name == nil {
			return false
		}
		tagged, _ := exactTaggedSymbol(typeChecker, typeChecker.GetSymbolAtLocation(name))
		return tagged
	}

	judgeIdentifier := func(identifier *ast.Node) {
		parent := identifier.Parent
		if parent == nil {
			return
		}
		reference := identifier
		switch parent.Kind {
		case ast.KindPropertyAccessExpression:
			if parent.AsPropertyAccessExpression().Name() == identifier {
				reference = parent
			}
		case ast.KindShorthandPropertyAssignment:
			// `({ merge } = schema)` reads schema's merge into a binding; `{ merge }` puts the binding merge into
			// an object. Either takes the function as a value.
			if flow.IsDestructuringTarget(parent.Parent) {
				judgeTaken(identifier, typeChecker.GetSymbolAtLocation(identifier))
			} else {
				judgeTaken(identifier, typeChecker.GetShorthandAssignmentValueSymbol(parent))
			}
			return
		case ast.KindPropertyAssignment:
			if parent.Name() == identifier {
				if flow.IsDestructuringTarget(parent.Parent) {
					judgeTaken(identifier, typeChecker.GetSymbolAtLocation(identifier))
				}
				return
			}
		case ast.KindBindingElement, ast.KindImportSpecifier, ast.KindExportSpecifier, ast.KindImportClause,
			ast.KindNamespaceImport, ast.KindExportAssignment, ast.KindJsxClosingElement, ast.KindLabeledStatement,
			ast.KindBreakStatement, ast.KindContinueStatement, ast.KindMetaProperty, ast.KindQualifiedName:
			// A binding element is judged whole (judgeBinding); the rest name no value, or alias one whose calls
			// resolve to the same declaration.
			return
		}
		if ast.IsDeclarationName(identifier) || ast.IsPartOfTypeNode(identifier) || ast.IsPartOfTypeQuery(identifier) {
			return
		}
		if exactUseIsCall(reference) {
			return
		}
		judgeTaken(reference, typeChecker.GetSymbolAtLocation(identifier))
	}

	judgeElementAccess := func(node *ast.Node) {
		argument := node.AsElementAccessExpression().ArgumentExpression
		if argument == nil || !ast.IsStringOrNumericLiteralLike(argument) || exactUseIsCall(node) {
			return
		}
		judgeTaken(node, typeChecker.GetSymbolAtLocation(argument))
	}

	// judgeBinding reports `const { merge } = schema` and `{ merge: run }`, which read the method into a binding.
	judgeBinding := func(element *ast.Node) {
		pattern := element.Parent
		if pattern == nil || pattern.Kind != ast.KindObjectBindingPattern ||
			element.AsBindingElement().DotDotDotToken != nil {
			return
		}
		key := element.PropertyNameOrName()
		if key == nil || (key.Kind != ast.KindIdentifier && !ast.IsStringOrNumericLiteralLike(key)) {
			return
		}
		patternType := typeChecker.GetTypeAtLocation(pattern)
		if patternType == nil {
			return
		}
		judgeTaken(element, checker.CheckerGetPropertyOfType(typeChecker, patternType, key.Text()))
	}

	// judgeDeclaration reports what a tag-carrying declaration can't keep: a tag naming no parameter, a decorator,
	// a default that isn't exact, and every declaration in its chain that disagrees about a tag.
	judgeDeclaration := func(declaration *ast.Node) {
		carrier := exactTagCarrier(declaration)
		if carrier == nil || carrier != declaration {
			return
		}
		tagging := exactTagsOf(typeChecker, carrier)
		for _, tag := range tagging.unknown {
			report(tag, unknownExactParameterText, nil)
		}
		name := carrier.Name()
		if name == nil {
			name = carrier
		}
		if len(tagging.tagged) > 0 && exactDecorated(carrier) {
			report(name, decoratedExactText, map[string]string{"name": exactName(carrier)})
		}
		for _, position := range taggedPositions(tagging.tagged) {
			parameter := tagging.tagged[position]
			if initializer := parameter.Initializer(); initializer != nil {
				judgeArgument(initializer, checker.CheckerGetTypeOfSymbol(typeChecker, parameter.Symbol()), parameter,
					carrier)
			}
		}
		// An overload lacking a tag another declares reports itself, so each disagreement is one finding.
		if symbol := carrier.Symbol(); symbol != nil {
			for _, other := range symbol.Declarations() {
				if other == carrier || exactTagCarrier(other) != other {
					continue
				}
				for _, position := range taggedPositions(exactTagsOf(typeChecker, other).tagged) {
					if _, tagged := tagging.tagged[position]; tagged {
						continue
					}
					if parameter, rest := exactParameterAt(carrier, position); parameter != nil && !rest {
						report(name, untaggedHereText, map[string]string{
							"parameter": parameter.Name().Text(), "other": exactName(other),
						})
					}
				}
			}
		}
		if carrier.Kind == ast.KindFunctionDeclaration || carrier.Kind == ast.KindConstructor ||
			len(tagging.tagged) == 0 || name.Kind != ast.KindIdentifier && !ast.IsStringOrNumericLiteralLike(name) {
			return
		}
		// Each type the container extends or implements is a view of the member through which a call runs this
		// body (Adamic.md#shapes.exact-contract-views). The member as that type declares it, the nearest one up that
		// road, keeps every tag this one declares, or the view is reported: at the clause for an interface or a type
		// (road 1), and at this override for a base class (road 4). A declaration further up is its own container's
		// to judge, and an untagged override of a tagged member is fine, since its body's spread isn't trusted.
		for _, element := range exactHeritageElements(carrier.Parent) {
			viewType := typeChecker.GetTypeAtLocation(element)
			if viewType == nil {
				continue
			}
			viewMember := checker.CheckerGetPropertyOfType(typeChecker, viewType, name.Text())
			if viewMember == nil {
				continue
			}
			for _, base := range viewMember.Declarations() {
				position, lacks := exactTagLacked(typeChecker, tagging, base)
				if !lacks {
					continue
				}
				values := map[string]string{
					"parameter": tagging.tagged[position].Name().Text(), "other": exactName(base),
				}
				if base.Parent != nil && ast.IsClassLike(base.Parent) {
					report(name, untaggedBaseText, values)
				} else {
					report(element, untaggedHeritageText, values)
				}
			}
		}
	}

	// judgeField reports a field that overrides a base's field held exact without being held exact itself.
	judgeField := func(field *ast.Node) {
		if field.Kind == ast.KindParameter && !ast.IsParameterPropertyDeclaration(field, field.Parent) {
			return
		}
		if field.Kind == ast.KindPropertyDeclaration && ast.HasSyntacticModifier(field, ast.ModifierFlagsAmbient) {
			return
		}
		if field.Name() == nil || field.Name().Kind != ast.KindIdentifier {
			return
		}
		bases := type_checking.OverriddenMembers(typeChecker, field, everyDeclaration)
		if len(bases) == 0 || newExactReading(typeChecker, true, nominalClasses).heldFieldDeclaration(field) {
			return
		}
		for _, base := range bases {
			if newExactReading(typeChecker, true, nominalClasses).heldFieldDeclaration(base) {
				report(field.Name(), inexactFieldOverrideText, map[string]string{
					"name": field.Name().Text(), "other": exactName(base),
				})
				return
			}
		}
	}

	// The views: an instance whose type has a tagged method, put where a type whose same-named member isn't
	// tagged is wanted. Each type's tagged members are read once per file.
	membersByType := map[*checker.Type][]exactMember{}
	taggedMembers := func(subject *checker.Type) []exactMember {
		if members, read := membersByType[subject]; read {
			return members
		}
		var members []exactMember
		if subject.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) != 0 {
			apparent := checker.CheckerGetApparentType(typeChecker, subject)
			for _, property := range typeChecker.GetPropertiesOfType(apparent) {
				if property.Flags()&(ast.SymbolFlagsMethod|ast.SymbolFlagsProperty) == 0 {
					continue
				}
				if positions := exactPositionsOf(typeChecker, property); len(positions) > 0 {
					members = append(members, exactMember{
						name: property.Name(), symbol: property, positions: positions,
					})
				}
			}
		}
		membersByType[subject] = members
		return members
	}
	// signaturePositions are the positions a function type's call signatures tag, read once per type per file.
	positionsByType := map[*checker.Type]map[int]bool{}
	signaturePositions := func(subject *checker.Type) map[int]bool {
		if positions, read := positionsByType[subject]; read {
			return positions
		}
		var positions map[int]bool
		for _, signature := range checker.CheckerGetSignaturesOfType(typeChecker, subject, checker.SignatureKindCall) {
			for position := range exactTagsOf(typeChecker, exactTagCarrier(signature.Declaration())).tagged {
				if positions == nil {
					positions = map[int]bool{}
				}
				positions[position] = true
			}
		}
		positionsByType[subject] = positions
		return positions
	}
	// holders read whether a type is one a holder of a property declared exact is reachable from (exact_holders.go).
	holders := newExactHolders(typeChecker, program)
	// untagged is the member the view sheds a tag of, or the zero member when the view is a function type's.
	var untagged exactMember
	// shedHolder is whether the view widens a value a holder is reachable from into a type that no longer shows what
	// it holds.
	shedHolder := false
	// skipSignatures is set while walking a site whose value is a name judgeTaken already rules on.
	skipSignatures := false
	judgeView := func(pair flow.Pair) (bool, bool) {
		source := pair.Source
		if source.Flags()&checker.TypeFlagsTypeParameter != 0 {
			constraint := checker.CheckerGetBaseConstraintOfType(typeChecker, source)
			if constraint == nil || constraint == source {
				return false, true
			}
			source = constraint
		}
		// A value a holder is reachable from, nested in another, widened into a type that names nothing, a holder of
		// a marked record seen as a type naming the record unmarked, or a value seen through an index signature a
		// write could replace a property on a path to a marker through: after it no type shows what it holds. One at
		// the site's top is judgeHolderUse's, where it is written.
		if len(pair.Path) > 0 && (exactNamesNothing(typeChecker, pair.Target) ||
			exactRecordUnmarked(typeChecker, pair.Source, pair.Target) ||
			holders.indexReplaces(pair.Source, pair.Target)) && holders.holds(pair.Source) {
			shedHolder = true
			return true, false
		}
		if pair.Target.Flags()&checker.TypeFlagsAnyOrUnknown != 0 {
			return false, true
		}
		for _, member := range taggedMembers(source) {
			if exactViewKeepsTags(typeChecker, member, pair.Target) {
				continue
			}
			untagged, shedHolder = member, false
			return true, false
		}
		// A function whose signature tags a parameter, seen as a function type whose signature doesn't: a call
		// through the view passes anything.
		if positions := signaturePositions(source); len(positions) > 0 && !skipSignatures {
			for _, signature := range checker.CheckerGetSignaturesOfType(typeChecker, pair.Target,
				checker.SignatureKindCall) {
				kept := exactTagsOf(typeChecker, exactTagCarrier(signature.Declaration())).tagged
				if !exactKeepsPositions(kept, positions) {
					untagged, shedHolder = exactMember{}, false
					return true, false
				}
			}
		}
		return false, true
	}
	reportView := func(node *ast.Node, found flow.Pair) {
		target := typeChecker.TypeToString(found.Target)
		if shedHolder {
			report(node, holderSeenAsUnmarkedText, map[string]string{"where": "where `" + target + "` is wanted"})
			return
		}
		if untagged.symbol == nil {
			report(node, functionSeenAsUntaggedText, map[string]string{"target": target})
			return
		}
		report(node, seenAsUntaggedText, map[string]string{"name": untagged.name, "target": target})
	}

	if !tagged {
		return rule.Listeners{ast.KindPropertyDeclaration: judgeField, ast.KindParameter: judgeField}
	}
	walker := flow.WalkerFor(ruleContext)
	acquisition := newExactAcquisition(typeChecker, walker, nominalClasses)
	reportProperty := func(node *ast.Node, found exactPropertyFinding) {
		values := map[string]string{"property": found.name, "target": typeChecker.TypeToString(found.target)}
		switch found.id {
		case "hiddenKeyProperty":
			values["source"] = typeChecker.TypeToString(found.source)
			values["slot"] = typeChecker.TypeToString(found.slot)
			report(node, hiddenKeyPropertyText, values)
		case "anyIntoExactProperty":
			report(node, anyIntoExactPropertyText, map[string]string{"target": values["target"]})
		case "inexactRecordProperty":
			report(node, inexactRecordPropertyText, values)
		default:
			report(node, inexactPropertyText, values)
		}
	}
	// One walk of each site judges both: a value acquiring a tagged property (acquiring, the site's own value, which
	// shows a property exact at the top), and an instance seen as a type that sheds a method's tag. acquired is the
	// acquisition's finding when it was that one.
	var acquiring *ast.Node
	var acquired exactPropertyFinding
	judgeSite := func(pair flow.Pair) (bool, bool) {
		if acquiring != nil {
			if found, wrong := acquisition.judge(pair, acquiring); wrong {
				acquired = found
				return true, false
			}
		}
		return judgeView(pair)
	}
	listening := flow.ListenOptions{AwaitedReturns: true, GeneratorReturns: true}
	listeners := walker.ListenersWith(listening, func(site flow.Site) {
		// A spread copies a class's fields and no method on its prototype, and a literal's method is the
		// literal's own; neither is a tagged method seen anew. A spread's acquisition is its literal's, whose last
		// write of a property is the spread's.
		if site.Spread || site.Method {
			return
		}
		skipSignatures = referencesTagged(site.Node)
		// An assertion into a tagged type is judgeCast's, here only for what lies below the type.
		acquiring, acquired = site.Node, exactPropertyFinding{}
		if assertion := exactAssertion(site.Node); assertion != nil && len(acquisition.targetSlots(
			checker.CheckerGetTypeFromTypeNode(typeChecker, assertion.Type()), nil)) > 0 {
			acquiring = nil
		}
		found, wrong := walker.Walk(site, judgeSite)
		acquiring = nil
		if !wrong {
			return
		}
		if acquired.id != "" {
			reportProperty(site.Node, acquired)
			return
		}
		reportView(site.Node, found)
	})
	// judgeTypeArgument reports a type argument bound to a type parameter whose constraint carries a tagged property,
	// when the type argument's own property is no tagged one and no argument passed as the parameter shows it exact.
	judgeTypeArgument := func(call *ast.Node, constraint constraintSite) {
		site := constraint.site
		for _, carried := range acquisition.targetSlots(site.Target, nil) {
			name, slot := carried.name, carried.slot
			if site.Source.Flags()&checker.TypeFlagsAny == 0 && acquisition.slotTypeHeld(site.Source, carried) {
				continue
			}
			passed := argumentsOfTypeParameter(typeChecker, call, constraint.typeParameter)
			if len(passed) == 0 {
				report(site.Node, untaggedTypeArgumentText, map[string]string{
					"property": name, "target": typeChecker.TypeToString(site.Target),
					"source": typeChecker.TypeToString(site.Source),
				})
				return
			}
			for _, argument := range passed {
				found := exactPropertyFinding{name: name, id: "inexactProperty", source: site.Source,
					target: site.Target, slot: slot}
				if carried.record {
					if acquisition.recordHeld(argument, name, slot) {
						continue
					}
					found.id = "inexactRecordProperty"
					reportProperty(argument, found)
					return
				}
				held, hidden := acquisition.propertyHeld(argument, name, slot, 0)
				if held {
					continue
				}
				if hidden != nil {
					found.id, found.source = "hiddenKeyProperty", hidden
				}
				reportProperty(argument, found)
				return
			}
		}
	}
	judgeConstraints := func(call *ast.Node) {
		skipSignatures = false
		for _, constraint := range constraintSites(typeChecker, call) {
			judgeTypeArgument(call, constraint)
			if found, wrong := walker.Walk(constraint.site, judgeView); wrong {
				reportView(constraint.site.Node, found)
			}
		}
	}
	// judgeCast reports an assertion into a type carrying a tagged property its operand's type doesn't carry exact.
	judgeCast := func(node *ast.Node) {
		typeNode := node.Type()
		if typeNode == nil || ast.IsConstTypeReference(typeNode) {
			return
		}
		target := checker.CheckerGetTypeFromTypeNode(typeChecker, typeNode)
		source := typeChecker.GetTypeAtLocation(node.Expression())
		if target == nil || source == nil {
			return
		}
		for _, carried := range acquisition.targetSlots(target, nil) {
			if source.Flags()&checker.TypeFlagsAny == 0 && acquisition.slotTypeHeld(source, carried) {
				continue
			}
			report(node, castIntoExactPropertyText, map[string]string{
				"property": carried.name, "target": typeChecker.TypeToString(target),
			})
			return
		}
	}
	// judgeExactProperty reports a tag on a property that isn't readonly, which carries nothing, and a marked record
	// one names through an alias, whose marker the alias's body holds (exactMarkerJudge reports one written here).
	judgeExactProperty := func(node *ast.Node) {
		readonly := ast.HasSyntacticModifier(node, ast.ModifierFlagsReadonly)
		if tag := exactPropertyTag(typeChecker, node); tag != nil && !readonly {
			report(tag, writableExactPropertyText, map[string]string{"name": exactName(node)})
		}
		if !readonly && exactMarkedRecordPropertyMarker(typeChecker, node) != nil {
			if marker, _ := exactMarkedRecordShape(typeChecker, exactPastUndefined(node.Type())); marker == nil {
				report(node.Type(), misplacedExactMarkerText, nil)
			}
		}
	}
	// judgeRecordUse reports a read, at access, of a property symbol declaring a marked record, named by name, that
	// does more than read the record, as allowed says, asked only of such a property (exactMarkedRecordUseAllowed):
	// the record is one object every holder reaches, so a write through any read of it is a value no acquisition
	// checked. Each property's symbol is read once. A binding or a destructuring target is never allowed, so it passes
	// nil.
	recordBySymbol := map[*ast.Symbol]bool{}
	judgeRecordUse := func(access *ast.Node, name *ast.Node, symbol *ast.Symbol, allowed func() bool) {
		if symbol == nil {
			return
		}
		marked, read := recordBySymbol[symbol]
		if !read {
			marked = exactMarkedRecordSymbol(typeChecker, symbol)
			recordBySymbol[symbol] = marked
		}
		if marked && (allowed == nil || !allowed()) {
			report(access, exactRecordPropertyUseText, map[string]string{"property": name.Text()})
		}
	}
	// judgeHolderUse reports a value a holder is reachable from (exactHolders.holds) widened into a type that names
	// nothing (exactHolders.widened): `use(holder)` for an `unknown`, `holder as any`. A holder of a marked record read
	// by a key it can't name is reported too: the read hands the record out where the property's own uses can't see
	// it. A name that is no value read, a declaration's or a property's, is none.
	judgeHolderUse := func(node *ast.Node) {
		parent := node.Parent
		if !holders.any() {
			return
		}
		if node.Kind == ast.KindIdentifier {
			if parent == nil || parent.Kind == ast.KindPropertyAccessExpression && parent.Name() == node ||
				parent.Kind != ast.KindShorthandPropertyAssignment && ast.IsDeclarationName(node) ||
				ast.IsPartOfTypeNode(node) || ast.IsPartOfTypeQuery(node) ||
				parent.Kind == ast.KindShorthandPropertyAssignment && flow.IsDestructuringTarget(parent.Parent) {
				return
			}
		}
		valueType := typeChecker.GetTypeAtLocation(node)
		if parent != nil && parent.Kind == ast.KindElementAccessExpression && parent.Expression() == node {
			if argument := parent.AsElementAccessExpression().ArgumentExpression; argument != nil &&
				!ast.IsStringOrNumericLiteralLike(argument) &&
				len(exactMarkedRecordNames(typeChecker, valueType)) > 0 {
				report(node, holderSeenAsUnmarkedText, map[string]string{"where": "where a key it can't name reads it"})
			}
			return
		}
		if !holders.holds(valueType) {
			return
		}
		if where := holders.widened(node, valueType); where != "" {
			report(node, holderSeenAsUnmarkedText, map[string]string{"where": where})
		}
	}
	// judgeReflection reports lib's reflection on a value a holder is reachable from (exactReflectionTarget), and a
	// `for...in` over one: reflection reads and writes keys no type names and hands values out as `any`, the last place
	// the rule can see the value.
	judgeReflection := func(node *ast.Node) {
		if !holders.any() {
			return
		}
		target, at := exactReflectionTarget(typeChecker, node), node
		if node.Kind == ast.KindForInStatement {
			target = node.Expression()
			at = target
		}
		if target != nil && holders.holds(typeChecker.GetTypeAtLocation(target)) {
			report(at, reflectedHolderText, map[string]string{"value": ruleContext.NodeText(target)})
		}
	}
	// judgeKeyTest reports `key in value` on a value a holder is reachable from, for a key its type doesn't name
	// (exactKeyNamed): the narrowing hands the property out as `unknown`, with no reflection and no cast.
	judgeKeyTest := func(node *ast.Node) {
		binary := node.AsBinaryExpression()
		if binary.OperatorToken.Kind != ast.KindInKeyword || !holders.any() {
			return
		}
		valueType := typeChecker.GetTypeAtLocation(binary.Right)
		if !exactKeyNamed(typeChecker, binary.Left, valueType) && holders.holds(valueType) {
			report(node, holderKeyTestedText, map[string]string{
				"value": ruleContext.NodeText(binary.Right), "key": ruleContext.NodeText(binary.Left),
			})
		}
	}
	judgeRecordAccess := func(access *ast.Node) {
		var name *ast.Node
		switch access.Kind {
		case ast.KindPropertyAccessExpression:
			name = access.AsPropertyAccessExpression().Name()
		case ast.KindElementAccessExpression:
			name = access.AsElementAccessExpression().ArgumentExpression
			if name == nil || !ast.IsStringOrNumericLiteralLike(name) {
				return
			}
		}
		judgeRecordUse(access, name, typeChecker.GetSymbolAtLocation(name), func() bool {
			return exactMarkedRecordUseAllowed(typeChecker, access)
		})
	}
	// judgeRecordBinding reports `const { byStatus } = holder`, which reads the record into a binding of its own.
	judgeRecordBinding := func(element *ast.Node) {
		pattern := element.Parent
		key := element.PropertyNameOrName()
		if pattern == nil || pattern.Kind != ast.KindObjectBindingPattern || key == nil ||
			(key.Kind != ast.KindIdentifier && !ast.IsStringOrNumericLiteralLike(key)) {
			return
		}
		patternType := typeChecker.GetTypeAtLocation(pattern)
		if patternType == nil {
			return
		}
		judgeRecordUse(element, key, checker.CheckerGetPropertyOfType(typeChecker, patternType, key.Text()), nil)
	}
	// judgeRecordPattern reports `({ byStatus } = holder)` and `({ byStatus: target } = holder)`, which read the
	// record into a target of their own, in a pattern taking apart a value of patternType and in each pattern nested
	// in it. A name in a pattern resolves to the pattern's own member, so the property is read off the type it takes
	// apart.
	var judgeRecordPattern func(pattern *ast.Node, patternType *checker.Type)
	judgeRecordPattern = func(pattern *ast.Node, patternType *checker.Type) {
		for _, member := range pattern.AsObjectLiteralExpression().Properties.Nodes {
			if member.Kind != ast.KindShorthandPropertyAssignment && member.Kind != ast.KindPropertyAssignment {
				continue
			}
			key := member.Name()
			if key.Kind != ast.KindIdentifier && !ast.IsStringOrNumericLiteralLike(key) {
				continue
			}
			property := checker.CheckerGetPropertyOfType(typeChecker, patternType, key.Text())
			judgeRecordUse(member, key, property, nil)
			if member.Kind != ast.KindPropertyAssignment || property == nil {
				continue
			}
			if nested := ast.SkipParentheses(member.AsPropertyAssignment().Initializer); nested.Kind ==
				ast.KindObjectLiteralExpression {
				judgeRecordPattern(nested, checker.CheckerGetTypeOfSymbol(typeChecker, property))
			}
		}
	}
	// judgeRecordDestructuring reads an assignment whose target is an object pattern (judgeRecordPattern). The rule's
	// own listener for an object literal passes a pattern by, so the assignment is where one is found.
	judgeRecordDestructuring := func(assignment *ast.Node) {
		binary := assignment.AsBinaryExpression()
		pattern := ast.SkipParentheses(binary.Left)
		if binary.OperatorToken.Kind != ast.KindEqualsToken || pattern.Kind != ast.KindObjectLiteralExpression {
			return
		}
		if patternType := typeChecker.GetTypeAtLocation(binary.Right); patternType != nil {
			judgeRecordPattern(pattern, patternType)
		}
	}
	// judgeImplementation reports a class implementing a type that carries a tagged property, whose own property isn't
	// a readonly field held exact: at its declaration in the class, or at the clause for one it inherits.
	judgeImplementation := func(class *ast.Node) {
		symbol := class.Symbol()
		if symbol == nil {
			return
		}
		for _, element := range ast.GetImplementsHeritageClauseElements(class) {
			viewType := typeChecker.GetTypeAtLocation(element)
			if viewType == nil {
				continue
			}
			instance := checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, symbol)
			for _, carried := range acquisition.targetSlots(viewType, nil) {
				name := carried.name
				member := checker.CheckerGetPropertyOfType(typeChecker, instance, name)
				// A field holds a whole value exact, never each value of a marked record, so none implements one.
				if member == nil ||
					!carried.record && newExactReading(typeChecker, true, nominalClasses).heldField(member) {
					continue
				}
				at := element
				if declaration := member.ValueDeclaration(); declaration != nil && declaration.Name() != nil &&
					(declaration.Parent == class || declaration.Kind == ast.KindParameter &&
						declaration.Parent != nil && declaration.Parent.Parent == class) {
					at = declaration.Name()
				}
				report(at, inexactImplementationText, map[string]string{
					"property": name, "target": typeChecker.TypeToString(viewType),
				})
			}
		}
	}
	add := func(kind ast.Kind, listener func(node *ast.Node)) {
		previous := listeners[kind]
		if previous == nil {
			listeners[kind] = listener
			return
		}
		listeners[kind] = func(node *ast.Node) {
			previous(node)
			listener(node)
		}
	}
	for _, kind := range []ast.Kind{ast.KindCallExpression, ast.KindNewExpression} {
		add(kind, func(node *ast.Node) {
			judgeCall(node)
			judgeConstraints(node)
		})
	}
	add(ast.KindIdentifier, judgeIdentifier)
	add(ast.KindElementAccessExpression, judgeElementAccess)
	add(ast.KindBindingElement, judgeBinding)
	for _, kind := range []ast.Kind{ast.KindFunctionDeclaration, ast.KindMethodDeclaration, ast.KindMethodSignature,
		ast.KindConstructor, ast.KindPropertySignature, ast.KindCallSignature} {
		add(kind, judgeDeclaration)
	}
	add(ast.KindPropertyDeclaration, judgeField)
	add(ast.KindParameter, judgeField)
	add(ast.KindPropertySignature, judgeExactProperty)
	add(ast.KindPropertyAccessExpression, judgeRecordAccess)
	add(ast.KindElementAccessExpression, judgeRecordAccess)
	for _, kind := range []ast.Kind{ast.KindIdentifier, ast.KindPropertyAccessExpression,
		ast.KindElementAccessExpression, ast.KindCallExpression} {
		add(kind, judgeHolderUse)
	}
	add(ast.KindCallExpression, judgeReflection)
	add(ast.KindForInStatement, judgeReflection)
	add(ast.KindBinaryExpression, judgeKeyTest)
	add(ast.KindBindingElement, judgeRecordBinding)
	add(ast.KindBinaryExpression, judgeRecordDestructuring)
	add(ast.KindAsExpression, judgeCast)
	add(ast.KindTypeAssertionExpression, judgeCast)
	add(ast.KindClassDeclaration, judgeImplementation)
	add(ast.KindClassExpression, judgeImplementation)
	add(ast.KindTypeReference, exactMarkerJudge(typeChecker, report))
	judgeResult := exactResultJudge(typeChecker, program, nominalClasses, report)
	for _, kind := range []ast.Kind{ast.KindFunctionDeclaration, ast.KindMethodDeclaration, ast.KindGetAccessor} {
		add(kind, judgeResult)
	}
	return listeners
}

// exactUndefined is whether a value is `undefined` as written, the global `undefined` or a `void` expression, which
// holds no key at all and so none its type hides (#ac1acn6). tsc lets it reach only a parameter whose type admits it. A
// value merely typed `S | undefined` is no such value, and is judged by its origin as any other.
func exactUndefined(typeChecker *checker.Checker, value *ast.Node) bool {
	unwrapped := ast.SkipParentheses(value)
	switch unwrapped.Kind {
	case ast.KindVoidExpression:
		return true
	case ast.KindIdentifier:
		if unwrapped.Text() != "undefined" {
			return false
		}
		symbol := typeChecker.GetSymbolAtLocation(unwrapped)
		// The global `undefined` is the checker's own and has no declaration; a binding named undefined has one.
		return symbol != nil && len(symbol.Declarations()) == 0
	}
	return false
}

// exactPositionsOfNamed is every position a tagged declaration a name resolves to tags: a function's or a member's,
// or for a class (class true) its constructor's.
func exactPositionsOfNamed(typeChecker *checker.Checker, symbol *ast.Symbol, class bool) map[int]bool {
	if !class {
		return exactPositionsOf(typeChecker, symbol)
	}
	positions := map[int]bool{}
	for _, declaration := range symbol.Declarations() {
		if !ast.IsClassLike(declaration) {
			continue
		}
		for _, member := range declaration.Members() {
			if member.Kind == ast.KindConstructor {
				for position := range exactTagsOf(typeChecker, member).tagged {
					positions[position] = true
				}
			}
		}
	}
	return positions
}

// exactKeepsPositions is whether tagged tags every one of positions.
func exactKeepsPositions(tagged map[int]*ast.Node, positions map[int]bool) bool {
	for position := range positions {
		if _, kept := tagged[position]; !kept {
			return false
		}
	}
	return true
}

// exactSlotKeepsTags is whether the slot a name of a tagged declaration is put into keeps its tags: the slot's type,
// read as the name's contextual type, has signatures of the kind the name is called with, and each one's declaration
// tags every position the name's declaration does, as a property signature carrying `@exact` can. A name in no typed
// slot, `const run = schema.merge`, has no such type and keeps nothing.
func exactSlotKeepsTags(typeChecker *checker.Checker, reference *ast.Node, symbol *ast.Symbol, class bool) bool {
	positions := exactPositionsOfNamed(typeChecker, symbol, class)
	slotType := checker.CheckerGetContextualType(typeChecker, exactUseOuter(reference), checker.ContextFlagsNone)
	if slotType == nil || len(positions) == 0 {
		return false
	}
	kind := checker.SignatureKindCall
	if class {
		kind = checker.SignatureKindConstruct
	}
	signatures := checker.CheckerGetSignaturesOfType(typeChecker, slotType, kind)
	if len(signatures) == 0 {
		return false
	}
	for _, signature := range signatures {
		if !exactKeepsPositions(exactTagsOf(typeChecker, exactTagCarrier(signature.Declaration())).tagged, positions) {
			return false
		}
	}
	return true
}

// exactHeritageElements are the types a class or an interface extends or implements, each written in its heritage.
func exactHeritageElements(container *ast.Node) []*ast.Node {
	if container == nil || !ast.IsClassLike(container) && container.Kind != ast.KindInterfaceDeclaration {
		return nil
	}
	return append(slices.Clip(ast.GetExtendsHeritageClauseElements(container)),
		ast.GetImplementsHeritageClauseElements(container)...)
}

// exactTagLacked is the first position tagging tags that base, a declaration a view of the member holds, does not,
// when there is one. A base declaring no parameter there passes nothing there; one that is no carrier, a property
// holding a function, can pass anything, so it lacks every tag.
func exactTagLacked(typeChecker *checker.Checker, tagging exactTagging, base *ast.Node) (int, bool) {
	baseCarrier := exactTagCarrier(base)
	baseTagging := exactTagsOf(typeChecker, baseCarrier)
	for _, position := range taggedPositions(tagging.tagged) {
		if _, tagged := baseTagging.tagged[position]; tagged {
			continue
		}
		if baseCarrier != nil {
			if parameter, _ := exactParameterAt(baseCarrier, position); parameter == nil {
				continue
			}
		}
		return position, true
	}
	return -1, false
}

// everyDeclaration counts every kind of declaration a member overrides: a method, a method signature, or a property
// holding a function, each a way to call the member.
func everyDeclaration(*ast.Node) bool {
	return true
}

// exactCarriersOfCall are the carriers whose tags hold a call's arguments: the resolved signature's, and for a
// callee whose type is a union, every member's signatures', each once.
func exactCarriersOfCall(typeChecker *checker.Checker, call *ast.Node, signature *checker.Signature) []*ast.Node {
	var carriers []*ast.Node
	add := func(declaration *ast.Node) {
		if carrier := exactTagCarrier(declaration); carrier != nil && !slices.Contains(carriers, carrier) &&
			len(exactTagsOf(typeChecker, carrier).tagged) > 0 {
			carriers = append(carriers, carrier)
		}
	}
	add(signature.Declaration())
	callee := call.Expression()
	if callee == nil || callee.Kind == ast.KindSuperKeyword {
		return carriers
	}
	calleeType := typeChecker.GetTypeAtLocation(callee)
	if calleeType == nil || calleeType.Flags()&checker.TypeFlagsUnion == 0 {
		return carriers
	}
	kind := checker.SignatureKindCall
	if call.Kind == ast.KindNewExpression {
		kind = checker.SignatureKindConstruct
	}
	for _, member := range calleeType.Types() {
		for _, memberSignature := range checker.CheckerGetSignaturesOfType(typeChecker, member, kind) {
			add(memberSignature.Declaration())
		}
	}
	return carriers
}

// exactPositionsOf is every position some declaration of a member symbol tags `@exact`.
func exactPositionsOf(typeChecker *checker.Checker, symbol *ast.Symbol) map[int]bool {
	var positions map[int]bool
	for _, declaration := range symbol.Declarations() {
		for position := range exactTagsOf(typeChecker, exactTagCarrier(declaration)).tagged {
			if positions == nil {
				positions = map[int]bool{}
			}
			positions[position] = true
		}
	}
	return positions
}

// exactViewKeepsTags is whether target, seen in place of a value with member, keeps every tag member declares: it
// has no member of that name, or that member is the same symbol, or each of its declarations is one member's
// declarations override (whose disagreement is reported there, as untaggedBase), or tags every position member does.
func exactViewKeepsTags(typeChecker *checker.Checker, member exactMember, target *checker.Type) bool {
	apparent := checker.CheckerGetApparentType(typeChecker, target)
	targetMember := checker.CheckerGetPropertyOfType(typeChecker, apparent, member.name)
	if targetMember == nil || targetMember == member.symbol {
		return true
	}
	var overridden []*ast.Node
	for _, declaration := range member.symbol.Declarations() {
		if declaration.Parent != nil && declaration.Kind != ast.KindParameter {
			overridden = append(overridden, declaration)
			overridden = append(overridden,
				type_checking.OverriddenMembers(typeChecker, declaration, everyDeclaration)...)
		}
	}
	for _, declaration := range targetMember.Declarations() {
		if slices.Contains(overridden, declaration) {
			continue
		}
		tagged := exactTagsOf(typeChecker, exactTagCarrier(declaration)).tagged
		for position := range member.positions {
			if _, kept := tagged[position]; !kept {
				return false
			}
		}
	}
	return true
}

// exactTaggedSymbol is whether a symbol, past any alias, names a declaration the contract holds: a function, a
// method or a property signature some declaration of which tags a parameter, or a class whose constructor does
// (class true).
func exactTaggedSymbol(typeChecker *checker.Checker, symbol *ast.Symbol) (tagged bool, class bool) {
	if symbol == nil {
		return false, false
	}
	resolved := symbol
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		resolved = checker.SkipAlias(symbol, typeChecker)
	}
	flags := resolved.Flags()
	if flags&(ast.SymbolFlagsFunction|ast.SymbolFlagsMethod|ast.SymbolFlagsProperty) != 0 &&
		len(exactPositionsOf(typeChecker, resolved)) > 0 {
		return true, false
	}
	if flags&ast.SymbolFlagsClass != 0 && len(exactPositionsOfNamed(typeChecker, resolved, true)) > 0 {
		return true, true
	}
	return false, false
}

// exactUseIsCall is whether an expression naming a declaration is the callee of a call or a `new`, past
// parentheses and non-null assertions, which is the use the contract checks.
func exactUseIsCall(reference *ast.Node) bool {
	expression := exactUseOuter(reference)
	parent := expression.Parent
	return parent != nil && (parent.Kind == ast.KindCallExpression || parent.Kind == ast.KindNewExpression) &&
		parent.Expression() == expression
}

// exactUseOuter is an expression past the parentheses and non-null assertions around it.
func exactUseOuter(reference *ast.Node) *ast.Node {
	expression := reference
	for expression.Parent != nil && (expression.Parent.Kind == ast.KindParenthesizedExpression ||
		expression.Parent.Kind == ast.KindNonNullExpression) {
		expression = expression.Parent
	}
	return expression
}

// exactUseAllowed is whether a name of a tagged declaration, in a use that is no call, reaches no body unchecked:
// a read of a member other than lib's `call`, `apply` and `bind`, a `typeof`, and for a class, a `new`, an
// `extends` and the right side of `instanceof`.
func exactUseAllowed(typeChecker *checker.Checker, program rule.Program, reference *ast.Node, class bool) bool {
	expression := exactUseOuter(reference)
	parent := expression.Parent
	if parent == nil {
		return false
	}
	switch parent.Kind {
	case ast.KindNewExpression:
		return parent.Expression() == expression
	case ast.KindPropertyAccessExpression:
		if parent.Expression() == expression {
			return !exactFunctionMember(typeChecker, program, parent.AsPropertyAccessExpression().Name())
		}
	case ast.KindElementAccessExpression:
		argument := parent.AsElementAccessExpression().ArgumentExpression
		if parent.Expression() == expression && argument != nil && ast.IsStringOrNumericLiteralLike(argument) {
			return !exactFunctionMember(typeChecker, program, argument)
		}
	case ast.KindTypeOfExpression:
		return true
	case ast.KindExpressionWithTypeArguments:
		return class && parent.Expression() == expression
	case ast.KindBinaryExpression:
		binary := parent.AsBinaryExpression()
		return class && binary.OperatorToken.Kind == ast.KindInstanceOfKeyword && binary.Right == expression
	}
	return false
}

// exactFunctionMember is a member name that resolves to lib's `call`, `apply` or `bind`, each a call whose
// arguments the contract can't read.
func exactFunctionMember(typeChecker *checker.Checker, program rule.Program, name *ast.Node) bool {
	if !slices.Contains(functionMembers, name.Text()) {
		return false
	}
	symbol := typeChecker.GetSymbolAtLocation(name)
	return symbol != nil && rule.IsSymbolFromDefaultLibrary(program, symbol)
}

// exactDecorated is whether a decorator receives a tagged declaration's function: one on the method itself or its
// parameters, or for a constructor one on its class.
func exactDecorated(carrier *ast.Node) bool {
	if ast.HasDecorators(carrier) {
		return true
	}
	if carrier.Kind == ast.KindConstructor && carrier.Parent != nil && ast.HasDecorators(carrier.Parent) {
		return true
	}
	return slices.ContainsFunc(exactParameterList(carrier), ast.HasDecorators)
}

// exactName is how a message names a declaration: `name` for a function, `Container.name` for a member, with
// `constructor` for a constructor's name.
func exactName(declaration *ast.Node) string {
	if declaration.Kind == ast.KindFunctionDeclaration {
		if name := declaration.Name(); name != nil {
			return name.Text()
		}
		return "default"
	}
	// A call signature is named by the type that holds it, `Mixed(...)`, through the alias a type literal is named by.
	if declaration.Kind == ast.KindCallSignature {
		holder := declaration.Parent
		if holder != nil && holder.Kind == ast.KindTypeLiteral && holder.Parent != nil &&
			holder.Parent.Kind == ast.KindTypeAliasDeclaration {
			holder = holder.Parent
		}
		if holder != nil {
			if name := holder.Name(); name != nil && name.Kind == ast.KindIdentifier {
				return name.Text() + "(...)"
			}
		}
		return "(...)"
	}
	member := "constructor"
	if declaration.Kind != ast.KindConstructor {
		member = "member"
		if name := declaration.Name(); name != nil &&
			(name.Kind == ast.KindIdentifier || ast.IsStringOrNumericLiteralLike(name)) {
			member = name.Text()
		}
	}
	container := declaration.Parent
	if declaration.Kind == ast.KindParameter && container != nil {
		container = container.Parent
	}
	if container != nil {
		if name := container.Name(); name != nil && name.Kind == ast.KindIdentifier {
			return name.Text() + "." + member
		}
	}
	return member
}
