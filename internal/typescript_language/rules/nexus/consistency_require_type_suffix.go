package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The suffixes each declaration form may end in.
//
// Reading mid-file, the suffix tells you the role at a glance: OrderType is a type alias,
// OrderProperties is a React props interface, OperatorKind is an enum-shaped const. The reader
// learns what a name is without scrolling to where it was declared, which is the whole return on
// spending four characters.
var (
	typeAliasSuffixes = []string{"Type", "Properties", "Interface", "Options"}
	interfaceSuffixes = []string{"Interface", "Properties", "Options"}
)

// kindSuffix is the role suffix of an enum-shaped const, `OperatorKind`, paired with its `OperatorKindType` alias.
const kindSuffix = "Kind"

// kindAliasSuffix ends the alias a kind is paired with, `OperatorKindType`.
const kindAliasSuffix = "Type"

// externalWord says a declaration's spelling is another system's. It goes right before the role word it describes:
// `ShopifyAddressExternalType`, `ShopifyAddressExternalInterface`, `SearchResponseExternalSchema` and
// `HttpMethodExternalKind`.
const externalWord = "External"

// externalRoleWords are the role words External goes right before, so a name ending in one of them and then External,
// `HttpMethodKindExternal`, has the two in the wrong order.
var externalRoleWords = []string{kindSuffix, "Type", "Interface", "Schema"}

// implementationSuffix is the last word a class may not end in. The interface carries the `Interface` suffix so that
// the class implementing it can take the plain name: `OrmDatabase` implements `OrmDatabaseInterface`, and
// `OrmDatabaseImplementation` spends a word saying what the suffix convention already says (#ftpcgxt).
const implementationSuffix = "Implementation"

// The rule's messages, one handle per id, whose wording lives in
// `policy/messages/typescript/consistency-require-type-suffix.json`.
var (
	consistencyRequireTypeSuffixNoTypeAliasSuffixText = policy.MessageOf(
		"nexus/consistency-require-type-suffix",
		"noTypeAliasSuffix",
	)
	consistencyRequireTypeSuffixNoInterfaceSuffixText = policy.MessageOf(
		"nexus/consistency-require-type-suffix",
		"noInterfaceSuffix",
	)
	consistencyRequireTypeSuffixNoConstEnumSuffixText = policy.MessageOf(
		"nexus/consistency-require-type-suffix",
		"noConstEnumSuffix",
	)
	consistencyRequireTypeSuffixNoImplementationSuffixText = policy.MessageOf(
		"nexus/consistency-require-type-suffix",
		"noImplementationSuffix",
	)
	consistencyRequireTypeSuffixExternalAfterRoleWordText = policy.MessageOf(
		"nexus/consistency-require-type-suffix",
		"externalAfterRoleWord",
	)
)

func messageNoTypeAliasSuffix(name string, plainName string) rule.Message {
	return rule.Message{
		Id: "noTypeAliasSuffix",
		Description: consistencyRequireTypeSuffixNoTypeAliasSuffixText.Render(
			map[string]string{"name": name, "plainName": plainName},
		),
	}
}

func messageNoInterfaceSuffix(name string, plainName string) rule.Message {
	return rule.Message{
		Id: "noInterfaceSuffix",
		Description: consistencyRequireTypeSuffixNoInterfaceSuffixText.Render(
			map[string]string{"name": name, "plainName": plainName},
		),
	}
}

func messageNoConstEnumSuffix(name string, plainName string) rule.Message {
	return rule.Message{
		Id: "noConstEnumSuffix",
		Description: consistencyRequireTypeSuffixNoConstEnumSuffixText.Render(
			map[string]string{"name": name, "suggestedName": plainName + kindSuffix},
		),
	}
}

func messageNoImplementationSuffix(name string, plainName string) rule.Message {
	return rule.Message{
		Id: "noImplementationSuffix",
		Description: consistencyRequireTypeSuffixNoImplementationSuffixText.Render(
			map[string]string{"name": name, "plainName": plainName},
		),
	}
}

