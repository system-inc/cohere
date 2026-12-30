package rule

import (
	"crypto/sha256"
	"fmt"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/program_facts"
)

type programView struct {
	program    *compiler.Program
	sourceFile *ast.SourceFile
	ruleName   string
	reads      ProgramRead
	typeReach  TypeReach

	// shapeOf is the shape the run took of a file, by name, nil outside a program fingerprint. See FileShape.
	shapeOf func(fileName string) string

	// ended is set once the file the view was given is over (ProgramViewSlot.Release).
	ended bool
}

// live panics if the view's file is over.
func (view *programView) live(method string) {
	if view.ended {
		// Invariant: a rule keeps what a Program answered, never the Program, so no call reaches a view
		// after its file ends; one that does is a rule bug, made loud here rather than read from a freed file.
		panic(fmt.Sprintf(
			"rule %s called Program.%s after the file it was given ended; a Program is good for its file only, so keep what it answered rather than the Program",
			view.ruleName,
			method,
		))
	}
}

// require panics unless the view is live and the rule declared read.
func (view *programView) require(read ProgramRead, method string) {
	view.live(method)
	if view.reads&read == 0 {
		// Invariant: every rule declares the Program reads it makes, which is what keys its cached findings;
		// an undeclared read would replay a stale verdict, so it stops the rule here instead.
		panic(fmt.Sprintf(
			"rule %s called Program.%s, which is %s, and declares ProgramReads %s; declare the read so the findings cache does not replay a stale verdict",
			view.ruleName,
			method,
			programReadNames[read],
			view.reads,
		))
	}
}

func (view *programView) Options() *core.CompilerOptions {
	view.require(ReadsCompilerOptions, "Options")
	return view.program.Options()
}

func (view *programView) GetCurrentDirectory() string {
	view.require(ReadsCompilerOptions, "GetCurrentDirectory")
	return view.program.GetCurrentDirectory().AsString()
}

func (view *programView) UseCaseSensitiveFileNames() bool {
	view.require(ReadsCompilerOptions, "UseCaseSensitiveFileNames")
	return view.program.UseCaseSensitiveFileNames()
}

func (view *programView) TestsRoutes() source_name.TestsRoutes {
	view.require(ReadsCompilerOptions, "TestsRoutes")
	return TestsRoutesOf(view.program)
}

func (view *programView) IsSourceFileDefaultLibrary(path tspath.PathKey) bool {
	view.require(ReadsDefaultLibrary, "IsSourceFileDefaultLibrary")
	return view.program.IsSourceFileDefaultLibrary(path)
}

func (view *programView) DefaultLibraryPath() string {
	view.require(ReadsDefaultLibrary, "DefaultLibraryPath")
	return view.program.Host().DefaultLibraryPath().AsString()
}

func (view *programView) ResolveModule(file ast.HasFileName, specifier *ast.StringLiteralLike) ResolvedModule {
	// Another file's imports are not in this file's fingerprint.
	if view.sourceFile == nil || file.FileName() != view.sourceFile.FileName() {
		view.require(ReadsOtherFiles, "ResolveModule on another file")
	} else {
		view.require(ReadsModuleResolution, "ResolveModule")
	}
	resolved := view.program.GetResolvedModuleFromModuleSpecifier(file, specifier)
	if resolved == nil && view.isOwnImport(file, specifier) {
		// Asked as the program asked for the file's other imports, by its module format and its project reference. It
		// reads the disk through the program, so what it finds and doesn't is on the run's record of its inputs. The
		// error is always nil in the compiler's own resolver, whose failed lookup answers an unresolved module.
		var resolveError error
		resolved, _, resolveError = compiler.ProgramNewResolver(view.program).ResolveModuleName(
			specifier.Text(),
			file.FileName(),
			view.program.GetModeForUsageLocation(file, specifier),
			view.program.GetRedirectForResolution(file),
		)
		if resolveError != nil {
			return ResolvedModule{}
		}
	}
	if resolved == nil || !resolved.IsResolved() {
		return ResolvedModule{}
	}
	return ResolvedModule{
		ResolvedFileName:        resolved.ResolvedFileName.AsString(),
		IsExternalLibraryImport: resolved.IsExternalLibraryImport,
		PackageName:             resolved.PackageId.Name,
	}
}

// isOwnImport is whether specifier is an import of the rule's own file. The program looks up every import of its files,
// so one it has no answer for is in a text that was parsed again, and a fix wrote its module's name. The name in a
// `require` call of a TypeScript file is no import, and leads nowhere in any program.
func (view *programView) isOwnImport(file ast.HasFileName, specifier *ast.StringLiteralLike) bool {
	return view.sourceFile != nil && file == ast.HasFileName(view.sourceFile) && specifier.Text() != "" &&
		slices.Contains(view.sourceFile.Imports(), specifier) && !ast.IsSourcePhaseImport(specifier.Parent)
}

