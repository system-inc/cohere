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
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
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
// asked first, since the walk reads every node of a file and few files have what begins one.
func nestsAnAmbientModule(sourceFile *ast.SourceFile) bool {
	if !spellsAnAmbientModule(sourceFile.Text()) {
		return false
	}
	return slices.ContainsFunc(sourceFile.Statements.Nodes, func(statement *ast.Node) bool {
		// Below the statement, which may be such a declaration itself and hold another.
		return statement.ForEachChild(func(child *ast.Node) bool { return eachNodeIn(child, ast.IsAmbientModule) })
	})
}

// spellsAnAmbientModule reports whether a text has what every such declaration has: `module` and then a string, or
// `global` and then a brace, with nothing but spacing and comments between. A comment or a string may have it too, so
// only its no is an answer. The words alone rule out too little: a project with a folder named modules has one in most
// of its imports.
//
// It says no to two that the compiler takes. A `global` with no brace declares nothing. And a word written with an
// escape, `mod\u0075le`, is an error of its own in the file, whatever else is in it.
func spellsAnAmbientModule(text string) bool {
	return isFollowed(text, "module", beginsAString) ||
		isFollowed(text, "global", func(rest string) bool { return rest[0] == '{' })
}

// isFollowed reports whether word stands anywhere in text with, after it and whatever the compiler's scanner skips
// there, a rest that begins as asked. The rest is never empty.
func isFollowed(text string, word string, begins func(rest string) bool) bool {
	for start := 0; ; {
		at := strings.Index(text[start:], word)
		if at < 0 {
			return false
		}
		start += at + len(word)
		after := scanner.SkipTrivia(text, start)
		if after < len(text) && begins(text[after:]) {
			return true
		}
	}
}

// beginsAString reports whether a text begins with a string that closes on its line, or that has a backslash before
// it does, which may carry it on to the next. One left open is a syntax error, and in a comment it is an apostrophe:
// most files that have `module` and a quote say "this module's".
func beginsAString(text string) bool {
	quote := text[0]
	if quote != '\'' && quote != '"' {
		return false
	}
	for index := 1; index < len(text); index++ {
		switch text[index] {
		case quote, '\\':
			return true
		case '\n', '\r':
			return false
		}
	}
	return false
}
