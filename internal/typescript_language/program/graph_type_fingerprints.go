package program

import (
	"crypto/sha256"
	"fmt"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// TypeFingerprints gives each project file a hash of everything its types can depend on, so a
// type-aware rule's findings for a file can be cached on the file's bytes plus this.
//
// A type-aware rule asks the checker about nodes in one file, and the checker's answers come from that
// file, every file it reaches through imports, and everything global. So the fingerprint covers:
//
//   - the file's import closure, hashed per strongly connected component so import cycles, which real
//     trees have, are one unit, and so a file reached by 40% of the tree is hashed once rather than once
//     per importer. The closure passes through a module the tsconfig doesn't name as it does through one it
//     does, since types pass through it the same way (#ypr5dgf);
//   - a global component folded into every fingerprint: every file in the program that is not a
//     project file (installed declarations), and every project file that can change other files' types
//     without being imported (reachesBeyondItsImports). Each with where its own imports resolved, and with
//     whether the compiler found it searching node_modules, which rule.Program answers under
//     ReadsModuleResolution;
//   - in that component too, everything reached through imports from a file that changes other files' types
//     without being imported. `declare global { type Kind = Imported }` gives every file the imported type, and
//     the text of the file saying so does not move when Imported does (#jxw8act).
//
// The global component is a superset on purpose. Including a file that turns out not to matter costs a
// miss when it changes; leaving out one that does would replay a type-aware finding computed against
// types that are gone, which is the stale verdict this cache must never produce.
//
// Edges come from the program's own module resolution, asked for the file the compiler itself loads for it, so
// a target is never compared by a spelling: compared raw, on a case-insensitive volume, they produced a graph
// with almost no edges, which reads as valid rather than as broken.
//
// Each file also carries where every one of its imports resolved, installed files included. A re-export that
// starts resolving to another installed declaration, both already in the program, moves no edge and no file's
// text: a package.json's "types" changing is enough. Without its resolutions in its hash, the importers of that
// re-exporter kept their key while the types they see changed (#9bjjk4a, found answering @system_cohere_lint).
func (graph *Graph) TypeFingerprints() map[tspath.PathKey][sha256.Size]byte {
	parts := graph.typeGraph()
	return parts.fingerprints(graph.Anchor, parts.contents)
}

// typeGraph is what every fingerprint is built over: the global component's own files, the import edges between the
// files that show their types to importers, and every file's content hash and resolutions.
//
// Computed once per graph. A walk keyed on both fingerprints asked for it twice, about 45ms each on ahra
// and all of it before the first worker starts (#zqsdzbq). The callers only read what it returns.
func (graph *Graph) typeGraph() *typeGraphParts {
	graph.typeGraphOnce.Do(func() { graph.typeGraphParts = graph.computeTypeGraph() })
	return &graph.typeGraphParts
}

func (graph *Graph) computeTypeGraph() typeGraphParts {
	allFiles := graph.Program.GetSourceFiles()
	facts := graph.typeFactsInParallel(allFiles)

	isProject := make(map[tspath.PathKey]bool, len(graph.ProjectFiles()))
	for _, sourceFile := range graph.ProjectFiles() {
		isProject[sourceFile.PathKey()] = true
	}

	parts := typeGraphParts{
		edges:       make(map[tspath.PathKey][]tspath.PathKey, len(isProject)),
		contents:    make(map[tspath.PathKey][sha256.Size]byte, len(allFiles)),
		resolutions: make(map[tspath.PathKey][sha256.Size]byte, len(allFiles)),
	}
	isMember := make(map[tspath.PathKey]bool, len(isProject))
	globalFiles := make([]int, 0, len(allFiles))
	for index, sourceFile := range allFiles {
		path := sourceFile.PathKey()
		parts.contents[path] = facts[index].contents
		parts.resolutions[path] = facts[index].resolutions
		if !isProject[path] || facts[index].beyond {
			globalFiles = append(globalFiles, index)
		}
		if isProject[path] || !facts[index].beyond {
			isMember[path] = true
			parts.members = append(parts.members, path)
		}
	}

	// By the anchored path, in sort and in hash, so every spelling of the root hashes alike (#547dhjz).
	stable := make(map[int]string, len(globalFiles))
	for _, index := range globalFiles {
		stable[index] = graph.Anchor.Stable(string(allFiles[index].PathKey()))
	}
	sort.Slice(
		globalFiles,
		func(first, second int) bool { return stable[globalFiles[first]] < stable[globalFiles[second]] },
	)
	global := sha256.New()
	for _, index := range globalFiles {
		global.Write([]byte(stable[index]))
		global.Write([]byte{0})
		global.Write(facts[index].contents[:])
		global.Write(facts[index].resolutions[:])
		// Whether the compiler found the file searching node_modules, which a rule reads
		// (rule.MergesWithLibrary) and which can change with the path and text unmoved: a file reached
		// both from a package and by a relative import is the program's own until the import goes.
		if graph.Program.IsSourceFileFromExternalLibrary(allFiles[index]) {
			global.Write([]byte{1})
		} else {
			global.Write([]byte{0})
		}
	}
	// The files that merge what they declare into names other files share, in the order the program loaded them: the
	// compiler merges in that order, so it decides which overload of a function two scripts declare is tried first
	// (#b10vhyg). Only their order among themselves, since a module's own place in the program changes nothing.
	for index, sourceFile := range allFiles {
		if facts[index].merges {
			global.Write([]byte(graph.Anchor.Stable(string(sourceFile.PathKey()))))
			global.Write([]byte{0})
		}
	}
	copy(parts.everyone[:], global.Sum(nil))

	// An import of a file that is no member needs no edge: that file is in the global component, and what it
	// reaches is reached from there.
	frontier := []tspath.PathKey{}
	for index, sourceFile := range allFiles {
		path := sourceFile.PathKey()
		toward := make([]tspath.PathKey, 0, len(facts[index].toward))
		for _, target := range facts[index].toward {
			if isMember[target] && target != path {
				toward = append(toward, target)
			}
		}
		if isMember[path] {
			parts.edges[path] = toward
		}
		if facts[index].beyond {
			frontier = append(frontier, toward...)
		}
	}
	parts.reached = closureOver(graph.Anchor, frontier, parts.edges)
	return parts
}

// closureOver is every path of frontier and every path edges lead to from one, sorted by anchored path.
func closureOver(
	anchor PathAnchor,
	frontier []tspath.PathKey,
	edges map[tspath.PathKey][]tspath.PathKey,
) []tspath.PathKey {
	stable := map[tspath.PathKey]string{}
	reached := []tspath.PathKey{}
	pending := slices.Clone(frontier)
	for len(pending) > 0 {
		path := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if _, seen := stable[path]; seen {
			continue
		}
		stable[path] = anchor.Stable(string(path))
		reached = append(reached, path)
		pending = append(pending, edges[path]...)
	}
	sort.Slice(reached, func(first, second int) bool { return stable[reached[first]] < stable[reached[second]] })
	return reached
}

// resolutionsOf hashes every module specifier and type reference a file wrote and the file each resolved to, or that
// it resolved to nothing, and answers the files the program holds for them. Sorted, so the order the compiler resolved
// in cannot move the hash.
//
// First the file's module format: the `type` of the package.json it is under, the format the compiler took from it, and
// which package.json that is. No text of the program holds it, and the checker reads it of the file and of each file
// it imports: whether a top-level `await` is allowed, whether a `require` may reach it, and what a default import of
// it is (#b10vhyg).
//
// Each module holds what else the checker reads of how it resolved. The same file reached through another pattern of a
// package.json's `imports` or `exports` can turn TS5097 on or off, an import that must not write `.ts` (#b10vhyg). The
// rest choose an error's words: the package's name, without its version, which no message holds, and the files a
// failed resolution passed over.
//
// Each holds whether the compiler called its target an installed package's (IsExternalLibraryImport), which rules
// read through the file's own resolution. The compiler decides it from the target's absolute path, any folder
// named node_modules in it counting, so under a root inside one every import reads as installed. The target is
// named from the root and the findings key holds no root (#cqzwpnc), so the flag itself is what tells a copy
// moved into or out of such a folder apart.
func (graph *Graph) resolutionsOf(path tspath.PathKey) ([sha256.Size]byte, []tspath.PathKey) {
	modules := graph.Program.GetResolvedModules()[path]
	references := graph.Program.GetResolvedTypeReferenceDirectives()[path]
	lines := make([]string, 0, 1+len(modules)+len(references))
	toward := make([]tspath.PathKey, 0, len(modules)+len(references))
	format := graph.Program.GetSourceFileMetaData(path)
	lines = append(lines, fmt.Sprintf("format\x00%s\x00%d\x00%s", format.PackageJsonType, format.ImpliedNodeFormat,
		graph.Anchor.Stable(format.PackageJsonDirectory.AsString())))
	for key, resolution := range modules {
		target, external, manner := "", false, ""
		if resolution != nil {
			target = graph.Anchor.Stable(resolution.ResolvedFileName.AsString())
			external = resolution.IsExternalLibraryImport
			manner = fmt.Sprintf("%s\x00%t\x00%t\x00%t\x00%s\x00%s\x00%s",
				resolution.Extension,
				resolution.ResolvedUsingTsExtension,
				resolution.ResolvedUsingExtraExtensions,
				resolution.IsCustomResolution,
				resolution.PackageId.Name,
				graph.Anchor.Stable(resolution.AlternateResult.AsString()),
				graph.Anchor.Stable(resolution.UnclaimedContentMapperFile.AsString()),
			)
			if resolution.ResolvedFileName != "" {
				if imported := graph.Program.GetSourceFileForResolvedModule(resolution); imported != nil {
					toward = append(toward, imported.PathKey())
				}
			}
		}
		lines = append(lines, fmt.Sprintf("module\x00%s\x00%d\x00%s\x00%t\x00%s",
			key.Name, key.Mode, target, external, manner))
	}
	for key, reference := range references {
		target, external := "", false
		if reference != nil {
			target = graph.Anchor.Stable(reference.ResolvedFileName.AsString())
			external = reference.IsExternalLibraryImport
			if reference.ResolvedFileName != "" {
				if referenced := graph.Program.GetSourceFile(reference.ResolvedFileName); referenced != nil {
					toward = append(toward, referenced.PathKey())
				}
			}
		}
		lines = append(lines, fmt.Sprintf("type\x00%s\x00%d\x00%s\x00%t", key.Name, key.Mode, target, external))
	}
	sort.Strings(lines)
	hash := sha256.New()
	for _, line := range lines {
		hash.Write([]byte(line))
		hash.Write([]byte{0})
	}
	var sum [sha256.Size]byte
	copy(sum[:], hash.Sum(nil))
	return sum, toward
}

// withResolutions is a member's hash: its own content or shape, and where its imports resolved.
func withResolutions(own [sha256.Size]byte, resolutions [sha256.Size]byte) [sha256.Size]byte {
	return sha256.Sum256(append(own[:], resolutions[:]...))
}

// reachesBeyondItsImports reports whether a file can change other files' types without being imported by them: a
// declaration file, a script, or a module that declares globals or augments another module.
//
// The parse says whether one does at its top level, the one place the compiler merges either from, however the words
// are spaced: a comment between them once hid a type error (#jxw8act). The text says it for one nested deeper, which
// the compiler refuses and merges nothing from today; naming the file costs a miss, and no verdict rests on that.
func reachesBeyondItsImports(sourceFile *ast.SourceFile) bool {
	if sourceFile.IsDeclarationFile || sourceFile.ExternalModuleIndicator == nil ||
		slices.ContainsFunc(sourceFile.Statements.Nodes, ast.IsAmbientModule) {
		return true
	}
	text := sourceFile.Text()
	return strings.Contains(text, "declare global") || strings.Contains(text, "declare module")
}

// mergesIntoSharedNames reports whether the compiler merges a file's declarations into names other files share when it
// starts checking: a script's, an ambient module's or an augmentation's, and an `export as namespace`.
func mergesIntoSharedNames(sourceFile *ast.SourceFile) bool {
	return !ast.IsExternalOrCommonJSModule(sourceFile) ||
		slices.ContainsFunc(sourceFile.Statements.Nodes, func(statement *ast.Node) bool {
			return ast.IsAmbientModule(statement) || statement.Kind == ast.KindNamespaceExportDeclaration
		})
}

// typeFacts is what the type graph reads of one file.
type typeFacts struct {
	contents    [sha256.Size]byte
	resolutions [sha256.Size]byte
	toward      []tspath.PathKey
	beyond      bool
	merges      bool
}

// typeFactsInParallel reads every file's facts, one for one with files. The texts and resolutions are already in
// memory; this is the only per-run cost the fingerprints add over the walk, and it's on the path to the first walk
// worker, where one file at a time it cost tens of milliseconds on ahra.
func (graph *Graph) typeFactsInParallel(files []*ast.SourceFile) []typeFacts {
	facts := make([]typeFacts, len(files))
	workers := runtime.NumCPU()
	var waitGroup sync.WaitGroup
	for worker := range workers {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			for index := worker; index < len(files); index += workers {
				facts[index].contents = sha256.Sum256([]byte(files[index].Text()))
				facts[index].beyond = reachesBeyondItsImports(files[index])
				facts[index].merges = mergesIntoSharedNames(files[index])
				facts[index].resolutions, facts[index].toward = graph.resolutionsOf(files[index].PathKey())
			}
		}()
	}
	waitGroup.Wait()
	return facts
}
