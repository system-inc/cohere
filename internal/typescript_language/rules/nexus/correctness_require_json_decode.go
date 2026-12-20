package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// jsonDecodeModule is one of nexus's modules that reads JSON text through a check: its name, as every file imports
// it, and the two calls every message names, one answering an outcome and the other throwing with the input's name.
type jsonDecodeModule struct {
	name          string
	decode        string
	decodeOrThrow string
}

// jsonDecodeModules are nexus's JSON modules, newest first, so a program that has both is sent to the newer: the
// serialization module with its decode calls, and the structured-text module an older nexus keeps, with its parse
// calls.
var jsonDecodeModules = []jsonDecodeModule{
	{name: "@nexus/source/serialization/Json", decode: "decodeJson", decodeOrThrow: "decodeJsonOrThrow"},
	{name: "@nexus/source/structured-text/json/Json", decode: "parseJson", decodeOrThrow: "parseJsonOrThrow"},
}

// jsonParseGlobal and jsonParseProperty spell the platform call the rule reports, `JSON.parse`.
const (
	jsonParseGlobal   = "JSON"
	jsonParseProperty = "parse"
)

// jsonParseText is the rule's one message, whose wording lives in
// `policy/messages/typescript/correctness-require-json-decode.json`.
var jsonParseText = policy.MessageOf("nexus/correctness-require-json-decode", "jsonParse")

// CorrectnessRequireJsonDecode reports a use of `JSON.parse` on the global `JSON`, sent to nexus's JSON module:
// `@nexus/source/serialization/Json`, or `@nexus/source/structured-text/json/Json` on an older nexus. `JSON.parse`
// answers `any`, and that `any` flows unchecked into every read downstream, where most no-unsafe findings come from.
// `decodeJson(text, context, isValue)` answers an outcome, its value checked by a guard where one is given and
// `unknown` where none is, and `decodeJsonOrThrow` throws with the input's name, so the text's shape is checked where
// it enters. The older module's `parseJson` and `parseJsonOrThrow` do the same.
//
//	invalid: const body = JSON.parse(text);
//	invalid: lines.map(JSON.parse);
//	invalid: const { parse } = JSON;
//	valid:   const body = decodeJsonOrThrow(text, 'webhook payload', isWebhookPayload);
//	valid:   const settings = decodeJson(text, 'settings file');
//
// # What it reports
//
// Each use of `parse` off the global `JSON`, called or not, since a parse handed on as a callback answers `any` the
// same: `JSON.parse`, `JSON?.parse`, `globalThis.JSON.parse`, `JSON['parse']`, and a destructuring that takes `parse`
// from `JSON`, declared (`const { parse } = JSON`, `{ parse: decode }`, `{ ['parse']: decode }`) or assigned
// (`({ parse } = JSON)`). `JSON` is known by the symbol the checker resolves it to, which must be the global itself,
// declared only in declaration files, so a local `JSON`, a parameter of that name or an import of a JSON5 library
// resolves to something else and is never reported. `JSON.stringify`, `JSON[key]` with a computed key, and a nested
// pattern that reaches `JSON` through `globalThis` are not reported.
//
// # No fix
//
// Neither call is the same as `JSON.parse`: each answers `unknown` or a guarded type where `JSON.parse` answers `any`,
// so code reading the result stops type-checking until it checks the shape; the first answers an outcome rather than
// throwing; the second throws an `Error` naming the input rather than a `SyntaxError`; and neither takes a reviver.
// Which guard fits, and what to name the input, is the caller's judgment.
//
// # Which programs
//
// Only one whose nexus has one of the modules: its `paths` map the module's name to a file in the program that exports
// both of its calls as values, read through the checker by name, so a project whose nexus has neither is never told to
// call what it doesn't have. Where a program has both, the newer serialization module wins, and the message names the
// calls of the module the program has. Both modules' files, each by its path and its text, are the rule's program
// fingerprint.
//
// # Which files
//
// Every file, tests and nexus's adapters among them, since `JSON.parse` reaches nothing of the world that an adapter
// stands in for. Only the file of the module the program has is declined, the one place its JSON text enters through
// `JSON.parse` to be checked. Where a program has both, the older module's file is judged like any other.
var CorrectnessRequireJsonDecode = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-json-decode",

	// `JSON` is known by the symbol its name resolves to, and the program's nexus by what its module exports.
	NeedsTypeChecker: true,

	// Each module's file is where the program's `paths` map its name, a compiler option, and whether it exports both
	// calls is a read of that other file, so their text is the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: jsonDecodeFingerprint,

	// The file of the module the program has is declined by its path.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		judgment := newJsonDecodeCapabilityJudgment(ruleContext, ruleContext.Program)
		if judgment.isProgramsModuleFile(ruleContext.SourceFile.FileName().AsString()) {
			return nil
		}
		return rule.Listeners{
			ast.KindPropertyAccessExpression: judgment.checkPropertyAccess,
			ast.KindElementAccessExpression:  judgment.checkElementAccess,
			ast.KindObjectBindingPattern:     judgment.checkBindingPattern,
			ast.KindObjectLiteralExpression:  judgment.checkAssignmentPattern,
		}
	},
}

// jsonDecodeFingerprint is the rule's program fingerprint: the path and text of each file either module's name maps
// to.
func jsonDecodeFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	moduleNames := make([]string, 0, len(jsonDecodeModules))
	for _, module := range jsonDecodeModules {
		moduleNames = append(moduleNames, module.name)
	}
	return mapped_module.FilesContentFingerprint(program, moduleNames)
}
