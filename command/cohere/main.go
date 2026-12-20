// Command cohere type-checks, lints, fixes, and formats a TypeScript codebase in one process,
// over one AST, against one type graph.
//
// See the domain body at `ahra tasks show system_cohere` for why this exists and what it replaces. The run itself
// lives in package driver and the process's reading in package process_boundary; this file is the binary's rules and
// nothing more.
package main

import (
	"github.com/system-inc/cohere/internal/process_boundary"
	// Links cohere's TypeScript rules, which the driver reads from the catalog they register in.
	_ "github.com/system-inc/cohere/internal/typescript_language/every_rule"
)

// main hands the process to process_boundary, with every rule linked.
func main() {
	process_boundary.Run()
}
