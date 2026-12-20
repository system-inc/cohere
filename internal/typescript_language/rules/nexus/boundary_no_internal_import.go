package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// boundaryNoInternalImportAliasedInternalText and boundaryNoInternalImportOutsideInternalText are the
// rule's messages, whose wording lives in `policy/messages/typescript/boundary-no-internal-import.json`.
var (
	boundaryNoInternalImportAliasedInternalText = policy.MessageOf(
		"nexus/boundary-no-internal-import",
		"aliasedInternal",
	)
	boundaryNoInternalImportOutsideInternalText = policy.MessageOf(
		"nexus/boundary-no-internal-import",
		"outsideInternal",
	)
)

func messageAliasedInternal() rule.Message {
	return rule.Message{
		Id:          "aliasedInternal",
		Description: boundaryNoInternalImportAliasedInternalText.Render(nil),
	}
}

func messageOutsideInternal() rule.Message {
	return rule.Message{
		Id:          "outsideInternal",
		Description: boundaryNoInternalImportOutsideInternalText.Render(nil),
	}
}

// BoundaryNoInternalImport confines an internal folder to the folder that owns it.
//
//	valid:   /a/b/Thing.ts        imports './internal/Detail'
//	valid:   /a/b/c/Thing.ts      imports '../internal/Detail'
//	invalid: /a/b/Thing.ts        imports '@structure/x/internal/Detail'
//	invalid: /a/other/Thing.ts    imports '../b/internal/Detail'
//
// The owning folder is the directory directly above the last 'internal' segment in the resolved
// import path. Files at or below that directory may import from it; everything else may not.
//
// Two details are load-bearing. The last 'internal' is what counts, not the first: a path with
// nested internal folders is owned by the innermost one, which is the stricter and correct reading.
// And the comparison resolves the relative specifier against the importing file's own directory
// rather than against the process working directory, which is what the TypeScript original did.
// That original compared two paths both made relative to cwd, so it agreed with this one whenever
// the linter ran from the repository root and silently stopped enforcing anything when it did not.
// Resolving against the importing file has no such dependence.
//
// The internal folder is looked for in the target's path relative to the project root, never in its absolute name
// (#cqzwpnc). A folder named internal above the root names where the checkout sits, not a folder of the project's,
// and the relative path keeps a specifier's climb out of the root as `..`, so `../../x/internal/Y` from the root's
// own `x` folder is still another tree's internal folder, where a path from the root clamped at the root would not
// be.
var BoundaryNoInternalImport = rule.Rule[rule.NoOptions]{
	Name: "nexus/boundary-no-internal-import",
	// The target is measured from the project root, which reads where the tsconfig sits.
	ProgramReads: rule.ReadsCompilerOptions,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}
		importingFile := imports.NormalizedFileName(ruleContext.SourceFile)
		projectRoot := ruleContext.ProjectRoot()

		return imports.SourceVisitors(func(source string, node *ast.Node) {
			checkInternalImport(ruleContext, node, projectRoot, importingFile, source)
		})
	},
}

// checkInternalImport decides one specifier against one importing file, both measured from projectRoot.
func checkInternalImport(
	ruleContext rule.Context,
	node *ast.Node,
	projectRoot string,
	importingFile string,
	source string,
) {
	if !strings.Contains(source, "internal") {
		return
	}

	// An alias or a bare package name gives no distance to reason about, so it cannot be shown to
	// be inside the owning folder and is refused outright. A relative specifier is the only shape
	// that can prove it belongs.
	if !strings.HasPrefix(source, ".") {
		if imports.HasPathSegment(source, "internal") {
			ruleContext.ReportNode(imports.SpecifierNode(node), messageAliasedInternal())
		}
		return
	}

	resolved := tspath.NormalizePath(tspath.ResolvePath(tspath.GetDirectoryPath(importingFile), source))

	// The target's folders from the root, a climb out of it as `..`, which is never a folder named internal.
	segments := strings.Split(rule.RelativePathFromRoot(projectRoot, resolved), "/")
	internalIndex := -1
	for index, segment := range segments {
		if segment == "internal" {
			internalIndex = index
		}
	}
	if internalIndex < 0 {
		return
	}

	// The owner is measured back to an absolute folder, so the importing file is compared with it whole: an internal
	// folder in the root itself is owned by the root, and one a climb out reached by a folder above it.
	owningFolder := tspath.EnsureTrailingDirectorySeparator(
		tspath.NormalizePath(tspath.CombinePaths(projectRoot, strings.Join(segments[:internalIndex], "/"))),
	)
	if !strings.HasPrefix(importingFile, owningFolder) {
		ruleContext.ReportNode(imports.SpecifierNode(node), messageOutsideInternal())
	}
}
