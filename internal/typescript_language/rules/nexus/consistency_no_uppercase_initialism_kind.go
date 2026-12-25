package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/text_rules/word_casing"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The messages for a kind's key or value, whose wording lives beside the rule's others in
// `policy/messages/consistency-no-uppercase-initialism.json`.
var (
	uppercaseInitialismKindText = policy.MessageOf(
		"nexus/consistency-no-uppercase-initialism",
		"uppercaseInitialismKind",
	)
	uppercaseInitialismKindTakenText = policy.MessageOf(
		"nexus/consistency-no-uppercase-initialism",
		"uppercaseInitialismKindTaken",
	)
	uppercaseInitialismKindUnspelledText = policy.MessageOf(
		"nexus/consistency-no-uppercase-initialism",
		"uppercaseInitialismKindUnspelled",
	)
)

// The messages for a key of an Api, in the same file.
var (
	uppercaseInitialismApiKeyText = policy.MessageOf(
		"nexus/consistency-no-uppercase-initialism",
		"uppercaseInitialismApiKey",
	)
	uppercaseInitialismApiKeyUnspelledText = policy.MessageOf(
		"nexus/consistency-no-uppercase-initialism",
		"uppercaseInitialismApiKeyUnspelled",
	)
)

// judgeUppercaseInitialismApiKeys reports each key of the Api a call makes that word casing changes, a screaming word
// among them, `CANCEL`, since no other rule reads an object's keys. A key that isn't UpperCamelCase is left to
// nexus/consistency-require-api-key-name, whose suggestion spells the initialism too, so a key has one finding. A
// spelling Nexus would refuse as a key (apiKeyPattern) is not suggested.
func judgeUppercaseInitialismApiKeys(ruleContext rule.Context, program rule.Program, call *ast.Node) {
	if ruleContext.TypeChecker == nil || program == nil {
		return
	}
	object := keysObjectOf(call)
	if object == nil {
		return
	}
	// The keys come first and whose call it is after, since that is the checker's to answer and nearly no object has a
	// key to report.
	keys := spelledKeysOf(object, func(text string) bool {
		return word_casing.WordCased(text) != text && file_name_words.IsPascalCase(text)
	})
	if len(keys) == 0 || !isApiMaker(ruleContext.TypeChecker, program, call.Expression()) {
		return
	}
	for _, key := range keys {
		suggestion, isCertain := word_casing.SuggestedName(key.text)
		message := uppercaseInitialismMessage(uppercaseInitialismApiKeyUnspelledText, key.text, "")
		if isCertain && apiKeyPattern.MatchString(suggestion) {
			message = uppercaseInitialismMessage(uppercaseInitialismApiKeyText, key.text, suggestion)
		}
		ruleContext.ReportNode(key.name, message)
	}
}

// uppercaseInitialismKindReads is what a file's walk learns of its kinds: each exported `as const` constant the file
// reads as a value union, `(typeof Kind)[keyof typeof Kind]`, in the order the walk first met a read, and whether any
// read sits in an External type.
type uppercaseInitialismKindReads struct {
	declarations   []*ast.Node
	readAsExternal map[*ast.Node]bool
}

// noteUppercaseInitialismKindRead records the constant node reads as a value union, when node is that read of a
// constant this file declares. The judging waits for the file's end, since a read in an External type may come after
// one in a type of the project's.
//
// Mutates: reads gains the constant and whether this read is an External type's.
func noteUppercaseInitialismKindRead(
	ruleContext rule.Context,
	node *ast.Node,
	reads *uppercaseInitialismKindReads,
) {
	declaration := uppercaseInitialismKindReadOf(ruleContext, node)
	if declaration == nil {
		return
	}
	if _, isKnown := reads.readAsExternal[declaration]; !isKnown {
		reads.declarations = append(reads.declarations, declaration)
	}
	reads.readAsExternal[declaration] = reads.readAsExternal[declaration] || rule.IsInExternalContractType(node)
}

// uppercaseInitialismKindReadOf is the variable declaration an indexed access type reads as a value union, the shape
// `(typeof Kind)[keyof typeof Kind]` where both names resolve to one constant declared in this file, or nil.
func uppercaseInitialismKindReadOf(ruleContext rule.Context, node *ast.Node) *ast.Node {
	if ruleContext.TypeChecker == nil {
		return nil
	}
	objectName, keyedName := valueUnionReadNames(node)
	if objectName == nil {
		return nil
	}
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(objectName)
	if symbol == nil || symbol != ruleContext.TypeChecker.GetSymbolAtLocation(keyedName) {
		return nil
	}
	// An imported constant's symbol here is the import's, with no value declaration, so a kind is judged in the file
	// that declares it, once. The file test is the guard on reporting another file's node: a constant another file
	// declares reaches this name only through an import or as a script's global, which is never exported, so no
	// fixture reaches it, and a mutation confirms it.
	declaration := symbol.ValueDeclaration()
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration ||
		ast.GetSourceFileOfNode(declaration) != ruleContext.SourceFile {
		return nil
	}
	return declaration
}

