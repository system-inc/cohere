package react

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	utilsreact "github.com/system-inc/cohere/internal/typescript_language/ecmascript/react"
)

// compilationRoots remembers, per function, whether React Compiler compiles it as a root, for the
// dynamic Hooks half of `react-hooks/rules-of-hooks` (see `hook_value_kind.go`).
//
// The compiled set is the shared infer-mode gate (`IsComponentOrHookLike` and
// `IsReachableRootPosition`), narrowed to the outermost function it accepts: the compiler skips a
// function's subtree once it queues it, so a component declared inside a compiled component is
// lowered as a nested function, never compiled on its own. Measured on 1.0.0: `props.store.useValue()`
// in such an inner component reports the nested-function message, never the dynamic one.
//
// Asked once per call expression, and the gate walks the function's body for evidence, so each
// answer is kept for the file.
type compilationRoots map[*ast.Node]bool

// isRoot reports whether a function is a root the compiler compiles, and not one nested inside
// another root. The verdict is kept in roots.
func (roots compilationRoots) isRoot(function *ast.Node) bool {
	if verdict, known := roots[function]; known {
		return verdict
	}
	verdict := utilsreact.IsComponentOrHookLike(function) && utilsreact.IsReachableRootPosition(function)
	// A reachable position passes only through component-or-hook-named functions, and the first of
	// those with evidence of its own is the root that swallows this one.
	for current := function.Parent; verdict && current != nil; current = current.Parent {
		if ast.IsFunctionLike(current) && utilsreact.IsComponentOrHookLike(current) {
			verdict = false
		}
	}
	roots[function] = verdict
	return verdict
}
