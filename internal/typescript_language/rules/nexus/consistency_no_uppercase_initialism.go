package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text_rules/word_casing"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/consistency-no-uppercase-initialism.json`, shared with
// cohere-go's twin.
var (
	uppercaseInitialismText = policy.MessageOf(
		"nexus/consistency-no-uppercase-initialism",
		"uppercaseInitialism",
	)
	uppercaseInitialismUnspelledText = policy.MessageOf(
		"nexus/consistency-no-uppercase-initialism",
		"uppercaseInitialismUnspelled",
	)
	uppercaseInitialismTakenText = policy.MessageOf(
		"nexus/consistency-no-uppercase-initialism",
		"uppercaseInitialismTaken",
	)
	uppercaseInitialismGivenUpText = policy.MessageOf(
		"nexus/consistency-no-uppercase-initialism",
		"uppercaseInitialismGivenUp",
	)
	uppercaseInitialismGlobalText = policy.MessageOf(
		"nexus/consistency-no-uppercase-initialism",
		"uppercaseInitialismGlobal",
	)
	uppercaseInitialismFileNameText = policy.MessageOf(
		"nexus/consistency-no-uppercase-initialism",
		"uppercaseInitialismFileName",
	)
	uppercaseInitialismFileNameUnspelledText = policy.MessageOf(
		"nexus/consistency-no-uppercase-initialism",
		"uppercaseInitialismFileNameUnspelled",
	)
)

// jsonSerializationMethod is the method JSON.stringify calls by name on the value it is handed, so its spelling is the
// language's.
const jsonSerializationMethod = "toJSON"

