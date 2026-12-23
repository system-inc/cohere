package nexus

import (
	"crypto/sha256"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// schemaSerializationRule is the rule's name, which its messages are kept under.
const schemaSerializationRule = "nexus/correctness-require-schema-serialization"

// The modules the rule reads: nexus's JSON module and the object it exports, and the module of the class every schema
// extends, which holds the helpers. SchemaInterface's module is schemaInterfaceModule.
const (
	schemaSerializationJsonModule = "@nexus/source/serialization/Json"
	schemaSerializationJsonName   = "Json"
	schemaSerializationBaseModule = "@nexus/source/schema/BaseSchema"
	schemaSerializationBaseName   = "BaseSchema"
)

// The members of a schema: the pair that keeps a value's structure, and the pair that goes all the way to JSON text and
// back, which the rule sends a crossing to.
const (
	schemaSerializationEncode      = "encode"
	schemaSerializationDecode      = "decode"
	schemaSerializationSerialize   = "serialize"
	schemaSerializationDeserialize = "deserialize"
)

// The calls of `Json` a crossing is written with, each by every name nexus has given it: the plain write, the read that
// answers an outcome, and the read that throws. They say what a call written here does, and never whether a program is
// judged.
var (
	schemaSerializationWrites       = map[string]bool{"serialize": true, "encode": true}
	schemaSerializationReads        = map[string]bool{"deserialize": true, "decode": true}
	schemaSerializationReadsOrThrow = map[string]bool{"deserializeOrThrow": true, "decodeOrThrow": true}
)

// CorrectnessRequireSchemaSerialization reports code that takes a schema's value to JSON text, or back, in two steps
// where the schema does both. A schema's `encode` answers the value as JSON holds it, an instant as its text, and its
// `serialize` answers that as JSON text; `decode` and `deserialize` are the way back. Written by hand, each crossing
// has to remember the schema's half, and one that forgets it writes a value its own schema can't read.
//
//	invalid: const text = Json.encode(OrderSchema.encode(order));       fix: OrderSchema.serialize(order)
//	invalid: const read = Json.decode(text);
//	         if(read.outcome === 'Invalid') return decodeFailure('not JSON');
//	         return OrderSchema.decode(read.value);                     suggestion: OrderSchema.deserialize(text)
//	valid:   const text = OrderSchema.serialize(order);
//	valid:   const order = OrderSchema.deserialize(text);
//
// # What it reports
//
//   - A write: `Json`'s write, given one argument, a call of a schema's `encode` with one argument.
//   - A read: a schema's `decode`, given what `Json`'s read answered: the throwing read's value, as it is or through
//     one const, or the `value` of the outcome a const holds, once the code has tested that outcome.
//
// `Json` is the object nexus's JSON module exports, by its symbol, so an alias or a namespace import is the same object
// and another `Json` isn't. A schema is a value whose `encode` or `decode` is the one nexus's SchemaInterface or
// BaseSchema declares, or overrides it, so every subclass is one and a class with a method of that name isn't.
//
// # What it leaves alone
//
//   - `schema.parse(Json.decodeOrThrow(text, 'a booking'))`, since no helper of a schema's throws and names its input.
//   - A write whose site handles the value having no JSON text, by `??`, a test, or a declared type that admits
//     undefined: `serialize` throws there.
//   - A write given a replacer or an indent, and a read `Json` was given a schema for, which has checked its value.
//   - A read whose const is used again.
//   - A read whose code tells text that isn't JSON from a value of the wrong shape, as a socket that answers one with a
//     SyntaxError and the other with an InvalidMessageType does. Which of the two went wrong is information,
//     `deserialize` answers one Failure for both, and a rule that asked for it there would ask the code to throw that
//     away. Two answers that say one thing in different words, or of which one logs, count as different. Where the rule
//     can't show the two are the same it stays quiet and notes it, which `--verbose --coverage` counts.
//   - The throwing read, where the code tests the schema's outcome and does anything but throw for a wrong shape. A
//     store that rolls back on text that isn't JSON and starts over from a wrong shape tells the two apart on purpose.
//     It is noted the same way. A result returned, handed on whole or never tested is still reported.
//   - A cast of what `Json` read, which adamic/no-unchecked-cast refuses in the typescript and adamic sets.
//   - A const that isn't one: a `let`, a pattern, an exported name.
//
// # The edit
//
// A write is a fix where the checker shows that the call's type stays (reportReplacement) and that the value always has
// JSON text, and a suggestion anywhere else, one that says it throws. A read is only ever a suggestion, since it
// changes what happens to text that isn't JSON: the throwing read threw, naming what was being read, and the other
// answered `Json`'s Invalid, where a deserialize answers the schema's Failure. Each suggestion says its own. One that
// drops a const and its test is offered only where those and the decode are three statements in a row. No edit is
// offered over a comment it would drop, or through an optional call. Each of these is noted.
//
// # Which programs
//
// One whose `paths` map nexus's JSON module to a file that exports `Json`, and one of the schema modules to a file.
// Neither object's members decide it, so a rename in nexus never quiets the rule: where a program's schemas have no
// `serialize` or `deserialize`, the finding stays, names no member and has no edit. The three modules' files, and
// everything they import, are the rule's program fingerprint.
//
// # Which files
//
// Every file, tests among them, but the two modules the helpers are written in, BaseSchema's and `Json`'s, each known
// by where the program's `paths` map its name.
var CorrectnessRequireSchemaSerialization = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-schema-serialization",

	// `Json` and a schema are each known by a symbol, and a write's fix by the types on both sides of it.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,

	// Each module's file is where the program's `paths` map its name, a compiler option, and what it exports is a read
	// of that other file, so their import closure is the program fingerprint. Whether a call's type holds `any` stops
	// at the types the default library declares.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles |
		rule.ReadsDefaultLibrary,
	ProgramFingerprint: schemaSerializationFingerprint,

	// The helpers' own modules are declined by their path, and so is a file that never writes `Json`.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		// Every crossing calls `Json`, and a file spells that name even where it imports it under another. This only
		// saves time: the listeners find nothing in a file without it.
		if !strings.Contains(ruleContext.SourceFile.Text(), schemaSerializationJsonName) {
			return nil
		}
		judgment := newSchemaSerializationJudgment(ruleContext, ruleContext.Program)
		if judgment.isHelperModule(ruleContext.SourceFile.FileName().AsString()) {
			return nil
		}
		return rule.Listeners{
			ast.KindCallExpression: judgment.checkCall,
		}
	},
}

// schemaSerializationFingerprint is the rule's program fingerprint: each file the three modules' names map to, and
// everything those files import.
func schemaSerializationFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program, []string{
		schemaSerializationJsonModule,
		schemaInterfaceModule,
		schemaSerializationBaseModule,
	})
}
