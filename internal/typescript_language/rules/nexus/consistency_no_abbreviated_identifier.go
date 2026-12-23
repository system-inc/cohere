package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/policy"
)

// ConsistencyNoAbbreviatedIdentifierOptions names the files and scopes where a framework owns an
// identifier's spelling.
//
// The rule itself knows nothing about any framework. A consumer names the paths and scopes where a
// framework mandates a name, because only the consumer knows which framework it is running.
// Structure passes Next.js's page, layout, route, and middleware paths; a codebase with no framework
// passes nothing and every identifier is judged on its merits.
type ConsistencyNoAbbreviatedIdentifierOptions struct {
	// FrameworkParameterFilePatterns are path substrings whose files may use framework-mandated
	// parameter names verbatim (`params`, `searchParams`). Next.js demands these spellings in page,
	// layout, and route files, and a rename there breaks the framework contract rather than
	// improving the name.
	FrameworkParameterFilePatterns []string `json:"frameworkParameterFilePatterns"`

	// FrameworkConstantFilePatterns are path substrings whose files may declare a framework-mandated
	// `config` constant. Next.js middleware requires `export const config` by that exact name.
	FrameworkConstantFilePatterns []string `json:"frameworkConstantFilePatterns"`

	// FrameworkParameterScopeNames are exact names of functions, interfaces, or type aliases inside
	// which framework-mandated parameter names are allowed, wherever the file lives. Next.js reads
	// `generateMetadata` and `generateStaticParams` by name.
	FrameworkParameterScopeNames []string `json:"frameworkParameterScopeNames"`

	// FrameworkParameterScopeSuffixes have the same effect, matched against the declaration name and
	// against that name with role suffixes stripped, so `PageRoute` also covers
	// `SomethingPageRouteProperties`.
	FrameworkParameterScopeSuffixes []string `json:"frameworkParameterScopeSuffixes"`

	// CapitalizedPrefixes judges a name that opens with a capital by its prefix too, `CharCodeAt` as
	// `charCodeAt` is judged, so a word is judged once whatever case its first letter is in (#1t86wcj).
	// The vocabulary reports such a prefix only where no other form does, so the option only adds
	// findings. It is off by default until a fix wave reads 0 in every consumer, and cohere-go's twin
	// of this rule always judges it.
	CapitalizedPrefixes bool `json:"capitalizedPrefixes"`
}

// The rule's four messages, one per shape a finding takes, whose wording lives in
// `policy/messages/consistency-no-abbreviated-identifier.json`. The reasoning they share is written
// once there as the `reasoning` phrase, because it is the same argument every time. The id names the
// shape, not the word: the word is already in the text, and the vocabulary's entries carry no id.
var (
	abbreviatedIdentifierText = policy.MessageOf(
		"nexus/consistency-no-abbreviated-identifier",
		"abbreviatedIdentifier",
	)
	abbreviatedSuffixText      = policy.MessageOf("nexus/consistency-no-abbreviated-identifier", "abbreviatedSuffix")
	millisecondSuffixText      = policy.MessageOf("nexus/consistency-no-abbreviated-identifier", "millisecondSuffix")
	abbreviatedWordSegmentText = policy.MessageOf(
		"nexus/consistency-no-abbreviated-identifier",
		"abbreviatedWordSegment",
	)
)

