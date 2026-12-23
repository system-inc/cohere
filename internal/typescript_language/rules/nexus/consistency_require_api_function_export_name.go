package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// apiFunctionModule is the module Nexus declares its API function's base class in, as every file imports it.
const apiFunctionModule = "@nexus/source/api/ApiFunction"

// apiFunctionClassName is the name apiFunctionModule exports the base class under.
const apiFunctionClassName = "ApiFunction"

// apiFunctionIdentifierProperty is the declaration's property holding the function's identifier.
const apiFunctionIdentifierProperty = "identifier"

// apiFunctionExportNameId is the rule's one message id.
const apiFunctionExportNameId = "exportNotNamedForIdentifier"

// apiFunctionExportNameText is the rule's message, whose wording lives in
// `policy/messages/typescript/consistency-require-api-function-export-name.json`.
var apiFunctionExportNameText = policy.MessageOf(
	"nexus/consistency-require-api-function-export-name",
	apiFunctionExportNameId,
)

// apiFunctionBaseDepth bounds the walk up a class's `extends` chain, as constructsAContainer's is bounded, so a
// chain the checker can't break still ends.
const apiFunctionBaseDepth = 16

// ConsistencyRequireApiFunctionExportName reports an exported API function whose name isn't its identifier followed
// by its class's name (#9epwj86).
//
//	valid:   export const PostApiReadFunction = new ApiReadFunction({ identifier: 'Post', ... });
//	invalid: export const GetPostApiReadFunction = new ApiReadFunction({ identifier: 'Post', ... });
//	invalid: export const PostApiWriteFunction = new ApiReadFunction({ identifier: 'Post', ... });
//
// An API function is a value a module exports and every client imports, declared once with the identifier its
// projections derive from: its HTTP route, its command, its tool. The export's name says the same thing twice, the
// identifier and then the kind of function, so whoever reads `PostApiReadFunction` anywhere knows which request it
// is and that it only reads, and the two can't drift.
//
// # What it judges
//
// A `const` a module's top level exports with the `export` keyword, declared by a plain name and holding `new C(...)`
// directly, where C is Nexus's `ApiFunction` class or a class whose `extends` chain reaches it. The class is resolved
// by symbol through the checker, through any import alias or namespace import, and each base along the chain is
// resolved the same way, so a class of that name declared anywhere else is no API function. The expected name is the
// identifier, then C's own declared name: a subclass two levels down, `new ApiReadStreamFunction(...)`, is named for
// itself, `WatchApiReadStreamFunction`, never for a base.
//
// A local, a name exported through an `export { ... }` clause, and a construction wrapped in a cast or a call are not
// judged, nor is a class with no name of its own to read.
//
// # What it can't check
//
// The identifier must be a string literal in the first argument's object literal: `{ identifier: 'Post' }`. Where the
// first argument is no object literal, holds no such property, holds one of another value, or spreads another object
// after it that may carry its own, the rule can't tell what the identifier is and reports nothing. Nexus's own
// `apiFunctionsOf` checks a module's exports against their identifiers at run time, so a name this rule can't read is
// still checked there.
//
// # Which programs
//
// Only one whose `paths` map `@nexus/source/api/ApiFunction` to a file that exports a class named `ApiFunction`, read
// through the checker by name and kind. Nothing of the class's members is read. That file, and everything it imports,
// is the rule's program fingerprint.
//
// # No fix
//
// Renaming an export moves every file that imports it, so the message names the expected name and the rename is the
// author's.
var ConsistencyRequireApiFunctionExportName = rule.Rule[rule.NoOptions]{
	Name: "nexus/consistency-require-api-function-export-name",

	// The class a construction names, and each base it extends, are resolved by symbol.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and what it exports is a read
	// of that other file, so its import closure is the program fingerprint. A class's declaration and its bases are
	// read through the checker in the file's import closure, which the findings cache keys on.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: apiFunctionExportNameFingerprint,
	TypeReach:          rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		judgment := &apiFunctionExportNameJudgment{ruleContext: ruleContext, program: ruleContext.Program}
		return rule.Listeners{
			ast.KindVariableStatement: judgment.checkVariables,
		}
	},
}

// apiFunctionExportNameFingerprint is the rule's program fingerprint: each file the module's name maps to, and
// everything those files import.
func apiFunctionExportNameFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program, []string{apiFunctionModule})
}