// ConsistencyNoUppercaseInitialism spells every word of a name with one capital, an initialism included: `userId`,
// `parseUrl`, `JsonEncoder`, `Sqlite`, `IOs`, `IpV4` (the ruling on #npb05mq). It is cohere-go's
// consistency-no-uppercase-initialism for TypeScript, reading the same judgment, internal/text_rules/word_casing,
// so a name is reported exactly where word casing changes it, and the name word casing gives is the one suggested.
//
//	valid:   const userId = 1; class JsonEncoder {}; type IOsDevice = {}; class XOAuth1Credentials {}
//	invalid: const userID = 1             (userId)
//	invalid: class XMLHttpRequest {}      (XmlHttpRequest)
//	invalid: function parseURL() {}       (parseUrl)
//	invalid: GraphQLClient.ts             (GraphQlClient.ts)
//
// Judged where a name is declared, once across merged declarations: a parameter, a variable at any scope, a
// destructured name the author chose, a rest element's among them, a function, a class, an interface, a type alias,
// an enum and its members, a type parameter, a namespace, a method, an accessor or a property of a class, an interface
// or a type literal, a parameter property, an import's local name where the file chooses it (`import { X as Y }`,
// `import * as Y`, a default import), and a file's stem, the part of its name before the first dot.
//
// A kind's keys and string values are judged too (#g8ykam8). A kind is an exported constant whose initializer is an
// object literal asserted `as const`, which its own file reads as a value union, `(typeof Kind)[keyof typeof Kind]`:
// that read makes its values the names a type holds, so `{ UPS: 'UPS' }` is told Ups at the key and at the value. The
// read is the program fact that tells a kind from a table of strings, a flag's settings or a map of class names,
// which are `as const` objects of string values too. A key or value is judged where it has a name's shape, a letter
// and then letters and digits, and a screaming word among them, `UPS` or `TRANSIT`, since no other rule reads a
// kind's members. A kind named `...External`, read as a value union in an External type, or typed by one in its
// annotation or a `satisfies` mirrors an outside system's values and is left.
//
// An Api's keys are judged as well, those of the object handed to Nexus's `Api.fromEntity` or `Api.group` (#2j6jhf3),
// since a function's name and address are worked out from them: `ReadURL` is told ReadUrl and `CANCEL` Cancel.
//
// Not judged yet:
//   - a string literal type's value, `'GET' | 'POST'`: most such values are someone else's spelling on the wire, an
//     HTTP method or a provider's status, and judging them waits on deciding how an outside value reaches the project's
//     spelling at the edge;
//   - any other object literal's keys, which are wire keys in TypeScript, as
//     nexus/consistency-require-identifier-casing leaves them;
//   - a kind's key or value in screaming snake case, `NOT_FOUND`, whose words word casing does not spell.
//
// Left alone, as the other naming rules leave them:
//   - an ambient declaration, which describes something under the spelling its owner chose;
//   - a member of a type named `...ExternalType`, `...ExternalInterface` or `...ExternalKindType`, at any depth
//     (rule.IsInExternalContractType), whose spelling someone outside the project decides; the type's own name and a
//     parameter of its methods are the project's, as nexus/consistency-require-identifier-casing reads them;
//   - a member a base or an implemented type declares, an `override` included, which is judged at the base, or at a
//     dependency or an External type, which fixes its spelling;
//   - an interface merged into one a dependency declares, and its members (rule.IsDeclaredByAContract);
//   - a decorated member, whose decorator is handed its name;
//   - `toJSON`, which JSON.stringify calls by name;
//   - an import that keeps the imported name, which is the module's spelling, and a shorthand destructured name,
//     which is the property's;
//   - a screaming snake case name, `MAX_RETRY_COUNT`, and a screaming word, `PORT` or `IMAGEURL`, a name in capitals
//     that listed initialisms can't spell whole (word_casing.IsScreamingWord), which
//     nexus/consistency-no-screaming-snake-case judges, while `JSON`, `DB` and `APIURL` spell initialisms; a
//     route's `GET` and `POST`, the only exports Next.js reads by name in capitals, are screaming words too;
//   - a file name a framework or a tool chooses, and a locale's translation table, `zh-TW.ts`, as
//     nexus/consistency-require-pascal-case-file-name leaves them, and every file name when no project root is known.
//
// A type's name that opens with an `I` that only says interface is told a name without it, `IAPIResponse` ApiResponse,
// and so is the file named for it, since nexus/consistency-no-interface-prefix refuses the name with it on
// (withoutInterfacePrefix).
//
// Where the name's words split is a guess, `ABCart` reading Cart or art, the finding names no spelling
// (word_casing.SuggestedName). Otherwise a parameter, a local and a function nothing outside the file can name are
// renamed by the fix, at the declaration and every reference, as nexus/consistency-require-identifier-casing renames
// them, and never where the new name is taken. A method, a property, a type, an import, a file and anything exported
// are reported without one, since their references cross files.
var ConsistencyNoUppercaseInitialism = rule.Rule[ProjectRootOptions]{
	Name:             "nexus/consistency-no-uppercase-initialism",
	NeedsTypeChecker: true,
	// Whether a contract's declaration is a package's (rule.IsDeclaredByAContract), and whether a name to suggest is a
	// global's (useOfName), are the program's answers.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	TypeReach:    rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, options rule.Given[ProjectRootOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}
		judgeMember := func(node *ast.Node) { judgeUppercaseInitialismMember(ruleContext, node) }
		judgeType := func(node *ast.Node) { judgeUppercaseInitialismType(ruleContext, node) }
		judgeNamed := func(node *ast.Node) {
			if !isAmbientDeclaration(node) {
				judgeUppercaseInitialismName(ruleContext, node.Name(), false)
			}
		}
		kindReads := &uppercaseInitialismKindReads{readAsExternal: map[*ast.Node]bool{}}
		return rule.Listeners{
			ast.KindSourceFile: func(node *ast.Node) { judgeUppercaseInitialismFileName(ruleContext, options) },
			ast.KindIndexedAccessType: func(node *ast.Node) {
				noteUppercaseInitialismKindRead(ruleContext, node, kindReads)
			},
			ast.KindEndOfFile: func(node *ast.Node) { judgeUppercaseInitialismKinds(ruleContext, kindReads) },
			ast.KindCallExpression: func(node *ast.Node) {
				judgeUppercaseInitialismApiKeys(ruleContext, ruleContext.Program, node)
			},
			ast.KindParameter: func(node *ast.Node) {
				judgeUppercaseInitialismParameter(ruleContext, node)
			},
			ast.KindVariableDeclaration: func(node *ast.Node) {
				judgeUppercaseInitialismVariable(ruleContext, node)
			},
			ast.KindBindingElement: func(node *ast.Node) {
				judgeUppercaseInitialismBindingElement(ruleContext, node)
			},
			ast.KindFunctionDeclaration:  func(node *ast.Node) { judgeUppercaseInitialismFunction(ruleContext, node) },
			ast.KindMethodDeclaration:    judgeMember,
			ast.KindMethodSignature:      judgeMember,
			ast.KindPropertyDeclaration:  judgeMember,
			ast.KindPropertySignature:    judgeMember,
			ast.KindGetAccessor:          judgeMember,
			ast.KindSetAccessor:          judgeMember,
			ast.KindClassDeclaration:     judgeType,
			ast.KindClassExpression:      judgeType,
			ast.KindInterfaceDeclaration: judgeType,
			ast.KindTypeAliasDeclaration: judgeType,
			ast.KindEnumDeclaration:      judgeType,
			ast.KindEnumMember:           judgeNamed,
			ast.KindTypeParameter:        judgeNamed,
			ast.KindModuleDeclaration:    judgeNamed,
			ast.KindNamespaceImport:      judgeNamed,
			ast.KindImportClause:         judgeNamed,
			ast.KindImportSpecifier: func(node *ast.Node) {
				// Without `as`, the local name is the module's export, spelled where it is declared.
				if node.AsImportSpecifier().PropertyName != nil {
					judgeUppercaseInitialismName(ruleContext, node.Name(), false)
				}
			},
		}
	},
}