// ConsistencyNoAbbreviatedIdentifier rejects abbreviated identifier names in favor of full words.
//
//	valid:   const properties = getProperties()
//	valid:   const configuration = load()
//	valid:   const durationInMilliseconds = 500
//	valid:   import { config } from 'external'
//	invalid: const props = getProperties()
//	invalid: const cfg = 1        (not matched; see the candidate gate)
//	invalid: const idx = 0
//	invalid: const durationMs = 500
//	invalid: const originalInitCwd = process.cwd()
//	invalid: function join(...args: string[])   (once, at the rest, not at its reads)
//
// The exemptions carry the judgment, and they divide into two kinds. Some names are not ours: a
// property read, an import specifier, a member of a qualified type name, a JSX tag or attribute. Renaming any of those
// changes what the code reaches for rather than what it calls something. The others are names a framework mandates,
// which the caller names through options because only the caller knows which framework it is running.
// Property declarations in our source and literals defining their own shape are judged. A contextual
// property already declared elsewhere is judged at its declaration, and dependency contracts and
// augmentations are silent. So are the members of an External type, one whose name ends in
// `ExternalType`, `ExternalInterface` or `ExternalKindType`, at any depth of its declared shape, along with a
// member another type restates from one by extending or intersecting it: the type writes down a spelling someone
// outside the project decides, while its own name is judged as any other (#84dm6sr). A key of an object literal in
// the initializer of a const whose name ends in `ExternalSchema` is the same, at any depth of the schema
// it builds (#y6z69s2), and so is a key of an External kind, `HttpMethodExternalKind = { ... } as const`. A key of
// a schema's object literal is silent where the interface the schema's check is annotated to declares it,
// `const isEntry: GuardType<EntryInterface> = entrySchema.check`, since the name was chosen and is judged at that
// declaration (#502an5t, abbreviated_guard_mirror.go). A key of an object literal typed by an
// External alias of a Record, or given by an index signature an External type declares, is the contract's too
// (#8q4bfg9), and so is a key a Record or another mapped type makes from an External key type (#9qsswva). Ownership
// comes from the
// checker and from where a member is declared, never from a property-name list. An interface that
// merges into a library's declaration of the same name, lib's or an installed package's, takes its name
// from that library, so its own name is not judged either (rule.MergesWithLibrary).
//
// No fix, and that is a deliberate departure from the TypeScript original, which renames the
// identifier in place. The original guards that rename with one scope-analysis call,
// `resolvesToImportedBinding`, and that guard's own comment says what it is for: it stops `--fix`
// from renaming a name this file does not own, after `loadConfig` from `tsconfig-paths` lost its
// import exactly that way. This port has no scope analysis, and a rule that reports without renaming
// cannot break an import, so the dependency disappears along with the fix. The suggested name
// travels in the message instead, where a reader applies it with the scope in front of them. Four
// other ported rules made the same call for the same reason.
//
// A name is judged where it is declared, and its reads are not reported again (#2wgkyfn, the text
// rules' first principle). One `msg` read twice was three findings for one defect, the noise that
// pushes people toward suppressions, and a read of an imported name was the other module's spelling
// reported here (#dx1vrfm). With no fix there is nothing a read's finding carried that the
// declaration's does not: the declaration is where the name is chosen, and where it is renamed.
var ConsistencyNoAbbreviatedIdentifier = rule.Rule[ConsistencyNoAbbreviatedIdentifierOptions]{
	Name:             "nexus/consistency-no-abbreviated-identifier",
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	TypeReach:        rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, options rule.Given[ConsistencyNoAbbreviatedIdentifierOptions]) rule.Listeners {
		settings, _ := options.Read()

		// From the project root, never the absolute name: a pattern's folder above the root, `/app/` in a checkout
		// under a folder named app, names only where the checkout sits, and read against the absolute name it
		// exempted every file of the project (#cqzwpnc).
		fromRoot := ruleContext.FilePathFromRoot()
		isFrameworkParameterFile := matchesAnyFilePattern(fromRoot, settings.FrameworkParameterFilePatterns)
		isFrameworkConstantFile := matchesAnyFilePattern(fromRoot, settings.FrameworkConstantFilePatterns)
		ownership := newDeclaredNameOwnership(ruleContext, fromRoot)

		judge := func(node *ast.Node) {
			name := declaredNameText(node)

			// Cheapest question first: could this name match any branch at all? Everything below
			// is a skip or a report keyed on the same spellings, so a name no branch could match
			// reports nothing whichever order the guards run in. See abbreviation_gate.go.
			if !isAbbreviationCandidate(name) {
				return
			}

			// Whether the name is one this file declares and owns, the judgment every naming rule shares
			// (declared_name_ownership.go), in two halves around the vocabulary: syntax before it, and the
			// checker only for a name the vocabulary has found.
			property, declared := ownership.declares(node, name)
			if !declared {
				return
			}

			// The vocabulary says what the word is; policy/Abbreviations.json holds it, and Swift
			// compiles in the same file. What follows is policy, which stays here.
			finding, found := findAbbreviation(name, !property)
			if !found || (!settings.CapitalizedPrefixes && isCapitalizedPrefix(finding, name)) {
				return
			}

			if !ownership.confirms(node, property) {
				return
			}

			// Spellings a framework or a convention mandates, each silencing exactly the finding
			// it names. Each was a `return` at that branch when the vocabulary was code, so
			// matching on the finding's form and word is the same decision in the same place.
			switch finding.form + " " + finding.entry.Abbreviation {
			case "whole params", "suffix params":
				// Next.js requires `params` and `searchParams` verbatim in page, layout, and
				// route files, and inside the functions it reads by name.
				if !property && (isFrameworkParameterFile || isInsideFrameworkScope(node, settings)) {
					return
				}
			case "whole ref":
				// React 19 made `ref` a regular property on function components. The canonical
				// name is load-bearing: interface keys, destructured shorthand, and
				// forward-into-child JSX attribute values all have to read as `ref` for consumers
				// to wire refs up correctly.
				if !property && isReactReferencePropertyContext(node) {
					return
				}
			case "whole config":
				// Next.js middleware requires `export const config` by that exact name.
				if !property && isFrameworkConstantFile {
					return
				}
			}
			// A rest `...args` is judged like any other `args`: strict code cannot bind its
			// expansion, so its advice names a descriptive name ending in it, and no spelling of
			// it is exempt (#2wgkyfn). See findAbbreviation.

			// The identifier's own text, not its leading trivia.
			//
			// `node.Loc.Pos()` sits before the trivia, so a binding preceded by a comment
			// reports at the comment. That is the one line an `eslint-disable-next-line` above
			// it cannot cover, since the directive matches the line after itself: `params` in
			// McpApi.ts reported at line 240 while its suppression sat on 241 covering 242, so a
			// correctly-suppressed identifier still produced a finding nothing could silence.
			ruleContext.ReportRange(rule.TokenRange(ruleContext.SourceFile, node), finding.message)
		}
		return declaredNameListeners(judge)
	},
}