func messageExternalAfterRoleWord(name string, order externalOrder) rule.Message {
	return rule.Message{
		Id: "externalAfterRoleWord",
		Description: consistencyRequireTypeSuffixExternalAfterRoleWordText.Render(
			map[string]string{
				"name":          name,
				"roleWord":      order.roleWord,
				"suggestedName": order.suggestedName,
			},
		),
	}
}

// ConsistencyRequireTypeSuffix enforces the role-suffix convention on declarations.
//
//	valid:   type OrderType = { id: string }
//	valid:   interface OrderProperties { id: string }
//	valid:   const OperatorKind = { Add: 'Add' } as const
//	valid:   const HttpMethodExternalKind = { GET: 'GET' } as const
//	invalid: type Order = { id: string }
//	invalid: interface Order { id: string }
//	invalid: const Operator = { Add: 'Add' } as const
//	invalid: class OrderImplementation implements OrderInterface {}
//	invalid: const HttpMethodKindExternal = { GET: 'GET' } as const
//
// A kind whose keys and values are another system's spellings puts External right before its `Kind`,
// `HttpMethodExternalKind` with `HttpMethodExternalKindType`, the name nexus/consistency-no-uppercase-initialism reads
// as External (rule.IsExternalKindName). It ends in `Kind`, so this rule passes it, and a const named
// `HttpMethodExternal` is told `HttpMethodExternalKind`, a name both rules accept.
//
// External goes right before the role word it describes, as `ShopifyAddressExternalType`,
// `ShopifyAddressExternalInterface` and `SearchResponseExternalSchema` read, so a type alias, interface, class or
// variable whose name ends in a role word and then External, `HttpMethodKindExternal`, `ShopifyAddressTypeExternal`,
// `ShopifyAddressInterfaceExternal` or `SearchResponseSchemaExternal`, is told the name with the two swapped, and so
// is a kind's paired alias, `HttpMethodKindExternalType` (externalAfterRoleWord). That finding stands in for the
// suffix finding the same name would draw, since the swapped name ends in the role word. The check lives here,
// where every declaration's role suffix is judged, and reads the name: a role word starts a word, so
// `PrototypeExternal` holds none, and `HttpMethodExternal`, External after no role word, is left to the suffix check.
// A name is read past External only for a kind's alias, a type alias reading a constant as a value union,
// `(typeof HttpMethodKindExternal)[keyof typeof HttpMethodKindExternal]` (isKindAlias). Any other name ending in
// ExternalType is an External type whose thing ends in a role word: `BaseRpcCallKindExternalType = 'request'` is
// the wire's spelling of a call's kind, and `NetworkInterfaceExternalType` the External type of a network interface.
//
// Every name it suggests has the `I` that only says interface taken off (withoutInterfacePrefix), since
// nexus/consistency-no-interface-prefix refuses that name: `interface IOrder` is told `OrderInterface`, and
// `const IOperator = { Add: 'Add' } as const` is told `OperatorKind` with its `OperatorKindType`.
//
// No fix. The new name is a judgment about what the value represents, and the rule offers four
// suffixes precisely because it cannot tell which one is right.
//
// The convention has a mirror on the class side: an interface carries `Interface` so that the class
// implementing it takes the plain name, so a class, declared or a named class expression, whose last
// word is `Implementation` is told to drop it (#ftpcgxt). Only the last word, since `ImplementationNotes`
// names notes about an implementation, and only after some other word, since a class named
// `Implementation` alone has no plainer name to take. A type alias or an interface already ends in one of
// the suffixes above, so it cannot end in the word without reporting. `Impl` is an abbreviation, and
// nexus/consistency-no-abbreviated-identifier refuses it through policy/Abbreviations.json.
//
// An interface merging with a library's is left alone: one at a script's top level or inside
// `declare global` that adds members to lib's `ArrayConstructor`, or to @types/node's
// `NodeJS.Process` inside `declare global { namespace NodeJS { ... } }`. Its name is the library's,
// which takes no suffix of ours, and renaming it ends the merge, so the members it adds go missing.
// The checker decides whether it merges (rule.MergesWithLibrary), and only for an interface whose
// name has no suffix, so a tree that follows the convention asks it nothing.
//
// So is a global interface restating one of TypeScript's own lib interfaces ahead of the lib that will
// declare it, as `interface ReadonlySetLike<T> { readonly size: number; ... }` does in a program whose
// lib stops before the collection lib that declares it. Nothing merges yet, but the name is still
// TypeScript's, and a rename would end the merge on the day the program's lib catches up. It has to
// carry a name some bundled lib file declares and declare only members that lib interface names
// (rule.RestatesBundledLibraryInterface), so a program's own global that only shares lib's name, or
// adds a member of its own, still reports.
//
// So is a type, interface or class exported from `declare module 'shop/http' { ... }` when the program
// does not implement that module: a runtime, a host or a package does, and programs import the name from
// it, so the name is the module's API (rule.IsExportOfModuleImplementedElsewhere). A helper the module
// does not export, and an export of a module whose file is the program's own, are still judged. A class
// merging with a library's declaration of its name carries the library's name too.
var ConsistencyRequireTypeSuffix = rule.Rule[rule.NoOptions]{
	Name: "nexus/consistency-require-type-suffix",
	// The checker and the library reads answer one question, whether a name is someone else's: an
	// interface merging with a library's, or an export of a module the program does not implement.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		// judgeName reports name when it puts External after its role word, and otherwise when it breaks its form's
		// suffix convention, which followsSuffix answers. Whether the name is someone else's, which isSomeoneElses
		// answers through the checker, is asked only of a name it would report, so a tree that follows the
		// convention asks it nothing. A kind's paired alias, which isKindAlias says the name is, is read past its
		// alias suffix too.
		judgeName := func(
			name *ast.Node,
			isKindAlias bool,
			followsSuffix bool,
			isSomeoneElses func() bool,
			messageBrokenSuffix func() rule.Message,
		) {
			order, isExternalAfterRole := externalAfterRoleWord(name.Text(), isKindAlias)
			if (followsSuffix && !isExternalAfterRole) || isSomeoneElses() {
				return
			}
			if isExternalAfterRole {
				order.suggestedName = nameToSuffix(name.Parent, order.suggestedName)
				ruleContext.ReportNode(name, messageExternalAfterRoleWord(name.Text(), order))
				return
			}
			ruleContext.ReportNode(name, messageBrokenSuffix())
		}
		judgeClass := func(node *ast.Node) {
			name := node.Name()
			if name == nil {
				return
			}
			judgeName(
				name,
				false,
				name.Text() == implementationSuffix || !strings.HasSuffix(name.Text(), implementationSuffix),
				func() bool { return isNamedElsewhere(ruleContext, node) },
				func() rule.Message {
					return messageNoImplementationSuffix(
						name.Text(),
						nameToSuffix(node, strings.TrimSuffix(name.Text(), implementationSuffix)),
					)
				},
			)
		}
		return rule.Listeners{
			ast.KindClassDeclaration: judgeClass,
			ast.KindClassExpression:  judgeClass,
			ast.KindTypeAliasDeclaration: func(node *ast.Node) {
				name := node.AsTypeAliasDeclaration().Name()
				if name == nil {
					return
				}
				judgeName(
					name,
					isKindAlias(node.Type()),
					hasAnySuffix(name.Text(), typeAliasSuffixes),
					func() bool { return isNamedElsewhere(ruleContext, node) },
					func() rule.Message {
						return messageNoTypeAliasSuffix(name.Text(), nameToSuffix(node, name.Text()))
					},
				)
			},

			ast.KindInterfaceDeclaration: func(node *ast.Node) {
				name := node.AsInterfaceDeclaration().Name()
				if name == nil {
					return
				}
				judgeName(
					name,
					false,
					hasAnySuffix(name.Text(), interfaceSuffixes),
					func() bool { return isNamedElsewhere(ruleContext, node) },
					func() rule.Message {
						return messageNoInterfaceSuffix(name.Text(), nameToSuffix(node, name.Text()))
					},
				)
			},

			ast.KindVariableDeclaration: func(node *ast.Node) {
				declaration := node.AsVariableDeclaration()
				if declaration == nil || declaration.Name() == nil {
					return
				}
				name := declaration.Name()
				if name.Kind != ast.KindIdentifier {
					return
				}
				// No variable's name is someone else's here: a module implemented elsewhere exports a variable
				// through its statement, which rule.IsExportOfModuleImplementedElsewhere answers false for.
				judgeName(
					name,
					false,
					!isConstEnumShape(declaration.Initializer) || strings.HasSuffix(name.Text(), kindSuffix),
					func() bool { return false },
					func() rule.Message {
						return messageNoConstEnumSuffix(name.Text(), nameToSuffix(node, name.Text()))
					},
				)
			},
		}
	},
}

