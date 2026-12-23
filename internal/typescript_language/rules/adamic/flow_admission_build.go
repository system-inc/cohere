package adamic

import (
	"slices"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// flowAdmissionIndexes holds the index for one program. Its sites are read through the checkers, so it is made once
// per program, when the first copy asks. What it holds is the names flowTypeNames gives types and declarationNames
// gives classes, which every checker of the program reads alike.
var flowAdmissionIndexes struct {
	sync.Mutex
	program rule.ProgramIdentity
	build   *flowAdmissionBuild
}

// flowAdmissionBuild is the index being made for one program, and the reads that fill it: each file's sites are read
// by the checker that owns the file, so none is checked again for the index (rule.FileReads).
type flowAdmissionBuild struct {
	reads      rule.FileReads
	adding     sync.Mutex
	admissions *flowAdmissions
}

// flowFileSites is what one file adds to the index: each site under the types its value may hold, each accessor
// class's sites by its name, and the types narrowings from `unknown`, `object` or `{}` give a value.
type flowFileSites struct {
	bySource             map[flowKey][]*flowSite
	seeds                map[string][]*flowSite
	narrowedFromAnything []flowKey
}

// flowSite is one site: the types of the slot its value goes into.
type flowSite struct {
	targets []flowKey
}

// flowAdmissionsOf is the program's index for the accessor classes in classes, each declaration with its name, every
// file read by readEachFile, the asking file's rule.Context.ReadEachFile.
func flowAdmissionsOf(
	program rule.Program,
	classes map[*ast.Node]string,
	readEachFile func(reads *rule.FileReads),
) *flowAdmissions {
	cache := &flowAdmissionIndexes
	cache.Lock()
	if cache.build == nil || cache.program != program.Identity() {
		build := &flowAdmissionBuild{admissions: &flowAdmissions{
			bySource:       map[flowKey][]*flowSite{},
			instantiations: map[string][]flowKey{},
			seeds:          map[string][]*flowSite{},
			handed:         map[flowPackage][]flowKey{},
			closures:       map[flowPackage]packageClosure{},
			reached:        map[string]*flowReached{},
		}}
		for _, sourceFile := range program.SourceFiles() {
			if !sourceFile.IsDeclarationFile && !rule.IsSourceFileDefaultLibrary(program, sourceFile) &&
				!program.IsSourceFileFromExternalLibrary(sourceFile) {
				build.reads.Files = append(build.reads.Files, sourceFile)
			}
		}
		build.reads.NewReader = func(typeChecker *checker.Checker) func(sourceFile *ast.SourceFile) {
			// The asking file's view of the program is good for the whole read, since that ask waits for its end.
			reading := newFlowReading(typeChecker, program, classes)
			return func(sourceFile *ast.SourceFile) {
				build.add(reading.sitesOf(sourceFile), reading.handover)
			}
		}
		cache.program, cache.build = program.Identity(), build
	}
	build := cache.build
	// Let go of before asking, since ReadEachFile waits on every other worker, and one walking a file may want this
	// lock. Nothing up the call chain holds another: the rule's listeners reach here through lostFromType and
	// accessorClassAdmitted, none of which takes a lock or is inside a sync.Once or a cache fill, and the class index
	// accessorClassAdmitted reads first lets go of its own before it answers (accessorClassesOf). The walk of a class's
	// reach takes the index's lock only once this has returned, and asks for no read (flowAdmissions.admits).
	cache.Unlock()
	readEachFile(&build.reads)
	return build.admissions
}

// add puts one file's sites in the index, with what the files its worker has read take from each package, in no order
// a query could tell: a query asks only what is reached.
func (build *flowAdmissionBuild) add(sites flowFileSites, handover *packageHandover) {
	build.adding.Lock()
	defer build.adding.Unlock()
	admissions := build.admissions
	for key, each := range sites.bySource {
		if _, named := admissions.bySource[key]; !named && key.generic() {
			admissions.instantiations[key.declaration] = append(admissions.instantiations[key.declaration], key)
		}
		admissions.bySource[key] = append(admissions.bySource[key], each...)
	}
	for class, each := range sites.seeds {
		admissions.seeds[class] = append(admissions.seeds[class], each...)
	}
	admissions.narrowedFromAnything = append(admissions.narrowedFromAnything, sites.narrowedFromAnything...)
	if handover == nil {
		return
	}
	for from, keys := range handover.taken {
		for _, key := range keys {
			if !slices.Contains(admissions.handed[from], key) {
				admissions.handed[from] = append(admissions.handed[from], key)
			}
		}
	}
}
