package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/react"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The rule's three messages, one per way a boolean's name misses its kind, whose wording lives in
// `policy/messages/typescript/consistency-require-boolean-name.json`.
var (
	booleanStateQuestionText = policy.MessageOf("nexus/consistency-require-boolean-name", "stateQuestion")
	booleanOptionPlainText   = policy.MessageOf("nexus/consistency-require-boolean-name", "optionPlain")
	booleanRefusedWordText   = policy.MessageOf("nexus/consistency-require-boolean-name", "refusedWord")
)

// booleanKind is which of the two kinds of boolean a declaration is, read off where it is declared, or the lone
// parameter that may be either.
type booleanKind int

const (
	// booleanState is a value read off something: a variable, a member of any type but an option bag, a key of an
	// untyped literal. Its name is a question.
	booleanState booleanKind = iota + 1

	// booleanOption is a setting a caller hands in: a member of an option bag. Its name says the behavior plainly.
	booleanOption

	// booleanParameter is a lone parameter, which the rule can't tell as a handed-in choice (cloneNode's deep) or a
	// fact about the caller's world (canStartAgain), so either reading passes.
	booleanParameter
)

// booleanQuestionWords open a state's name, and an option's name opens with none of them. booleanRefusedWords are a
// word of no boolean's name, anywhere in it: should is what a setting said before settings were named plainly, and did
// and was say when, which is and has already say (`hasLoaded`, `isCancelled`). The words are what the rule judges, so
// they are its own.
var (
	booleanQuestionWords = map[string]bool{"is": true, "has": true, "can": true}
	booleanRefusedWords  = map[string]bool{"should": true, "did": true, "was": true}
)

// booleanOptionBagSuffixes end the name of an option bag's type, before the role suffix the house's type names carry,
// so `RpcCallOptionsInterface`, `ServingSettingsInterface`, `PoolOptionsType` and a class `PoolSettings` are bags.
var (
	booleanOptionBagSuffixes = []string{"Options", "Settings"}
	booleanRoleSuffixes      = []string{"Interface", "Type"}
)

// booleanDeclaration is a name the rule judges: its kind, and for an option, the bag it is a member of, as a message
// names it.
type booleanDeclaration struct {
	kind  booleanKind
	owner string
}

// booleanFinding is the message a name earns for its kind, and the word the message names.
type booleanFinding struct {
	text policy.MessageHandle
	word string
}

