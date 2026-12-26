package adamic

import (
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/policy"
)

var ambientDeclarationText = policy.MessageOf("adamic/no-ambient-declarations", "ambientDeclaration")

var ambientFieldText = policy.MessageOf("adamic/no-ambient-declarations", "ambientField")

// NoAmbientDeclarations refuses runtime claims with no emitted definition. Each
// form has a strict-accepted, Node-failing probe in testdata/ambient. References
// alone are not runtime claims: only a value use from the referenced declarations
// reports. Declaration files belong to the host's contract, outside this rule.
// Type-only bindings are erased contracts, not runtime reads. An unbacked field
// or a field narrowing its inherited type can instead promise a value absent at
// runtime; same-type inherited fields and class-assigned fields stay quiet. A
// `declare module` of interfaces alone stays quiet when each adds only optional
// members or merges into an interface declared in checked source.
//
// Every finding stands on a form the file itself writes, a reference directive or a `declare` (ambientFormsOf), so a
// file holding neither is declined before the checker is asked anything, and identifiers are heard only in a file with
// a directive to match them to.
var NoAmbientDeclarations = rule.Rule[rule.NoOptions]{
	Name:             "adamic/no-ambient-declarations",
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachContents,
	TypeReachReason:  "it is judged again on every run and never kept (#vjfs45f), so nothing of it is keyed",
	ProgramReads:     rule.ReadsDefaultLibrary | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	NoListener:       rule.NoListenerDeclinesIrrelevantFiles,
	FindsNothingIn:   func(file *ast.SourceFile) bool { return ambientFormsOf(file) == ambientForms{} },
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		file := ruleContext.SourceFile
		if file == nil {
			return nil
		}
		forms := ambientFormsOf(file)
		message := func(name string) rule.Message {
			return rule.Message{
				Id:          "ambientDeclaration",
				Description: ambientDeclarationText.Render(map[string]string{"declaration": name}),
			}
		}
		report := func(node *ast.Node) { ruleContext.ReportNode(node, message(node.Text())) }
		declared := func(
			node *ast.Node,
		) bool {
			return ast.GetCombinedModifierFlags(node)&ast.ModifierFlagsAmbient != 0
		}
		// A declaration only its own file can name is judged by that file's uses, and any other by every file's, since
		// resolving the whole program's names for one private brand cost more than the rest of a replayed run
		// (#vjfs45f). The two sets are kept apart, so neither declaration is judged by the other's reading.
		var published map[string]bool
		var fileUses map[*ast.Symbol]bool
		usedAtRuntime := func(node *ast.Node) bool {
			if published == nil {
				published = ambientPublishedNames(file)
			}
			symbol := ambientCanonicalSymbol(ruleContext, ruleContext.TypeChecker.GetSymbolAtLocation(node))
			// A binding pattern has no symbol, and neither does a name the checker can't resolve, so nothing uses it.
			if symbol == nil {
				return false
			}
			if ruleContext.Program == nil || ambientNamedOnlyInItsFile(file, node, published) {
				if fileUses == nil {
					fileUses = ambientRuntimeUses(ruleContext, []*ast.SourceFile{file})
				}
				return fileUses[symbol]
			}
			return ambientProgramUsesOf(ruleContext, ruleContext.Program)[symbol]
		}
		reportDeclaration := func(node *ast.Node) {
			if declared(node) && node.Name() != nil && ruleContext.TypeChecker != nil && usedAtRuntime(node.Name()) {
				report(node.Name())
			}
		}
		// A directive is reported once even if several uses depend on it.
		reported := map[*ast.FileReference]bool{}
		referenceUse := func(node *ast.Node) {
			if ruleContext.TypeChecker == nil ||
				!ast.IsInExpressionContext(node) ||
				ast.IsDeclarationNameOrImportPropertyName(node) ||
				ast.IsPartOfTypeNode(node) {
				return
			}
			symbol := ruleContext.TypeChecker.GetSymbolAtLocation(node)
			if symbol == nil {
				return
			}
			for _, declaration := range symbol.Declarations() {
				source := ast.GetSourceFileOfNode(declaration)
				if source == nil || !source.IsDeclarationFile {
					continue
				}
				sourceName := filepath.ToSlash(source.FileName().AsString())
				matches := func(reference *ast.FileReference, kind string) bool {
					switch kind {
					case "path":
						return filepath.Clean(
							sourceName,
						) == filepath.Clean(filepath.Join(filepath.Dir(file.FileName().AsString()), reference.FileName))
					case "types":
						// A file of the `@types` package the directive names, a scoped name's slash written as
						// `__`, by the program's answer that the file is installed (#cqzwpnc).
						return rule.IsFileOfPackage(ruleContext.Program, source,
							"@types/"+strings.ReplaceAll(strings.TrimPrefix(reference.FileName, "@"), "/", "__"))
					case "lib":
						// One of the default libraries by the program's own answer, and the one the directive
						// names by its base name, so a project's own file named like a library is no library
						// and is judged by the directive that brings it in (#cqzwpnc).
						return ruleContext.Program != nil &&
							ruleContext.Program.IsSourceFileDefaultLibrary(source.PathKey()) &&
							tspath.GetBaseFileName(sourceName) == "lib."+strings.ToLower(reference.FileName)+".d.ts"
					}
					return false
				}
				for kind, references := range map[string][]*ast.FileReference{
					"path":  file.ReferencedFiles,
					"types": file.TypeReferenceDirectives,
					"lib":   file.LibReferenceDirectives,
				} {
					for _, reference := range references {
						if !reported[reference] && matches(reference, kind) {
							reported[reference] = true
							ruleContext.ReportRange(
								reference.TextRange,
								message("reference "+reference.FileName+" used by "+node.Text()),
							)
						}
					}
				}
			}
		}
		listeners := rule.Listeners{}
		if forms.reference {
			listeners[ast.KindIdentifier] = referenceUse
		}
		if forms.declare {
			listeners[ast.KindPropertyDeclaration] = func(node *ast.Node) {
				if !declared(node) ||
					node.Name() == nil ||
					ruleContext.TypeChecker == nil ||
					node.Parent == nil ||
					!ast.IsClassLike(node.Parent) ||
					declared(node.Parent) {
					return
				}
				reason := ambientFieldReason(ruleContext, node)
				if reason != "" {
					ruleContext.ReportNode(
						node.Name(),
						rule.Message{Id: "ambientField", Description: ambientFieldText.Render(map[string]string{
							"declaration": scanner.GetTextOfNode(node.Name()),
							"type": ruleContext.TypeChecker.TypeToString(
								ruleContext.TypeChecker.GetTypeAtLocation(node),
							),
							"reason": reason,
						})},
					)
				}
			}
			listeners[ast.KindVariableDeclaration] = reportDeclaration
			listeners[ast.KindFunctionDeclaration] = reportDeclaration
			listeners[ast.KindClassDeclaration] = reportDeclaration
			listeners[ast.KindModuleDeclaration] = func(node *ast.Node) {
				// String-named modules and `global` augment the host's declarations. A
				// module block of interfaces tsc holds every value to is the one exception.
				if declared(node) &&
					node.Name() != nil &&
					(node.Name().Kind == ast.KindStringLiteral || node.Name().Text() == "global") &&
					!(node.Name().Kind == ast.KindStringLiteral && ambientAugmentationChecked(ruleContext, node)) {
					report(node.Name())
				}
			}
		}
		return listeners
	},
}