// matchesAnyFilePattern reports whether the linted file, by its path from the project root, matches any
// caller-supplied path substring.
func matchesAnyFilePattern(fromRoot string, patterns []string) bool {
	for _, pattern := range patterns {
		if pattern != "" && strings.Contains(fromRoot, pattern) {
			return true
		}
	}
	return false
}

// declaresName reports whether an identifier is the name a declaration binds: a variable, a
// parameter or destructured element, a function, class, interface, type, enum or namespace, a type
// parameter, or a statement label. A read, a write or a type reference is a use, and is not.
//
// The compiler's own `IsDeclarationName` answers for every declaration but the label, which the
// grammar gives a statement rather than a declaration node, and which `break` and `continue` read.
// An import-equals alias is a declaration the compiler counts, and an import, the one spelling of
// import that `binding.IsForeignName` does not cover, so it is answered here as the other four are
// there.
func declaresName(node *ast.Node) bool {
	parent := node.Parent
	if parent == nil {
		return false
	}
	switch parent.Kind {
	case ast.KindLabeledStatement:
		return parent.AsLabeledStatement().Label == node
	case ast.KindImportEqualsDeclaration:
		return false
	}
	return ast.IsDeclarationName(node)
}

// isReactReferencePropertyContext reports whether a `ref` identifier is participating in React 19's
// ref-as-property pattern.
//
// React 19 made `ref` a regular property on plain function components, so the canonical name became
// load-bearing: any other spelling silently breaks ref forwarding for consumers. The positions that
// count are the original's: an interface member, a shorthand key, and any name inside a function
// whose parameter destructures the `ref` key.
//
// A binding element named `ref` is not one of them by itself. The original's key test sees an
// ESTree Property key, and a destructured binding is that Property's value, so only the function
// test can exempt it: `function Child({ ref })` is clean, while `const { ref } = properties`,
// `[what, ref] = row` and `{ name: ref }` all report there. Exempting every binding element, as this
// did, silenced a git ref named `ref` in a `for...of` over rows (#08f09jf).
func isReactReferencePropertyContext(node *ast.Node) bool {
	if node.Text() != "ref" {
		return false
	}
	parent := node.Parent
	if parent == nil {
		return false
	}

	// An interface or type-literal member: `ref?: React.Ref<T>`. Already exempt via the property
	// signature case above, kept here so this predicate answers the whole question on its own.
	if parent.Kind == ast.KindPropertySignature {
		signature := parent.AsPropertySignatureDeclaration()
		if signature != nil && signature.Name() == node {
			return true
		}
	}

	// A shorthand in an object literal: `{ ref }`.
	if parent.Kind == ast.KindShorthandPropertyAssignment {
		return true
	}

	// Any name inside a function that destructures `ref` from its properties object, which is the
	// forwarding case: `function Child({ ref }) { return <Inner ref={ref} />; }`. ESTree gives a
	// method, a constructor and an accessor a FunctionExpression for a value, so the original walks
	// into those too.
	for current := parent; current != nil; current = current.Parent {
		switch current.Kind {
		case ast.KindFunctionDeclaration, ast.KindFunctionExpression, ast.KindArrowFunction,
			ast.KindMethodDeclaration, ast.KindConstructor, ast.KindGetAccessor, ast.KindSetAccessor:
			if functionDestructuresReference(current) {
				return true
			}
		}
	}
	return false
}

