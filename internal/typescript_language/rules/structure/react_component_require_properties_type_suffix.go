package structure

import (
	"crypto/sha256"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/module"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/react"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// messageUseComponentPropertyTypeSuffixText is the rule's `useComponentPropertyTypeSuffix` message,
// whose wording lives in `policy/messages/typescript/react-component-require-properties-type-suffix.json`.
var messageUseComponentPropertyTypeSuffixText = policy.MessageOf(
	"structure/react-component-require-properties-type-suffix",
	"useComponentPropertyTypeSuffix",
)

// messageUseComponentPropertyTypeSuffix is the finding, rendered when it is reported so the text
// comes from the current catalog.
func messageUseComponentPropertyTypeSuffix() rule.Message {
	return rule.Message{
		Id:          messageUseComponentPropertyTypeSuffixText.Id,
		Description: messageUseComponentPropertyTypeSuffixText.Render(nil),
	}
}

// messageUseInterfaceSuffixText is the rule's `useInterfaceSuffix` message, whose wording lives in
// `policy/messages/typescript/react-component-require-properties-type-suffix.json`.
var messageUseInterfaceSuffixText = policy.MessageOf(
	"structure/react-component-require-properties-type-suffix",
	"useInterfaceSuffix",
)

// messageUseInterfaceSuffix is the finding, rendered when it is reported so the text comes from the
// current catalog.
func messageUseInterfaceSuffix() rule.Message {
	return rule.Message{Id: messageUseInterfaceSuffixText.Id, Description: messageUseInterfaceSuffixText.Render(nil)}
}

// messageUseTypeAliasSuffixText is the rule's `useTypeAliasSuffix` message, whose wording lives in
// `policy/messages/typescript/react-component-require-properties-type-suffix.json`.
var messageUseTypeAliasSuffixText = policy.MessageOf(
	"structure/react-component-require-properties-type-suffix",
	"useTypeAliasSuffix",
)

// messageUseTypeAliasSuffix is the finding, rendered when it is reported so the text comes from the
// current catalog.
func messageUseTypeAliasSuffix() rule.Message {
	return rule.Message{Id: messageUseTypeAliasSuffixText.Id, Description: messageUseTypeAliasSuffixText.Render(nil)}
}

// schemaOutputModule is the module nexus declares the type a schema produces in, as every file imports it, and
// schemaOutputTypeName the name it exports that type under.
const (
	schemaOutputModule   = "@nexus/source/schema/SchemaInterface"
	schemaOutputTypeName = "SchemaOutputType"
)

// ReactComponentRequirePropertiesTypeSuffix flags a component property type not named `*Properties`.
//
//	valid:   function Button(properties: ButtonProperties) { ... }
//	invalid: function Button(properties: ButtonProps) { ... }
//	invalid: interface ButtonInterface {} function Button(properties: ButtonInterface) { ... }
//
// Three message ids, and they are three sites rather than three defects. One wrong name produces a
// finding at the parameter and another at the declaration, because a reader fixing this has to
// touch both and seeing only one would leave the rename half done.
//
// The declaration findings depend on a set the parameter visitor fills, so declaration order
// decides: an interface declared after the component that uses it is reported, one declared before
// is not seen yet when its own visitor runs. That is the original's behavior and it is reproduced
// rather than corrected, since the alternative walks the file twice for a finding whose use site is
// already reported.
//
// The rename is derived rather than appended blindly. `ButtonProps` becomes `ButtonProperties` and
// `ButtonInterface` becomes `ButtonProperties`, because appending would produce `ButtonPropsProperties`,
// which nobody wants and which the author would have to fix by hand anyway. See propertiesTypeNameFor.
//
// The fix is a rename, and a rename that misses one reference writes a program that does not compile.
// That parses, so the fix pass has nothing to refuse, and a fix that writes broken code is worse than
// none (#m0b6r0g: renaming only the parameter and the declaration left one project's `--fix` with over a
// hundred type errors). So the fix is offered only where the rename is provably whole inside this file: the
// type is an interface or type alias declared here and only here, nothing outside the file can see it, and
// its new name appears nowhere in the file. Then every reference to it, found by asking the checker which
// symbol each same-named identifier is, is renamed with its declaration as one merged fix. Anywhere else
// the finding stands with no fix, and the author renames through an editor, which sees every file. See
// wholeRenameFix.
//
// Several findings can name one type, at each component's parameter and at its declaration, and each
// would carry the same rename. Only the first finding for a type carries it: two copies of one fix
// overlap, so the fix pass would refuse one of them every run and report the refusal.
//
// A type a dependency declares keeps its own name (#kk5kk04). Next's `PageProps<'/x'>` and
// `LayoutProps<'/x'>` are globals from a generated declaration file, and React's `ComponentProps` comes
// from a package: they carry the framework's spelling, and renaming one at the parameter wrote
// `PageProperties<'/x'>`, a name nothing declares, so the fix broke type checking. Ownership is decided
// by where the type is declared rather than how it is spelled, which takes the checker. Without one the
// rule cannot establish ownership and leaves the name alone.
//
// A schema's value type is nexus/consistency-require-schema-name's to name, and it ends in `Type`
// (#yqz2era): `WelcomeEmailType = SchemaOutputType<typeof WelcomeEmailSchema>`, which a component in
// its own file or any other takes as its properties. Each naming shape has one owning rule (#4b337jk),
// so a properties type that is a type alias whose target is nexus's `SchemaOutputType` is left alone,
// at the parameter and at the declaration, however it is named. The target is told by symbol, through
// any import alias or namespace, against the `SchemaOutputType` the module
// `@nexus/source/schema/SchemaInterface` exports where the program's `paths` map it, as the schema rule
// reads it, so a look-alike declared anywhere else is no schema's value type, and a program whose nexus
// doesn't export it has none. An alias that wraps it, `Readonly<SchemaOutputType<...>>`, names a type of
// its own, which the schema rule doesn't judge, so it is this rule's and still ends in `Properties`.
var ReactComponentRequirePropertiesTypeSuffix = rule.Rule[rule.NoOptions]{
	Name:             "structure/react-component-require-properties-type-suffix",
	NeedsTypeChecker: true,

	// Whether a properties type is a schema's value type reads what nexus's SchemaInterface module exports: the `paths`
	// that map it, a compiler option, and the file they map it to, so its import closure is the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: schemaOutputFingerprint,
	TypeReach:          rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if !FileContextFor(ruleContext.SourceFile.FileName().AsString(), ruleContext.FilePathFromRoot()).IsReactFile {
			return nil
		}

		// nexus's SchemaOutputType, nil where the program's nexus exports none, read of the program the first time a
		// properties type is a type alias of a type reference, since most files have none.
		var schemaOutputType *ast.Symbol
		schemaOutputTypeRead := false
		readSchemaOutputType := func() *ast.Symbol {
			if !schemaOutputTypeRead {
				schemaOutputTypeRead = true
				schemaOutputType = mapped_module.Export(ruleContext.Program, ruleContext.TypeChecker,
					schemaOutputModule, schemaOutputTypeName, ast.SymbolFlagsTypeAlias)
			}
			return schemaOutputType
		}
		isSchemaOutput := func(typeNode *ast.Node) bool {
			return isSchemaOutputAlias(ruleContext, typeNode, readSchemaOutputType)
		}

		// Type names seen at a component's first parameter that lack the suffix. Filled by the
		// component visitors and read by the declaration ones.
		componentPropertyTypes := map[string]bool{}

		// The symbols behind those names, so a declaration is given the rename only when it is the
		// type a component takes rather than another of the same name.
		componentPropertySymbols := map[*ast.Symbol]bool{}

		// Each type's rename, decided once, and whether a finding already carries it.
		renames := map[*ast.Symbol]wholeRename{}
		renameCarried := map[*ast.Symbol]bool{}

		// renameFixes is the whole rename of symbol to target for the first finding that asks, and
		// nothing for the findings after it or for a rename that cannot be proven whole.
		renameFixes := func(symbol *ast.Symbol, target string) []rule.Fix {
			if symbol == nil || renameCarried[symbol] {
				return nil
			}
			rename, decided := renames[symbol]
			if !decided {
				rename.fix, rename.isWhole = wholeRenameFix(ruleContext, symbol, target)
				renames[symbol] = rename
			}
			if !rename.isWhole {
				return nil
			}
			renameCarried[symbol] = true
			return []rule.Fix{rename.fix}
		}

		// Type names the file already declares. A rename onto one of these produces a duplicate
		// identifier, and where the taken name is the alias's own right-hand side it also produces a
		// type that references itself. Both parse, so the fix pass cannot refuse them.
		declaredTypeNames := map[string]bool{}

		checkParameterType := func(parameters []*ast.Node) {
			if len(parameters) == 0 {
				return
			}

			// A plain identifier parameter only, matching the original. A destructured parameter is
			// `react-component-no-destructuring`'s business, and its type is often a composed one
			// (`TypeA & { ... }`) rather than the single name this rule renames.
			//
			// Caught by the tree rather than by review: without this the rule reports a component
			// whose parameter destructures and is typed `MenuItemInterface`. That is a genuine
			// violation of the convention and the gate does not report it, so reporting it here
			// would have been a second only-cohere divergence, arrived at by accident rather than
			// by a ruling.
			parameterName := parameters[0].AsParameterDeclaration().Name()
			if parameterName == nil || parameterName.Kind != ast.KindIdentifier {
				return
			}

			typeName := typeReferenceName(parameterTypeNode(parameters[0]))
			if typeName == "" || strings.HasSuffix(typeName, "Properties") {
				return
			}
			if react.IsUnownedPropertiesType(ruleContext, parameterTypeNode(parameters[0])) {
				return
			}
			if isSchemaOutput(parameterTypeNode(parameters[0])) {
				return
			}

			componentPropertyTypes[typeName] = true

			// Reported on the type reference rather than the parameter, so the finding underlines
			// the name that has to change.
			typeNode := parameterTypeNode(parameters[0])
			if declaredTypeNames[propertiesTypeNameFor(typeName)] {
				// The target name is taken, so renaming onto it would break the file. Reported
				// without a fix rather than silenced: the name still violates the convention and
				// the author is the one who can decide which of the two survives.
				ruleContext.ReportNode(typeNode.AsTypeReferenceNode().TypeName,
					messageUseComponentPropertyTypeSuffix())
				return
			}
			ruleContext.ReportNodeWithFixes(typeNode.AsTypeReferenceNode().TypeName,
				messageUseComponentPropertyTypeSuffix(),
				renameFixes(propertyTypeSymbol(ruleContext, typeNode), propertiesTypeNameFor(typeName))...)
		}

		reportDeclaration := func(name *ast.Node, message rule.Message) {
			if name == nil || name.Kind != ast.KindIdentifier {
				return
			}
			if !componentPropertyTypes[name.Text()] || strings.HasSuffix(name.Text(), "Properties") {
				return
			}
			if declaredTypeNames[propertiesTypeNameFor(name.Text())] {
				ruleContext.ReportNode(name, message)
				return
			}
			// The finding is by name, as the original's is, but the rename is by symbol: a declaration
			// that only shares a component's type name, in a scope of its own, is reported and not renamed.
			declared := ruleContext.TypeChecker.GetSymbolAtLocation(name)
			if !componentPropertySymbols[declared] {
				ruleContext.ReportNode(name, message)
				return
			}
			ruleContext.ReportNodeWithFixes(name, message, renameFixes(declared, propertiesTypeNameFor(name.Text()))...)
		}

		return rule.Listeners{
			// The map has to be complete before any declaration is judged, and a single walk in
			// source order does not guarantee that: an interface declared above the component that
			// uses it is visited first, sees an empty map, and is skipped.
			//
			// That silence was the defect. The usage still got its fix, so the rule renamed
			// `CardProps` to `CardProperties` at the call site and left the declaration named
			// `CardProps`, producing a file that parses and does not compile. Declaration-first is
			// the conventional ordering, so it was the common case rather than an edge, and the
			// fixtures passed because on that ordering the rule emits one finding instead of two,
			// which `ExpectFindings` cannot distinguish from correct behavior.
			//
			// The source-file listener fires before its children, so filling the map here removes
			// the ordering assumption rather than reversing it. Same shape as `react/no-multi-comp`,
			// which collects in this listener for the same reason.
			ast.KindSourceFile: func(node *ast.Node) {
				// Every type name the file declares, so a rename can refuse a target that is
				// already taken. The four declaration kinds are the shelf's, which counts an enum
				// as well: an enum declares a type as much as a value, and renaming onto one
				// produces a duplicate identifier exactly as renaming onto an interface does.
				for name := range module.AllDeclaredTypeNames(ruleContext.SourceFile) {
					declaredTypeNames[name] = true
				}
				collectComponentPropertyTypeNames(ruleContext, isSchemaOutput, componentPropertyTypes,
					componentPropertySymbols)
			},

			ast.KindFunctionDeclaration: func(node *ast.Node) {
				declaration := node.AsFunctionDeclaration()
				name := declaration.Name()
				if name == nil || !react.IsLikelyComponentName(name.Text()) {
					return
				}
				checkParameterType(parameterNodes(declaration.Parameters))
			},

			ast.KindVariableDeclaration: func(node *ast.Node) {
				declaration := node.AsVariableDeclaration()
				name := declaration.Name()
				if name == nil || name.Kind != ast.KindIdentifier || !react.IsLikelyComponentName(name.Text()) {
					return
				}
				// The nil check has to precede SkipParentheses, which dereferences its argument.
				// `let Button;` is ordinary code and reaches this listener.
				if declaration.Initializer == nil {
					return
				}
				initializer := ast.SkipParentheses(declaration.Initializer)
				if initializer == nil {
					return
				}
				switch initializer.Kind {
				case ast.KindArrowFunction:
					checkParameterType(parameterNodes(initializer.AsArrowFunction().Parameters))
				case ast.KindFunctionExpression:
					checkParameterType(parameterNodes(initializer.AsFunctionExpression().Parameters))
				}
			},

			ast.KindInterfaceDeclaration: func(node *ast.Node) {
				reportDeclaration(node.AsInterfaceDeclaration().Name(), messageUseInterfaceSuffix())
			},

			ast.KindTypeAliasDeclaration: func(node *ast.Node) {
				reportDeclaration(node.AsTypeAliasDeclaration().Name(), messageUseTypeAliasSuffix())
			},
		}
	},
}