// ambientForms is which of the forms the rule can report a file writes.
type ambientForms struct {
	// reference is a `/// <reference>` directive, by path, types or lib, which a value use in the file reports.
	reference bool
	// declare is the `declare` keyword, which every other finding stands on: a class's property, a variable, a
	// function, a class, and a `declare module` or `declare global` block.
	declare bool
}

// ambientFormsOf is the forms the rule judges in file, none for a declaration file or one that isn't TypeScript, read
// off its directives and its text, never its types. The word `declare` in a
// comment or a string counts, and costs only a listener that finds nothing. A keyword spelled with an escape is a
// `declare` the text doesn't show and a syntax error the parser records, so a file with one counts too.
func ambientFormsOf(file *ast.SourceFile) ambientForms {
	if file.IsDeclarationFile {
		return ambientForms{}
	}
	// An Adamic `.a` file is TypeScript, so ask source_name what each name is treated as.
	switch strings.ToLower(filepath.Ext(source_name.TreatedAs(tspath.GetBaseFileName(file.FileName().AsString())))) {
	case ".ts", ".tsx":
	default:
		return ambientForms{}
	}
	return ambientForms{
		reference: len(file.ReferencedFiles) > 0 || len(file.TypeReferenceDirectives) > 0 ||
			len(file.LibReferenceDirectives) > 0,
		declare: ambientWritesDeclare(file.Text()) || len(file.Diagnostics()) > 0,
	}
}