// valueUnionReadNames is the two names an indexed access type reads a value union through, in the shape
// `(typeof Kind)[keyof typeof Kind]`: the name whose values it reads and the name whose keys index them, or two nils
// for any other shape. Whether the two are one constant is the caller's question.
func valueUnionReadNames(node *ast.Node) (*ast.Node, *ast.Node) {
	access := node.AsIndexedAccessTypeNode()
	object := ast.SkipTypeParentheses(access.ObjectType)
	index := ast.SkipTypeParentheses(access.IndexType)
	if object.Kind != ast.KindTypeQuery || index.Kind != ast.KindTypeOperator ||
		index.AsTypeOperatorNode().Operator != ast.KindKeyOfKeyword {
		return nil, nil
	}
	keyed := ast.SkipTypeParentheses(index.AsTypeOperatorNode().Type)
	if keyed.Kind != ast.KindTypeQuery {
		return nil, nil
	}
	objectName := object.AsTypeQueryNode().ExprName
	keyedName := keyed.AsTypeQueryNode().ExprName
	if objectName.Kind != ast.KindIdentifier || keyedName.Kind != ast.KindIdentifier {
		return nil, nil
	}
	return objectName, keyedName
}

// judgeUppercaseInitialismKinds judges every kind the file read, in the order it first read them.
func judgeUppercaseInitialismKinds(ruleContext rule.Context, reads *uppercaseInitialismKindReads) {
	for _, declaration := range reads.declarations {
		judgeUppercaseInitialismKind(ruleContext, declaration, reads.readAsExternal[declaration])
	}
}

// judgeUppercaseInitialismKind judges a kind's keys and string values, when declaration is a kind: an exported
// constant whose initializer is an object literal asserted `as const`, read as a value union. A kind named
// `...ExternalKind` (rule.IsExternalKindName), read as a value union in an External type, or typed by one in its
// annotation or a `satisfies`, mirrors an outside system's values and is left.
func judgeUppercaseInitialismKind(ruleContext rule.Context, declaration *ast.Node, isReadAsExternal bool) {
	name := declaration.Name()
	list := declaration.Parent
	if name.Kind != ast.KindIdentifier || list == nil || list.Kind != ast.KindVariableDeclarationList ||
		list.Flags&ast.NodeFlagsConst == 0 || isAmbientDeclaration(declaration) ||
		isReadAsExternal || rule.IsExternalKindName(name.Text()) ||
		len(exportedNamesOf(ruleContext, list.Parent, name)) == 0 {
		return
	}
	object, isTypedAsExternal := uppercaseInitialismKindObjectOf(declaration)
	if object == nil || isTypedAsExternal {
		return
	}
	for _, member := range object.Properties() {
		if member.Kind != ast.KindPropertyAssignment {
			continue
		}
		isKeyTaken := func(suggestion string) bool { return hasKindKey(ruleContext, object, suggestion) }
		judgeUppercaseInitialismKindMember(ruleContext, name.Text(), member.Name(), isKeyTaken)
		isValueTaken := func(suggestion string) bool { return hasKindValue(ruleContext, object, suggestion) }
		judgeUppercaseInitialismKindMember(ruleContext, name.Text(), member.Initializer(), isValueTaken)
	}
}

// hasKindKey is whether object, a kind's, has key already, written there or brought in by a spread. Two keys of one
// name are an error where both are written, and otherwise the later silently takes the earlier's place.
func hasKindKey(ruleContext rule.Context, object *ast.Node, key string) bool {
	objectType := ruleContext.TypeChecker.GetTypeAtLocation(object)
	return ruleContext.TypeChecker.GetPropertyOfType(objectType, key) != nil
}

// hasKindValue is whether a key of object, a kind's, holds value already. Two keys of one value are one member of the
// kind's type, with nothing to say so.
func hasKindValue(ruleContext rule.Context, object *ast.Node, value string) bool {
	objectType := ruleContext.TypeChecker.GetTypeAtLocation(object)
	return slices.ContainsFunc(
		ruleContext.TypeChecker.GetPropertiesOfType(objectType),
		func(property *ast.Symbol) bool {
			held := ruleContext.TypeChecker.GetTypeOfSymbol(property)
			return held.Flags()&checker.TypeFlagsStringLiteral != 0 && held.AsLiteralType().Value() == value
		},
	)
}