// collectComponentPropertyTypeNames records every type a component in this file takes as properties.
//
// A pre-pass rather than a side effect of the component listener, because the declaration listener
// needs the complete set before it judges anything and walk order does not supply that. Reaching
// every component means walking the whole tree rather than the top level: a component can be
// declared inside a function, and the original's map was filled from a listener that saw those too.
// What a component's properties type is lives on the react shelf (react.ForEachComponentPropertiesType).
//
// A dependency's type is left out, so a declaration of ours that happens to share its name is not
// renamed on its account. So is a schema's value type, whose name is the schema rule's.
//
// Mutates: into gains each property type name the walk finds, so the listener's one set holds the whole file
// Mutates: symbolsInto gains each property type's symbol, so a declaration is renamed only as a component's type
func collectComponentPropertyTypeNames(
	ruleContext rule.Context,
	isSchemaOutput func(typeNode *ast.Node) bool,
	into map[string]bool,
	symbolsInto map[*ast.Symbol]bool,
) {
	react.ForEachComponentPropertiesType(ruleContext, func(typeName string, typeNode *ast.Node) {
		if strings.HasSuffix(typeName, "Properties") || isSchemaOutput(typeNode) {
			return
		}
		into[typeName] = true
		symbolsInto[propertyTypeSymbol(ruleContext, typeNode)] = true
	})
}

