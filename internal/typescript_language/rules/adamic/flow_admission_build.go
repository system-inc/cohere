package adamic

import (
	"slices"
	"sync"
	"sync/atomic"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// flowAdmissionIndexes holds the index for one program. Its sites are read through the checker, so it is made once
// per program by the first checker that asks. What it holds is nodes, declarations and the names flowTypeNames gives
// types, which every checker of the program reads alike.
var flowAdmissionIndexes struct {
	sync.Mutex
	program rule.ProgramIdentity
	build   *flowAdmissionBuild
}

// flowAdmissionBuild is the index being made for one program, shared by every worker that asks: each takes the next
// file no one has taken, reads its sites through its own checker and adds them, so the files are read across the
// workers rather than by one while the others wait. Each waits until every file is read, then reads the whole index.
type flowAdmissionBuild struct {
	files      []*ast.SourceFile
	classes    map[*ast.Node]bool
	next       atomic.Int64
	read       sync.WaitGroup
	adding     sync.Mutex
	admissions *flowAdmissions
}

// flowFileSites is what one file adds to the index: each site under the types its value may hold, each accessor
// class's sites, and the types narrowings from `unknown`, `object` or `{}` give a value.
type flowFileSites struct {
	bySource             map[flowKey][]*flowSite
	seeds                map[*ast.Node][]*flowSite
	narrowedFromAnything []flowKey
}

// flowSite is one site: the types of the slot its value goes into.
type flowSite struct {
	targets []flowKey
}

// flowAdmissionsOf is the program's index for the accessor classes in classes, read through typeChecker.
func flowAdmissionsOf(
	program rule.Program,
	typeChecker *checker.Checker,
	classes map[*ast.Node]bool,
) *flowAdmissions {
	cache := &flowAdmissionIndexes
	cache.Lock()
	if cache.build == nil || cache.program != program.Identity() {
		build := &flowAdmissionBuild{classes: classes, admissions: &flowAdmissions{
			bySource:       map[flowKey][]*flowSite{},
			instantiations: map[*ast.Node][]flowKey{},
			seeds:          map[*ast.Node][]*flowSite{},
			handed:         map[flowPackage][]flowKey{},
			closures:       map[flowPackage]packageClosure{},
			reached:        map[*ast.Node]*flowReached{},
		}}
		for _, sourceFile := range program.SourceFiles() {
			if !sourceFile.IsDeclarationFile && !rule.IsSourceFileDefaultLibrary(program, sourceFile) &&
				!program.IsSourceFileFromExternalLibrary(sourceFile) {
				build.files = append(build.files, sourceFile)
			}
		}
		build.read.Add(len(build.files))
		cache.program, cache.build = program.Identity(), build
	}
	build := cache.build
	cache.Unlock()
	var reading *flowReading
	for {
		index := int(build.next.Add(1)) - 1
		if index >= len(build.files) {
			break
		}
		if reading == nil {
			reading = newFlowReading(typeChecker, program, build.classes)
		}
		build.add(reading.sitesOf(build.files[index]), reading.handover)
		build.read.Done()
	}
	build.read.Wait()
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
