// Package guard_overlay is what the guards' overlay probes plant into (guard_overlay_test.go): a few rules beside the
// rule interface, loaded through lintPackages as the rule packages are, so a probe that plants a file in an overlay
// pays for a load of this package and the rule interface rather than of the whole lint tree (#3tz0apw). Each file
// holds what one probe plants into, and on disk each is what its guard admits.
package guard_overlay

import "github.com/microsoft/TypeScript/tsc/shim/ast"

// CountLocals reads a node's symbol table without creating it. The creating-getter probe's overlay swaps the read for
// ast.GetLocals, which creates the table when it is missing, and the scan must name that call.
func CountLocals(node *ast.Node) int {
	count := 0
	for range node.Locals().All() {
		count++
	}
	return count
}