// isSchemaOutputAlias says whether a properties type is a type alias whose target is nexus's SchemaOutputType: the
// alias the reference names, followed through an import, declared as a reference whose name resolves, through any
// import alias or namespace, to the symbol outputType answers, which nexus exports and which is read only once an
// alias of a reference is found.
func isSchemaOutputAlias(ruleContext rule.Context, typeNode *ast.Node, outputType func() *ast.Symbol) bool {
	alias := propertyTypeSymbol(ruleContext, typeNode)
	if alias == nil || alias.Flags()&ast.SymbolFlagsTypeAlias == 0 {
		return false
	}
	for _, declaration := range alias.Declarations() {
		if declaration.Kind != ast.KindTypeAliasDeclaration || declaration.AsTypeAliasDeclaration().Type == nil {
			continue
		}
		target := ast.SkipTypeParentheses(declaration.AsTypeAliasDeclaration().Type)
		if target.Kind != ast.KindTypeReference {
			continue
		}
		if exported := outputType(); exported != nil &&
			resolvedSymbolAt(ruleContext, target.AsTypeReferenceNode().TypeName) == exported {
			return true
		}
	}
	return false
}

// schemaOutputFingerprint is the rule's program fingerprint: each file nexus's SchemaInterface module maps to, and
// everything those files import, since what it exports decides which properties types are a schema's value type.
func schemaOutputFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program, []string{schemaOutputModule})
}