// functionDestructuresReference reports whether any parameter of a function destructures `ref` at
// the top level of an object pattern.
//
// Only the top level, because React 19's ref-as-property only ever sits there. The key is asked, not
// the binding, as the original's `objectPatternHasReferenceShorthand` asks: `{ ref: forwarded }`
// destructures `ref` and `{ name: ref }` does not. A rest element is no key at all.
func functionDestructuresReference(functionNode *ast.Node) bool {
	parameters := functionNode.Parameters()
	for _, parameterNode := range parameters {
		parameter := parameterNode.AsParameterDeclaration()
		if parameter == nil {
			continue
		}
		binding := parameter.Name()
		if binding == nil || binding.Kind != ast.KindObjectBindingPattern {
			continue
		}
		pattern := binding.AsBindingPattern()
		if pattern == nil || pattern.Elements == nil {
			continue
		}
		for _, elementNode := range pattern.Elements.Nodes {
			element := elementNode.AsBindingElement()
			if element == nil || element.DotDotDotToken != nil {
				continue
			}
			key := element.PropertyName
			if key == nil {
				key = element.Name()
			}
			if key != nil && key.Kind == ast.KindIdentifier && key.Text() == "ref" {
				return true
			}
		}
	}
	return false
}

// isInsideFrameworkScope reports whether an identifier sits inside a declaration the framework owns.
//
// A path pattern alone is not enough. Next.js reads `generateMetadata` and `generateStaticParams` by
// name wherever they are declared, and a project may route through a component named `*PageRoute`
// that lives outside the app directory entirely. In both cases the enclosing declaration, not the
// filename, is what makes the spelling mandatory, so this checks the enclosing function and the
// enclosing interface or type alias.
//
// A type name is matched after stripping the role suffixes our conventions append, so that
// `PublicProfilePageRouteProperties` matches a `PageRoute` suffix the same way the function does.
func isInsideFrameworkScope(node *ast.Node, settings ConsistencyNoAbbreviatedIdentifierOptions) bool {
	if len(settings.FrameworkParameterScopeNames) == 0 && len(settings.FrameworkParameterScopeSuffixes) == 0 {
		return false
	}

	matches := func(name string) bool {
		for _, scopeName := range settings.FrameworkParameterScopeNames {
			if name == scopeName {
				return true
			}
		}
		if len(settings.FrameworkParameterScopeSuffixes) == 0 {
			return false
		}
		baseName := name
		for _, roleSuffix := range []string{"Properties", "Interface", "Options", "Type"} {
			baseName = strings.TrimSuffix(baseName, roleSuffix)
		}
		for _, suffix := range settings.FrameworkParameterScopeSuffixes {
			if strings.HasSuffix(name, suffix) || strings.HasSuffix(baseName, suffix) {
				return true
			}
		}
		return false
	}

	if functionName, hasName := enclosingFunctionName(node); hasName && matches(functionName) {
		return true
	}
	if typeName, hasName := enclosingTypeDeclarationName(node); hasName && matches(typeName) {
		return true
	}
	return false
}

// enclosingFunctionName walks up to the nearest function and returns its name.
//
// The walk stops at the first function rather than continuing past it, matching the original: a name
// mandated by an outer scope does not reach through an inner function that chose its own.
func enclosingFunctionName(node *ast.Node) (string, bool) {
	for current := node.Parent; current != nil; current = current.Parent {
		switch current.Kind {
		case ast.KindFunctionDeclaration:
			if name := current.Name(); name != nil {
				return name.Text(), true
			}
			return "", false

		case ast.KindFunctionExpression, ast.KindArrowFunction:
			// An arrow or function expression assigned to a variable takes the variable's name.
			parent := current.Parent
			if parent != nil && parent.Kind == ast.KindVariableDeclaration {
				declaration := parent.AsVariableDeclaration()
				if declaration != nil {
					if name := declaration.Name(); name != nil && name.Kind == ast.KindIdentifier {
						return name.Text(), true
					}
				}
			}
			return "", false
		}
	}
	return "", false
}