// uppercaseInitialismKindObjectOf is the object literal a kind's initializer asserts `as const`, through parentheses
// and `satisfies`, or nil when the initializer is no such object, and whether the declaration's annotation or a
// `satisfies` it passes names an External type.
func uppercaseInitialismKindObjectOf(declaration *ast.Node) (*ast.Node, bool) {
	isTypedAsExternal := namesExternalContractType(declaration.Type())
	isAssertedConst := false
	current := declaration.Initializer()
	for current != nil {
		switch {
		case current.Kind == ast.KindParenthesizedExpression:
		case ast.IsSatisfiesExpression(current):
			isTypedAsExternal = isTypedAsExternal || namesExternalContractType(current.Type())
		case ast.IsConstAssertion(current):
			isAssertedConst = true
		case current.Kind == ast.KindObjectLiteralExpression && isAssertedConst:
			return current, isTypedAsExternal
		default:
			return nil, false
		}
		current = current.Expression()
	}
	return nil, false
}

// namesExternalContractType reports whether typeNode, or any type written in it, refers to a type by a name
// rule.IsExternalContractName accepts, as `Record<string, CarrierExternalType>` does.
func namesExternalContractType(typeNode *ast.Node) bool {
	if typeNode == nil {
		return false
	}
	if typeNode.Kind == ast.KindTypeReference {
		typeName := typeNode.AsTypeReferenceNode().TypeName
		if typeName.Kind == ast.KindQualifiedName {
			typeName = typeName.AsQualifiedName().Right
		}
		if rule.IsExternalContractName(typeName.Text()) {
			return true
		}
	}
	return typeNode.ForEachChild(namesExternalContractType)
}

// judgeUppercaseInitialismKindMember reports a kind's key or string value that word casing changes, with the spelling
// it gives where that is certain. Only a name's shape is judged, a letter and then letters and digits: a computed
// key, a number, a path or a sentence holds no name, and a screaming snake case one is nobody's spelling to suggest.
// A screaming word, `UPS`, is judged here, unlike a constant's name, since nexus/consistency-no-screaming-snake-case
// reads no object's keys. isTaken is whether the kind has a spelling already, as a key for a key and as a value for a
// value, and then the finding asks for another name.
func judgeUppercaseInitialismKindMember(
	ruleContext rule.Context,
	kind string,
	node *ast.Node,
	isTaken func(suggestion string) bool,
) {
	if node == nil || (node.Kind != ast.KindIdentifier && !ast.IsStringLiteralLike(node)) ||
		!isKindMemberName(node.Text()) {
		return
	}
	suggestion, isCertain := word_casing.SuggestedName(node.Text())
	if suggestion == node.Text() {
		return
	}
	text := uppercaseInitialismKindText
	values := map[string]string{"kind": kind, "name": node.Text(), "externalKind": externalKindNameOf(kind)}
	switch {
	case !isCertain:
		text = uppercaseInitialismKindUnspelledText
	case isTaken(suggestion):
		text = uppercaseInitialismKindTakenText
		values["suggestedName"] = suggestion
	default:
		values["suggestedName"] = suggestion
	}
	ruleContext.ReportNode(node, rule.Message{Id: text.Id, Description: text.Render(values)})
}

// externalKindNameOf is the name a kind's finding offers for keeping another system's spellings, one
// rule.IsExternalKindName accepts: External right before the kind's `Kind`, so `ImageKind` is `ImageExternalKind`,
// and a name that puts External after it, `HttpMethodKindExternal`, or lacks the `Kind`, `HttpMethodExternal`, is
// `HttpMethodExternalKind`. A name left with no word of its own keeps its whole spelling ahead of the suffix.
func externalKindNameOf(kind string) string {
	thing := strings.TrimSuffix(strings.TrimSuffix(kind, externalWord), kindSuffix)
	if thing == "" {
		thing = kind
	}
	return thing + rule.ExternalKindSuffix
}

// isKindMemberName reports whether text has a name's shape: an ASCII letter, then ASCII letters and digits.
func isKindMemberName(text string) bool {
	if text == "" {
		return false
	}
	for index := range len(text) {
		character := text[index]
		isLetter := ('A' <= character && character <= 'Z') || ('a' <= character && character <= 'z')
		if !isLetter && (index == 0 || character < '0' || character > '9') {
			return false
		}
	}
	return true
}