// propertyTypeSymbol is the type a parameter's type reference names, followed through an import to
// what it imports, or nil when the checker cannot place it.
func propertyTypeSymbol(ruleContext rule.Context, typeNode *ast.Node) *ast.Symbol {
	if ruleContext.TypeChecker == nil || typeNode == nil || typeNode.Kind != ast.KindTypeReference {
		return nil
	}
	return resolvedSymbolAt(ruleContext, typeNode.AsTypeReferenceNode().TypeName)
}

// resolvedSymbolAt is the symbol an identifier names, followed through an import alias, so an
// imported name and the declaration it imports compare equal.
func resolvedSymbolAt(ruleContext rule.Context, identifier *ast.Node) *ast.Symbol {
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(identifier)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, ruleContext.TypeChecker)
	}
	return symbol
}

// wholeRename is one type's rename, decided once per file: the merged fix, and whether it is whole.
type wholeRename struct {
	fix     rule.Fix
	isWhole bool
}

// wholeRenameFix renames symbol to target at its declaration and at every reference in this file, as
// one fix, or declines when that cannot be proven to be every reference there is.
//
// A rename that misses one reference writes a program that does not compile, and the fix pass cannot
// see that: the output parses. So each condition below is a way a reference could sit where this file's
// walk cannot reach it, or where the new name would mean something else, and any one of them withholds
// the fix while the finding stays:
//
//   - The type is an interface or a type alias with no value of the same name merged into it. A class
//     or an enum is a value too, and renaming one renames what the program runs.
//   - Every declaration is in this file. An imported type is declared in another file, which keeps the
//     old name, and so does every other file importing it.
//   - Nothing outside the file can see it: no declaration is exported or global, and no export clause
//     or `export default` names it. Another file may already import it by its old name.
//   - The new name appears nowhere in the file. A rename onto a name already in use there, an import,
//     a type in an inner scope, collides with it or is captured by it.
//   - The checker places every identifier of the old name, labels and member names aside. One it cannot
//     place is the type's name where a value is looked for, `typeof ButtonInterface`, which the rename
//     would leave behind. A JSDoc mention is not in the walk at all, and is left as it was.
//
// When all hold, the references are the identifiers of the same name that the checker says are this
// symbol, compared after following imports, so the declaration, the parameter, an `Omit<>` argument, an
// `extends` clause and a local's annotation are all found. The edits are joined with MergeFixes, so the
// fix pass lands the rename whole or not at all: flattened, it would judge each edit apart and could
// land some of them.
func wholeRenameFix(ruleContext rule.Context, symbol *ast.Symbol, target string) (rule.Fix, bool) {
	if ruleContext.TypeChecker == nil || symbol == nil {
		return rule.Fix{}, false
	}
	if symbol.Flags()&(ast.SymbolFlagsInterface|ast.SymbolFlagsTypeAlias) == 0 ||
		symbol.Flags()&(ast.SymbolFlagsValue|ast.SymbolFlagsAlias) != 0 {
		return rule.Fix{}, false
	}
	if !isDeclaredOnlyInThisFile(ruleContext, symbol) {
		return rule.Fix{}, false
	}
	if isVisibleToOtherFiles(ruleContext, symbol) {
		return rule.Fix{}, false
	}
	if len(reference.IdentifiersNamed(ruleContext, target)) != 0 {
		return rule.Fix{}, false
	}

	edits := []rule.Fix{}
	for _, identifier := range reference.IdentifiersNamed(ruleContext, symbol.Name()) {
		if isLabelOrMemberName(identifier) {
			continue
		}
		named := resolvedSymbolAt(ruleContext, identifier)
		if named == nil {
			// The type's name written where the checker looks for a value, `typeof ButtonInterface` or
			// `{ key: ButtonInterface }`, places nowhere. It is already an error, but it is the type's
			// name, and renaming around it would leave it spelled the old way.
			return rule.Fix{}, false
		}
		if named == symbol {
			edits = append(edits, ruleContext.ReplaceNode(identifier, target))
		}
	}
	return ruleContext.MergeFixes(edits)
}

