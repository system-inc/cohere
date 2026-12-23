package next_configuration

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// exportedAgain is the first place, beside the statement that exports value, where a file might give its default
// export another value or change it: a second assignment to `module.exports`, whose last one Node keeps, an assignment
// to a member of it, or a read that could change it later, in a condition or a function as well. Nil when there is
// none. `exports` counts as `module.exports` does, though Node drops it once `module.exports` is assigned, which can
// only turn an answer Undecided.
func exportedAgain(program rule.Program, file *ast.SourceFile, value *ast.Node) *ast.Node {
	var again *ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		exports := exportsReached(program, node)
		if exports == nil || assigns(exports, value) {
			return node.ForEachChild(visit)
		}
		// What `module` itself holds is no literal, so a copy of it shares what the file exports.
		held := value
		if node.Text() == "module" && exports == node {
			held = node
		}
		if writesThrough(exports) || !keepsNothing(exports, held) {
			again = exports
			return true
		}
		return node.ForEachChild(visit)
	}
	file.AsNode().ForEachChild(visit)
	return again
}

// exportsReached is the expression that reaches what a CommonJS file exports from node, its `module` or `exports`:
// `module.exports`, `exports`, or `module` itself where the syntax doesn't say which member is read. Nil for any other
// member of `module`, as `module.id`, and for a name a function declares.
func exportsReached(program rule.Program, node *ast.Node) *ast.Node {
	if node.Kind != ast.KindIdentifier || (node.Text() != "module" && node.Text() != "exports") || !readsBinding(node) {
		return nil
	}
	if _, _, isLocal := localBinding(program, node); isLocal {
		return nil
	}
	if node.Text() == "exports" {
		return node
	}
	_, keys := memberReached(node)
	if len(keys) == 0 || keys[0] == "" {
		return node
	}
	if keys[0] != "exports" {
		return nil
	}
	access := node.Parent
	for !ast.IsAccessExpression(access) {
		access = access.Parent
	}
	return access
}

// assigns says whether an expression is the target of the assignment that gives it value.
func assigns(target *ast.Node, value *ast.Node) bool {
	parent := target.Parent
	return parent.Kind == ast.KindBinaryExpression && parent.AsBinaryExpression().Right == value &&
		parent.AsBinaryExpression().Left == target
}
