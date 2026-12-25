package structure

import (
	"slices"
	"sort"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/directives"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// mergeShape is how one import declaration may merge with another of its module.
type mergeShape int

const (
	// mergeKept never merges: a side-effect import, a namespace import, a type-only default, a deferred or source
	// phase import, or one carrying attributes. `import * as N, { a }` is a syntax error and `import type D, { a }`
	// is TS1363, so those pairs stay two statements; the others would change what the statement means.
	mergeKept mergeShape = iota
	// mergeValue is a value import of a default, named specifiers, or both, inline `type` names among them.
	mergeValue
	// mergeTypeNamed is a statement-level `import type { .. }`, which no runtime evaluates.
	mergeTypeNamed
)

// namedSpecifier is one name inside an import's braces: the name the module exports, the local name, and the
// specifier's text as written, `type A as B` with its keyword and alias.
type namedSpecifier struct {
	exported string
	local    string
	text     string
}

// importMerge is what a merge reads of one import declaration: its shape, and the parts a merged statement is
// written from, the quoted specifier as written, the default's name and each named specifier. carriesSuppression
// and hasInnerComment are what a merge could not keep in place, so a section whose merge holds either is reported
// without a fix.
type importMerge struct {
	shape              mergeShape
	quotedSpecifier    string
	defaultName        string
	named              []namedSpecifier
	carriesSuppression bool
	hasInnerComment    bool
}

// readMergeShape reads what a merge needs of one declaration, given the comments it carries, leading then trailing.
func readMergeShape(
	sourceFile *ast.SourceFile,
	fileComments []comments.Comment,
	declaration *ast.Node,
	carried []comments.Comment,
) importMerge {
	sourceText := sourceFile.Text()
	merge := importMerge{shape: mergeKept}
	statementStart := tokenStart(sourceFile, declaration)
	for _, comment := range fileComments {
		if comment.Range.Pos() >= statementStart && comment.Range.End() <= declaration.End() {
			merge.hasInnerComment = true
		}
	}
	for _, carriedComment := range carried {
		if isSuppressionComment(sourceFile, carriedComment) {
			merge.carriesSuppression = true
		}
	}

	importDeclaration := declaration.AsImportDeclaration()
	if importDeclaration.ModuleSpecifier != nil {
		specifierRange := rule.TokenRange(sourceFile, importDeclaration.ModuleSpecifier)
		merge.quotedSpecifier = sourceText[specifierRange.Pos():specifierRange.End()]
	}
	if importDeclaration.ImportClause == nil || importDeclaration.Attributes != nil {
		return merge
	}

	bindings := imports.BindingsOf(declaration)
	if bindings.Namespace != nil {
		return merge
	}
	if isTypeOnlyImport(declaration) {
		if bindings.Default != nil {
			return merge
		}
		merge.shape = mergeTypeNamed
	} else {
		if importDeclaration.ImportClause.AsImportClause().PhaseModifier != ast.KindUnknown {
			return merge
		}
		merge.shape = mergeValue
	}

	if bindings.Default != nil {
		merge.defaultName = bindings.Default.Text()
	}
	for _, element := range bindings.Named {
		elementRange := rule.TokenRange(sourceFile, element)
		specifier := namedSpecifier{text: sourceText[elementRange.Pos():elementRange.End()]}
		if exported := element.PropertyNameOrName(); exported != nil {
			specifier.exported = exported.Text()
		}
		if local := element.Name(); local != nil {
			specifier.local = local.Text()
		}
		merge.named = append(merge.named, specifier)
	}
	return merge
}

// isSuppressionComment reports a comment that silences a check, by the readers that make it silence one: a lint
// disable by directives.ParseDisable, as the suppression index reads it, and a `@ts-ignore` or `@ts-expect-error` by
// the list the compiler kept of its own. A reading of the comment's text here would miss a shape either one honors, and
// the fix would then move an import out from under its comment.
func isSuppressionComment(sourceFile *ast.SourceFile, comment comments.Comment) bool {
	if _, isDisable := directives.ParseDisable(comment.Text); isDisable {
		return true
	}
	// The compiler keeps the last line of a comment over several, so its place is somewhere in the comment's.
	return slices.ContainsFunc(sourceFile.CommentDirectives, func(directive ast.CommentDirective) bool {
		return directive.Loc.Pos() >= comment.Range.Pos() && directive.Loc.End() <= comment.Range.End()
	})
}

// mergePlan is the section's statements of one module merged into one: for each import a merged statement renders
// in place of, the imports it stands for in source order, and the imports that render inside another's statement.
type mergePlan struct {
	merged   map[int][]int
	absorbed map[int]bool
	// fixable is false when a merge holds an import carrying a suppression or a comment inside it, which the merged
	// statement cannot keep on the line it silenced or described.
	fixable bool
}

// planMerges writes one statement per module where the language allows one (#76rs2g8).
//
// Inside a run between side-effect imports, a module's value imports merge into the first, and its `import type
// {..}` statements join it with each name marked inline: `import { a }` and `import type { B }` become
// `import { a, type B }`, and `import D from` with `import type { T }` becomes `import D, { type T }`. A second
// default stays its own statement, since a clause binds one. With no value import, two `import type {..}` statements
// merge into one. A lone `import type {..}` stays as it is: `import { type A }` alone still loads the module under
// verbatimModuleSyntax, so writing it inline would add a load the file never had.
//
// Across a side-effect import, a module merges only when one side holds nothing but `import type {..}` statements of
// it. Those names move into the value import on the other side. Nothing they name exists at run time, so no module
// loads earlier or later than it did. Any other pair across a barrier stays where it is written.
//
// The comments each merged statement carried stack above the merged one, in source order. When one of them is a
// suppression, or a comment sits inside a merged statement, the section is still reported, and offered no fix: a
// disable written for one statement would come to cover the merged one, or a comment would lose the specifier it
// described.
func planMerges(classified []classifiedImport) mergePlan {
	plan := mergePlan{merged: map[int][]int{}, absorbed: map[int]bool{}, fixable: true}

	runOf := make([]int, len(classified))
	run := 0
	modules := []string{}
	byModule := map[string][]int{}
	for index := range classified {
		if classified[index].isSideEffect {
			run++
			continue
		}
		runOf[index] = run
		if _, isSeen := byModule[classified[index].source]; !isSeen {
			modules = append(modules, classified[index].source)
		}
		byModule[classified[index].source] = append(byModule[classified[index].source], index)
	}

	for _, module := range modules {
		if len(byModule[module]) < 2 {
			continue
		}
		runs := []int{}
		perRun := map[int][]int{}
		valueRun := -1
		for _, index := range byModule[module] {
			if _, isSeen := perRun[runOf[index]]; !isSeen {
				runs = append(runs, runOf[index])
			}
			perRun[runOf[index]] = append(perRun[runOf[index]], index)
			if valueRun < 0 && classified[index].shape == mergeValue {
				valueRun = runOf[index]
			}
		}
		if valueRun >= 0 {
			for _, otherRun := range runs {
				if otherRun == valueRun || !allTypeNamed(classified, perRun[otherRun]) {
					continue
				}
				perRun[valueRun] = append(perRun[valueRun], perRun[otherRun]...)
				delete(perRun, otherRun)
			}
		}
		for _, moduleRun := range runs {
			indices, isKept := perRun[moduleRun]
			if !isKept {
				continue
			}
			target, group := mergedGroup(classified, indices)
			if len(group) < 2 {
				continue
			}
			plan.merged[target] = group
			for _, index := range group {
				if index != target {
					plan.absorbed[index] = true
				}
				if classified[index].carriesSuppression || classified[index].hasInnerComment {
					plan.fixable = false
				}
			}
		}
	}
	return plan
}

// allTypeNamed reports whether every one of indices is a statement-level `import type {..}`.
func allTypeNamed(classified []classifiedImport, indices []int) bool {
	for _, index := range indices {
		if classified[index].shape != mergeTypeNamed {
			return false
		}
	}
	return true
}

// mergedGroup is the statement one module's imports in one run merge into (planMerges), given in any order: the
// import it renders in place of, and the imports it stands for in source order. Fewer than two is no merge.
func mergedGroup(classified []classifiedImport, indices []int) (int, []int) {
	ordered := append([]int{}, indices...)
	sort.Ints(ordered)
	values := []int{}
	types := []int{}
	for _, index := range ordered {
		switch classified[index].shape {
		case mergeValue:
			values = append(values, index)
		case mergeTypeNamed:
			types = append(types, index)
		}
	}

	switch {
	case len(values) > 0:
		group := []int{values[0]}
		hasDefault := classified[values[0]].defaultName != ""
		for _, index := range values[1:] {
			if classified[index].defaultName != "" {
				if hasDefault {
					continue
				}
				hasDefault = true
			}
			group = append(group, index)
		}
		group = append(group, types...)
		sort.Ints(group)
		return values[0], group
	case len(types) > 1:
		return types[0], types
	}
	return -1, nil
}

// renderedText is the text one import renders as: its own when it merges with nothing, and otherwise the merged
// statement with every comment its imports carried stacked above it.
func renderedText(plan mergePlan, classified []classifiedImport, index int) string {
	group, isMerged := plan.merged[index]
	if !isMerged {
		return classified[index].text
	}
	lines := []string{}
	for _, member := range group {
		lines = append(lines, commentTexts(classified[member].carried)...)
	}
	return strings.Join(append(lines, mergedStatement(classified, index, group)), "\n")
}

// mergedStatement writes one statement for a module's imports: the default, if one of them binds it, then every name
// in the order nexus/consistency-require-sorted-named-imports wants, by the name the module exports and then the
// local name with case folded, `type` ignored. Beside a value import, a name from `import type {..}` is marked
// inline; with none, the statement stays `import type`. The specifier keeps the target's quotes, and the semicolon
// is written when the target wrote one.
func mergedStatement(classified []classifiedImport, target int, group []int) string {
	isTypeOnly := classified[target].shape == mergeTypeNamed
	defaultName := ""
	named := []namedSpecifier{}
	isWritten := map[string]bool{}
	for _, member := range group {
		if defaultName == "" {
			defaultName = classified[member].defaultName
		}
		for _, specifier := range classified[member].named {
			if classified[member].shape == mergeTypeNamed && !isTypeOnly {
				specifier.text = "type " + specifier.text
			}
			if isWritten[specifier.text] {
				continue
			}
			isWritten[specifier.text] = true
			named = append(named, specifier)
		}
	}
	sort.SliceStable(named, func(first int, second int) bool {
		if byExported := imports.CompareCaseFolded(named[first].exported, named[second].exported); byExported != 0 {
			return byExported < 0
		}
		return imports.CompareCaseFolded(named[first].local, named[second].local) < 0
	})

	clause := defaultName
	if len(named) > 0 || defaultName == "" {
		if clause != "" {
			clause += ", "
		}
		texts := make([]string, 0, len(named))
		for _, specifier := range named {
			texts = append(texts, specifier.text)
		}
		if len(texts) == 0 {
			clause += "{}"
		} else {
			clause += "{ " + strings.Join(texts, ", ") + " }"
		}
	}

	keyword := "import "
	if isTypeOnly {
		keyword = "import type "
	}
	statement := keyword + clause + " from " + classified[target].quotedSpecifier
	if classified[target].hasSemicolon {
		statement += ";"
	}
	return statement
}

// headerWord is the word every import header opens with, which isImportHeaderComment reads misspellings of.
const headerWord = "dependencies"

// isImportHeaderComment reports a line comment that heads a group of imports, or was written to: `// Dependencies -
// Nexus`, a header naming a heading this rule no longer writes, a bare `// Dependencies`, and a misspelling within
// three edits of the word, `// Depdencies - Utilities` or `// Dependency - Nexus`, each followed by nothing or by a
// hyphen. The rendering drops every one of them and writes its own, so no stray header survives a fix.
func isImportHeaderComment(comment comments.Comment) bool {
	if comment.IsBlock {
		return false
	}
	inner := text.TrimWhitespace(commentInnerText(comment))
	wordEnd := 0
	for wordEnd < len(inner) && isLetter(inner[wordEnd]) {
		wordEnd++
	}
	if wordEnd == 0 || text.MinimumEditDistance(strings.ToLower(inner[:wordEnd]), headerWord) > 3 {
		return false
	}
	rest := strings.TrimLeft(inner[wordEnd:], " \t")
	return rest == "" || strings.HasPrefix(rest, "-")
}

// isLetter reports an ASCII letter.
func isLetter(character byte) bool {
	return (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z')
}
