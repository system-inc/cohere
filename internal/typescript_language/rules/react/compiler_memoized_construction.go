package react

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	hir "github.com/system-inc/cohere/internal/typescript_language/ecmascript/high_level_intermediate_representation"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/next_configuration"
)

// compilerMemoizesConstruction reports whether React Compiler memoizes the value declaration builds exactly as the
// memo exhaustive-deps and jsx-no-constructed-context-values ask for would, so asking for that memo would ask for
// one the redundant-memo rule unwraps again (#7c2y6ad).
//
// It holds only where hir.Compilation calls the function holding declaration Compiled, which means every
// default-on validator ran clean, the file isn't a module only server components import, where the compiler never
// runs, and hir.WrapPreservesMemoization reads Identical for the memo the finding asks for: `const name = value`
// wrapped as `useCallback(value, deps)` when value is an inline function, `useMemo(() => value, deps)` otherwise,
// with the dependencies exhaustive-deps would ask that memo to name. Identical is the one verdict on which the
// redundant-memo rule unwraps a memo, and its unwrap writes exactly the declaration judged here, so the two meet
// on both sides of its fix. Anywhere else, Bailed, Undecided, SameChecks or Different, or with the compiler off,
// the finding stands as upstream makes it.
//
// program is the calling rule's ctx.Program, which the rule declares reading as hir.Compilation's package comment
// says, keeping next_configuration.CompilerVerdictFingerprint as its program fingerprint.
func compilerMemoizesConstruction(ruleContext rule.Context, program rule.Program, declaration *ast.Node) bool {
	if program == nil || declaration == nil || declaration.Kind != ast.KindVariableDeclaration {
		return false
	}
	variable := declaration.AsVariableDeclaration()
	if variable.Initializer == nil || variable.Name() == nil || variable.Name().Kind != ast.KindIdentifier {
		return false
	}
	if next_configuration.ServerComponentsOnly(program, ruleContext.SourceFile) {
		return false
	}
	compilation := hir.Compilation(ruleContext, program, declaration)
	if compilation.State != hir.CompilationCompiled {
		return false
	}
	dependencies := memoDependenciesOf(ruleContext, variable.Initializer, compilation.Root,
		variable.Name().Text())
	return constructionQuietUnder(hir.WrapPreservesMemoization(ruleContext, compilation, declaration, dependencies))
}

// constructionQuietUnder is whether a wrap verdict quiets a construction finding: Identical alone, the one verdict
// the redundant-memo rule unwraps on. SameChecks keeps every cache check and changes code the memo kept alive, which
// the port can't yet tell from Identical reliably, so the redundant-memo rule leaves such a memo in place, and the
// finding asking for it stands.
func constructionQuietUnder(verdict hir.UnwrapVerdict) bool {
	return verdict.State == hir.UnwrapIdentical
}

// memoDependenciesOf is the dependency array exhaustive-deps asks a memo of value to name, inside componentScope:
// every path value reads from the component, but stable ones, each the way it was written, `?.` included. A read of
// name, the binding value initializes, is value referring to itself, which a memo's array leaves out as
// exhaustive-deps does for a recursive useCallback.
func memoDependenciesOf(ruleContext rule.Context, value *ast.Node, componentScope *ast.Node,
	name string) []hir.WrapDependency {
	reads := gatherDependencies(ruleContext, value, componentScope)
	for path := range reads {
		if root, _, _ := strings.Cut(path, "."); root == name {
			delete(reads, path)
		}
	}
	suggested := collectRecommendations(reads, nil, false).suggested
	dependencies := make([]hir.WrapDependency, 0, len(suggested))
	for _, path := range suggested {
		segments := strings.Split(path, ".")
		dependency := hir.WrapDependency{Root: segments[0]}
		for index, segment := range segments[1:] {
			dependency.Path = append(dependency.Path, hir.DependencyPathEntry{
				Property: segment,
				Optional: optionalAtPrefix(strings.Join(segments[:index+2], "."), reads),
			})
		}
		dependencies = append(dependencies, dependency)
	}
	return dependencies
}