// enclosingTypeDeclarationName walks up to the nearest interface or type alias and returns its name.
func enclosingTypeDeclarationName(node *ast.Node) (string, bool) {
	for current := node.Parent; current != nil; current = current.Parent {
		switch current.Kind {
		case ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration:
			if name := current.Name(); name != nil {
				return name.Text(), true
			}
			return "", false
		}
	}
	return "", false
}

// declaresNestedBinding reports whether an identifier is the name of a binding declared below module
// scope: a parameter, a destructured element, or a variable, function or class inside a function or
// block.
//
// A Next.js contract export is a module-scope name. A nested binding with the same spelling is a
// different variable that only shares the letters, so it gets no contract exemption.
func declaresNestedBinding(node *ast.Node) bool {
	parent := node.Parent
	if parent == nil || parent.Name() != node {
		return false
	}
	switch parent.Kind {
	case ast.KindParameter, ast.KindBindingElement:
		return true
	case ast.KindFunctionDeclaration, ast.KindClassDeclaration:
		return parent.Parent == nil || parent.Parent.Kind != ast.KindSourceFile
	case ast.KindVariableDeclaration:
		// Declaration, then its list, then the statement holding the list.
		list := parent.Parent
		if list == nil || list.Parent == nil {
			return true
		}
		statement := list.Parent
		return statement.Parent == nil || statement.Parent.Kind != ast.KindSourceFile
	}
	return false
}

// abbreviatedPropertyMember separates property declarations from reads and binding names.
// A computed string literal is a known key; other computed expressions remain references.
func abbreviatedPropertyMember(node *ast.Node) *ast.Node {
	if node == nil {
		return nil
	}
	key := node
	parent := node.Parent
	if parent != nil && parent.Kind == ast.KindComputedPropertyName && node.Kind == ast.KindStringLiteral {
		key = parent
		parent = parent.Parent
	}
	if parent == nil || parent.Name() != key {
		return nil
	}
	switch parent.Kind {
	case ast.KindPropertySignature, ast.KindMethodSignature, ast.KindPropertyDeclaration,
		ast.KindMethodDeclaration, ast.KindGetAccessor, ast.KindSetAccessor,
		ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
		return parent
	}
	return nil
}

func abbreviatedOwnsProperty(ruleContext rule.Context, name *ast.Node) bool {
	member := abbreviatedPropertyMember(name)
	owner := member.Parent
	if owner == nil {
		return false
	}
	// A member of an External type is the outside contract's spelling, at any depth of its shape, and so
	// is a key of an External schema's object literals.
	if rule.IsDependencyDeclaration(ruleContext.Program, member) || rule.IsExternalContractMember(member) {
		return false
	}
	if owner.Kind == ast.KindObjectLiteralExpression {
		if ruleContext.TypeChecker == nil {
			return true
		}
		// The question below takes nothing from the literal, so a call around it is resolved with the literal's part
		// of its types unknown, and the checker types a function's parameters only once. Asking the ordinary question
		// first resolves that call whole, so a function in it keeps the types the call really gives, whichever rule
		// reads them later. The checker keeps the answer, so a literal's later keys cost next to nothing.
		ruleContext.TypeChecker.GetContextualType(owner, checker.ContextFlagsNone)
		contextual := ruleContext.TypeChecker.GetContextualType(owner, checker.ContextFlagsIgnoreNodeInferences)
		// Alternatives that disagree about whose the key is leave it ours, whatever either one says alone.
		if abbreviatedContextOwnersDisagree(ruleContext, contextual, name.Text(), owner) {
			return true
		}
		if abbreviatedExternalContextKey(ruleContext, contextual, name.Text()) {
			return false
		}
		if (contextual == nil || contextual.Flags()&checker.TypeFlagsAny != 0) &&
			abbreviatedUnderUnresolvedContract(ruleContext, owner) {
			return false
		}
		return !abbreviatedContextDeclaresProperty(ruleContext, contextual, name.Text(), owner)
	}
	for current := member; current != nil; current = current.Parent {
		if current.Kind == ast.KindModuleDeclaration &&
			(ast.IsGlobalScopeAugmentation(current) || current.Name().Kind == ast.KindStringLiteral) {
			return false
		}
	}
	if ruleContext.TypeChecker == nil {
		return true
	}
	if owner.Kind == ast.KindTypeLiteral && abbreviatedCombinedContract(ruleContext, owner, name.Text()) {
		return false
	}
	// Declaration merging can add a member to a foreign interface without a module wrapper.
	if owner.Name() != nil &&
		rule.IsDeclaredByADependency(ruleContext.Program, ruleContext.TypeChecker.GetSymbolAtLocation(owner.Name())) {
		return false
	}
	return !abbreviatedInheritedContract(
		ruleContext,
		owner,
		name.Text(),
		ast.IsStatic(member),
		make(map[*ast.Node]bool),
	)
}

