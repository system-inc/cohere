package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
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

// randomCapabilityMembers are the members a program's Random must have to be judged, since every fix calls one of them.
var randomCapabilityMembers = []string{randomCapabilityFraction, randomCapabilityUuid}

// randomDraw is one way code draws from the machine's random, as the rule reports it: its message, and the call
// that replaces it, empty where there is none.
type randomDraw struct {
	id          string
	replacement string
}

// The draws the rule reports, each by its message. `crypto.getRandomValues(...)` has no fix: which of the draws
// `Random` offers fits the array it fills is the caller's judgment.
var (
	randomMathRandom = randomDraw{
		id:          "mathRandom",
		replacement: randomCapabilityName + "." + randomCapabilityFraction + "()",
	}
	randomCryptoRandomUuid = randomDraw{
		id:          "randomUuid",
		replacement: randomCapabilityName + "." + randomCapabilityUuid + "()",
	}
	randomGetRandomValues = randomDraw{id: "getRandomValues"}
)

// randomTexts are the rule's messages by id, whose wording lives in
// `policy/messages/typescript/correctness-require-random.json`.
var randomTexts = func() map[string]policy.MessageHandle {
	texts := map[string]policy.MessageHandle{}
	for _, draw := range []randomDraw{randomMathRandom, randomCryptoRandomUuid, randomGetRandomValues} {
		texts[draw.id] = policy.MessageOf("nexus/correctness-require-random", draw.id)
	}
	return texts
}()

// CorrectnessRequireRandom reports code that draws from the machine's random itself rather than the random its run was
// handed. nexus gives every reach into the world a capability, an object code calls in place of the platform, so a test
// or a simulated world can hand in a pretend one: `Random` from `@nexus/source/security/Random` draws from the random
// runWithRandom handed the work, a test case's seeded random among them. A direct `Math.random()` draws from the
// machine whatever the run was handed, so a run can't be replayed from its seed, and a failure that hung on a draw
// can't be drawn again.
//
//	invalid: const jitter = Math.random() * 100;            fix: Random.fraction() * 100
//	invalid: const identifier = crypto.randomUUID();        fix: Random.uuid()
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
// that exports `Random`, a value whose type has `fraction` and `uuid`, read through the checker by name, so a project
// on an older nexus, one whose Random exports plain functions alone among them, is never told to call what its nexus
// doesn't have. Those files, and everything they import, are the rule's program fingerprint.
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
	// capability is a read of that other file, so its import closure is the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: randomCapabilityFingerprint,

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
				randomCapabilityMembers,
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
