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

// implementationSuffix is the last word a class may not end in. The interface carries the `Interface` suffix so that
// the class implementing it can take the plain name: `OrmDatabase` implements `OrmDatabaseInterface`, and
// `OrmDatabaseImplementation` spends a word saying what the suffix convention already says (#ftpcgxt).
const implementationSuffix = "Implementation"

// The rule's messages, one handle per id, whose wording lives in
// `policy/messages/consistency-require-type-suffix.json`.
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
)

func messageNoTypeAliasSuffix(name string) rule.Message {
	return rule.Message{
		Id:          "noTypeAliasSuffix",
		Description: consistencyRequireTypeSuffixNoTypeAliasSuffixText.Render(map[string]string{"name": name}),
	}
}

func messageNoInterfaceSuffix(name string) rule.Message {
	return rule.Message{
		Id:          "noInterfaceSuffix",
		Description: consistencyRequireTypeSuffixNoInterfaceSuffixText.Render(map[string]string{"name": name}),
	}
}

func messageNoConstEnumSuffix(name string, suggestedName string) rule.Message {
	return rule.Message{
		Id: "noConstEnumSuffix",
		Description: consistencyRequireTypeSuffixNoConstEnumSuffixText.Render(
			map[string]string{"name": name, "suggestedName": suggestedName},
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

// ConsistencyRequireTypeSuffix enforces the role-suffix convention on declarations.
//
//	valid:   type OrderType = { id: string }
//	valid:   interface OrderProperties { id: string }
//	valid:   const OperatorKind = { Add: 'Add' } as const
//	valid:   const HttpMethodKindExternal = { GET: 'GET' } as const
//	invalid: type Order = { id: string }
//	invalid: interface Order { id: string }
//	invalid: const Operator = { Add: 'Add' } as const
//	invalid: class OrderImplementation implements OrderInterface {}
//
// A kind whose keys and values are another system's spellings ends in `External` after its `Kind`,
// `HttpMethodKindExternal` with `HttpMethodKindExternalType`, the name nexus/consistency-no-uppercase-initialism asks
// for. That rule owns the ending and this one the role suffix before it, and both read the ending through
// rule.IsExternalKindName, so a const named `HttpMethodExternal` is told `HttpMethodKindExternal`, never a name the
// other rule refuses.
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
		judgeClass := func(node *ast.Node) {
			name := node.Name()
			if name == nil || name.Text() == implementationSuffix ||
				!strings.HasSuffix(name.Text(), implementationSuffix) ||
				rule.MergesWithLibrary(ruleContext, node) ||
				rule.IsExportOfModuleImplementedElsewhere(ruleContext, node) {
				return
			}
			ruleContext.ReportNode(name, messageNoImplementationSuffix(
				name.Text(),
				strings.TrimSuffix(name.Text(), implementationSuffix),
			))
		}
		return rule.Listeners{
			ast.KindClassDeclaration: judgeClass,
			ast.KindClassExpression:  judgeClass,
			ast.KindTypeAliasDeclaration: func(node *ast.Node) {
				name := node.AsTypeAliasDeclaration().Name()
				if name == nil || hasAnySuffix(name.Text(), typeAliasSuffixes) ||
					rule.IsExportOfModuleImplementedElsewhere(ruleContext, node) {
					return
				}
				ruleContext.ReportNode(name, messageNoTypeAliasSuffix(name.Text()))
			},

			ast.KindInterfaceDeclaration: func(node *ast.Node) {
				name := node.AsInterfaceDeclaration().Name()
				if name == nil || hasAnySuffix(name.Text(), interfaceSuffixes) ||
					rule.MergesWithLibrary(ruleContext, node) ||
					rule.RestatesBundledLibraryInterface(node) ||
					rule.IsExportOfModuleImplementedElsewhere(ruleContext, node) {
					return
				}
				ruleContext.ReportNode(name, messageNoInterfaceSuffix(name.Text()))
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
				if !isConstEnumShape(declaration.Initializer) {
					return
				}
				if isKindName(name.Text()) {
					return
				}
				ruleContext.ReportNode(name, messageNoConstEnumSuffix(name.Text(), suggestedKindName(name.Text())))
			},
		}
	},
}

// isKindName reports whether name ends in the role suffix of an enum-shaped const, `OperatorKind`, or in it and then
// the External ending, `HttpMethodKindExternal` (rule.IsExternalKindName). The role suffix is this rule's, and the
// ending is nexus/consistency-no-uppercase-initialism's, which leaves the keys and values of a kind so named as
// another system's spellings. Reading `Kind` before the ending is what lets one name satisfy both rules.
func isKindName(name string) bool {
	roleName := name
	if rule.IsExternalKindName(name) {
		roleName = strings.TrimSuffix(name, rule.ExternalKindSuffix)
	}
	return strings.HasSuffix(roleName, kindSuffix)
}

// suggestedKindName is the name an enum-shaped const is told to take: `Kind` appended, or put before an External
// ending, so `HttpMethodExternal` keeps the ending the initialism rule reads and becomes `HttpMethodKindExternal`.
func suggestedKindName(name string) string {
	if rule.IsExternalKindName(name) {
		return strings.TrimSuffix(name, rule.ExternalKindSuffix) + kindSuffix + rule.ExternalKindSuffix
	}
	return name + kindSuffix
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