// isNamedElsewhere is whether declaration, an interface, type alias, class or enum, has a name someone else gave: it
// merges with a library's declaration, restates one of TypeScript's own lib interfaces, or is an export of a module the
// program does not implement.
func isNamedElsewhere(ruleContext rule.Context, declaration *ast.Node) bool {
	return isNamedByAnotherModule(ruleContext, declaration) ||
		declaration.Kind == ast.KindInterfaceDeclaration && rule.RestatesBundledLibraryInterface(declaration)
}

// isNamedByAnotherModule is whether declaration merges with a library's, or is an export of a module the program does
// not implement. A type alias merges with nothing.
func isNamedByAnotherModule(ruleContext rule.Context, declaration *ast.Node) bool {
	return declaration.Kind != ast.KindTypeAliasDeclaration && rule.MergesWithLibrary(ruleContext, declaration) ||
		rule.IsExportOfModuleImplementedElsewhere(ruleContext, declaration)
}

// nameToSuffix is the name of declaration a suggestion builds on: name with the interface prefix off
// (withoutInterfacePrefix), or name itself when it has none.
func nameToSuffix(declaration *ast.Node, name string) string {
	if plainName, hasPrefix := withoutInterfacePrefix(declaration, name); hasPrefix {
		return plainName.text
	}
	return name
}

