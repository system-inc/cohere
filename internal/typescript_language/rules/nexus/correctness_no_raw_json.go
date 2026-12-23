package nexus

import (
	"crypto/sha256"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// jsonModule is the module nexus reads and writes JSON text in, as every file imports it, and jsonDoor the object it
// exports its calls on.
const (
	jsonModule = "@nexus/source/serialization/Json"
	jsonDoor   = "Json"
)

// rawJsonMembers are the calls of nexus's JSON module a message names: the one that writes JSON text, the one that
// reads it into an outcome, and the one that reads it or throws naming the input.
type rawJsonMembers struct {
	write       string
	read        string
	readOrThrow string
}

// rawJsonMemberSets are the spellings nexus's `Json` has for its calls, newest first, so one with both is named by the
// newer: serialize and deserialize, and encode and decode, which today's nexus has.
var rawJsonMemberSets = []rawJsonMembers{
	{write: "serialize", read: "deserialize", readOrThrow: "deserializeOrThrow"},
	{write: "encode", read: "decode", readOrThrow: "decodeOrThrow"},
}

// rawJsonGlobal, rawJsonParse and rawJsonStringify spell the platform calls the rule reports, `JSON.parse` and
// `JSON.stringify`.
const (
	rawJsonGlobal    = "JSON"
	rawJsonParse     = "parse"
	rawJsonStringify = "stringify"
)

// The rule's two messages, whose wording lives in `policy/messages/typescript/correctness-no-raw-json.json`. Each has
// a phrase that names the calls the program's `Json` has, and the module alone where it has none.
var (
	rawJsonParseText               = policy.MessageOf("nexus/correctness-no-raw-json", "jsonParse")
	rawJsonParseThroughMembers     = rawJsonParseText.Option("parseInstead", "members")
	rawJsonParseThroughModule      = rawJsonParseText.Option("parseInstead", "module")
	rawJsonStringifyText           = policy.MessageOf("nexus/correctness-no-raw-json", "jsonStringify")
	rawJsonStringifyThroughMembers = rawJsonStringifyText.Option("stringifyInstead", "members")
	rawJsonStringifyThroughModule  = rawJsonStringifyText.Option("stringifyInstead", "module")
)

// CorrectnessNoRawJson reports a use of `JSON.parse` or `JSON.stringify` on the global `JSON` outside nexus's JSON
// module, `@nexus/source/serialization/Json`, the one place a program's JSON text is written and read, the way Node's
// file system and `Buffer` are reached only through their nexus modules. `JSON.parse` answers `any`, and that `any`
// flows unchecked into every read downstream, where most no-unsafe findings come from: `Json.deserialize(text,
// context, Schema)` answers an outcome, its value checked by the schema where one is given and `unknown` where none
// is, and `Json.deserializeOrThrow` throws with the input's name. `JSON.stringify` written in one place means how a
// value becomes JSON text is decided once, through `Json.serialize`.
//
//	invalid: const body = JSON.parse(text);
//	invalid: const text = JSON.stringify(order);
//	invalid: lines.map(JSON.parse);
//	invalid: const { stringify } = JSON;
//	valid:   const body = Json.deserializeOrThrow(text, 'webhook payload', WebhookPayloadSchema);
//	valid:   const text = Json.serialize(order);
//
// # What it reports
//
// Each use of `parse` or `stringify` off the global `JSON`, called or not, since a call handed on as a callback
// reaches JSON the same: `JSON.parse`, `JSON?.stringify`, `globalThis.JSON.parse`, `JSON['stringify']`, and a
// destructuring that takes either from `JSON`, declared (`const { parse } = JSON`, `{ stringify: write }`,
// `{ ['parse']: read }`) or assigned (`({ parse } = JSON)`). `JSON` is known by the symbol the checker resolves it to,
// which must be the global itself, declared only in declaration files, so a local `JSON`, a parameter of that name or
// an import of a JSON5 library resolves to something else and is never reported. `JSON[key]` with a computed key, a
// rest element, and a nested pattern that reaches `JSON` through `globalThis` are not reported.
//
// # No fix
//
// `Json.deserialize` is not the same as `JSON.parse`: it answers `unknown` or a schema's type where `JSON.parse`
// answers `any`, so code reading the result stops type-checking until it checks the shape; it answers an outcome
// rather than throwing; `Json.deserializeOrThrow` throws an `Error` naming the input rather than a `SyntaxError`; and
// neither takes a reviver. Which schema fits, and what to name the input, is the caller's judgment. A write moves with
// an import of `Json` the file may not have, and whether a value has a schema to encode it first is the caller's too.
//
// # Which programs
//
// Only one whose nexus has its JSON module: its `paths` map `@nexus/source/serialization/Json` to a file in the
// program, so a project with no nexus is never told to call what it doesn't have. That is the rule's one gate. The
// message names the calls the program's `Json` has, read through the checker by name where the message is built:
// serialize, deserialize and deserializeOrThrow where it has them, the encode, decode and decodeOrThrow of today's
// nexus where it has those, and the module alone where it has neither. The module's file, and everything it imports,
// is the rule's program fingerprint.
//
// # Which files
//
// Every file, tests and nexus's adapters among them, since `JSON` reaches nothing of the world that an adapter stands
// in for. Only the module's own file is declined, by the name the program's `paths` give it, never by a folder's name,
// so a project's own `serialization/Json.ts` is judged.
var CorrectnessNoRawJson = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-no-raw-json",

	// `JSON` is known by the symbol its name resolves to, and the calls a message names by what the module exports.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and the calls it has are a read
	// of that other file, so its import closure is the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: rawJsonFingerprint,
	TypeReach:          rule.TypeReachShapes,

	// The module's own file is declined by its path, and so is a file that never writes `JSON`.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		// Every form the rule reports spells `JSON` somewhere in the file, so a file without the word has none, and
		// most files are declined before the program is read. This only saves time: without it the listeners find
		// nothing in such a file either, so no finding changes.
		if !strings.Contains(ruleContext.SourceFile.Text(), rawJsonGlobal) {
			return nil
		}
		judgment := newRawJsonJudgment(ruleContext, ruleContext.Program)
		if judgment.isModuleFile(ruleContext.SourceFile.FileName().AsString()) {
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

// rawJsonFingerprint is the rule's program fingerprint: the file the module's name maps to, and everything it imports.
func rawJsonFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program, []string{jsonModule})
}