// A local override can still carry a contract, a dependency's or an External type's, through another
// local override. Follow the declarations behind inherited properties, with a cycle guard for erroneous
// heritage.
//
// Mutates: seen the walk marks every owner it visits, so one guard spans the whole recursion
func abbreviatedInheritedContract(
	ruleContext rule.Context,
	owner *ast.Node,
	name string,
	static bool,
	seen map[*ast.Node]bool,
) bool {
	if seen[owner] {
		return false
	}
	seen[owner] = true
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
			if rule.IsUnresolvedType(baseType) {
				return true
			}
			if baseType == nil {
				continue
			}
			symbol := ruleContext.TypeChecker.GetPropertyOfType(baseType, name)
			if rule.IsDeclaredByAContract(ruleContext.Program, symbol) {
				return true
			}
			if symbol == nil {
				continue
			}
			for _, declaration := range symbol.Declarations() {
				if declaration.Parent != nil &&
					abbreviatedInheritedContract(ruleContext, declaration.Parent, name, static, seen) {
					return true
				}
			}
		}
	}
	return false
}

// A contextual type may be a union whose alternatives do not share the property, read as
// type_checking.ContextualAlternatives reads it, so `NoInfer<Value | Matcher>` offers Value's members. A named
// declaration in any alternative still owns that spelling; a synthetic index/mapped property without a declaration of
// this name does not. Inferred self-context is not an earlier declaration.
func abbreviatedContextDeclaresProperty(
	ruleContext rule.Context,
	contextual *checker.Type,
	name string,
	literal *ast.Node,
) bool {
	// A missing contract has no declaration from which to infer ownership.
	if rule.IsUnresolvedType(contextual) {
		return true
	}
	for _, alternative := range type_checking.ContextualAlternatives(ruleContext.TypeChecker, contextual) {
		if rule.IsUnresolvedType(alternative) {
			return true
		}
		symbol := ruleContext.TypeChecker.GetPropertyOfType(alternative, name)
		if symbol == nil {
			continue
		}
		for _, declaration := range symbol.Declarations() {
			key := declaration.Name()
			if abbreviatedPropertyMember(key) == declaration && declaration.Parent != literal {
				return true
			}
		}
	}
	return false
}

// abbreviatedContextOwnersDisagree reports a key the union alternatives declaring it
// (type_checking.ContextualUnionAlternatives) give two owners: one an outside contract's, a dependency's or an
// External type's, and one the project's own. Which declaration the key fills is then the question, and the answer
// decides whether its spelling is ours, so the key fails closed and is judged as the literal's own rather than left to
// either. An intersection is one alternative, its members combined into one property, owned outside when any member's
// declaration is, as abbreviatedCombinedContract reads a type that restates a contract's member. An alternative the
// checker couldn't resolve gives no owner, and neither does a property only literal itself declares, as the
// checker's inference from the literal does: a tuple a callback returns, `[row.tags, { at: row.seenAt }]`, is
// contextually typed by the union of its own elements' types, so its key `at` meets the literal's own property beside
// lib's `Array.prototype.at`, and the literal is no owner of its own key. A primitive element, `[row.id, ...]`, offers
// nothing at all, since ContextualUnionAlternatives drops a primitive.
func abbreviatedContextOwnersDisagree(
	ruleContext rule.Context,
	contextual *checker.Type,
	name string,
	literal *ast.Node,
) bool {
	outside := false
	ours := false
	for _, alternative := range type_checking.ContextualUnionAlternatives(ruleContext.TypeChecker, contextual) {
		if rule.IsUnresolvedType(alternative) {
			continue
		}
		symbol := ruleContext.TypeChecker.GetPropertyOfType(alternative, name)
		if symbol == nil || abbreviatedDeclaredOnlyBy(symbol, literal) {
			continue
		}
		if rule.IsDeclaredByAContract(ruleContext.Program, symbol) ||
			abbreviatedExternalContextKey(ruleContext, alternative, name) {
			outside = true
		} else {
			ours = true
		}
	}
	return outside && ours
}