// ConsistencyRequireBooleanName holds Kirk's two kinds of boolean (#986p9jm, #pwsp8vy): a boolean that describes
// state reads as a question, a boolean option names its behavior plainly, and nothing says should, did or was.
//
//	valid:   const isOpen = true
//	valid:   interface PanelStateInterface { hasItems: boolean; canEdit?: boolean }
//	valid:   interface CopyOptionsInterface { recursive: boolean }
//	valid:   function copy(source: string, options: { overwrite: boolean }): void
//	valid:   function cloneNode(deep: boolean): void       (a lone parameter may be plain)
//	valid:   function start(canStartAgain: boolean): void  (or a question)
//	valid:   button.disabled = true                        (a read, and the DOM's member)
//	invalid: const loading = true
//	invalid: const isolated = true                         (is opens a word, not this one)
//	invalid: interface PanelStateInterface { open: boolean }
//	invalid: interface CopyOptionsInterface { isRecursive: boolean }
//	invalid: function copy(options: { shouldOverwrite: boolean }): void
//	invalid: function retry(wasCancelled: boolean): void
//
// What a name is judged by is where it is declared. A variable, a property, a private field, a getter, a member of a
// type, and a key of an object literal nothing types are state, and open with is, has or can as a whole word, read by
// the house's word split (file_name_words.WordsOf), so `isolated`, `hash` and `cancel` are no questions. A member of a
// type whose own declared name ends in Options or Settings, before its role suffix, is an option, and so is a member of
// a parameter's inline object type; either opens with none of is, has or can. The type's own declaration is read,
// climbing only through type syntax as rule.IsInExternalContractType climbs, so a type literal nested in a bag's member
// is the bag's, and an alias naming a bag's type makes nothing a bag. A function component's properties are state,
// whether its `...PropertiesInterface` or the inline type of the one parameter the React shelf calls its properties
// (react.IsComponentPropertiesParameter), since Structure tells its own properties, `isLoading` and `isOpen`, from the
// DOM's, `disabled` and `checked`, by the prefix. A lone parameter may be plain or a question. should, did and was are
// refused in every position and anywhere in a name, as whole words: `shouldRun`, `isShouldRender` and `hasWasSent`
// are, `isWasmReady` is not. A function or method is a predicate, named by its verb, and is not judged.
//
// Whose a name is, it never decides itself: it asks the judgment the word rules ask (declared_name_ownership.go), so a
// member a library or lib's DOM declares, one an External type or schema declares, one implementing, overriding or
// intersected with such a member, and a key a declared member types are each left to their declaration. Beyond that, a
// name that only repeats one declared elsewhere is judged there, once: a member redeclaring one its class or interface
// inherits, a setter beside its getter, a destructured `{ force }`, a key whose literal's contextual type has a member
// of its name, a mapped type's over a schema's columns among them, and a shorthand key reading a variable this rule
// judges. A result envelope's flag, `success` beside `error`, is nexus/consistency-no-boolean-outcome's, whose repair
// is a named outcome rather than a better name, so it is left to that rule (booleanOutcomeFlagOf). Data under test gets
// no exemption: a test's payload is typed from the shape it stands for, and a case table's column is a name of ours.
//
// The type is the checker's, declared or inferred: boolean, true or false, alone or with undefined or null. A name
// whose words already fit its kind is never asked for its type, so most declarations cost the checker nothing.
//
// No fix. A rename moves every use, across files the rule doesn't see, which a codemod does.
var ConsistencyRequireBooleanName = rule.Rule[rule.NoOptions]{
	Name:             "nexus/consistency-require-boolean-name",
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		// Whether a name is a boolean is the checker's to say, so a run without one judges nothing.
		if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
			return nil
		}
		ownership := newDeclaredNameOwnership(ruleContext, ruleContext.FilePathFromRoot())
		isComponentFile := react.IsComponentFileName(ruleContext.SourceFile.FileName().AsString())
		judge := func(node *ast.Node) {
			// Cheapest first: where the name is declared, then whether its words fit that kind. Nearly every name
			// stops at one of the two.
			declaration, judged := booleanDeclarationOf(node, isComponentFile)
			if !judged {
				return
			}
			name := declaredNameText(node)
			// A quoted key no identifier could spell, `'aria-hidden'`, names something outside the language.
			if node.Kind == ast.KindStringLiteral && !scanner.IsIdentifierText(name, core.LanguageVariantStandard) {
				return
			}
			finding, found := booleanNameFinding(name, declaration.kind)
			if !found {
				return
			}
			property, declared := ownership.declares(node, name)
			if !declared || !isBooleanName(ruleContext, node) {
				return
			}
			if repeatsJudgedDeclaration(ruleContext, node, isComponentFile) || !ownership.confirms(node, property) {
				return
			}
			// Each message takes the values its text names and no others.
			values := map[string]string{"name": name}
			switch finding.text.Id {
			case booleanOptionPlainText.Id:
				values["word"] = finding.word
				values["owner"] = declaration.owner
			case booleanRefusedWordText.Id:
				values["word"] = finding.word
			}
			ruleContext.ReportRange(rule.TokenRange(ruleContext.SourceFile, node), rule.Message{
				Id:          finding.text.Id,
				Description: finding.text.Render(values),
			})
		}
		return declaredNameListeners(judge)
	},
}

