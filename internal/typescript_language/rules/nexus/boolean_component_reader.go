package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/text_rules/abbreviation"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/react"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// What nexus/consistency-require-boolean-name asks of a boolean that may be a component's property: whether it is one,
// and whether the component reports changes of it, which is the one thing in the type that says it is state.

// componentPropertiesSuffix ends the name of a component's properties type, before the role suffix, as
// structure/react-component-require-properties-type-suffix asks every one to be named.
const componentPropertiesSuffix = "Properties"

// booleanComponentReader answers for one file. types are what the file's components take as their properties, split
// into their alternatives, and are read once, when the first name asks: most files have no name to ask about.
type booleanComponentReader struct {
	ruleContext     rule.Context
	isComponentFile bool
	isRead          bool
	types           []*checker.Type
}

func newBooleanComponentReader(ruleContext rule.Context, isComponentFile bool) *booleanComponentReader {
	return &booleanComponentReader{ruleContext: ruleContext, isComponentFile: isComponentFile}
}

// propertyOf reports whether the member node names is a component's own property, and the change handler beside it, or
// "" for none.
//
// A property is a component's by its declaration: the type a component of this file takes has a property declared
// there, whatever the member's own type is called, and through an interface it extends, an alias, an intersection, one
// alternative of a union, or a Pick or an Omit. So a member of an object handed to a component, a table's column or a
// row, is not the component's. A type named as a component's properties are counts too, since its component may sit in
// another file, which this rule doesn't read. Either way the file is one that can hold a component, so a plain module's
// `RequestParameterProperties` is data.
func (reader *booleanComponentReader) propertyOf(node *ast.Node, name string) (bool, string) {
	member := node.Parent
	if member.Kind == ast.KindComputedPropertyName {
		member = member.Parent
	}
	if !reader.isComponentFile || member.Kind != ast.KindPropertySignature {
		return false, ""
	}
	isProperty := false
	for _, propertiesType := range slices.Concat(reader.componentTypes(), reader.namedTypes(member)) {
		property := reader.ruleContext.TypeChecker.GetPropertyOfType(propertiesType, name)
		if property == nil || !slices.Contains(property.Declarations(), member) {
			continue
		}
		isProperty = true
		if handler := reader.changeHandlerOf(propertiesType, name); handler != "" {
			return true, handler
		}
	}
	return isProperty, ""
}

// componentTypes are the types this file's components take as their properties.
func (reader *booleanComponentReader) componentTypes() []*checker.Type {
	if reader.isRead {
		return reader.types
	}
	reader.isRead = true
	typeChecker := reader.ruleContext.TypeChecker
	react.ForEachComponentPropertiesParameter(reader.ruleContext.SourceFile, func(parameter *ast.Node) {
		if annotation := parameter.Type(); annotation != nil {
			propertiesType := checker.CheckerGetTypeFromTypeNode(typeChecker, annotation)
			alternatives := type_checking.ContextualUnionAlternatives(typeChecker, propertiesType)
			reader.types = append(reader.types, alternatives...)
		}
	})
	return reader.types
}

// namedTypes are the alternatives of the type member is declared in, when its name says it is a component's
// properties, and none otherwise.
func (reader *booleanComponentReader) namedTypes(member *ast.Node) []*checker.Type {
	declaration := member.Parent
	for declaration != nil && (ast.IsTypeNode(declaration) || ast.IsTypeElement(declaration)) {
		declaration = declaration.Parent
	}
	if declaration == nil || declaration.Kind != ast.KindInterfaceDeclaration &&
		declaration.Kind != ast.KindTypeAliasDeclaration {
		return nil
	}
	name := declaration.Name().Text()
	for _, roleSuffix := range booleanRoleSuffixes {
		name = strings.TrimSuffix(name, roleSuffix)
	}
	if !strings.HasSuffix(name, componentPropertiesSuffix) {
		return nil
	}
	typeChecker := reader.ruleContext.TypeChecker
	return type_checking.ContextualUnionAlternatives(typeChecker, typeChecker.GetTypeAtLocation(declaration))
}

// changeHandlerOf is the name of the function propertiesType has for telling its caller that name's value changed,
// `onOpenChange` for `open`, declared by it or by a type it extends, and "" for none. The function has to be able to
// take a boolean, or to take nothing: a menu's `search` says whether to show the search box, and its
// `onSearchChange(term: string)` reports the text typed there, which is no change of `search`.
func (reader *booleanComponentReader) changeHandlerOf(propertiesType *checker.Type, name string) string {
	typeChecker := reader.ruleContext.TypeChecker
	handlerName := "on" + abbreviation.Capitalize(name) + "Change"
	handler := typeChecker.GetPropertyOfType(propertiesType, handlerName)
	if handler == nil {
		return ""
	}
	handlerType := checker.CheckerGetTypeOfSymbol(typeChecker, handler)
	for _, signature := range type_checking.CollectAllCallSignatures(typeChecker, handlerType) {
		if len(signature.Parameters()) == 0 || canBeBoolean(typeChecker.GetTypeAtPosition(signature, 0)) {
			return handlerName
		}
	}
	return ""
}

// canBeBoolean reports a type a boolean may be handed to as itself: boolean, alone or among a union's members, as
// React's `SetStateAction<boolean>` has it, any or unknown.
func canBeBoolean(valueType *checker.Type) bool {
	return slices.ContainsFunc(type_checking.UnionTypeParts(valueType), func(part *checker.Type) bool {
		return part.Flags()&(checker.TypeFlagsBooleanLike|checker.TypeFlagsAnyOrUnknown) != 0
	})
}
