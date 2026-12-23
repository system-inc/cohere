package adamic

import (
	"strconv"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// declarationsBelow is the declarations of one kind below holder that no other named declaration inside it holds.
type declarationsBelow struct {
	holder *ast.Node
	kind   ast.Kind
}

// parts is each of the declarations' own part, in the order they are written.
func (below declarationsBelow) parts() map[*ast.Node]string {
	parts, written := map[*ast.Node]string{}, map[string]int{}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		name := writtenDeclarationName(node)
		if node.Kind == below.kind {
			part := strconv.Itoa(int(node.Kind)) + ":" + name
			written[part]++
			if count := written[part]; name == "" || count > 1 {
				parts[node] = part + "~" + strconv.Itoa(count)
			} else {
				parts[node] = part
			}
		}
		if name == "" {
			node.ForEachChild(visit)
		}
		return false
	}
	below.holder.ForEachChild(visit)
	return parts
}
