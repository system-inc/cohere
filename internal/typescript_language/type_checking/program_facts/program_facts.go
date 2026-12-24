// Package program_facts is what a program says of its files that decides types and that no file's text holds: the
// module format of each file and how its imports resolved (FileResolutions), the order the program loaded them in
// (LoadOrder), and whether a file changes other files' types without being imported (DeclaresBeyondItsImports).
//
// A fingerprint that leaves one of these out replays a stale verdict, and two fingerprints rest on them: the type
// fingerprint of each file (program.Graph.TypeFingerprints) and the hash of an import closure
// (import_closure.Fingerprint). Both read them here, so what the checker comes to read next joins both at once. Each
// names a file from the project's root in its own way, so every function here takes the naming.
//
// It imports nothing of ours, so package rule can hand its answers to a rule and package program can fold them into a
// key.
package program_facts

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// DeclaresBeyondItsImports reports whether the compiler can merge what a file declares into other files' types without
// their importing it: a declaration file, a script, or a module that declares globals or adds to another module, at any
// depth. The compiler takes most of those from the top level alone, but a wildcard's, `declare module "*.svg"`, from
// inside a function or a namespace too.
//
// It reads the parse, however the words are spaced: a comment between them once hid a type error (#jxw8act). And never
// the text alone, where a comment that shows how to add to a module has the same words: it made that module one every
// file sees, and with it all that a file adding to it imports (#whk2bgh).
func DeclaresBeyondItsImports(sourceFile *ast.SourceFile) bool {
	return sourceFile.IsDeclarationFile || sourceFile.ExternalModuleIndicator == nil ||
		slices.ContainsFunc(sourceFile.Statements.Nodes, ast.IsAmbientModule) || nestsAnAmbientModule(sourceFile)
}

// nestsAnAmbientModule reports whether a file declares globals or a module by name below its top level. The text is
// asked first, since every one of them has one of the two words and few files do.
func nestsAnAmbientModule(sourceFile *ast.SourceFile) bool {
	text := sourceFile.Text()
	if !strings.Contains(text, "module") && !strings.Contains(text, "global") {
		return false
	}
	return slices.ContainsFunc(sourceFile.Statements.Nodes, func(statement *ast.Node) bool {
		// Below the statement, which may be such a declaration itself and hold another.
		return statement.ForEachChild(func(child *ast.Node) bool { return eachNodeIn(child, ast.IsAmbientModule) })
	})
}
