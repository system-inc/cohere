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
	inexactArgumentText       = policy.MessageOf(singleSpreadName, "inexactArgument")
	hiddenKeyArgumentText     = policy.MessageOf(singleSpreadName, "hiddenKeyArgument")
	spreadArgumentText        = policy.MessageOf(singleSpreadName, "spreadArgument")
	takenAsValueText          = policy.MessageOf(singleSpreadName, "takenAsValue")
	seenAsUntaggedText        = policy.MessageOf(singleSpreadName, "seenAsUntagged")
	untaggedBaseText          = policy.MessageOf(singleSpreadName, "untaggedBase")
	untaggedHereText          = policy.MessageOf(singleSpreadName, "untaggedHere")
	inexactFieldOverrideText  = policy.MessageOf(singleSpreadName, "inexactFieldOverride")
	decoratedExactText        = policy.MessageOf(singleSpreadName, "decoratedExact")
	unknownExactParameterText = policy.MessageOf(singleSpreadName, "unknownExactParameter")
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
// slot the flow walker finds, for an instance seen as a type whose method isn't tagged. In a program holding no
// `@exact` tag (tagged false, programHoldsExactTag) none of these can find anything, and only a field overriding one
// held exact is judged.
func exactParameterListeners(ruleContext rule.Context, program rule.Program, tagged bool) rule.Listeners {
	typeChecker := ruleContext.TypeChecker
	report := func(node *ast.Node, handle policy.MessageHandle, values map[string]string) {
		ruleContext.ReportNode(node, rule.Message{Id: handle.Id, Description: handle.Render(values)})
	}

	// judgeArgument reports a value reaching a tagged parameter that isn't exact, or whose type names a key the
	// parameter's leaves out.
	judgeArgument := func(value *ast.Node, slotType *checker.Type, parameter *ast.Node, carrier *ast.Node) {
		values := map[string]string{"parameter": parameter.Name().Text(), "callee": exactName(carrier)}
		if !exactHeld(typeChecker, value) {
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
			tagging := exactTagsOf(carrier)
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
		report(reference, takenAsValueText, map[string]string{"name": checker.SkipAlias(symbol, typeChecker).Name()})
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
		tagging := exactTagsOf(carrier)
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
				for _, position := range taggedPositions(exactTagsOf(other).tagged) {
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
		if carrier.Kind == ast.KindFunctionDeclaration || carrier.Kind == ast.KindConstructor {
			return
		}
		for _, base := range type_checking.OverriddenMembers(typeChecker, carrier, everyDeclaration) {
			baseCarrier := exactTagCarrier(base)
			baseTagging := exactTagsOf(baseCarrier)
			for _, position := range taggedPositions(tagging.tagged) {
				if _, tagged := baseTagging.tagged[position]; tagged {
					continue
				}
				// A base declaring no parameter there passes nothing there; one that isn't a carrier, a field
				// holding a function, can pass anything.
				if baseCarrier != nil {
					if parameter, _ := exactParameterAt(baseCarrier, position); parameter == nil {
						continue
					}
				}
				report(name, untaggedBaseText, map[string]string{
					"parameter": tagging.tagged[position].Name().Text(), "other": exactName(base),
				})
			}
			for _, position := range taggedPositions(baseTagging.tagged) {
				if _, tagged := tagging.tagged[position]; tagged {
					continue
				}
				if parameter, rest := exactParameterAt(carrier, position); parameter != nil && !rest {
					report(name, untaggedHereText, map[string]string{
						"parameter": parameter.Name().Text(), "other": exactName(base),
					})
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
		if len(bases) == 0 || newExactReading(typeChecker, true).heldFieldDeclaration(field) {
			return
		}
		for _, base := range bases {
			if newExactReading(typeChecker, true).heldFieldDeclaration(base) {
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
				if positions := exactPositionsOf(property); len(positions) > 0 {
					members = append(members, exactMember{
						name: property.Name(), symbol: property, positions: positions,
					})
				}
			}
		}
		membersByType[subject] = members
		return members
	}
	var untagged exactMember
	judgeView := func(pair flow.Pair) (bool, bool) {
		source := pair.Source
		if source.Flags()&checker.TypeFlagsTypeParameter != 0 {
			constraint := checker.CheckerGetBaseConstraintOfType(typeChecker, source)
			if constraint == nil || constraint == source {
				return false, true
			}
			source = constraint
		}
		if pair.Target.Flags()&checker.TypeFlagsAnyOrUnknown != 0 {
			return false, true
		}
		for _, member := range taggedMembers(source) {
			if exactViewKeepsTags(typeChecker, member, pair.Target) {
				continue
			}
			untagged = member
			return true, false
		}
		return false, true
	}
	reportView := func(node *ast.Node, found flow.Pair) {
		report(node, seenAsUntaggedText, map[string]string{
			"name": untagged.name, "target": typeChecker.TypeToString(found.Target),
		})
	}

	if !tagged {
		return rule.Listeners{ast.KindPropertyDeclaration: judgeField, ast.KindParameter: judgeField}
	}
	walker := flow.WalkerFor(ruleContext)
	listening := flow.ListenOptions{AwaitedReturns: true, GeneratorReturns: true}
	listeners := walker.ListenersWith(listening, func(site flow.Site) {
		// A spread copies a class's fields and no method on its prototype, and a literal's method is the
		// literal's own; neither is a tagged method seen anew.
		if site.Spread || site.Method {
			return
		}
		if found, wrong := walker.Walk(site, judgeView); wrong {
			reportView(site.Node, found)
		}
	})
	judgeConstraints := func(call *ast.Node) {
		for _, constraint := range constraintSites(typeChecker, call) {
			if found, wrong := walker.Walk(constraint.site, judgeView); wrong {
				reportView(constraint.site.Node, found)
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
		ast.KindConstructor, ast.KindPropertySignature} {
		add(kind, judgeDeclaration)
	}
	add(ast.KindPropertyDeclaration, judgeField)
	add(ast.KindParameter, judgeField)
	return listeners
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
			len(exactTagsOf(carrier).tagged) > 0 {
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
func exactPositionsOf(symbol *ast.Symbol) map[int]bool {
	var positions map[int]bool
	for _, declaration := range symbol.Declarations() {
		for position := range exactTagsOf(exactTagCarrier(declaration)).tagged {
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
		tagged := exactTagsOf(exactTagCarrier(declaration)).tagged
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
		len(exactPositionsOf(resolved)) > 0 {
		return true, false
	}
	if flags&ast.SymbolFlagsClass != 0 {
		for _, declaration := range resolved.Declarations() {
			if !ast.IsClassLike(declaration) {
				continue
			}
			for _, member := range declaration.Members() {
				if member.Kind == ast.KindConstructor && len(exactTagsOf(member).tagged) > 0 {
					return true, true
				}
			}
		}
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
