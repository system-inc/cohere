package program

import (
	"crypto/sha256"
	"runtime"
	"slices"
	"sort"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/program_facts"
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
//     without being imported (program_facts.DeclaresBeyondItsImports). Each with where its own imports
//     resolved, and with whether the compiler found it searching node_modules, which rule.Program answers under
//     ReadsModuleResolution;
//   - in that component too, everything reached through imports from a file that changes other files' types
//     without being imported. `declare global { type Kind = Imported }` gives every file the imported type, and
//     the text of the file saying so does not move when Imported does (#jxw8act). Where all a file changes is a type
//     of a module of the project, each such module has an edge to it in place of this, since whoever sees the change
//     sees that module (program_facts.AugmentedModules, #whk2bgh).
//
// The global component is a superset on purpose. Including a file that turns out not to matter costs a
// miss when it changes; leaving out one that does would replay a type-aware finding computed against
// types that are gone, which is the stale verdict this cache must never produce.
//
// Edges come from the program's own module resolution, asked for the file the compiler itself loads for it, so
// a target is never compared by a spelling: compared raw, on a case-insensitive volume, they produced a graph
// with almost no edges, which reads as valid rather than as broken.
//
// Each also holds the order the program loaded all of those files in, relative to each other (loadOrders), since the
// compiler orders a union's members and merges a global's declarations by it.
//
// Each file also carries where every one of its imports resolved, installed files included. A re-export that
// starts resolving to another installed declaration, both already in the program, moves no edge and no file's
// text: a package.json's "types" changing is enough. Without its resolutions in its hash, the importers of that
// re-exporter kept their key while the types they see changed (#9bjjk4a, found answering @system_cohere_lint).
func (graph *Graph) TypeFingerprints() map[tspath.PathKey][sha256.Size]byte {
	parts := graph.typeGraph()
	return parts.fingerprints(graph.Anchor, parts.contents).ByFile
}

// typeGraph is what every fingerprint is built over: the global component's own files, the import edges between the
// files that show their types to importers, and every file's content hash and resolutions.
//
// Computed once per graph. A walk keyed on both fingerprints asked for it twice, about 45ms each on a large project
// and all of it before the first worker starts (#zqsdzbq). The callers only read what it returns.
//
// One asked for first of a graph that let go of its program is a mistake in cohere, and panics: made of nothing, it
// would give every file the same key whatever it says.
func (graph *Graph) typeGraph() *typeGraphParts {
	graph.typeGraphOnce.Do(graph.makeTypeGraph)
	if graph.typeGraphParts.contents == nil {
		// Invariant: a run asks for its keys before it lets go of the program they are of.
		panic("program: a fingerprint was first asked for after the graph let go of its program (Graph.LetGo)")
	}
	return &graph.typeGraphParts
}

// makeTypeGraph makes typeGraph's answer. Only typeGraphOnce calls it.
func (graph *Graph) makeTypeGraph() {
	graph.typeGraphParts = graph.computeTypeGraph()
}

// StartTypeGraph begins the type graph on a goroutine of its own and returns at once. Whoever asks for a fingerprint
// first waits for it, and so does LetGo, since it reads the program. One that starts only after LetGo makes nothing.
func (graph *Graph) StartTypeGraph() {
	go graph.typeGraphOnce.Do(graph.makeTypeGraph)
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
	copy(parts.everyone[:], global.Sum(nil))

	// An import of a file that is no member needs no edge: that file is in the global component, and what it
	// reaches is reached from there.
	membersToward := func(index int) []tspath.PathKey {
		toward := make([]tspath.PathKey, 0, len(facts[index].toward))
		for _, target := range facts[index].toward {
			if isMember[target] && target != allFiles[index].PathKey() {
				toward = append(toward, target)
			}
		}
		return toward
	}
	for index, sourceFile := range allFiles {
		if isMember[sourceFile.PathKey()] {
			parts.edges[sourceFile.PathKey()] = membersToward(index)
		}
	}
	augmented := program_facts.AugmentedModules(graph.Program, allFiles)
	showsEveryone := make([]bool, len(allFiles))
	for index, sourceFile := range allFiles {
		modules := augmented[sourceFile]
		// A file that is no member of the import graph has no edges, and none can lead to it.
		if !isMember[sourceFile.PathKey()] ||
			slices.ContainsFunc(modules, func(path tspath.PathKey) bool { return !isMember[path] }) {
			modules = nil
		}
		showsEveryone[index] = facts[index].beyond && len(modules) == 0
		for _, path := range modules {
			if path != sourceFile.PathKey() {
				parts.edges[path] = append(parts.edges[path], sourceFile.PathKey())
			}
		}
	}
	// After every augmentation has its edges, since a file everyone sees may be one of those augmented.
	frontier := []tspath.PathKey{}
	for index, sourceFile := range allFiles {
		if !showsEveryone[index] {
			continue
		}
		if isMember[sourceFile.PathKey()] {
			frontier = append(frontier, parts.edges[sourceFile.PathKey()]...)
		} else {
			frontier = append(frontier, membersToward(index)...)
		}
	}
	parts.reached = closureOver(graph.Anchor, frontier, parts.edges)
	parts.components = stronglyConnected(parts.members, parts.edges)

	shared := make(map[tspath.PathKey]bool, len(globalFiles)+len(parts.reached))
	for _, index := range globalFiles {
		shared[allFiles[index].PathKey()] = true
	}
	for _, path := range parts.reached {
		shared[path] = true
	}
	order := program_facts.NewLoadOrder(allFiles, shared, func(file *ast.SourceFile) string {
		return graph.Anchor.Stable(string(file.PathKey()))
	})
	parts.shared = shared
	parts.orders = loadOrders(order, parts.components, parts.edges)
	parts.sharedOrder = order.Of(order.NewFileSet())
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

// withResolutions is a member's hash: its own content or shape, and where its imports resolved.
func withResolutions(own [sha256.Size]byte, resolutions [sha256.Size]byte) [sha256.Size]byte {
	return sha256.Sum256(append(own[:], resolutions[:]...))
}

// typeFacts is what the type graph reads of one file.
type typeFacts struct {
	contents    [sha256.Size]byte
	resolutions [sha256.Size]byte
	toward      []tspath.PathKey
	beyond      bool
}

// typeFactsInParallel reads every file's facts, one for one with files. The texts and resolutions are already in
// memory; this is the only per-run cost the fingerprints add over the walk, and it's on the path to the first walk
// worker, where one file at a time it cost tens of milliseconds on a large project.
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
				facts[index].beyond = program_facts.DeclaresBeyondItsImports(files[index])
				facts[index].resolutions, facts[index].toward = program_facts.FileResolutions(
					graph.Program, files[index].PathKey(), graph.Anchor.Stable)
			}
		}()
	}
	waitGroup.Wait()
	return facts
}