// booleanDeclarationOf is the kind of the declaration node names, a binding's or a member's, and false for a name the
// rule doesn't judge: a read, a function, a method, a type, or a destructured `{ force }`, whose name is the member's.
// isComponentFile says whether the file can hold a component (react.IsComponentFileName).
func booleanDeclarationOf(node *ast.Node, isComponentFile bool) (booleanDeclaration, bool) {
	key := node
	parent := node.Parent
	if parent != nil && parent.Kind == ast.KindComputedPropertyName && node.Kind == ast.KindStringLiteral {
		key = parent
		parent = parent.Parent
	}
	if parent == nil || parent.Name() != key {
		return booleanDeclaration{}, false
	}
	switch parent.Kind {
	case ast.KindVariableDeclaration:
		return booleanDeclaration{kind: booleanState}, true
	case ast.KindParameter:
		// A constructor's `private readonly open: boolean` declares a member of its class.
		if ast.IsParameterPropertyDeclaration(parent, parent.Parent) {
			return booleanMemberDeclaration(parent.Parent.Parent, isComponentFile), true
		}
		return booleanDeclaration{kind: booleanParameter}, true
	case ast.KindBindingElement:
		// `{ force }` takes the member's name, judged where the member is declared. `{ force: isForced }` and an
		// array's element choose a name of their own.
		if parent.AsBindingElement().PropertyName == nil && parent.Parent.Kind == ast.KindObjectBindingPattern {
			return booleanDeclaration{}, false
		}
		if bindsParameter(parent) {
			return booleanDeclaration{kind: booleanParameter}, true
		}
		return booleanDeclaration{kind: booleanState}, true
	case ast.KindPropertySignature, ast.KindPropertyDeclaration, ast.KindGetAccessor, ast.KindSetAccessor:
		return booleanMemberDeclaration(parent.Parent, isComponentFile), true
	case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
		if parent.Parent.Kind == ast.KindObjectLiteralExpression {
			return booleanDeclaration{kind: booleanState}, true
		}
	}
	return booleanDeclaration{}, false
}

// bindsParameter reports whether element, a binding element, destructures a parameter, at any depth of its pattern.
func bindsParameter(element *ast.Node) bool {
	for current := element.Parent; current != nil; current = current.Parent {
		switch current.Kind {
		case ast.KindObjectBindingPattern, ast.KindArrayBindingPattern, ast.KindBindingElement:
		case ast.KindParameter:
			return true
		default:
			return false
		}
	}
	return false
}

// booleanMemberDeclaration is the kind of a member whose owner, an interface, a class, or a type literal, is given.
// The climb goes through type syntax only, to the first declaration with a name or the first parameter: a bag's type by
// its own name, or a parameter's inline type, which is a bag unless it is a component's properties.
func booleanMemberDeclaration(owner *ast.Node, isComponentFile bool) booleanDeclaration {
	for current := owner; current != nil; current = current.Parent {
		switch {
		case current.Kind == ast.KindInterfaceDeclaration || current.Kind == ast.KindTypeAliasDeclaration ||
			current.Kind == ast.KindClassDeclaration || current.Kind == ast.KindClassExpression:
			name := current.Name()
			if name != nil && isOptionBagName(name.Text()) {
				return booleanDeclaration{kind: booleanOption, owner: "`" + name.Text() + "`"}
			}
			return booleanDeclaration{kind: booleanState}
		case current.Kind == ast.KindParameter:
			if isComponentFile && react.IsComponentPropertiesParameter(current) {
				return booleanDeclaration{kind: booleanState}
			}
			if name := current.Name(); name != nil && name.Kind == ast.KindIdentifier {
				return booleanDeclaration{
					kind:  booleanOption,
					owner: "the inline type of parameter `" + name.Text() + "`",
				}
			}
			return booleanDeclaration{kind: booleanOption, owner: "a parameter's inline type"}
		case ast.IsTypeNode(current) || ast.IsTypeElement(current):
		default:
			return booleanDeclaration{kind: booleanState}
		}
	}
	return booleanDeclaration{kind: booleanState}
}

// isOptionBagName reports a type's name that ends in Options or Settings, alone or before a role suffix.
func isOptionBagName(name string) bool {
	for _, bagSuffix := range booleanOptionBagSuffixes {
		if strings.HasSuffix(name, bagSuffix) {
			return true
		}
		for _, roleSuffix := range booleanRoleSuffixes {
			if strings.HasSuffix(name, bagSuffix+roleSuffix) {
				return true
			}
		}
	}
	return false
}

// booleanNameFinding is what name earns as a boolean of kind, read by its words: a refused word anywhere in it, then by
// its first word, a state with no question word or an option with one.
func booleanNameFinding(name string, kind booleanKind) (booleanFinding, bool) {
	words := file_name_words.WordsOf(name)
	if len(words) == 0 {
		return booleanFinding{}, false
	}
	// A refused word is refused wherever the name says it, as a whole word, so `isShouldRender` and `hasWasSent` are
	// refused as `shouldRender` is, and `isWasmReady` is not.
	for _, word := range words {
		if lowered := strings.ToLower(word); booleanRefusedWords[lowered] {
			return booleanFinding{text: booleanRefusedWordText, word: lowered}, true
		}
	}
	first := strings.ToLower(words[0])
	switch {
	case kind == booleanState && !booleanQuestionWords[first]:
		return booleanFinding{text: booleanStateQuestionText}, true
	case kind == booleanOption && booleanQuestionWords[first]:
		return booleanFinding{text: booleanOptionPlainText, word: first}, true
	}
	return booleanFinding{}, false
}

