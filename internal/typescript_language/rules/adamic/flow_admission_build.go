package adamic

import (
	"slices"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// flowAdmissionIndexes holds the index for one program. Its parts are read through the checkers, so it is made once
// per program, when the first copy asks. What it holds is the names flowTypeNames gives types and declarationNames
// gives classes, which every checker of the program reads alike.
var flowAdmissionIndexes struct {
	sync.Mutex
	program rule.ProgramIdentity
	build   *flowAdmissionBuild
}

// flowAdmissionBuild is the index being made for one program: the reads that give each of the project's own files its
// part, each by the checker that owns the file, so none is checked again for the index (rule.FileReads), the files
// whose classes make the outside part, and the index joined from them all.
type flowAdmissionBuild struct {
	reads   rule.FileReads
	outside []*ast.SourceFile

	adding sync.Mutex
	parts  []copyPart

	joining    sync.Once
	admissions *flowAdmissions
}

// flowAdmissionsOf is the program's index, every file's part read by readEachFile, the asking file's
// rule.Context.ReadEachFile, and the outside part through typeChecker, the asking file's own.
func flowAdmissionsOf(
	program rule.Program,
	typeChecker *checker.Checker,
	readEachFile func(reads *rule.FileReads),
) *flowAdmissions {
	cache := &flowAdmissionIndexes
	cache.Lock()
	if cache.build == nil || cache.program != program.Identity() {
		cache.program, cache.build = program.Identity(), newFlowAdmissionBuild(program)
	}
	build := cache.build
	// Let go of before asking, since ReadEachFile waits on every other worker, and one walking a file may want this
	// lock. Nothing up the call chain holds another: the rule's listeners reach here through lostFromType and
	// accessorClassAdmitted, none of which takes a lock or is inside a sync.Once or a cache fill. The walk of a class's
	// reach takes the index's lock only once this has returned, and asks for no read (flowAdmissions.admits).
	cache.Unlock()
	readEachFile(&build.reads)
	// Every file is read by now, so a worker waiting here waits only on the one joining, which waits on nobody.
	build.joining.Do(func() { build.join(program, typeChecker) })
	if build.admissions == nil {
		// Invariant: the join ends for any parts, so one that panicked is a bug in it, and each file that asks says so.
		panic("adamic/no-prototype-member-copy's index was never joined, since the first join of it panicked")
	}
	return build.admissions
}

// newFlowAdmissionBuild is a program's index with nothing read yet.
func newFlowAdmissionBuild(program rule.Program) *flowAdmissionBuild {
	build := &flowAdmissionBuild{}
	for _, sourceFile := range program.SourceFiles() {
		if sourceFile.IsDeclarationFile || rule.IsSourceFileDefaultLibrary(program, sourceFile) ||
			program.IsSourceFileFromExternalLibrary(sourceFile) {
			build.outside = append(build.outside, sourceFile)
		} else {
			build.reads.Files = append(build.reads.Files, sourceFile)
		}
	}
	build.reads.NewReader = func(typeChecker *checker.Checker) func(sourceFile *ast.SourceFile) {
		// The asking file's view of the program is good for the whole read, since that ask waits for its end.
		reading := newFlowReading(typeChecker, program)
		return func(sourceFile *ast.SourceFile) {
			part := reading.partOf(sourceFile)
			build.adding.Lock()
			defer build.adding.Unlock()
			build.parts = append(build.parts, part)
		}
	}
	return build
}

// join reads the outside part and makes the index, and lets the parts go.
func (build *flowAdmissionBuild) join(program rule.Program, typeChecker *checker.Checker) {
	admissions := joinCopyParts(append(build.parts, newFlowReading(typeChecker, program).outsidePart(build.outside)))
	admissions.declarations = newClassDeclarations(program)
	build.admissions, build.parts = admissions, nil
}

/*
 * joinCopyParts is the index of the files parts were read from, the same whether each was read just now or kept from an
 * earlier run, since it asks no checker and no file. The parts may come in any order: the classes are put in their
 * files' order here, and a query asks only what is reached, which no order of the roads changes.
 */
func joinCopyParts(parts []copyPart) *flowAdmissions {
	admissions := &flowAdmissions{
		classes:        map[string][]accessorClass{},
		roads:          map[flowKey][]flowKey{},
		instantiations: map[string][]flowKey{},
		seeds:          map[string][]flowKey{},
		handed:         map[flowPackage][]flowKey{},
		closures:       map[flowPackage]packageClosure{},
		reached:        map[string]*flowReached{},
	}
	var classes []copyClass
	// The files write the same few roads over and over, so each is taken once.
	joined := map[copyRoad]bool{}
	for _, part := range parts {
		classes = append(classes, part.classes...)
		for _, road := range part.roads {
			if joined[road] {
				continue
			}
			joined[road] = true
			if _, named := admissions.roads[road.from]; !named && road.from.generic() {
				admissions.instantiations[road.from.declaration] = append(
					admissions.instantiations[road.from.declaration], road.from)
			}
			admissions.roads[road.from] = append(admissions.roads[road.from], road.to)
		}
		for _, seed := range part.seeds {
			admissions.seeds[seed.class] = append(admissions.seeds[seed.class], seed.to)
		}
		admissions.narrowedFromAnything = append(admissions.narrowedFromAnything, part.narrowedFromAnything...)
		for _, handed := range part.handed {
			if !slices.Contains(admissions.handed[handed.from], handed.key) {
				admissions.handed[handed.from] = append(admissions.handed[handed.from], handed.key)
			}
		}
	}
	sortByPath(classes)
	for _, class := range classes {
		for _, accessor := range class.accessors {
			admissions.classes[accessor] = append(admissions.classes[accessor],
				accessorClass{name: class.name, file: class.file})
		}
	}
	return admissions
}