// abbreviatedDeclaredOnlyBy reports a property every declaration of which is a member of literal, as a property the
// checker infers from the literal itself is, which no earlier declaration gives.
func abbreviatedDeclaredOnlyBy(symbol *ast.Symbol, literal *ast.Node) bool {
	declarations := symbol.Declarations()
	if len(declarations) == 0 {
		return false
	}
	for _, declaration := range declarations {
		if declaration.Parent != literal {
			return false
		}
	}
	return true
}

// abbreviatedUnderUnresolvedContract reports whether literal, an object literal with no contextual type or only
// any, has that because the value it is handed to is one the checker couldn't resolve, a package the tree doesn't
// hold. The checker gives no contextual type to a literal nested under an unresolved one, as `{ typescript: {
// ignoreBuildErrors } } satisfies NextConfig` is with `next` missing, and only any to an argument of a call or `new`
// on an unresolved value, as `new Database(path, { readonly })` is with better-sqlite3 missing, so such a literal
// looks untyped when its keys are the missing declaration's. A missing contract has no declaration from which to infer
// ownership, so the key is not ours to judge, as abbreviatedContextDeclaresProperty reads an unresolved contextual
// type itself. The climb goes through enclosing literals' property values and array elements, which inherit their
// parent's missing type, to the first parent with a contextual type of its own, or to the call or `new` the literal
// is an argument of. A literal under a resolved type that only lacks the key, or handed to a resolved parameter typed
// any, stays ours.
func abbreviatedUnderUnresolvedContract(ruleContext rule.Context, literal *ast.Node) bool {
	current := literal
	for {
		parent := current.Parent
		for parent != nil && parent.Kind == ast.KindParenthesizedExpression {
			current = parent
			parent = parent.Parent
		}
		if parent == nil {
			return false
		}
		switch parent.Kind {
		case ast.KindPropertyAssignment, ast.KindArrayLiteralExpression:
			outer := parent
			if parent.Kind == ast.KindPropertyAssignment {
				if parent.Initializer() != current || parent.Parent.Kind != ast.KindObjectLiteralExpression {
					return false
				}
				outer = parent.Parent
			}
			contextual := ruleContext.TypeChecker.GetContextualType(outer, checker.ContextFlagsIgnoreNodeInferences)
			if contextual != nil {
				return rule.IsUnresolvedType(contextual)
			}
			current = outer
		case ast.KindCallExpression, ast.KindNewExpression:
			if parent.Expression() == current {
				return false
			}
			return rule.IsUnresolvedType(ruleContext.TypeChecker.GetTypeAtLocation(parent.Expression()))
		default:
			return false
		}
	}
}

// A key an index signature gives has no member of its own to sit in an External type's shape, so
// rule.IsInExternalContractType never reaches it, and a literal typed `Record<string, LocaleInterface>` would report
// a locale code someone outside the project chose. The External type says it instead (#8q4bfg9): a literal's key is
// the contract's when its contextual type, or an alternative of it, is an alias whose name is External, as
// `type LocaleTableExternalType = Record<string, LocaleInterface>` is, or when the index signature that gives the key
// sits in an External type's shape. The same Record unaliased, or an alias of a name of the project's own, is judged.
func abbreviatedExternalContextKey(ruleContext rule.Context, contextual *checker.Type, name string) bool {
	if contextual == nil || rule.IsUnresolvedType(contextual) {
		return false
	}
	if alias := contextual.Alias(); alias != nil && alias.Symbol() != nil &&
		rule.IsExternalContractName(alias.Symbol().Name()) {
		return true
	}
	// A `NoInfer` or a type parameter is read as what it stands for, one step at a time, so an alias at each step is
	// asked before the step below it is split.
	if read := type_checking.ContextualReading(ruleContext.TypeChecker, contextual); read != contextual {
		return abbreviatedExternalContextKey(ruleContext, read, name)
	}
	if contextual.Flags()&checker.TypeFlagsUnionOrIntersection != 0 {
		for _, alternative := range contextual.Types() {
			if abbreviatedExternalContextKey(ruleContext, alternative, name) {
				return true
			}
		}
		return false
	}
	if abbreviatedExternalMappedKey(ruleContext, contextual, name) {
		return true
	}
	index := checker.CheckerGetApplicableIndexInfo(
		ruleContext.TypeChecker,
		contextual,
		ruleContext.TypeChecker.GetStringLiteralType(name),
	)
	return index != nil && rule.IsInExternalContractType(index.Declaration())
}