// isBooleanNameType reports a type the rule judges a name of: boolean, true or false, alone or in a union with
// undefined or null, as an optional member's is.
func isBooleanNameType(valueType *checker.Type) bool {
	if valueType == nil {
		return false
	}
	if valueType.Flags()&checker.TypeFlagsBooleanLike != 0 {
		return true
	}
	if valueType.Flags()&checker.TypeFlagsUnion == 0 {
		return false
	}
	holdsBoolean := false
	for _, part := range valueType.Types() {
		switch {
		case part.Flags()&checker.TypeFlagsBooleanLike != 0:
			holdsBoolean = true
		case part.Flags()&(checker.TypeFlagsUndefined|checker.TypeFlagsNull) != 0:
		default:
			return false
		}
	}
	return holdsBoolean
}

// isBooleanName reports whether node names a boolean, by the checker's type for its declaration. A `let found;` with no
// annotation and no initializer has no type of its own there, the checker reading its type off each assignment as the
// flow reaches it, so its type is the assignments' it holds: a boolean when every `found = ...` in its scope assigns a
// boolean, undefined or null, and one of them a boolean.
func isBooleanName(ruleContext rule.Context, node *ast.Node) bool {
	if isBooleanNameType(ruleContext.TypeChecker.GetTypeAtLocation(node)) {
		return true
	}
	declaration := node.Parent
	if declaration.Kind != ast.KindVariableDeclaration || declaration.Type() != nil ||
		declaration.Initializer() != nil || declaration.Symbol() == nil {
		return false
	}
	scope := declaration.Parent
	for scope != nil && scope.Kind != ast.KindSourceFile && !ast.IsFunctionLikeDeclaration(scope) {
		scope = scope.Parent
	}
	if scope == nil {
		return false
	}
	holdsBoolean := false
	holdsOther := false
	var walk func(current *ast.Node) bool
	walk = func(current *ast.Node) bool {
		if current.Kind == ast.KindBinaryExpression {
			assignment := current.AsBinaryExpression()
			if assignment.OperatorToken.Kind == ast.KindEqualsToken && assignment.Left.Kind == ast.KindIdentifier &&
				ruleContext.TypeChecker.GetSymbolAtLocation(assignment.Left) == declaration.Symbol() {
				assigned := ruleContext.TypeChecker.GetTypeAtLocation(assignment.Right)
				switch {
				case isBooleanNameType(assigned):
					holdsBoolean = true
				case assigned != nil && assigned.Flags()&(checker.TypeFlagsUndefined|checker.TypeFlagsNull) != 0:
				default:
					holdsOther = true
				}
			}
		}
		// Stops the walk at the first assignment of anything else, which settles the answer.
		return holdsOther || current.ForEachChild(walk)
	}
	scope.ForEachChild(walk)
	return holdsBoolean && !holdsOther
}

// repeatsJudgedDeclaration reports a name that only repeats one declared elsewhere, which is judged there, once: a
// result envelope's flag, which nexus/consistency-no-boolean-outcome judges; a setter beside its getter; a member
// redeclaring one its class or interface inherits; a key its literal's contextual type gives, a mapped type's among
// them; and a shorthand key reading a variable this rule judges as state.
func repeatsJudgedDeclaration(ruleContext rule.Context, node *ast.Node, isComponentFile bool) bool {
	member := node.Parent
	if member.Kind == ast.KindComputedPropertyName {
		member = member.Parent
	}
	switch member.Kind {
	case ast.KindPropertySignature:
		owner := member.Parent
		if owner.Kind == ast.KindTypeLiteral && owner.Parent.Kind == ast.KindTypeAliasDeclaration {
			owner = owner.Parent
		}
		if flag, _, _ := booleanOutcomeFlagOf(owner); flag == member {
			return true
		}
		return redeclaresInheritedMember(ruleContext, member.Parent, node, false)
	case ast.KindSetAccessor:
		if symbol := member.Symbol(); symbol != nil {
			for _, declaration := range symbol.Declarations() {
				if declaration.Kind == ast.KindGetAccessor {
					return true
				}
			}
		}
		return redeclaresInheritedMember(ruleContext, member.Parent, node, ast.IsStatic(member))
	case ast.KindPropertyDeclaration, ast.KindGetAccessor:
		return redeclaresInheritedMember(ruleContext, member.Parent, node, ast.IsStatic(member))
	case ast.KindParameter:
		if ast.IsParameterPropertyDeclaration(member, member.Parent) {
			return redeclaresInheritedMember(ruleContext, member.Parent.Parent, node, false)
		}
	case ast.KindPropertyAssignment:
		return keyFollowsContextualType(ruleContext, member, node)
	case ast.KindShorthandPropertyAssignment:
		return keyFollowsContextualType(ruleContext, member, node) ||
			readsJudgedVariable(ruleContext, member, isComponentFile)
	}
	return false
}