func (view *programView) ResolveModuleNameInPlaceOf(
	file *ast.SourceFile,
	specifier *ast.StringLiteralLike,
	moduleName string,
) ResolvedModule {
	view.require(ReadsOtherFiles, "ResolveModuleNameInPlaceOf")
	// The error is always nil in the compiler's own resolver, whose failed lookup answers an unresolved module.
	resolved, _, resolveError := compiler.ProgramNewResolver(view.program).ResolveModuleName(
		moduleName,
		file.FileName(),
		view.program.GetModeForUsageLocation(file, specifier),
		nil,
	)
	if resolveError != nil || resolved == nil || !resolved.IsResolved() {
		return ResolvedModule{}
	}
	return ResolvedModule{
		ResolvedFileName:        resolved.ResolvedFileName.AsString(),
		IsExternalLibraryImport: resolved.IsExternalLibraryImport,
		PackageName:             resolved.PackageId.Name,
	}
}

func (view *programView) FileResolutions(file *ast.SourceFile) ([sha256.Size]byte, []*ast.SourceFile) {
	view.require(ReadsOtherFiles, "FileResolutions")
	if view.sourceFile != nil && file.FileName() == view.sourceFile.FileName() {
		view.require(ReadsModuleResolution, "FileResolutions on the rule's own file")
	}
	directory := view.program.GetCurrentDirectory().AsString()
	caseSensitive := view.program.UseCaseSensitiveFileNames()
	sum, paths := program_facts.FileResolutions(view.program, file.PathKey(), func(path string) string {
		if path == "" {
			// A file under no package.json, or an import that resolved to nothing.
			return ""
		}
		return fingerprintPathIn(directory, path, caseSensitive)
	})
	files := make([]*ast.SourceFile, 0, len(paths))
	for _, path := range paths {
		files = append(files, view.program.GetSourceFileByPath(path))
	}
	return sum, files
}

func (view *programView) Augmentations() map[tspath.PathKey][]*ast.SourceFile {
	view.require(ReadsOtherFiles, "Augmentations")
	return program_facts.Augmenting(view.program, view.program.SourceFiles())
}

func (view *programView) FileShape(file *ast.SourceFile) (string, bool) {
	view.require(ReadsOtherFiles, "FileShape")
	if view.typeReach != TypeReachShapes || view.shapeOf == nil {
		return "", false
	}
	shape := view.shapeOf(file.FileName().AsString())
	return shape, shape != ""
}

func (view *programView) IsSourceFileFromExternalLibrary(file *ast.SourceFile) bool {
	// Any file, not only this one. A file the tsconfig names is a root and always answers false, and every
	// other file is in the type fingerprint's global component with its answer folded in
	// (Graph.TypeFingerprints), so the key a type-aware rule is cached on already covers the read.
	view.require(ReadsModuleResolution, "IsSourceFileFromExternalLibrary")
	return view.program.IsSourceFileFromExternalLibrary(file)
}

func (view *programView) GetSourceFileForResolvedModule(fileName string) *ast.SourceFile {
	view.require(ReadsOtherFiles, "GetSourceFileForResolvedModule")
	// Upstream's own takes the compiler's resolved module, which a rule never holds (it holds this
	// package's ResolvedModule). This is the lookup it made by name before typed file paths: the file,
	// else the file a project reference redirects the name to.
	name := tspath.RootedFilePath(fileName)
	if file := view.program.GetSourceFile(name); file != nil {
		return file
	}
	if redirect := view.program.GetParseFileRedirect(name); redirect != "" {
		return view.program.GetSourceFile(redirect)
	}
	return nil
}

func (view *programView) SourceFiles() []*ast.SourceFile {
	view.require(ReadsOtherFiles, "SourceFiles")
	return view.program.SourceFiles()
}

func (view *programView) GetSourceFile(fileName string) *ast.SourceFile {
	view.require(ReadsOtherFiles, "GetSourceFile")
	return view.program.GetSourceFile(tspath.RootedFilePath(fileName))
}

func (view *programView) FileSystem() vfs.FS {
	view.require(ReadsOtherFiles, "FileSystem")
	return view.program.Host().FS()
}

func (view *programView) DesignSystemFileSystem() *RecordingFileSystem {
	view.require(ReadsDesignSystem, "DesignSystemFileSystem")
	recorder := NewRecordingFileSystem(view.program.Host().FS())
	recordDesignSystemFileSystem(view.program, recorder)
	return recorder
}

func (view *programView) Identity() ProgramIdentity {
	view.live("Identity")
	return identityOf(view.program)
}