// judgeUppercaseInitialismName reports name when word casing changes it, with the name it suggests where that is
// certain, and the rename where fixable allows one and the new name is free in the file. A name the shapes above did
// not hand in, a computed or string name, has no spelling of its own to judge.
func judgeUppercaseInitialismName(ruleContext rule.Context, name *ast.Node, fixable bool) {
	if name == nil || (name.Kind != ast.KindIdentifier && name.Kind != ast.KindPrivateIdentifier) {
		return
	}
	text := strings.TrimPrefix(name.Text(), "#")
	suggestion, isCertain := word_casing.SuggestedName(text)
	if suggestion == text || isScreamingSnakeCase(text) || word_casing.IsScreamingWord(text) {
		return
	}
	if !isCertain {
		ruleContext.ReportNode(name, uppercaseInitialismMessage(uppercaseInitialismUnspelledText, text, ""))
		return
	}
	message := uppercaseInitialismMessage(uppercaseInitialismText, text, suggestion)
	if fixable && name.Kind == ast.KindIdentifier {
		if fix, isSafe := fileLocalRenameFix(ruleContext, name, suggestion); isSafe {
			ruleContext.ReportNodeWithFixes(name, message, fix)
			return
		}
	}
	ruleContext.ReportNode(name, message)
}

// uppercaseInitialismMessage renders one of the rule's messages for a name and, where the message names one, the
// spelling it suggests.
func uppercaseInitialismMessage(text policy.MessageHandle, name string, suggestion string) rule.Message {
	values := map[string]string{"name": name}
	if suggestion != "" {
		values["suggestedName"] = suggestion
	}
	return rule.Message{Id: text.Id, Description: text.Render(values)}
}