// keyFollowsContextualType reports a key, member's name, whose literal's contextual type has a property of that name,
// so the type fixes the name and the literal only fills it. The ownership judgment already leaves a key a named
// declaration gives; this reaches a mapped type's keys too, which have none: an entity's columns in a `where`, the
// relations a load names, a selection over a schema's fields, each spelled where the schema is. Inferences from the
// literal itself are left out, so a generic call's own argument types nothing, and a key a contextual type gives only
// through an index signature, `Record<string, boolean>`, is the literal's own name, judged.
func keyFollowsContextualType(ruleContext rule.Context, member *ast.Node, name *ast.Node) bool {
	contextual := ruleContext.TypeChecker.GetContextualType(member.Parent, checker.ContextFlagsIgnoreNodeInferences)
	return booleanContextHasProperty(ruleContext, contextual, declaredNameText(name))
}

// booleanContextHasProperty reports whether contextualType, or any alternative of it, has a property named name. A
// contextual type the checker couldn't resolve is taken to have it, since its declaration may give the name once it
// exists.
func booleanContextHasProperty(ruleContext rule.Context, contextualType *checker.Type, name string) bool {
	if contextualType == nil {
		return false
	}
	if rule.IsUnresolvedType(contextualType) {
		return true
	}
	if contextualType.Flags()&checker.TypeFlagsUnionOrIntersection != 0 {
		for _, part := range contextualType.Types() {
			if booleanContextHasProperty(ruleContext, part, name) {
				return true
			}
		}
		return false
	}
	return ruleContext.TypeChecker.GetPropertyOfType(contextualType, name) != nil
}

// redeclaresInheritedMember reports whether owner, a class or an interface, inherits a member of name's spelling from
// a type it extends or implements, so the name was chosen there. A static member is asked of the base class's
// constructor, which an implemented interface doesn't describe. A private name is no inherited member's.
func redeclaresInheritedMember(ruleContext rule.Context, owner *ast.Node, name *ast.Node, static bool) bool {
	if name.Kind == ast.KindPrivateIdentifier {
		return false
	}
	heritage := abbreviatedHeritage(owner)
	if heritage == nil {
		return false
	}
	for _, clause := range heritage.Nodes {
		if static && clause.AsHeritageClause().Token == ast.KindImplementsKeyword {
			continue
		}
		for _, base := range clause.AsHeritageClause().Types.Nodes {
			baseType := ruleContext.TypeChecker.GetTypeAtLocation(base)
			if static {
				baseType = ruleContext.TypeChecker.GetTypeAtLocation(base.Expression())
			}
			if baseType == nil || rule.IsUnresolvedType(baseType) {
				continue
			}
			if ruleContext.TypeChecker.GetPropertyOfType(baseType, declaredNameText(name)) != nil {
				return true
			}
		}
	}
	return false
}

// readsJudgedVariable reports whether shorthand, a `{ loading }` key, reads a variable of ours this rule judges as
// state, whose declaration carries the finding the key would repeat. A key reading a parameter or an import is a name
// the literal declares, judged as a key.
func readsJudgedVariable(ruleContext rule.Context, shorthand *ast.Node, isComponentFile bool) bool {
	symbol := ruleContext.TypeChecker.GetShorthandAssignmentValueSymbol(shorthand)
	if symbol == nil {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		name := declaration.Name()
		if name == nil || rule.IsDependencyDeclaration(ruleContext.Program, declaration) {
			continue
		}
		if judged, isJudged := booleanDeclarationOf(name, isComponentFile); isJudged && judged.kind == booleanState {
			return true
		}
	}
	return false
}