// nameWithTypeSuffix is the name this rule would ask of declaration, an interface, type alias, class or enum, were it
// named name: name itself when it follows the convention, and otherwise the first name the rule's message gives. It is
// for nexus/consistency-no-interface-prefix, so the name that rule asks for is one this rule accepts.
func nameWithTypeSuffix(declaration *ast.Node, name string) string {
	if declaration.Kind == ast.KindEnumDeclaration {
		return name
	}
	isAlias := declaration.Kind == ast.KindTypeAliasDeclaration
	if order, isExternalAfterRole := externalAfterRoleWord(
		name,
		isAlias && isKindAlias(declaration.Type()),
	); isExternalAfterRole {
		return order.suggestedName
	}
	switch {
	case isAlias && !hasAnySuffix(name, typeAliasSuffixes):
		return name + "Type"
	case declaration.Kind == ast.KindInterfaceDeclaration && !hasAnySuffix(name, interfaceSuffixes):
		return name + "Interface"
	case ast.IsClassLike(declaration) && name != implementationSuffix:
		return strings.TrimSuffix(name, implementationSuffix)
	}
	return name
}

// externalOrder is what a name that puts External after its role word is told: the role word, and the name with
// External moved right before it.
type externalOrder struct {
	roleWord      string
	suggestedName string
}

