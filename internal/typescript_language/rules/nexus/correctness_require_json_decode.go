package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// jsonDecodeModule is the module nexus decodes JSON text in, as every file imports it.
const jsonDecodeModule = "@nexus/source/serialization/Json"

// jsonDecodeName and jsonDecodeOrThrowName are the two calls the module exports that every message names: one answers
// an outcome, the other throws with the input's name.
const (
	jsonDecodeName        = "decodeJson"
	jsonDecodeOrThrowName = "decodeJsonOrThrow"
)

// jsonParseGlobal and jsonParseProperty spell the platform call the rule reports, `JSON.parse`.
const (
	jsonParseGlobal   = "JSON"
	jsonParseProperty = "parse"
)

// jsonParseText is the rule's one message, whose wording lives in
// `policy/messages/correctness-require-json-decode.json`.
var jsonParseText = policy.MessageOf("nexus/correctness-require-json-decode", "jsonParse")

// CorrectnessRequireJsonDecode reports a use of `JSON.parse` on the global `JSON`, sent to nexus's
// `@nexus/source/serialization/Json`. `JSON.parse` answers `any`, and that `any` flows unchecked into every read
// downstream, where most no-unsafe findings come from. `decodeJson(text, context, isValue)` answers an outcome, its
// value checked by a guard where one is given and `unknown` where none is, and `decodeJsonOrThrow` throws with the
// input's name, so the text's shape is checked where it enters.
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
// so code reading the result stops type-checking until it checks the shape; `decodeJson` answers an outcome rather than
// throwing; `decodeJsonOrThrow` throws an `Error` naming the input rather than a `SyntaxError`; and neither takes a
// reviver. Which guard fits, and what to name the input, is the caller's judgment.
//
// # Which programs
//
// Only one whose nexus has the module: its `paths` map `@nexus/source/serialization/Json` to a file in the program that
// exports `decodeJson` and `decodeJsonOrThrow` as values, read through the checker by name, so a project on an older
// nexus, which parses JSON elsewhere or not at all, is never told to call what its nexus doesn't have. Those files,
// each by its path and its text, are the rule's program fingerprint.
//
// # Which files
//
// Every file, tests and nexus's adapters among them, since `JSON.parse` reaches nothing of the world that an adapter
// stands in for. Only the module's own file is declined, the one place all JSON text enters through `JSON.parse` to be
// checked.
var CorrectnessRequireJsonDecode = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-json-decode",

	// `JSON` is known by the symbol its name resolves to, and the program's nexus by what its module exports.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and whether it exports both
	// calls is a read of that other file, so its text is the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: jsonDecodeFingerprint,

	// The module's own file is declined by its path.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		judgment := &jsonDecodeCapabilityJudgment{
			decode: newCapabilityJudgment(
				ruleContext,
				ruleContext.Program,
				jsonDecodeModule,
				jsonDecodeName,
				nil,
			),
			decodeOrThrow: newCapabilityJudgment(
				ruleContext,
				ruleContext.Program,
				jsonDecodeModule,
				jsonDecodeOrThrowName,
				nil,
			),
		}
		if isMappedModuleFile(
			judgment.decode.modulePaths,
			judgment.decode.caseSensitive,
			ruleContext.SourceFile.FileName().AsString(),
		) {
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

// jsonDecodeFingerprint is the rule's program fingerprint: the path and text of each file the module's name maps to.
func jsonDecodeFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mappedModuleFilesContentFingerprint(program, []string{jsonDecodeModule})
}