// judgeUppercaseInitialismFileName judges the file's stem, when the run's project root is known and the file's name is
// the project's own to choose (pascalCaseFileNameJudged). The finding sits at the file's start, with no rename, since
// a file's name is a path every importer spells.
func judgeUppercaseInitialismFileName(ruleContext rule.Context, options rule.Given[ProjectRootOptions]) {
	settings, configured := options.Read()
	if !configured {
		return
	}
	fileName, generated, judged := pascalCaseFileNameJudged(
		settings.ProjectRoot,
		ruleContext.SourceFile.FileName().AsString(),
	)
	if !judged || generated {
		// A generated file's stem is its generator's.
		return
	}
	stem, rest, _ := strings.Cut(fileName, ".")
	suggestion, isCertain := word_casing.SuggestedName(stem)
	if suggestion == stem || isScreamingSnakeCase(stem) || word_casing.IsScreamingWord(stem) {
		return
	}
	if plainName, hasPrefix := withoutInterfacePrefix(ruleContext.SourceFile.AsNode(), stem); hasPrefix {
		// The file is named for the type in it, whose name takes no interface prefix.
		suggestion, isCertain = plainName.text, plainName.isCertain
	}
	start := ruleContext.SourceFile.AsNode().Loc
	if !isCertain {
		ruleContext.ReportRange(
			start.WithEnd(start.Pos()),
			uppercaseInitialismMessage(uppercaseInitialismFileNameUnspelledText, fileName, ""),
		)
		return
	}
	ruleContext.ReportRange(
		start.WithEnd(start.Pos()),
		uppercaseInitialismMessage(uppercaseInitialismFileNameText, fileName, suggestion+"."+rest),
	)
}

// judgeUppercaseInitialismParameter judges a parameter bound to a plain name. A destructured one is judged at its
// elements. A parameter property is a class property, judged here and renamed by no fix, since its name is a member's.
func judgeUppercaseInitialismParameter(ruleContext rule.Context, node *ast.Node) {
	name := node.Name()
	if name == nil || name.Kind != ast.KindIdentifier || name.Text() == "this" || isAmbientDeclaration(node) {
		return
	}
	judgeUppercaseInitialismName(ruleContext, name, !ast.IsParameterPropertyDeclaration(node, node.Parent))
}

// judgeUppercaseInitialismVariable judges a variable bound to a plain name, at any scope, a catch clause's binding
// included. An exported one keeps its spelling for its importers, so no fix renames it.
func judgeUppercaseInitialismVariable(ruleContext rule.Context, node *ast.Node) {
	name := node.Name()
	if name == nil || name.Kind != ast.KindIdentifier || isAmbientDeclaration(node) {
		return
	}
	list := node.Parent
	if list == nil || list.Kind != ast.KindVariableDeclarationList {
		judgeUppercaseInitialismName(ruleContext, name, true)
		return
	}
	judgeUppercaseInitialismName(ruleContext, name, len(exportedNamesOf(ruleContext, list.Parent, name)) == 0)
}

// judgeUppercaseInitialismBindingElement judges a destructured name the author chose: an array element, an object
// element renamed with `key: name`, or a rest element `...name`. A shorthand `{ userID }` takes the property's
// spelling.
func judgeUppercaseInitialismBindingElement(ruleContext rule.Context, node *ast.Node) {
	element := node.AsBindingElement()
	name := element.Name()
	// A nested pattern is judged at its own elements, and an element with no name binds nothing.
	if name == nil || name.Kind != ast.KindIdentifier ||
		(node.Parent.Kind == ast.KindObjectBindingPattern && element.PropertyName == nil &&
			element.DotDotDotToken == nil) {
		return
	}
	root := node
	for root != nil && (root.Kind == ast.KindBindingElement || root.Kind == ast.KindObjectBindingPattern ||
		root.Kind == ast.KindArrayBindingPattern) {
		root = root.Parent
	}
	if root == nil || isAmbientDeclaration(root) {
		return
	}
	fixable := true
	if root.Kind == ast.KindVariableDeclaration && root.Parent != nil &&
		root.Parent.Kind == ast.KindVariableDeclarationList {
		fixable = len(exportedNamesOf(ruleContext, root.Parent.Parent, name)) == 0
	}
	judgeUppercaseInitialismName(ruleContext, name, fixable)
}

// judgeUppercaseInitialismFunction judges a function declaration's name, once across its overloads.
func judgeUppercaseInitialismFunction(ruleContext rule.Context, node *ast.Node) {
	name := node.Name()
	if name == nil || name.Kind != ast.KindIdentifier || isAmbientDeclaration(node) ||
		!isFirstDeclaration(ruleContext, name, node) {
		return
	}
	judgeUppercaseInitialismName(ruleContext, name, len(exportedNamesOf(ruleContext, node, name)) == 0)
}

