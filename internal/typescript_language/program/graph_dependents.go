package program

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// DependentClosureLimit is where a closure stops being a saving and starts being the whole tree.
//
// Measured over a project of a few thousand files: the mean one-hop set is about 4 files and the
// mean full closure about 60, because more than four in five files reach their entire closure
// within 25. For those the closure costs about what one hop costs, so there is nothing to trade.
//
// The tail is where the bound earns its place. A helper every component calls has hundreds of
// direct importers and closes at two fifths of the tree, and a hook with two importers can grow
// past 600 in seven steps. Walking those is the whole-tree cost with extra bookkeeping, so the
// honest answer above the bound is to say the closure is too large and check everything.
//
// 500 rather than a rounder number because the distribution has a gap there: 5% of files close
// between 101 and 500 and a separate 5% close above it, so the bound falls between two populations
// rather than through the middle of one.
const DependentClosureLimit = 500

// DependentClosure is the seeds plus every file the type check reports on (CheckedFiles) that reaches them through
// imports. A path through a file nothing reports on, another project's say, is followed all the same, since types pass
// through it.
//
// The second return is false when the closure exceeded DependentClosureLimit, and the caller is
// expected to check the whole tree rather than to use a truncated set. A partial closure reported as
// a complete one is the failure this whole scoping effort has to avoid: it would be fast, silent,
// and wrong in the direction that hides findings.
//
// Demonstrated before this existed, by changing one function's return type to `any`: the whole tree
// reported seven new findings, three in the edited file and four in a consumer two directories away,
// and a run scoped to the edited file alone saw only the three.
func (graph *Graph) DependentClosure(seeds []*ast.SourceFile) ([]*ast.SourceFile, bool) {
	if len(seeds) == 0 {
		return nil, true
	}

	own := slices.Concat(graph.ProjectFiles(), graph.OutsideFiles())
	isOwn := make(map[tspath.PathKey]bool, len(own))
	for _, sourceFile := range own {
		isOwn[sourceFile.PathKey()] = true
	}

	// Reversed once per call rather than cached, because a run builds one closure and the reversal is
	// a walk over a map the program already holds.
	//
	// Both sides go through toPath. The resolution map keys its rows by an already-normalised path
	// while a resolution names its target as an ordinary file name, and on a case-insensitive volume
	// those differ in case alone. Comparing them raw produced a graph with almost no edges, which read
	// as `every file reaches its whole closure in one hop` rather than as a broken map.
	importers := make(map[tspath.PathKey][]tspath.PathKey, len(own))
	for fromPath, resolutions := range graph.Program.GetResolvedModules() {
		if !isOwn[fromPath] {
			continue
		}
		for _, resolution := range resolutions {
			if resolution == nil || resolution.ResolvedFileName == "" {
				continue
			}
			toward := graph.pathFor(resolution.ResolvedFileName.AsString())
			if !isOwn[toward] {
				continue
			}
			importers[toward] = append(importers[toward], fromPath)
		}
	}

	seen := make(map[tspath.PathKey]struct{}, len(seeds))
	frontier := make([]tspath.PathKey, 0, len(seeds))
	for _, seed := range seeds {
		if _, already := seen[seed.PathKey()]; already {
			continue
		}
		seen[seed.PathKey()] = struct{}{}
		frontier = append(frontier, seed.PathKey())
	}

	for len(frontier) > 0 {
		next := make([]tspath.PathKey, 0, len(frontier))
		for _, current := range frontier {
			for _, importer := range importers[current] {
				if _, already := seen[importer]; already {
					continue
				}
				seen[importer] = struct{}{}
				if len(seen) > DependentClosureLimit {
					return nil, false
				}
				next = append(next, importer)
			}
		}
		frontier = next
	}

	// Emitted in CheckedFiles order rather than in discovery order, so a scoped run reports findings
	// in the sequence an unscoped run would and the two can be diffed directly.
	closure := make([]*ast.SourceFile, 0, len(seen))
	for _, sourceFile := range graph.CheckedFiles() {
		if _, reaches := seen[sourceFile.PathKey()]; reaches {
			closure = append(closure, sourceFile)
		}
	}
	return closure, true
}

// pathFor normalises a file name the way the program keys its own maps.
func (graph *Graph) pathFor(fileName string) tspath.PathKey {
	return toPath(fileName, graph.Anchor.Root(), graph.Configuration.CaseSensitivity())
}
