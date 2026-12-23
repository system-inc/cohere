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

// The rule's messages, whose wording lives in `policy/messages/typescript/correctness-no-raw-json.json`. Each that
// sends a file to `Json` has a phrase that names the calls the program's `Json` has, and the module alone where it has
// none. A raw call's has another, said only in a file that may run before our loader, on when raw JSON's home is right.
var (
	rawJsonParseText               = policy.MessageOf("nexus/correctness-no-raw-json", "jsonParse")
	rawJsonParseThroughMembers     = rawJsonParseText.Option("parseInstead", "members")
	rawJsonParseThroughModule      = rawJsonParseText.Option("parseInstead", "module")
	rawJsonParseEarly              = rawJsonParseText.Option("parseBeforeLoader", "early")
	rawJsonParseLate               = rawJsonParseText.Option("parseBeforeLoader", "late")
	rawJsonStringifyText           = policy.MessageOf("nexus/correctness-no-raw-json", "jsonStringify")
	rawJsonStringifyThroughMembers = rawJsonStringifyText.Option("stringifyInstead", "members")
	rawJsonStringifyThroughModule  = rawJsonStringifyText.Option("stringifyInstead", "module")
	rawJsonStringifyEarly          = rawJsonStringifyText.Option("stringifyBeforeLoader", "early")
	rawJsonStringifyLate           = rawJsonStringifyText.Option("stringifyBeforeLoader", "late")
	rawJsonParseUnderJsonText      = policy.MessageOf("nexus/correctness-no-raw-json", "jsonParseUnderJson")
	rawJsonStringifyUnderJsonText  = policy.MessageOf("nexus/correctness-no-raw-json", "jsonStringifyUnderJson")
	rawJsonHomeText                = policy.MessageOf("nexus/correctness-no-raw-json", "nativeJsonImport")
	rawJsonHomeThroughMembers      = rawJsonHomeText.Option("homeInstead", "members")
	rawJsonHomeThroughModule       = rawJsonHomeText.Option("homeInstead", "module")
)

// CorrectnessNoRawJson reports a use of `JSON.parse` or `JSON.stringify` on the global `JSON` outside nexus's JSON
// module, `@nexus/source/serialization/Json`, the one place a program's JSON text is written and read, the way Node's
// file system and `Buffer` are reached only through their nexus modules. `JSON.parse` answers `any`, and that `any`
// flows unchecked into every read downstream, where most no-unsafe findings come from: `Json.deserialize(text,
// context, Schema)` answers an outcome, its value checked by the schema where one is given and `unknown` where none
// is, and `Json.deserializeOrThrow` throws with the input's name. `JSON.stringify` written in one place means how a
// value becomes JSON text is decided once, through `Json.serialize`. Where nexus keeps the platform's calls in a file
// of their own, `NativeJson`, that file is the one place in the module's stead, and importing it is reported in every
// file that could import `Json`.
//
//	invalid: const body = JSON.parse(text);
//	invalid: const text = JSON.stringify(order);
//	invalid: lines.map(JSON.parse);
//	invalid: const { stringify } = JSON;
//	invalid: import { NativeJson } from '@nexus/source/serialization/NativeJson';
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
// Each import that loads raw JSON's home as well, `import()`, `require()` and a re-export among them, in a file that
// could import `Json`. See "Who may import the home".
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
// nexus where it has those, and the module alone where it has neither.
//
// # Which files
//
// Every file, tests and nexus's adapters among them, since `JSON` reaches nothing of the world that an adapter stands
// in for. Only the one place is declined: raw JSON's home where the program's `paths` map
// `@nexus/source/serialization/NativeJson` to a file, which leaves the module's own file judged like any other, and the
// module's own file where they don't. Each is known by the name the `paths` give it, never by a folder's name, so a
// project's own `serialization/Json.ts` is judged.
//
// # Who may import the home
//
// A file that can't import `Json`, which is one of two:
//
//   - The module's own file, or one it loads before it runs, which would import in a circle. It may import the home by
//     its alias as well.
//   - A file that loads no module through one of the program's aliases before it runs (importsValueThroughAlias), by a
//     relative path. Node may load it before the loader that resolves aliases, and a file that does import through one
//     is proof the loader is there. nexus/import-require-path-alias lets that path climb as far as it must.
//
// A raw call in the first kind of file is sent to the home. In the second it is sent to `Json`, with when the home is
// right instead, since nothing in the program says which files Node loads first.
//
// What it can't see: a file that runs after the loader, imports by relative paths alone and uses the home anyway; and
// the platform's calls handed on by a file that may import the home, in a re-export or an object of its own.
var CorrectnessNoRawJson = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-no-raw-json",

	// `JSON` is known by the symbol its name resolves to, and the calls a message names by what the module exports.
	NeedsTypeChecker: true,

	// The module's file and the home are where the program's `paths` map their names, a compiler option. The calls the
	// module has, and the files it loads, are a read of other files, so they are the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: rawJsonFingerprint,
	TypeReach:          rule.TypeReachShapes,

	// The one place raw JSON belongs is declined by its path, and so is a file that neither writes `JSON` nor loads the
	// home.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		judgment := newRawJsonJudgment(ruleContext, ruleContext.Program)
		homeImports := judgment.homeImports()
		// Every raw call spells `JSON` somewhere in the file, so a file without the word has none, and most files are
		// declined here. This only saves time: without it the listeners find nothing in such a file either, so no
		// finding changes.
		if len(homeImports) == 0 && !strings.Contains(ruleContext.SourceFile.Text(), rawJsonGlobal) {
			return nil
		}
		if judgment.isRawJsonPlace(ruleContext.SourceFile.FileName().AsString()) {
			return nil
		}
		return rule.Listeners{
			ast.KindSourceFile:               func(*ast.Node) { judgment.checkHomeImports(homeImports) },
			ast.KindPropertyAccessExpression: judgment.checkPropertyAccess,
			ast.KindElementAccessExpression:  judgment.checkElementAccess,
			ast.KindObjectBindingPattern:     judgment.checkBindingPattern,
			ast.KindObjectLiteralExpression:  judgment.checkAssignmentPattern,
		}
	},
}

// rawJsonFingerprint is the rule's program fingerprint: the file the module's name maps to and everything it imports,
// for the calls a message names and the files the module loads, and whether raw JSON's home is there.
func rawJsonFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	module := mapped_module.FilesContentFingerprint(program, []string{jsonModule})
	home := mapped_module.FilesFingerprint(program, []string{nativeJsonModule})
	return sha256.Sum256(append(module[:], home[:]...))
}