// isLabelOrMemberName reports an identifier no scope lookup reaches, so it cannot be a reference to a
// type: a statement label, the label a `break` or `continue` names, or the member name after a dot. The
// checker places none of them, and without this a label or `value.ButtonInterface` that only shares the
// type's spelling would cost the rename its fix.
func isLabelOrMemberName(identifier *ast.Node) bool {
	parent := identifier.Parent
	if parent == nil {
		return false
	}
	switch parent.Kind {
	case ast.KindLabeledStatement:
		return parent.AsLabeledStatement().Label == identifier
	case ast.KindBreakStatement:
		return parent.AsBreakStatement().Label == identifier
	case ast.KindContinueStatement:
		return parent.AsContinueStatement().Label == identifier
	case ast.KindPropertyAccessExpression:
		return parent.AsPropertyAccessExpression().Name() == identifier
	}
	return false
}

// isDeclaredOnlyInThisFile reports whether every declaration of symbol is in the file being linted.
func isDeclaredOnlyInThisFile(ruleContext rule.Context, symbol *ast.Symbol) bool {
	if len(symbol.Declarations()) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if ast.GetSourceFileOfNode(declaration) != ruleContext.SourceFile {
			return false
		}
	}
	return true
}

// isVisibleToOtherFiles reports whether another file could name symbol: a declaration that is exported,
// or global, or a top-level `export { Name }`, `export default Name` or `export = Name`.
//
// The export clauses are matched by name rather than by symbol. A clause naming the type by its old
// name is enough to make renaming it unsafe, whatever it resolves to, and erring toward no fix costs
// only a fix.
func isVisibleToOtherFiles(ruleContext rule.Context, symbol *ast.Symbol) bool {
	for _, declaration := range symbol.Declarations() {
		if ast.HasSyntacticModifier(declaration, ast.ModifierFlagsExport|ast.ModifierFlagsDefault) {
			return true
		}
		if isGlobalDeclaration(ruleContext, declaration) {
			return true
		}
	}
	for _, identifier := range reference.IdentifiersNamed(ruleContext, symbol.Name()) {
		if identifier.Parent != nil &&
			(ast.IsExportSpecifier(identifier.Parent) || ast.IsExportAssignment(identifier.Parent)) {
			return true
		}
	}
	return false
}