// ambientWritesDeclare is whether text holds `declare` as a whole word, so prose saying `declared` is no form. Only an
// ASCII character can join the word to a longer one here: a space beyond ASCII ends the keyword too, and reading its
// first byte as a letter would hide the declaration after it.
func ambientWritesDeclare(text string) bool {
	joins := func(character byte) bool {
		return character < utf8.RuneSelf && scanner.IsIdentifierPart(rune(character))
	}
	const keyword = "declare"
	for start := 0; ; {
		found := strings.Index(text[start:], keyword)
		if found < 0 {
			return false
		}
		first, next := start+found, start+found+len(keyword)
		if (first == 0 || !joins(text[first-1])) && (next == len(text) || !joins(text[next])) {
			return true
		}
		start = next
	}
}

// ambientAugmentationChecked is whether a `declare module` block only merges
// types into the module's interfaces, each one sound on its own: it adds only
// optional members, which every read must test for, or it merges into an
// interface declared in checked source, where a construction lacking an added
// member fails to compile (Adamic.md#modules.interface-augmentation). Any other
// statement in the block, a value beside the interfaces, keeps it reported.
func ambientAugmentationChecked(ruleContext rule.Context, module *ast.Node) bool {
	body := module.Body()
	if ruleContext.TypeChecker == nil ||
		body == nil ||
		body.Kind != ast.KindModuleBlock ||
		len(body.Statements()) == 0 {
		return false
	}
	for _, statement := range body.Statements() {
		if statement.Kind != ast.KindInterfaceDeclaration ||
			!(ambientMembersOptional(statement) || ambientInterfaceInCheckedSource(ruleContext, statement)) {
			return false
		}
	}
	return true
}

// ambientMembersOptional is whether an augmenting interface adds only optional
// properties and methods. An extends clause, an index signature or a call
// signature can add a required member, so each counts as one.
func ambientMembersOptional(augmentation *ast.Node) bool {
	if ast.GetHeritageClause(augmentation, ast.KindExtendsKeyword) != nil {
		return false
	}
	for _, member := range augmentation.Members() {
		if (member.Kind != ast.KindPropertySignature && member.Kind != ast.KindMethodSignature) ||
			!ast.HasQuestionToken(member) {
			return false
		}
	}
	return true
}

// ambientInterfaceInCheckedSource is whether the interface an augmentation merges
// into is declared in source tsc checks, read from the merged symbol rather than
// the module's name: where the module resolves is where its own declaration is.
// A declaration file and any `declare` block are ambient, and so is every other
// augmentation, so none of them qualifies; a `@ts-nocheck` file is not checked.
// A class merged with the interface is refused, since tsc never checks a class
// against the members an interface merges into it.
func ambientInterfaceInCheckedSource(ruleContext rule.Context, augmentation *ast.Node) bool {
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(augmentation.Name())
	if symbol == nil || symbol.Flags()&ast.SymbolFlagsClass != 0 {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		source := ast.GetSourceFileOfNode(declaration)
		if declaration.Kind == ast.KindInterfaceDeclaration &&
			declaration.Flags&ast.NodeFlagsAmbient == 0 &&
			source != nil &&
			(source.CheckJsDirective == nil || source.CheckJsDirective.Enabled) {
			return true
		}
	}
	return false
}

