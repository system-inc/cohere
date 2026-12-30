package nexus

import (
	"crypto/sha256"
	"fmt"
	"regexp"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// environmentVariableCapabilityModule is the module nexus's environment variables live in, as every file imports it.
const environmentVariableCapabilityModule = "@nexus/source/environment/EnvironmentVariables"

// environmentVariableGlobal is the global whose environment variables the rule reports a reach into.
const environmentVariableGlobal = "process"

// environmentVariableCapabilityName is the object the module exports as nexus's EnvironmentVariables, and the name
// every fix calls through.
const environmentVariableCapabilityName = "EnvironmentVariables"

// environmentVariableCapabilityGet is the member of nexus's EnvironmentVariables that reads one variable of those in
// effect, environmentVariableCapabilityAll the member that reads all of them, and environmentVariableCapabilitySet the
// member that sets or removes one.
const (
	environmentVariableCapabilityGet = "get"
	environmentVariableCapabilityAll = "all"
	environmentVariableCapabilitySet = "set"
)

// newEnvironmentVariableMessage is one way code reaches the machine's environment variables, as the rule reports it:
// its message by id, whose wording lives in
// `policy/messages/typescript/correctness-require-environment-variable.json`, naming the one member that stands in for
// the reach.
func newEnvironmentVariableMessage(id string, member string) capabilityMessage {
	return newCapabilityMessage("nexus/correctness-require-environment-variable", id, []string{member})
}

// environmentVariableReplacementTexts are the messages of a rewrite the rule suggests, since the call it writes isn't
// shown to have the type of the reach it replaces.
var environmentVariableReplacementTexts = newReplacementTexts("nexus/correctness-require-environment-variable")

// The reaches the rule reports, each its message. A read of one variable, a read of all of them, and an assignment of
// one written as a statement are fixed; a variable read more than once in one scope, a delete and a write of the whole
// object are not.
var (
	environmentVariableRead = newEnvironmentVariableMessage("environmentVariable",
		environmentVariableCapabilityGet)
	environmentVariableReadAgain = newEnvironmentVariableMessage("repeatedEnvironmentVariable",
		environmentVariableCapabilityGet)
	environmentVariableReadAll = newEnvironmentVariableMessage("environmentVariables",
		environmentVariableCapabilityAll)
	environmentVariableSet = newEnvironmentVariableMessage("setEnvironmentVariable",
		environmentVariableCapabilitySet)
	environmentVariableDelete = newEnvironmentVariableMessage("deleteEnvironmentVariable",
		environmentVariableCapabilitySet)
	environmentVariableWriteAll = newEnvironmentVariableMessage("writeEnvironmentVariables",
		environmentVariableCapabilitySet)
)

// CorrectnessRequireEnvironmentVariable reports code that reaches the machine's own environment variables rather than
// those its run was handed. nexus gives every reach into the world a capability, an object code calls in place of the
// platform, so a test or a simulated world can hand in a pretend one: `EnvironmentVariables.get(name)` from
// `@nexus/source/environment/EnvironmentVariables` reads a variable of those in effect: the process's in Node, a
// Worker's bindings in a Cloudflare Worker, a test case's own dictionary in a test. A direct `process.env.NAME` reads
// the machine's whatever the run was handed, so a test that sets a variable for its case is ignored, a Worker that has
// no process has nothing there to read, and a direct assignment changes the variable for every test that shares the
// machine's process.
//
//	invalid: const home = process.env.HOME;                 fix: EnvironmentVariables.get('HOME')
//	invalid: const value = process.env[name];               fix: EnvironmentVariables.get(name)
//	invalid: process.env.MODE = 'quiet';                    fix: EnvironmentVariables.set('MODE', 'quiet')
//	invalid: spawn(command, { env: { ...process.env } });   fix: EnvironmentVariables.all()
//	invalid: delete process.env.MODE;                       no fix
//	valid:   const home = EnvironmentVariables.get('HOME');
//	valid:   const mode = process.env.NODE_ENV;
//	valid:   const site = process.env.NEXT_PUBLIC_SITE_URL;   in a Next program
//
// # What it reports
//
// A use of `process.env` on the global `process`, written bare or through `globalThis`. The receiver is known by the
// symbol the checker resolves its name to, which must be the global itself, the one the name resolves to with no
// scope around it, declared only in declaration files: `@types/node`'s. A local `const process`, a parameter or an
// import named `process`, or an `env` on any other object resolves to something else and is never reported.
//
// Each use is reported by what it does:
//
//   - A read of one variable, `process.env.NAME`, `process.env['NAME']` or `process.env[name]`.
//   - An assignment of one, `process.env.NAME = value`, and a compound one, `process.env.NAME ??= value`.
//   - A delete of one, `delete process.env.NAME`.
//   - A read of the whole object: handed to a program it starts, spread, looked through with `Object.keys`.
//   - A write of the whole object: `process.env = ...`, or the object handed to `Object.assign`,
//     `Reflect.deleteProperty` and the like, which write it.
//
// # What it never reports
//
// A read of a name the build writes the value of into the code it builds, by dotted name or string key, and a test of
// whether one is set, `'NODE_ENV' in process.env`. In code a bundler builds, `process.env.NODE_ENV` is not a read of
// any variable at all: the build replaces that exact spelling with a literal, so routed through EnvironmentVariables it
// can't be inlined, and a page, whose variables are only what the build wrote in, would answer nothing. The names are:
//
//   - `NODE_ENV`, in every program, since every bundler writes it in.
//   - `NEXT_RUNTIME` and any name that opens with `NEXT_PUBLIC_`, in a Next program, one with a file that imports
//     `next` or a path into it (next_js.ImportsNext, as `cohere:next` is detected). Outside one they are
//     variables like any other.
//   - Each name in the `buildInlinedEnvironmentVariables` option: the names the project's own build replaces with
//     literals, Structure's `STRUCTURE_ENV` among them. The option says what the build does, so a name on it is one
//     the build inlines, never a name excused from the rule.
//
// A write, a delete, a computed key, a destructured read and the object used whole are reported for every name, since
// a build inlines a read of one written-out name and nothing else.
//
// # The fix
//
// A read of one variable becomes `EnvironmentVariables.get(key)`: a string key as written, a dotted name quoted as the
// file quotes its strings, and a computed key's expression as written. A read of the whole object becomes
// `EnvironmentVariables.all()`. An assignment written as a statement, `process.env.NAME = value;`, becomes
// `EnvironmentVariables.set('NAME', value);`. Each reaches the variables in effect, which are the machine's own outside
// every run in Node, so the code does what it did until a run hands in others.
//
// A read's rewrite is a fix, applied with nobody reading it, only where the checker proves its type stays, and
// otherwise the same edit is a suggestion that names both types (reportReplacement). A Next program's `process.env`
// always has `NODE_ENV`, which `EnvironmentVariables.all()` doesn't promise, so the object read whole is a suggestion
// there. So is a variable read after it was assigned, which TypeScript has narrowed to the assigned value's type. An
// assignment written as a statement has a value nothing reads, so its rewrite is a fix.
//
// The fix writes the import of `EnvironmentVariables` when the file has none (namedImportEdit), joined with the
// replacement into one fix so a call never lands without its import, as nexus/correctness-require-clock writes its own.
// It offers no fix where `EnvironmentVariables` already means something else at the use, where a comment sits inside
// what the fix rewrites, in a script, in a `.cjs` or `.cts` file, CommonJS by its extension, where the import can't
// go, and in the capability's own module. Each is counted under a note that says why. A `.js` or `.ts` file its
// package.json makes CommonJS keeps its fix for now.
//
// Some writes are reported with no fix, each under a note. An assignment used as a value has no call to stand in for
// it, since `EnvironmentVariables.set` answers nothing. A compound assignment, an increment and a destructured write
// each read before they write, which is the caller's to spell. An assigned value that may be undefined is written by
// Node as the text "undefined", and `EnvironmentVariables.set` removes the variable instead, so which was meant is the
// caller's call. A delete is `EnvironmentVariables.set(name, undefined)`, and a write of the whole object has no single
// call: it is one EnvironmentVariables.set call for each name it changes. A read of the whole object in a file that
// also assigns `process.env` whole has no fix either: such a file saves the real object to put it back, and
// `EnvironmentVariables.all()` is a read-only view whose type can't be assigned to `process.env`.
//
// A variable read more than once in one function body, or in the module's top level outside every function, has no
// fix for any of its reads, under a note, and its message says to read it once into a local and test the local.
// `if (process.env.PORT) { port = parseInt(process.env.PORT, 10) }` relies on TypeScript narrowing the second read by
// the guard's, which it never does for a call's result, so rewriting one read or both leaves the use typed as possibly
// undefined. A variable is the same where its name is, dotted or a string key, or where its computed key is written
// the same. A read in a nested function is that function's own, and a variable read once keeps its fix.
//
// # Which programs
//
// Only one whose nexus has the capability: its `paths` map `@nexus/source/environment/EnvironmentVariables` to a file
// in the program that exports `EnvironmentVariables` as a value, read through the checker by name, whatever its members
// are. A project whose variables are still members of Process has no capability to be told of. Where
// `EnvironmentVariables` lacks the member a message names or a fix calls, the finding stays, names no member and has no
// fix, so no project is told to call what its nexus doesn't have. Those files, and everything they import, are the
// rule's program fingerprint.
//
// # Which files
//
// Every file, tests among them, since a test that reads the machine's variables is the test its own variables can't
// reach. nexus's own source is judged too, except where it reaches the real world on purpose: an adapter, a file
// exporting what fills one of nexus's adapter interfaces, and its `source/environment` folder, where the environments
// that hand every run the real world are built and where EnvironmentVariables and its adapters live,
// EnvironmentVariablesNativeAdapter among them. An adapter is told by what the file exports, read through the checker
// (adapter_interface.IsNexusAdapterFile), never by its name.
//
// Nor is a file Next loads its configuration through judged: next.config at the project root and every file it loads
// by a relative specifier, transitively (isInNextConfigurationClosure). Next loads it in Node before the program's path
// aliases resolve (Next issue 74140) and before any environment is entered, so nexus's EnvironmentVariables can't be
// reached there, and the machine's own variables are the ones it runs with. The closure is read from the program, so
// its members' paths join the program fingerprint.
//
// Nor is a file of nexus's own that Node loads before the loader that resolves aliases (isNexusFileBeforeLoader), as
// the runtime that installs that loader is: nexus's EnvironmentVariables is reached through an alias, so it can't be
// imported there.
var CorrectnessRequireEnvironmentVariable = rule.Rule[CorrectnessRequireEnvironmentVariableOptions]{
	Name: "nexus/correctness-require-environment-variable",

	// A reach is known by the symbol its receiver resolves to, and the fix asks what a name means at the use.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and whether it exports the
	// capability is a read of that other file, so its import closure is the program fingerprint, with whether any file
	// imports `next`, which decides the Next names. Whether the file is one next.config loads is where next.config's
	// imports resolve, this file's own when it is next.config. Whether a reach's type holds `any` stops at the types
	// the default library declares.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles |
		rule.ReadsDefaultLibrary,
	ProgramFingerprint: environmentVariableCapabilityFingerprint,
	TypeReach:          rule.TypeReachShapes,

	// nexus's environments are declined by their path, and its adapters by what they export.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(
		ruleContext rule.Context,
		options rule.Given[CorrectnessRequireEnvironmentVariableOptions],
	) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		if isAdapterOrEnvironmentFile(ruleContext, ruleContext.FilePathFromRoot()) {
			return nil
		}
		// Unconfigured, the option is empty, so the zero value is the rule's default.
		configured, _ := options.Read()
		judgment := &environmentVariableCapabilityJudgment{
			buildInlinedNames: configured.BuildInlinedEnvironmentVariables,
			program:           ruleContext.Program,
			capability: newCapabilityJudgment(
				ruleContext,
				ruleContext.Program,
				environmentVariableCapabilityModule,
				environmentVariableCapabilityName,
			),
			isLoadedBeforeNexus: func() bool {
				return isInNextConfigurationClosure(ruleContext.Program, ruleContext.SourceFile) ||
					isNexusFileBeforeLoader(ruleContext.Program, ruleContext.SourceFile)
			},
		}
		return rule.Listeners{
			ast.KindPropertyAccessExpression: judgment.checkPropertyAccess,
		}
	},
}