// externalAfterRoleWord reads a name that ends in one of externalRoleWords and then External, `HttpMethodKindExternal`
// or `SearchResponseSchemaExternal`, or, when isKindAlias, a kind's paired alias so spelled,
// `HttpMethodKindExternalType`, and gives the role word and the name with External right before it,
// `HttpMethodExternalKind`. Any other name answers false: External after no role word, `HttpMethodExternal`, External
// in its place, `ShopifyAddressExternalType`, and a look-alike, `HttpMethodKindExternalish`. A role word is matched
// with its capital, so it always starts a word, and a role word alone before External, `KindExternal`, is told
// `ExternalKind`.
func externalAfterRoleWord(name string, isKindAlias bool) (externalOrder, bool) {
	stem, aliasSuffix := name, ""
	if isKindAlias && strings.HasSuffix(name, kindSuffix+externalWord+kindAliasSuffix) {
		stem, aliasSuffix = strings.TrimSuffix(name, kindAliasSuffix), kindAliasSuffix
	}
	roleName, isExternal := strings.CutSuffix(stem, externalWord)
	if !isExternal {
		return externalOrder{}, false
	}
	for _, roleWord := range externalRoleWords {
		if thing, isRole := strings.CutSuffix(roleName, roleWord); isRole {
			return externalOrder{roleWord: roleWord, suggestedName: thing + externalWord + roleWord + aliasSuffix}, true
		}
	}
	return externalOrder{}, false
}

// isKindAlias reports whether typeNode, a type alias's type, reads one constant as a value union,
// `(typeof HttpMethodKind)[keyof typeof HttpMethodKind]`, the alias a kind is paired with. It reads the names'
// spelling alone, as the alias's own name is read, so it asks the checker nothing.
func isKindAlias(typeNode *ast.Node) bool {
	if typeNode == nil {
		return false
	}
	access := ast.SkipTypeParentheses(typeNode)
	if access.Kind != ast.KindIndexedAccessType {
		return false
	}
	objectName, keyedName := valueUnionReadNames(access)
	return objectName != nil && objectName.Text() == keyedName.Text()
}

// hasAnySuffix reports whether a name ends in any of the allowed suffixes.
func hasAnySuffix(name string, suffixes []string) bool {
	for _, suffix := range suffixes {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

// isConstEnumShape detects an object literal wrapped in `as const` whose every property is
// `KeyName: 'KeyName'`, with key and string value matching exactly.
//
// That signature is a discriminated value set where the runtime form is the type form, which is
// what the Kind convention applies to. The key-equals-value check is what makes the detector
// discriminate rather than merely detect: a lookup table (a CSS class map, an id-by-name
// dictionary, a wire-name translation) is structurally `{ key: 'unrelated string' } as const` too,
// but its keys are labels and its values are unrelated data, so it fails the check cleanly.
// A computed key like `[OtherKind.X]: 'something'` fails it too, which is correct: that is a typed
// map over an existing kind rather than a new kind.
func isConstEnumShape(initializer *ast.Node) bool {
	if initializer == nil || initializer.Kind != ast.KindAsExpression {
		return false
	}

	asExpression := initializer.AsAsExpression()
	if asExpression == nil || asExpression.Type == nil {
		return false
	}
	if asExpression.Type.Kind != ast.KindTypeReference {
		return false
	}
	typeName := asExpression.Type.AsTypeReferenceNode().TypeName
	if typeName == nil || typeName.Kind != ast.KindIdentifier || typeName.Text() != "const" {
		return false
	}

	if asExpression.Expression == nil || asExpression.Expression.Kind != ast.KindObjectLiteralExpression {
		return false
	}
	objectLiteral := asExpression.Expression.AsObjectLiteralExpression()
	if objectLiteral == nil || objectLiteral.Properties == nil || len(objectLiteral.Properties.Nodes) == 0 {
		return false
	}

	// Every property has to match. One lookup-table entry is enough to say this is not an enum,
	// which is the conservative direction: a missed enum costs a naming nudge, while a flagged
	// lookup table asks for a rename that would be wrong.
	for _, property := range objectLiteral.Properties.Nodes {
		if property.Kind != ast.KindPropertyAssignment {
			return false
		}
		assignment := property.AsPropertyAssignment()
		if assignment == nil {
			return false
		}

		key := assignment.Name()
		if key == nil || key.Kind != ast.KindIdentifier {
			return false
		}
		value := assignment.Initializer
		if value == nil || value.Kind != ast.KindStringLiteral {
			return false
		}
		if key.Text() != value.Text() {
			return false
		}
	}
	return true
}