// A key a mapped type makes from its key type, as `Record<GraphQlTypeNameExternalType, ScalarInterface>` makes one
// per literal, has no member of its own to sit in an External type's shape either, and the literal it spells is the
// External alias's (#9qsswva). So a literal's key is the contract's when contextual, a mapped type, makes it from a
// key type rule.IsExternalContractKeyType accepts, spelled as the key type spells it. A homomorphic mapped type over
// such a Record, as `Readonly<...>` is, maps over the Record's keys, which the checker reads as the Record's key type.
// A key the mapped type doesn't make, which the checker refuses as an excess key anyway, a key type of the project's
// own or `string`, and keys an `as` clause respells are judged. The caller has split unions and intersections off.
func abbreviatedExternalMappedKey(ruleContext rule.Context, contextual *checker.Type, name string) bool {
	if contextual.ObjectFlags()&checker.ObjectFlagsMapped == 0 {
		return false
	}
	// Asking for the property resolves the mapped type's members, which reads its key type and its `as` clause.
	if ruleContext.TypeChecker.GetPropertyOfType(contextual, name) == nil {
		return false
	}
	// The `as` clause is read off the mapped type an instantiation, such as a Record's, was made from.
	declared := contextual
	if contextual.Target() != nil {
		declared = contextual.Target()
	}
	if declared.AsMappedType().NameType() != nil {
		return false
	}
	return rule.IsExternalContractKeyType(contextual.AsMappedType().ConstraintType())
}

func abbreviatedHeritage(owner *ast.Node) *ast.NodeList {
	switch owner.Kind {
	case ast.KindInterfaceDeclaration:
		return owner.AsInterfaceDeclaration().HeritageClauses
	case ast.KindClassDeclaration:
		return owner.AsClassDeclaration().HeritageClauses
	case ast.KindClassExpression:
		return owner.AsClassExpression().HeritageClauses
	}
	return nil
}

// Only union/intersection constituents at this shape's level can share its spelling, when a contract
// declares it there, a dependency or an External type. Stop at properties and named declarations so a
// nested shape or an alias used elsewhere stays ours.
func abbreviatedCombinedContract(ruleContext rule.Context, literal *ast.Node, name string) bool {
	for current := literal; current.Parent != nil; current = current.Parent {
		parent := current.Parent
		var constituents *ast.NodeList
		switch parent.Kind {
		case ast.KindParenthesizedType:
			continue
		case ast.KindIntersectionType:
			constituents = parent.AsIntersectionTypeNode().Types
		case ast.KindUnionType:
			constituents = parent.AsUnionTypeNode().Types
		default:
			return false
		}
		for _, constituent := range constituents.Nodes {
			if constituent != current && abbreviatedTypeHasContractProperty(
				ruleContext,
				ruleContext.TypeChecker.GetTypeAtLocation(constituent),
				name,
			) {
				return true
			}
		}
	}
	return false
}

func abbreviatedTypeHasContractProperty(ruleContext rule.Context, valueType *checker.Type, name string) bool {
	// An unresolved constituent may own the spelling once its declaration exists.
	if rule.IsUnresolvedType(valueType) {
		return true
	}
	if valueType == nil {
		return false
	}
	// A union need not share the property across every alternative. Each constituent gets a vote.
	if valueType.Flags()&checker.TypeFlagsUnionOrIntersection != 0 {
		for _, part := range valueType.Types() {
			if abbreviatedTypeHasContractProperty(ruleContext, part, name) {
				return true
			}
		}
		return false
	}
	return rule.IsDeclaredByAContract(ruleContext.Program, ruleContext.TypeChecker.GetPropertyOfType(valueType, name))
}
