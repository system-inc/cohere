// Package incremental re-exports typescript-go's incremental build machinery.
//
// Hand-written rather than generated, for the same reason the parser and format shims are:
// internal/typescript_language/tools/generate_shims covers the packages a headless linter needed, and incremental was
// not among them because a linter that always checks everything has no use for change detection.
//
// Note this is internal/execute/incremental, which lives inside the CLI driver rather than
// beside the compiler. That placement is the reason it was easy to miss: a search for
// internal/incremental finds nothing.
//
// What this buys, measured on the ahra tree rather than assumed: tsgo --noEmit --incremental
// costs 2.11s cold and 0.85s warm, so the mechanism is worth ~1.26s to the compiler that
// ships it. What it does not buy is a warm program. ReadBuildInformationProgram returns a *Program
// whose `program` field is nil (incremental.go:44-62), GetProgram panics on that path
// (program.go:110), and upstream calls compiler.NewProgram unconditionally right after
// reading the build info (tsc.go:304-310). The build info is a change-detection input, not a
// graph you load instead of building.
//
// One thing that looks alarming and is not, because the first version of this comment got it
// backwards and a reader deserves the corrected form rather than the scary one.
//
// The build info our tree produces carries no semanticDiagnosticsPerFile at all, and neither
// does one from a fresh --noEmit --incremental run: verified on two artifacts, both with
// fileNames 9,982 matching program size. That is normal, and it does not mean the cache is
// inert.
//
// The skip does not replay stored diagnostics. It runs on content hashes. On load,
// setSemanticDiagnostics (buildinfotosnapshot.go:152-159) seeds an empty "no diagnostics"
// entry for every file not in changedFilesSet, and changedFilesSet is computed by comparing
// each file's hash against oldFileInfo.version (programtosnapshot.go:104-110). Then
// collectSemanticDiagnosticsOfAffectedFiles (program.go:290-303) checks only files missing
// from that map. So an unchanged file is seeded clean and never re-checked, which is where
// the 2.11s to 0.85s comes from.
//
// The practical consequence for a caller: do not treat an empty semanticDiagnosticsPerFile as
// a cold cache, and do not go looking for stored diagnostics to replay. Hand the machinery a
// build info and a freshly built program, and the signatures do the work.
package incremental

import (
	"context"
	_ "unsafe" // for go:linkname

	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/execute/incremental"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

// Program is the incremental wrapper around a compiler program. Its `program` field is nil
// when it came from ReadBuildInformationProgram, so treat it as change detection rather than a graph.
type Program = incremental.Program

// BuildInfo is the parsed .tsbuildinfo. Read IsValidVersion and IsIncremental before trusting
// it: ReadBuildInformationProgram returns nil for either failure, and a nil here means "rebuild
// everything" rather than "something went wrong".
type BuildInfo = incremental.BuildInfo

// BuildInfoReader reads a .tsbuildinfo from disk through a compiler host.
type BuildInfoReader = incremental.BuildInfoReader

// Host is the incremental machinery's view of the filesystem.
type Host = incremental.Host

// NewBuildInformationReader builds a reader over a compiler host.
func NewBuildInformationReader(host compiler.CompilerHost) BuildInfoReader {
	return incremental.NewBuildInfoReader(host)
}

// ReadBuildInformationProgram loads the previous run's change-detection state. Returns nil when no
// build info exists, its version does not match, or it was not written incrementally.
func ReadBuildInformationProgram(
	configuration *tsoptions.ParsedCommandLine,
	reader BuildInfoReader,
	host compiler.CompilerHost,
) *Program {
	return incremental.ReadBuildInfoProgram(configuration, reader, host)
}

// CreateHost adapts a compiler host for the incremental machinery.
func CreateHost(compilerHost compiler.CompilerHost) Host {
	return incremental.CreateHost(compilerHost)
}

// NewProgram wraps a built program in the incremental machinery, computing what changed
// against oldProgram. Pass nil for oldProgram on a cold run.
//
// The wrap is where change detection happens: programToSnapshot hashes every file and
// compares against the old snapshot's versions, so the returned Program already knows its
// changed set before anything is checked.
//
// nestedEmitNow is a clock for project-reference builds and nil is correct for a one-shot
// check. testing populates an extra diagnostics-inspection struct and should stay false
// outside upstream's own tests.
func NewProgram(program *compiler.Program, oldProgram *Program, host Host) *Program {
	return incremental.NewProgram(program, oldProgram, host, nil, false)
}

// EmitBuildInformation serializes the build info and hands its text to write, and emits nothing else: no
// JavaScript, no declarations, and no file of its own.
//
// It calls upstream's build-info emit directly rather than Program.Emit, because Emit writes only the
// build info when the config says noEmit and emits every file otherwise. A composite or incremental
// tsconfig without noEmit would have its JavaScript, declarations and build info written beside it,
// into the tree being judged.
//
// The text is written wherever write puts it, never at the config's own build-info path, which is
// inside the project (beside the tsconfig, or under its outDir). The file names inside the text are
// still relative to that path, as ReadBuildInformationProgram expects when the text is read back.
//
// Returns nil when there was nothing to write: no build-info path for this config, or a snapshot that
// has not changed since it was read. A result's diagnostics include a failed write, which must not
// pass silently, since the next run would then be cold while this one reported success.
func EmitBuildInformation(
	callerContext context.Context,
	program *Program,
	write func(text string) error,
) *compiler.EmitResult {
	return emitBuildInfo(program, callerContext, compiler.EmitOptions{
		WriteFile: func(_ tspath.RootedFilePath, text string, _ *compiler.WriteFileData) error {
			return write(text)
		},
	})
}

// Unsafe: binds upstream's unexported method Program.emitBuildInfo, the build-info half of Program.Emit
// with none of the file emit around it. Its parameters are unnamed, since a declaration with no body reads
// none. Upstream names them, after the receiver: ctx, options.
//
//go:linkname emitBuildInfo github.com/microsoft/TypeScript/tsc/internal/execute/incremental.(*Program).emitBuildInfo
func emitBuildInfo(*incremental.Program, context.Context, compiler.EmitOptions) *compiler.EmitResult
