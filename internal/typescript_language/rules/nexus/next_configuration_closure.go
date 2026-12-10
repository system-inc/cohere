package nexus

import (
	"crypto/sha256"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// How a rule asks whether a file is one Next loads its configuration through. Next loads next.config in Node, before
// the program's path aliases resolve (Next issue 74140), so a file next.config loads can't reach nexus by its alias,
// and nexus/import-no-node-builtin and nexus/correctness-require-working-directory decline every such file: there is
// no nexus there to use instead. Node defines `import.meta.dirname` there, so
// nexus/correctness-no-load-time-import-meta-path declines a file only next.config loads, one no other file of the
// program loads too, since another importer can put it in a server bundle, where the path reads undefined.
//
// The closure is read from the program, never from a list of file names: the next.config at the project root, which is
// the directory the program's tsconfig sits in, and every file it loads at run time by a relative specifier,
// transitively.
// A relative specifier is what Node resolves there. A specifier through `paths` doesn't resolve where next.config
// loads, so a file reached only by one isn't loaded there, and a package's own files are the package's. An import
// written `type`, an import type and a JSDoc import name types alone, which load nothing.
//
// Each rule declares ReadsCompilerOptions, ReadsModuleResolution and ReadsOtherFiles for it, since the walk resolves
// other files' imports and, when the file asking is next.config, its own. What a rule's verdict reads of it is whether
// one file is a member, so the members' paths are what a rule adds to its program fingerprint.

// nextConfigurationFileNames are the names Next loads its configuration from at the project root, in the order it
// looks: `CONFIG_FILES` in next/dist/shared/lib/constants (Next 16.5), next.config.mts where Node strips types.
var nextConfigurationFileNames = []string{"next.config.js", "next.config.mjs", "next.config.ts", "next.config.mts"}

// nextConfigurationClosure is one program's files that Next loads its configuration through.
type nextConfigurationClosure struct {
	// files are next.config and every file it loads by a relative specifier, transitively.
	files map[tspath.PathKey]*ast.SourceFile

	// loadedOnlyByConfiguration are the files no file outside the closure loads, directly or through another file of
	// the closure, read on the first ask since only one rule asks it and it reads every file's imports.
	loadedOnlyByConfiguration map[tspath.PathKey]bool
}

// nextConfigurationClosureCache holds one closure per program, for the reason `boundary_no_project_theme_value.go`
// gives: the file cache is per file, the program does not exist at registration, and the closure is a fact about the
// whole run, asked by three rules.
var nextConfigurationClosureCache struct {
	sync.Mutex
	program rule.ProgramIdentity
	closure *nextConfigurationClosure
}

// isInNextConfigurationClosure says whether a file is next.config or a file it loads, transitively. A nil program,
// one that could not be built, has no closure.
func isInNextConfigurationClosure(program rule.Program, sourceFile *ast.SourceFile) bool {
	if program == nil || sourceFile == nil {
		return false
	}
	nextConfigurationClosureCache.Lock()
	defer nextConfigurationClosureCache.Unlock()
	_, member := nextConfigurationClosureFor(program).files[sourceFile.PathKey()]
	return member
}

// isLoadedOnlyByNextConfiguration says whether a file is in the closure and no file outside it loads it.
func isLoadedOnlyByNextConfiguration(program rule.Program, sourceFile *ast.SourceFile) bool {
	if program == nil || sourceFile == nil {
		return false
	}
	nextConfigurationClosureCache.Lock()
	defer nextConfigurationClosureCache.Unlock()
	return nextConfigurationLoadedOnlyFor(program)[sourceFile.PathKey()]
}

// nextConfigurationClosureFingerprint is fingerprint with the closure's members added, for a rule whose verdict is
// also whether a file is one of them.
func nextConfigurationClosureFingerprint(program rule.Program, fingerprint [sha256.Size]byte) [sha256.Size]byte {
	nextConfigurationClosureCache.Lock()
	defer nextConfigurationClosureCache.Unlock()
	closure := nextConfigurationClosureFor(program)
	members := make([]tspath.PathKey, 0, len(closure.files))
	for member := range closure.files {
		members = append(members, member)
	}
	return nextConfigurationFingerprintWith(program, fingerprint, closure, members)
}

// nextConfigurationLoadedOnlyFingerprint is fingerprint with the files only next.config loads added, for a rule whose
// verdict is also whether a file is one of them.
func nextConfigurationLoadedOnlyFingerprint(program rule.Program, fingerprint [sha256.Size]byte) [sha256.Size]byte {
	nextConfigurationClosureCache.Lock()
	defer nextConfigurationClosureCache.Unlock()
	loadedOnly := nextConfigurationLoadedOnlyFor(program)
	members := make([]tspath.PathKey, 0, len(loadedOnly))
	for member := range loadedOnly {
		members = append(members, member)
	}
	return nextConfigurationFingerprintWith(program, fingerprint, nextConfigurationClosureFor(program), members)
}

// nextConfigurationFingerprintWith hashes fingerprint and the path of each member, in order, so the same members
// hash the same whichever order the maps hand them in.
func nextConfigurationFingerprintWith(
	program rule.Program,
	fingerprint [sha256.Size]byte,
	closure *nextConfigurationClosure,
	members []tspath.PathKey,
) [sha256.Size]byte {
	paths := make([]string, 0, len(members))
	for _, member := range members {
		paths = append(paths, rule.FingerprintPath(program, closure.files[member].FileName().AsString()))
	}
	slices.Sort(paths)
	hash := sha256.New()
	hash.Write(fingerprint[:])
	for _, memberPath := range paths {
		hash.Write([]byte(memberPath))
		hash.Write([]byte{0})
	}
	var combined [sha256.Size]byte
	copy(combined[:], hash.Sum(nil))
	return combined
}

// nextConfigurationClosureFor returns the program's closure, building it on the first ask. The caller holds the
// cache's lock.
func nextConfigurationClosureFor(program rule.Program) *nextConfigurationClosure {
	if nextConfigurationClosureCache.program == program.Identity() && nextConfigurationClosureCache.closure != nil {
		return nextConfigurationClosureCache.closure
	}
	closure := &nextConfigurationClosure{files: map[tspath.PathKey]*ast.SourceFile{}}
	if configuration := nextConfigurationFile(program); configuration != nil {
		queue := []*ast.SourceFile{configuration}
		closure.files[configuration.PathKey()] = configuration
		for len(queue) > 0 {
			file := queue[0]
			queue = queue[1:]
			for _, specifier := range file.Imports() {
				if !tspath.IsExternalModuleNameRelative(specifier.Text()) {
					continue
				}
				target := nextConfigurationLoadedFile(program, nextConfigurationLoadedName(program, file, specifier))
				if target == nil {
					continue
				}
				if _, seen := closure.files[target.PathKey()]; !seen {
					closure.files[target.PathKey()] = target
					queue = append(queue, target)
				}
			}
		}
	}
	nextConfigurationClosureCache.program = program.Identity()
	nextConfigurationClosureCache.closure = closure
	return closure
}

// nextConfigurationLoadedOnlyFor returns the closure's files no file outside it loads, reading them on the first ask.
// The caller holds the cache's lock.
//
// A file outside the closure that loads one of its files, by any specifier, an alias among them, puts that file where
// the outside file runs, and with it every file of the closure it loads in turn. What is left runs only where Next
// loads its configuration. A test that loads a file of the closure counts as outside too: the rule asking can't tell
// which of the program's other files a bundle reaches, so it counts every one.
func nextConfigurationLoadedOnlyFor(program rule.Program) map[tspath.PathKey]bool {
	closure := nextConfigurationClosureFor(program)
	if closure.loadedOnlyByConfiguration != nil {
		return closure.loadedOnlyByConfiguration
	}
	loadedOnly := map[tspath.PathKey]bool{}
	if len(closure.files) > 0 {
		// The closure's base names, so a resolved name is looked up as a file only when it could be one of the
		// closure's: the lookup canonicalizes the name, which is most of what the walk over every import costs.
		baseNames := make([]string, 0, len(closure.files))
		for _, member := range closure.files {
			baseNames = append(baseNames, path.Base(member.FileName().AsString()))
		}
		var loadedFromOutside []*ast.SourceFile
		reached := map[tspath.PathKey]bool{}
		reach := func(file *ast.SourceFile) {
			for _, specifier := range file.Imports() {
				name := nextConfigurationLoadedName(program, file, specifier)
				if name == "" || !slices.ContainsFunc(baseNames, func(baseName string) bool {
					return strings.EqualFold(path.Base(name), baseName)
				}) {
					continue
				}
				target := nextConfigurationLoadedFile(program, name)
				if target == nil || reached[target.PathKey()] {
					continue
				}
				if _, member := closure.files[target.PathKey()]; member {
					reached[target.PathKey()] = true
					loadedFromOutside = append(loadedFromOutside, target)
				}
			}
		}
		for _, file := range program.SourceFiles() {
			if file == nil || file.IsDeclarationFile ||
				strings.Contains(file.FileName().AsString(), "/node_modules/") {
				continue
			}
			if _, member := closure.files[file.PathKey()]; !member {
				reach(file)
			}
		}
		for len(loadedFromOutside) > 0 {
			file := loadedFromOutside[0]
			loadedFromOutside = loadedFromOutside[1:]
			reach(file)
		}
		for member := range closure.files {
			if !reached[member] {
				loadedOnly[member] = true
			}
		}
	}
	closure.loadedOnlyByConfiguration = loadedOnly
	return loadedOnly
}

// nextConfigurationFile is the program's next.config at the project root, the first of Next's names the program
// holds, or nil when it holds none.
func nextConfigurationFile(program rule.Program) *ast.SourceFile {
	projectRoot := program.GetCurrentDirectory()
	// The directory the tsconfig sits in rather than the run's, since a run from a parent directory still builds the
	// project whose next.config Next loads.
	if options := program.Options(); options != nil && options.ConfigFilePath != "" {
		projectRoot = filepath.ToSlash(filepath.Dir(options.ConfigFilePath.AsString()))
	}
	for _, name := range nextConfigurationFileNames {
		if file := program.GetSourceFile(tspath.CombinePaths(projectRoot, name)); file != nil {
			return file
		}
	}
	return nil
}

// nextConfigurationLoadedName is the name of the file a specifier of file loads when file runs, or empty when it loads
// none: a specifier that names types alone, one that doesn't resolve, or one that resolves into a package.
func nextConfigurationLoadedName(program rule.Program, file *ast.SourceFile, specifier *ast.Node) string {
	if !nextConfigurationSpecifierLoads(specifier) {
		return ""
	}
	resolved := program.ResolveModule(file, specifier)
	if !resolved.IsResolved() || resolved.IsExternalLibraryImport {
		return ""
	}
	return resolved.ResolvedFileName
}

// nextConfigurationLoadedFile is the project file a loaded name, from nextConfigurationLoadedName, names, or nil for
// an empty name, a file the program doesn't hold, or a declaration file, which loads nothing.
func nextConfigurationLoadedFile(program rule.Program, name string) *ast.SourceFile {
	if name == "" {
		return nil
	}
	target := program.GetSourceFileForResolvedModule(name)
	if target == nil || target.IsDeclarationFile {
		return nil
	}
	return target
}

// nextConfigurationSpecifierLoads says whether a specifier among a file's imports loads its module when the file
// runs: a static import or re-export not written `type`, an `import x = require(...)` not written `type`, or a
// dynamic `import(...)` or `require(...)`. An import type and a JSDoc import name types alone.
func nextConfigurationSpecifierLoads(specifier *ast.Node) bool {
	parent := specifier.Parent
	if parent == nil {
		return false
	}
	switch parent.Kind {
	case ast.KindImportDeclaration:
		clause := parent.AsImportDeclaration().ImportClause
		return clause == nil || !clause.IsTypeOnly()
	case ast.KindExportDeclaration:
		return !parent.AsExportDeclaration().IsTypeOnly
	case ast.KindExternalModuleReference:
		return parent.Parent != nil && parent.Parent.Kind == ast.KindImportEqualsDeclaration &&
			!parent.Parent.AsImportEqualsDeclaration().IsTypeOnly
	case ast.KindCallExpression:
		return true
	}
	return false
}