func ambientFieldReason(ruleContext rule.Context, field *ast.Node) string {
	class := field.Parent
	if class.Symbol() == nil || field.Symbol() == nil {
		return ""
	}
	classType := ruleContext.TypeChecker.GetDeclaredTypeOfSymbol(class.Symbol())
	fieldType := ruleContext.TypeChecker.GetTypeAtLocation(field)
	for _, baseType := range ruleContext.TypeChecker.GetBaseTypes(classType) {
		lookup := baseType
		if ast.IsStatic(field) && baseType.Symbol() != nil {
			lookup = ruleContext.TypeChecker.GetTypeOfSymbol(baseType.Symbol())
		}
		base := ruleContext.TypeChecker.GetPropertyOfType(lookup, field.Symbol().Name())
		if base == nil {
			continue
		}
		baseFieldType := ruleContext.TypeChecker.GetTypeOfSymbolAtLocation(base, field)
		if checker.CheckerIsTypeIdenticalTo(ruleContext.TypeChecker, fieldType, baseFieldType) {
			return ""
		}
		return "the inherited runtime field has type " +
			ruleContext.TypeChecker.TypeToString(baseFieldType) +
			", which the declaration narrows without defining that narrower value"
	}
	if ambientClassAssignsField(class, field) {
		return ""
	}
	return "no base class provides the property and no assignment in this class supplies its runtime value"
}

func ambientClassAssignsField(class, field *ast.Node) bool {
	var walk func(*ast.Node) bool
	walk = func(node *ast.Node) bool {
		if node == nil || ast.IsClassLike(node) || (ast.IsFunctionLike(node) && node.Kind != ast.KindArrowFunction) {
			return false
		}
		if ast.IsAssignmentExpression(node, false) {
			left := ast.SkipParentheses(node.AsBinaryExpression().Left)
			if left.Kind == ast.KindPropertyAccessExpression {
				access := left.AsPropertyAccessExpression()
				if access.Expression.Kind == ast.KindThisKeyword && access.Name().Text() == field.Symbol().Name() {
					return true
				}
			}
			if left.Kind == ast.KindElementAccessExpression {
				access := left.AsElementAccessExpression()
				if access.Expression.Kind == ast.KindThisKeyword &&
					access.ArgumentExpression.Kind == ast.KindStringLiteral &&
					access.ArgumentExpression.Text() == field.Symbol().Name() {
					return true
				}
			}
		}
		return node.ForEachChild(walk)
	}
	for _, member := range class.Members() {
		if ast.IsStatic(member) != ast.IsStatic(field) {
			continue
		}
		if ast.IsFunctionLike(member) {
			if walk(member.Body()) {
				return true
			}
		} else if walk(member) {
			return true
		}
	}
	return false
}

func ambientCanonicalSymbol(ruleContext rule.Context, symbol *ast.Symbol) *ast.Symbol {
	if symbol == nil {
		return nil
	}
	resolved := symbol
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		resolved = ruleContext.TypeChecker.GetAliasedSymbol(symbol)
	}
	if resolved != nil && resolved.ExportSymbol() != nil {
		return resolved.ExportSymbol()
	}
	return resolved
}

// ambientNamedOnlyInItsFile is whether no other file can name the declaration name belongs to, so its file holds every
// use of it: the file is a module, whose names no other file sees unless it exports them; the binder gave the
// declaration no exported symbol, its own or one a merged declaration of the same name exports; and nothing publishes
// the name under an alias (ambientPublishedNames). A name the binder gave no symbol is left to the whole program.
func ambientNamedOnlyInItsFile(file *ast.SourceFile, name *ast.Node, published map[string]bool) bool {
	symbol := name.Parent.Symbol()
	return ast.IsExternalModule(file) &&
		symbol != nil && symbol.Parent() == nil && symbol.ExportSymbol() == nil &&
		!published[symbol.Name()]
}

// ambientPublishedNames is every name file writes where an alias of it can leave the file: in an export clause of its
// own names, `export { x }` or `export type { x }`, in `export default x` or `export = x`, and in an import alias,
// `export import a = x`. Each is read wherever it is written, since a namespace the file exports can hold one. A name
// written there only in passing counts too, which costs that declaration the whole program's walk and no finding.
func ambientPublishedNames(file *ast.SourceFile) map[string]bool {
	published := map[string]bool{}
	var walk func(node *ast.Node, inAlias bool)
	walk = func(node *ast.Node, inAlias bool) {
		if inAlias && node.Kind == ast.KindIdentifier {
			published[node.Text()] = true
		}
		publishes := inAlias ||
			node.Kind == ast.KindExportDeclaration && node.AsExportDeclaration().ModuleSpecifier == nil ||
			node.Kind == ast.KindExportAssignment ||
			node.Kind == ast.KindImportEqualsDeclaration
		node.ForEachChild(func(child *ast.Node) bool {
			walk(child, publishes)
			return false
		})
	}
	walk(file.AsNode(), false)
	return published
}

