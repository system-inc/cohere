package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// randomCapabilityModule is the module nexus's random draws live in, as every file imports it.
const randomCapabilityModule = "@nexus/source/security/Random"

// randomCapabilityName is the object the module exports as nexus's Random, and the name every fix calls through.
const randomCapabilityName = "Random"

// randomCapabilityFraction is the member of nexus's Random that draws a fraction as `Math.random()` answers one, and
// randomCapabilityUuid the member that draws a version 4 UUID.
const (
	randomCapabilityFraction = "fraction"
	randomCapabilityUuid     = "uuid"
)

// randomDraw is one way code draws from the machine's random, as the rule reports it: its message, whose wording lives
// in `policy/messages/typescript/correctness-require-random.json`, and the member whose call replaces it, empty where
// there is none.
type randomDraw struct {
	message capabilityMessage
	called  string
}

// randomReplacementTexts are the messages of a rewrite the rule suggests, since the draw it writes isn't shown to have
// the type of the draw it replaces.
var randomReplacementTexts = newReplacementTexts("nexus/correctness-require-random")

// The draws the rule reports. `crypto.getRandomValues(...)` has no fix: which of the draws `Random` offers fits the
// array it fills is the caller's judgment.
var (
	randomMathRandom = randomDraw{
		message: newCapabilityMessage("nexus/correctness-require-random", "mathRandom",
			[]string{randomCapabilityFraction}),
		called: randomCapabilityFraction,
	}
	randomCryptoRandomUuid = randomDraw{
		message: newCapabilityMessage("nexus/correctness-require-random", "randomUuid",
			[]string{randomCapabilityUuid}),
		called: randomCapabilityUuid,
	}
	randomGetRandomValues = randomDraw{
		message: newCapabilityMessage("nexus/correctness-require-random", "getRandomValues",
			[]string{"bytes", "fillBytes", "fillWords"}),
	}
)

// CorrectnessRequireRandom reports code that draws from the machine's random itself rather than the random its run was
// handed. nexus gives every reach into the world a capability, an object code calls in place of the platform, so a test
// or a simulated world can hand in a pretend one: `Random` from `@nexus/source/security/Random` draws from the random
// runWithRandom handed the work, a test case's seeded random among them. A direct `Math.random()` draws from the
// machine whatever the run was handed, so a run can't be replayed from its seed, and a failure that hung on a draw
// can't be drawn again.
//
//	invalid: const jitter = Math.random() * 100;            fix: Random.fraction() * 100
//	invalid: const identifier = crypto.randomUUID();        suggestion: Random.uuid()
//	invalid: crypto.getRandomValues(bytes);                 no fix
//	valid:   const jitter = Random.fraction() * 100;
//	valid:   const keyMaterial = Random.bytes(32, RandomNativeAdapter.fillBytes);
//
// # What it reports
//
// A call of `Math.random()`, `crypto.randomUUID()` or `crypto.getRandomValues(...)`, each written on the bare global
// or through `globalThis`, `globalThis.crypto.randomUUID()`. The receiver is known by the symbol the checker resolves
// its name to, which must be the global itself, the one the name resolves to with no scope around it, declared only in
// declaration files: the standard library's, the DOM's or `@types/node`'s. A local `const Math`, a parameter named
// `crypto`, an import of Node's `crypto` module, or a method named `random` on any other object resolves to something
// else and is never reported.
//
// # The fix
//
// `Math.random()` becomes `Random.fraction()`, a number from 0 up to but not including 1 as Math.random answers, and
// `crypto.randomUUID()` becomes `Random.uuid()`, a version 4 UUID in the same lowercase form. Each draws from the
// random in effect, which is the machine's own cryptographic source outside every run, so the code does what it did
// until a run hands in another random.
//
// Each is a fix, applied with nobody reading it, only where the checker proves the draw's type stays, and otherwise the
// same edit is a suggestion that names both types (reportReplacement). `crypto.randomUUID()` answers a type of its own,
// a string of five parts, where `Random.uuid()` answers a `string`, so that rewrite is a suggestion.
//
// The fix writes the import of `Random` when the file has none (namedImportEdit), joined with the replacement into one
// fix so a call never lands without its import, as nexus/correctness-require-clock writes its own. It offers no fix
// where `Random` already means something else at the call, where a comment sits inside the draw, in a script, in a
// `.cjs` or `.cts` file, CommonJS by its extension, where the import can't go, and in the random's own module. Each is
// counted under a note that says why.
//
// `crypto.getRandomValues(...)` has no fix: it fills a typed array the caller made, of any width, in place, and
// `Random` draws bytes with `Random.bytes(length)` and fills with `Random.fillBytes(bytes)` or
// `Random.fillWords(words)`, so which one fits is the caller's judgment, as is whether the draw is a secret, which
// draws from RandomNativeAdapter.
//
// # Which programs
//
// Only one whose nexus has the capability: its `paths` map `@nexus/source/security/Random` to a file in the program
// that exports `Random` as a value, read through the checker by name, whatever its members are. A project whose Random
// exports plain functions alone has no capability to be told of. Where `Random` lacks a member a message names or a fix
// calls, the finding stays, names no member and has no fix, so no project is told to call what its nexus doesn't have.
// Those files, and everything they import, are the rule's program fingerprint.
//
// # Which files
//
// Every file, tests among them, since a test that draws from the machine is the test its seed can't replay. nexus's
// own source is judged too, except where it reaches the real world on purpose: an adapter, a file exporting what fills
// one of nexus's adapter interfaces, RandomNativeAdapter among them, and its `source/environment` folder, where the
// environments that hand every run the real random are built. An adapter is told by what the file exports, read
// through the checker (adapter_interface.IsNexusAdapterFile), never by its name.
var CorrectnessRequireRandom = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-require-random",

	// A draw is known by the symbol its receiver resolves to, and the fix asks what a name means at the call.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and whether it exports the
	// capability is a read of that other file, so its import closure is the program fingerprint. Whether a draw's type
	// holds `any` stops at the types the default library declares.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles |
		rule.ReadsDefaultLibrary,
	ProgramFingerprint: randomCapabilityFingerprint,
	TypeReach:          rule.TypeReachShapes,

	// nexus's environments are declined by their path, and its adapters by what they export.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		if isAdapterOrEnvironmentFile(ruleContext, ruleContext.FilePathFromRoot()) {
			return nil
		}
		judgment := &randomCapabilityJudgment{
			capability: newCapabilityJudgment(
				ruleContext,
				ruleContext.Program,
				randomCapabilityModule,
				randomCapabilityName,
			),
		}
		return rule.Listeners{
			ast.KindCallExpression: judgment.checkCall,
		}
	},
}

// randomCapabilityFingerprint is the rule's program fingerprint: each file the module's name maps to, and everything
// those files import.
func randomCapabilityFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program, []string{randomCapabilityModule})
}