// judgeUppercaseInitialismMember judges a method, an accessor or a property of a class, an interface or a type
// literal. An object literal's members are its keys, which are not judged.
func judgeUppercaseInitialismMember(ruleContext rule.Context, node *ast.Node) {
	name := node.Name()
	owner := node.Parent
	if name == nil || owner == nil {
		return
	}
	switch owner.Kind {
	case ast.KindClassDeclaration, ast.KindClassExpression, ast.KindInterfaceDeclaration, ast.KindTypeLiteral:
	default:
		return
	}
	if name.Kind != ast.KindIdentifier && name.Kind != ast.KindPrivateIdentifier {
		return
	}
	if isAmbientDeclaration(node) || ast.HasDecorators(node) || name.Text() == jsonSerializationMethod ||
		rule.IsInExternalContractType(node) || !isFirstDeclaration(ruleContext, name, node) {
		return
	}
	// An override, written with the keyword or without it, is a member the base declares.
	if name.Kind == ast.KindIdentifier && owner.Kind != ast.KindTypeLiteral &&
		heritageDeclaresMember(ruleContext, owner, name.Text(), ast.IsStatic(node)) {
		return
	}
	if owner.Kind == ast.KindInterfaceDeclaration && ruleContext.TypeChecker != nil &&
		rule.IsDeclaredByAContract(ruleContext.Program, ruleContext.TypeChecker.GetSymbolAtLocation(owner.Name())) {
		return
	}
	judgeUppercaseInitialismName(ruleContext, name, false)
}

// judgeUppercaseInitialismType judges a class, interface, type alias or enum name, once across declarations that
// merge. An interface merged into one a dependency declares keeps the dependency's spelling.
func judgeUppercaseInitialismType(ruleContext rule.Context, node *ast.Node) {
	name := node.Name()
	if name == nil || name.Kind != ast.KindIdentifier || isAmbientDeclaration(node) ||
		!isFirstDeclaration(ruleContext, name, node) {
		return
	}
	if ruleContext.TypeChecker != nil &&
		rule.IsDeclaredByAContract(ruleContext.Program, ruleContext.TypeChecker.GetSymbolAtLocation(name)) {
		return
	}
	plainName, hasPrefix := withoutInterfacePrefix(node, name.Text())
	if !hasPrefix {
		judgeUppercaseInitialismName(ruleContext, name, false)
		return
	}
	judgeUppercaseInitialismPrefixedType(ruleContext, node, plainName)
}

// judgeUppercaseInitialismPrefixedType judges a type's name that opens with the interface prefix, `IAPIResponse`. The
// name it suggests has the prefix off, `ApiResponse`, since nexus/consistency-no-interface-prefix refuses the name with
// it on. Where the file or a global has that name already it asks for another, or for what has it to be renamed first,
// as that rule does.
func judgeUppercaseInitialismPrefixedType(ruleContext rule.Context, node *ast.Node, plainName plainTypeName) {
	name := node.Name()
	if word_casing.WordCased(name.Text()) == name.Text() || word_casing.IsScreamingWord(name.Text()) {
		return
	}
	if !plainName.isCertain {
		ruleContext.ReportNode(name, uppercaseInitialismMessage(uppercaseInitialismUnspelledText, name.Text(), ""))
		return
	}
	text := uppercaseInitialismText
	use, newName := useOfName(ruleContext, ruleContext.Program, node, plainName.text)
	switch use {
	case nameInFile:
		text = uppercaseInitialismTakenText
	case nameGivenUp:
		ruleContext.ReportNode(name, rule.Message{
			Id: uppercaseInitialismGivenUpText.Id,
			Description: uppercaseInitialismGivenUpText.Render(map[string]string{
				"name": name.Text(), "suggestedName": plainName.text, "newName": newName,
			}),
		})
		return
	case nameOfGlobal:
		text = uppercaseInitialismGlobalText
	case nameFree:
	}
	ruleContext.ReportNode(name, uppercaseInitialismMessage(text, name.Text(), plainName.text))
}