// ambientProgramUses holds, for each checker, what every name of the program stands for where it is used at runtime.
// Every file a checker judges reads the one answer, so the program's names are resolved once for a checker and not once
// for each file that publishes a `declare`.
var ambientProgramUses = rule.NewCheckerMemo("ambientProgramUses", func() *map[*ast.Symbol]bool {
	return new(map[*ast.Symbol]bool)
})

// ambientProgramUsesOf is program's on ruleContext's checker, worked out when first asked. It is kept only once it is
// whole, so a walk that ends in the middle leaves the next file to start again. It takes no lock: a checker is held by
// one worker for as long as a rule judges a file on it (Graph.CheckerForFile).
func ambientProgramUsesOf(ruleContext rule.Context, program rule.Program) map[*ast.Symbol]bool {
	uses := ambientProgramUses.For(program, ruleContext.TypeChecker)
	if *uses == nil {
		*uses = ambientRuntimeUses(ruleContext, program.SourceFiles())
	}
	return *uses
}

// Scan real expression uses across files, including import aliases. Skip
// erased subtrees as a whole: a computed key in an interface is syntactically an
// expression but is not evaluated. Declaration names and type queries are not
// reads, and an ambient class's extends clause is likewise erased.
func ambientRuntimeUses(ruleContext rule.Context, files []*ast.SourceFile) map[*ast.Symbol]bool {
	uses := map[*ast.Symbol]bool{}
	if ruleContext.TypeChecker == nil {
		return uses
	}
	visit := func(file *ast.SourceFile) {
		if file == nil || file.IsDeclarationFile {
			return
		}
		var walk func(*ast.Node) bool
		walk = func(node *ast.Node) bool {
			if (ast.IsTypeNode(node) &&
				(node.Kind != ast.KindExpressionWithTypeArguments || ast.IsPartOfTypeNode(node))) ||
				node.Kind == ast.KindInterfaceDeclaration ||
				node.Kind == ast.KindTypeAliasDeclaration ||
				node.Kind == ast.KindTypeParameter ||
				ast.GetCombinedModifierFlags(node)&ast.ModifierFlagsAmbient != 0 {
				return false
			}
			if node.Kind == ast.KindIdentifier &&
				!ast.IsDeclarationNameOrImportPropertyName(node) &&
				ast.IsInExpressionContext(node) {
				uses[ambientCanonicalSymbol(ruleContext, ruleContext.TypeChecker.GetSymbolAtLocation(node))] = true
			}
			if node.Kind == ast.KindImportSpecifier && !node.AsImportSpecifier().IsTypeOnly {
				clause := node.Parent.Parent
				if !clause.AsImportClause().IsTypeOnly() {
					uses[ambientCanonicalSymbol(
						ruleContext,
						ruleContext.TypeChecker.GetSymbolAtLocation(node.Name()),
					)] = true
				}
			}
			if node.Kind == ast.KindImportClause && !node.AsImportClause().IsTypeOnly() && node.Name() != nil {
				uses[ambientCanonicalSymbol(
					ruleContext,
					ruleContext.TypeChecker.GetSymbolAtLocation(node.Name()),
				)] = true
			}
			if node.Kind == ast.KindExportSpecifier &&
				!node.AsExportSpecifier().IsTypeOnly &&
				!node.Parent.Parent.AsExportDeclaration().IsTypeOnly {
				uses[ambientCanonicalSymbol(
					ruleContext,
					ruleContext.TypeChecker.GetExportSpecifierLocalTargetSymbol(node),
				)] = true
			}
			if node.Kind == ast.KindShorthandPropertyAssignment {
				uses[ambientCanonicalSymbol(
					ruleContext,
					ruleContext.TypeChecker.GetShorthandAssignmentValueSymbol(node),
				)] = true
			}
			node.ForEachChild(walk)
			return false
		}
		walk(file.AsNode())
	}
	for _, file := range files {
		visit(file)
	}
	return uses
}
