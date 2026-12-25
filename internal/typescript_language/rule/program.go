package rule

import (
	"crypto/sha256"
	"strings"
	"weak"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

const (
	ReadsCompilerOptions ProgramRead = 1 << iota
	ReadsDefaultLibrary
	ReadsModuleResolution
	ReadsOtherFiles
	ReadsDesignSystem
	ReadsFileLocation
)

// programReadNames names each read in a refusal.
var programReadNames = map[ProgramRead]string{
	ReadsCompilerOptions:  "ReadsCompilerOptions",
	ReadsDefaultLibrary:   "ReadsDefaultLibrary",
	ReadsModuleResolution: "ReadsModuleResolution",
	ReadsOtherFiles:       "ReadsOtherFiles",
	ReadsDesignSystem:     "ReadsDesignSystem",
	ReadsFileLocation:     "ReadsFileLocation",
}

// ProgramIdentity tells one program from another without handing out the program, so a rule may cache
// what it derived from a run and notice the next run, and cannot reach past its declaration through it.
//
// It holds the program weakly, so a cache that keeps one never keeps a replaced program in memory. Two are equal
// exactly when they name one program, even once it is gone: Go promises that a weak pointer never equals one made to
// an object that later took the same address, so a cache keyed on a freed program is never read for a new one.
type ProgramIdentity struct {
	program weak.Pointer[compiler.Program]
}

// identityOf is program's identity.
func identityOf(program *compiler.Program) ProgramIdentity {
	return ProgramIdentity{program: weak.Make(program)}
}

// Program is ctx.Program: the program, as far as a rule declared it reads it. Each method says which
// read it is.
type Program interface {
	// ReadsCompilerOptions.
	Options() *core.CompilerOptions
	GetCurrentDirectory() string
	UseCaseSensitiveFileNames() bool
	// ReadsCompilerOptions too: the `tests` folders Next serves as routes in the program (TestsRoutesOf), which the
	// findings key holds as a fact of its own (source_name.TestsRoutes.KeyFact).
	TestsRoutes() source_name.TestsRoutes

	// ReadsDefaultLibrary.
	IsSourceFileDefaultLibrary(path tspath.PathKey) bool
	DefaultLibraryPath() string

	// ReadsModuleResolution for the file the rule was handed, ReadsOtherFiles for any other.
	ResolveModule(file ast.HasFileName, specifier *ast.StringLiteralLike) ResolvedModule

	// ReadsModuleResolution: whether the compiler found file by searching node_modules, an installed
	// package's rather than one the program names or reaches by path.
	IsSourceFileFromExternalLibrary(file *ast.SourceFile) bool

	// ReadsOtherFiles, and ReadsModuleResolution too for the file the rule was handed: a hash of file's module format
	// and of how everything it imports resolved (program_facts.FileResolutions), and the files the program holds for
	// those. The hash names each path as FingerprintPath does.
	FileResolutions(file *ast.SourceFile) ([sha256.Size]byte, []*ast.SourceFile)

	// ReadsOtherFiles: for each module, by its path, the files that add to it and show nobody else anything
	// (program_facts.Augmenting), worked out at each call.
	Augmentations() map[tspath.PathKey][]*ast.SourceFile

	// ReadsOtherFiles: the shape the run took of file (program.FileShape), for a program fingerprint to hold in place
	// of its text. False for a rule that doesn't claim TypeReachShapes, whose fingerprint has to hold the text, and for
	// a file the run took no shape of.
	FileShape(file *ast.SourceFile) (string, bool)

	// ReadsOtherFiles, for any file, one parsed outside the program included: where moduleName would resolve if file
	// wrote it in place of specifier, by the compiler's own resolver under the program's options, for a fix that writes
	// a name the file doesn't import yet.
	// Nothing in the program holds the answer, since no import asked it, so a rule asking keys on it in its
	// ProgramFingerprint. Each path it tries is asked of the program's own file system, so a run records it.
	ResolveModuleNameInPlaceOf(
		file *ast.SourceFile,
		specifier *ast.StringLiteralLike,
		moduleName string,
	) ResolvedModule

	// ReadsOtherFiles.
	GetSourceFileForResolvedModule(fileName string) *ast.SourceFile
	SourceFiles() []*ast.SourceFile
	GetSourceFile(fileName string) *ast.SourceFile
	FileSystem() vfs.FS

	// ReadsDesignSystem: a file system that records every path it is asked about and refuses writes.
	DesignSystemFileSystem() *RecordingFileSystem

	// Identity reads nothing.
	Identity() ProgramIdentity
}

// ViewProgram gives one rule its view of program while it runs on sourceFile: every method outside the
// rule's ProgramReads panics, naming the rule and the read it did not declare. A nil program is a nil
// Program, so `ctx.Program == nil` still says the program could not be built.
func ViewProgram(program *compiler.Program, sourceFile *ast.SourceFile, subject Traits) Program {
	if program == nil {
		return nil
	}
	return &programView{
		program:    program,
		sourceFile: sourceFile,
		ruleName:   subject.Name,
		reads:      subject.ProgramReads,
		typeReach:  subject.TypeReach,
	}
}

// ViewProgramToFingerprint is the view a rule's ProgramFingerprint is computed through: no file is the rule's own, and
// shapeOf is the shape the run took of a file by its name, empty for one it took none of (Program.FileShape).
func ViewProgramToFingerprint(
	program *compiler.Program,
	shapeOf func(fileName string) string,
	subject Traits,
) Program {
	if program == nil {
		return nil
	}
	return &programView{
		program:   program,
		shapeOf:   shapeOf,
		ruleName:  subject.Name,
		reads:     subject.ProgramReads,
		typeReach: subject.TypeReach,
	}
}

// ViewProgramUnder is program, a rule's view, viewed instead under subject's name and declared reads, for the
// file the view was given: a shared derivation that runs one rule's own analysis on another rule's behalf reads
// the program as that rule declared, so the asking rule neither needs that rule's reads nor lends it its own. It
// is sound for the findings cache only where what subject reads is already in every key (compiler options, the
// default library), which its caller states. A program that is no view, a harness's or nil, is returned as it is.
func ViewProgramUnder(program Program, subject Traits) Program {
	view, isView := program.(*programView)
	if !isView {
		return program
	}
	view.live("ViewProgramUnder")
	return &programView{
		program:    view.program,
		sourceFile: view.sourceFile,
		shapeOf:    view.shapeOf,
		ruleName:   subject.Name,
		reads:      subject.ProgramReads,
		typeReach:  subject.TypeReach,
	}
}

// FingerprintPath is how a ProgramFingerprint names a file or directory so the hash holds wherever the tree
// sits: the findings key leaves out where the project is, so a copy taken with its cache replays what the
// original recorded (#cqzwpnc), and the hash is the same across fixtures built in different directories.
// Reading the current directory is ReadsCompilerOptions, so a rule calling this declares it.
//
// A path under the program's current directory is named from it. A path outside it is named by its whole
// path: a copy at another depth would otherwise name one directory with a different count of parent steps,
// and never match. Whole names keep what a rule's verdict can depend on: a path outside the tree contains none
// of its files, wherever the tree is, and a move that puts the path inside the tree or above it changes its
// name. A directory above the current one does contain the tree's files, at a place that depends on where the
// tree sits, so it is named by its whole path and the current directory's, and a fingerprint holding one moves
// with the tree: such a fingerprint replays only where it was recorded, which is where it is true.
//
// A path under the current directory is named by slicing off the directory and its separator, which
// allocates nothing. tspath's general answer splits both paths into components and joins them again, and
// a fingerprint names every file of the program, once per computation: on an edit run of a large project that was
// 1.6 GB (#9prvp67). The slice is the string tspath gives for a descendant, which
// TestFingerprintPathSlicesWhatTspathWouldJoin holds over a written tree of every shape a repository's
// names take, both ways a host can treat case. On a case-insensitive host a program's paths are canonical,
// lowercased, while the directory keeps its case, so the directory is compared as tspath lowers it; only an
// ASCII directory takes the slice, since ToFileNameLowerCase treats a few other characters specially.
// A directory spelled otherwise takes tspath's answer, and a path that answer places outside is named whole.
func FingerprintPath(program Program, path string) string {
	return fingerprintPathIn(program.GetCurrentDirectory(), path, program.UseCaseSensitiveFileNames())
}

// fingerprintPathIn is FingerprintPath in a program whose current directory is directory.
func fingerprintPathIn(directory string, path string, caseSensitive bool) string {
	inside, relative := fingerprintPathFrom(directory, path, caseSensitive)
	switch {
	case inside:
		return relative
	case strings.Trim(strings.ReplaceAll(relative, "..", ""), "/") == "":
		return path + " above " + directory
	}
	return path
}

// fingerprintPathFrom is path relative to directory, and whether that stays at or under it: the slice where it
// applies, as FingerprintPath's comment says, and tspath's answer otherwise.
func fingerprintPathFrom(directory string, path string, caseSensitive bool) (bool, string) {
	if inside, under := fingerprintPathUnder(directory, path, caseSensitive); under {
		return true, inside
	}
	relative := tspath.GetRelativePathFromDirectory(directory, path, caseSensitivity(caseSensitive))
	return relative != ".." && !strings.HasPrefix(relative, "../"), relative
}

// ProjectRoot is the directory the program's tsconfig sits in, where a project's root files live: its
// next.config, its root stylesheet. Reading the options and the current directory is ReadsCompilerOptions.
//
// `ConfigFilePath` rather than `GetCurrentDirectory`, because the working directory is where cohere was
// invoked from and the project root is where its config lives, and the two differ whenever anyone runs the
// linter from a parent directory. It falls back to the current directory when the program was built without a
// config file, which is what the in-memory test harnesses do.
func ProjectRoot(program Program) string {
	if options := program.Options(); options != nil && options.ConfigFilePath != "" {
		return tspath.GetDirectoryPath(options.ConfigFilePath.AsString())
	}
	return program.GetCurrentDirectory()
}

// fingerprintPathUnder is the part of path below directory, when path is a descendant and the bytes say so:
// exactly, or on a case-insensitive host against the directory lowered as tspath lowers ASCII.
func fingerprintPathUnder(directory string, path string, caseSensitive bool) (string, bool) {
	if directory == "" || len(path) <= len(directory) {
		return "", false
	}
	for index := 0; index < len(directory); index++ {
		character := directory[index]
		if character >= 0x80 {
			return "", false
		}
		if !caseSensitive && 'A' <= character && character <= 'Z' {
			character += 'a' - 'A'
		}
		if path[index] != character {
			return "", false
		}
	}
	rest := path[len(directory):]
	if strings.HasSuffix(directory, "/") {
		return rest, true
	}
	if inside, separated := strings.CutPrefix(rest, "/"); separated && inside != "" {
		return inside, true
	}
	return "", false
}

// caseSensitivity is a program's answer to UseCaseSensitiveFileNames as the CaseSensitivity tspath takes.
func caseSensitivity(caseSensitive bool) tspath.CaseSensitivity {
	if caseSensitive {
		return tspath.CaseSensitive
	}
	return tspath.CaseInsensitive
}