// CorrectnessRequireEnvironmentVariableOptions are what a project says of its own build.
type CorrectnessRequireEnvironmentVariableOptions struct {
	// BuildInlinedEnvironmentVariables are the names the project's build replaces with literals, each exact, whose
	// read by its written-out name is left alone as `NODE_ENV`'s is.
	BuildInlinedEnvironmentVariables []string `json:"buildInlinedEnvironmentVariables"`
}

// environmentVariableNamePattern is the shape of a name a build can inline: letters, digits and underscores, opening
// with no digit, so `process.env.NAME` can spell it. An empty name would match a computed key's, whose name is
// empty, and leave every computed read alone.
var environmentVariableNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// decodeCorrectnessRequireEnvironmentVariableOptions is the rule's options as the config wrote them, refused where a
// name on buildInlinedEnvironmentVariables is no environment variable name, so a config that lists one fails to load
// naming the entry rather than quieting reads it never meant.
func decodeCorrectnessRequireEnvironmentVariableOptions(
	raw []byte,
) (CorrectnessRequireEnvironmentVariableOptions, error) {
	decoded, decodeError := rule.DecodeOptionsInto[CorrectnessRequireEnvironmentVariableOptions]()(raw)
	if decodeError != nil {
		return decoded, decodeError
	}
	for index, name := range decoded.BuildInlinedEnvironmentVariables {
		if !environmentVariableNamePattern.MatchString(name) {
			return decoded, fmt.Errorf(
				"buildInlinedEnvironmentVariables[%d] is %q, which is no environment variable name: each entry is "+
					"a name a build inlines, letters, digits and underscores opening with no digit, as "+
					"`process.env.NAME` spells it",
				index,
				name,
			)
		}
	}
	return decoded, nil
}

// environmentVariableCapabilityFingerprint is the rule's program fingerprint: each file the module's name maps to, and
// everything those files import, whether the program is a Next program, and the path of each file next.config loads.
func environmentVariableCapabilityFingerprint(
	program rule.Program,
	_ rule.Given[CorrectnessRequireEnvironmentVariableOptions],
) [sha256.Size]byte {
	fingerprint := mapped_module.FilesContentFingerprint(program, []string{environmentVariableCapabilityModule})
	if environmentVariableProgramIsNext(program) {
		fingerprint = sha256.Sum256(append(fingerprint[:], "next"...))
	}
	return nextConfigurationClosureFingerprint(program, fingerprint)
}