// isGlobalDeclaration reports a declaration every file in the program sees: one at the top of a file
// that is a script rather than a module, or one inside `declare global` or `declare module "name"`.
func isGlobalDeclaration(ruleContext rule.Context, declaration *ast.Node) bool {
	for ancestor := declaration.Parent; ancestor != nil; ancestor = ancestor.Parent {
		if ast.IsAmbientModule(ancestor) {
			return true
		}
		if ancestor.Kind == ast.KindSourceFile {
			return declaration.Parent == ancestor && !ast.IsExternalModule(ruleContext.SourceFile)
		}
	}
	return false
}

// propertiesTypeNameFor derives the corrected name rather than appending to the wrong one.
//
// `ButtonProps` and `ButtonInterface` both become `ButtonProperties`. Appending would produce
// `ButtonPropsProperties`, which nobody wants and which the author would have to fix by hand,
// making the fix worse than no fix.
//
// The two suffixes are stripped in turn, `Interface` and then `Props`, each at most once, because they
// stack: `SummaryRowPropsInterface` is `SummaryRow` twice suffixed, and it becomes `SummaryRowProperties`
// rather than `SummaryRowPropsProperties` (#m0b6r0g). A name that is nothing but suffixes, `Props`,
// `Interface` or `PropsInterface`, has no stem left and becomes `Properties`, the file-local name a
// component's properties take when the type carries no component name to begin with. Keeping a suffix to
// avoid that would write `PropsProperties`, the doubled name this exists to prevent.
func propertiesTypeNameFor(name string) string {
	stem := strings.TrimSuffix(name, "Interface")
	stem = strings.TrimSuffix(stem, "Props")
	return stem + "Properties"
}
