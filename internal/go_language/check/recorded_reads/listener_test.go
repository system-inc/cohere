package recorded_reads

import (
	"context"
	"go/types"
	"maps"
	"runtime/pprof"
	"sync"
	"unsafe"

	"golang.org/x/tools/go/analysis"
)

// The kinds of read go/types tells the listener of (hearingSource).
const (
	kindContent    = "content"
	kindUnderlying = "kind"
	kindMethods    = "methods"
	kindMethod     = "method"
	kindLookup     = "lookup"
	kindMethodSet  = "methodset"
	kindAlias      = "alias"

	// kindParameters is a type's type parameters, and kindConstraint one type parameter's constraint, of the type
	// parameter's own name.
	kindParameters = "parameters"
	kindConstraint = "constraint"

	// kindPackage is another package's name, kindScope one name looked up in its scope, and kindNames every name there.
	kindPackage = "package"
	kindScope   = "scope"
	kindNames   = "names"
)

// The kinds of what a verdict writes that go/types tells of no read of (comparedPlacings).
const (
	// writtenObject is an object's own line, and writtenMethod a declared method's, with its receiver.
	writtenObject = "object"
	writtenMethod = "methodline"

	// writtenMethodNames is that the names of a type's exported methods are written, however few, and writtenMethodName
	// that one of them is.
	writtenMethodNames = "methodnames"
	writtenMethodName  = "methodname"

	// writtenProperties is what every rule's walk of a type finds, written in the type's place
	// (type_predicates.Observe).
	writtenProperties = "properties"
)

// byChecker is who reads what the type checker does as it checks a package.
const byChecker = "the type checker"

// The reasons a line of cohere's own leaves an action's reads for (placings).
const (
	// enteredHome is an answer computed in the package that declares what it is about, whose reads they are.
	enteredHome = "home"

	// enteredNamed is an object's place in its package, which names it and decides nothing.
	enteredNamed = "named"

	// enteredLookup is the answer to a question recorded as a lookup, judged by that lookup's own argument.
	enteredLookup = "lookup"

	// enteredAnswered is a question every build answers alike.
	enteredAnswered = "answered"

	// enteredAsked is a question a verdict asks on the way to a line, whose answer alone the line holds.
	enteredAsked = "asked"
)

// speaker is go/types as the overlay leaves it, by a method the toolchain's own lacks, so this package compiles and is
// linted without the overlay.
type speaker interface {
	ListenToReads(heard interface {
		Heard(kind string, read types.Type, name string)
		HeardIn(kind string, read *types.Scope, name string)
		Walk(question string, asked types.Type) unsafe.Pointer
		Entering() bool
		Judging() bool
		StartLine()
		FinishLine() string
		LineRead(kind string, object types.Object)
		Mark(kind string, object types.Object, asked types.Type) string
		Digested(digest []byte, parts [][]byte)
		Compared(digest []byte)
		ComparedRead(kind string, object types.Object, name string)
		ComparedIn(kind string, of *types.Scope, name string)
		Check(own *types.Package) unsafe.Pointer
		Of(kind string, read types.Type, name string) unsafe.Pointer
		Enter(why string, own *types.Package) unsafe.Pointer
		Reader() *types.Package
		ContextOf(shared *types.Context) *types.Context
		Silence() unsafe.Pointer
		Resume(labels unsafe.Pointer)
	})
}

// labelHolder is runtime/pprof as the overlay leaves it.
type labelHolder interface {
	CurrentLabels() unsafe.Pointer
	HoldLabels(labels unsafe.Pointer)
}

// listener hears every read of a goroutine whose labels a collector's are.
type listener struct {
	labels labelHolder

	// collectors are each collector by its labels.
	collectors sync.Map

	// owners are the type names of every loaded package with each underlying type, but a basic one or any's.
	ownersLock sync.RWMutex
	owners     map[types.Type][]*types.TypeName

	// origins are the underlying type each instance's is made from, its generic's, by the instance's, of every instance
	// anyone was handed: who reads one may not be who asked for it.
	origins sync.Map

	// contexts are the context each package is heard over (ContextOf).
	contextsLock sync.Mutex
	contexts     map[contextOf]*types.Context

	// keep is handed each collector whose reads are an action's, an answer's before its reads are made.
	keep func(gathered *collector)

	// entered is how many times each reason was entered.
	enteredLock sync.Mutex
	entered     map[string]int
}

// origin is what an instance's underlying type is made from: its generic's, and the package that declares the generic.
type origin struct {
	under     types.Type
	declaring *types.Package
}

// newListener is a listener go/types tells of each read, and false in a binary built without the overlay. keep is
// handed each collector, once made, and called from several goroutines.
func newListener(keep func(gathered *collector)) (*listener, bool) {
	speaks, isSpeaker := any(&types.StdSizes{}).(speaker)
	labels, isHolder := any(pprof.LabelSet{}).(labelHolder)
	if !isSpeaker || !isHolder {
		return nil, false
	}
	heard := &listener{labels: labels, owners: map[types.Type][]*types.TypeName{}, keep: keep,
		entered: map[string]int{}, contexts: map[contextOf]*types.Context{}}
	speaks.ListenToReads(heard)
	return heard, true
}

// armed is the collector the running goroutine's reads are gathered into, nil for none.
func (heard *listener) armed() *collector {
	current := heard.labels.CurrentLabels()
	if current == nil {
		return nil
	}
	stored, _ := heard.collectors.Load(current)
	into, _ := stored.(*collector)
	return into
}

// Silence has the running goroutine heard no more until Resume is given what it returns, its labels, nil for none.
func (heard *listener) Silence() unsafe.Pointer {
	current := heard.labels.CurrentLabels()
	if current != nil {
		heard.labels.HoldLabels(nil)
	}
	return current
}

// Resume gives the running goroutine back the labels Silence, Of or Enter took.
func (heard *listener) Resume(labels unsafe.Pointer) { heard.labels.HoldLabels(labels) }

// Heard is told of a read of kind of read, of the method name when it is one method's.
func (heard *listener) Heard(kind string, read types.Type, name string) {
	into := heard.armed()
	if into == nil {
		return
	}
	held := heard.Silence()
	defer heard.Resume(held)
	into.lock.Lock()
	defer into.lock.Unlock()
	heard.record(into, kind, read, name)
}

// HeardIn is told of a read of the package whose scope is read: its name, every name it holds, or the one name.
func (heard *listener) HeardIn(kind string, read *types.Scope, name string) {
	into := heard.armed()
	if into == nil {
		return
	}
	if into.verdict != nil || read == into.own.Scope() {
		return
	}
	into.lock.Lock()
	defer into.lock.Unlock()
	into.add(readKey{kind: kind, scope: read, name: name})
}

// Walk is told of a question asked of a type and of all it holds, such as whether it holds a lock (walk), and has
// what the walk reads gathered as that question's until Resume is given what it returns: nil for one asked within
// another,
// whose reads are the outer's, and of none for one asked before, which reads the same again.
func (heard *listener) Walk(question string, asked types.Type) unsafe.Pointer {
	into := heard.armed()
	if into == nil || into.isWalk || into.verdict != nil {
		return nil
	}
	into.lock.Lock()
	defer into.lock.Unlock()
	if into.walks[walk{question: question, asked: asked}] != nil {
		return heard.Silence()
	}
	held := heard.labels.CurrentLabels()
	walking := newCollector(into.own, into.by)
	walking.isWalk = true
	into.walks[walk{question: question, asked: asked}] = walking
	heard.hold(walking)
	return held
}

// Check has what the type checker reads as it checks own gathered as own's until Resume is given what it returns. A
// rule may check files of its package again, as vet's cgocall does, which makes a package no tree holds: what that
// reads is the rule's, as anything it reads is.
func (heard *listener) Check(own *types.Package) unsafe.Pointer {
	held := heard.labels.CurrentLabels()
	if heard.armed() != nil {
		return held
	}
	checking := newCollector(own, byChecker)
	heard.keep(checking)
	heard.hold(checking)
	return held
}

// Of is told of a read of read whole, a lookup of name or its method set. When another package's named type is read, or
// pointed to, it is recorded, and what go/types reads to answer it is silenced until Resume is given what Of returns.
// Of any other type it returns nil, and what answers it is heard: an own type's method set is made of what it embeds.
func (heard *listener) Of(kind string, read types.Type, name string) unsafe.Pointer {
	into := heard.armed()
	if into == nil {
		return nil
	}
	held := heard.Silence()
	into.lock.Lock()
	defer into.lock.Unlock()
	heard.recordAlias(into, read)
	asked := types.Unalias(read)
	if pointer, isPointer := asked.(*types.Pointer); isPointer {
		heard.recordAlias(into, pointer.Elem())
		asked = types.Unalias(pointer.Elem())
	}
	named, isNamed := asked.(*types.Named)
	if !isNamed || named.Obj().Pkg() == nil || named.Obj().Pkg() == into.own {
		heard.Resume(held)
		return nil
	}
	into.add(readKey{kind: kind, of: named.Origin().Obj(), name: name})
	return held
}

// Enter has the running goroutine's reads gathered elsewhere until Resume is given what it returns, nil when they
// already are: an answer's as own's, the package it is computed in, and any other reason's nowhere.
func (heard *listener) Enter(why string, own *types.Package) unsafe.Pointer {
	into := heard.armed()
	if into == nil {
		return nil
	}
	heard.enteredLock.Lock()
	heard.entered[why]++
	heard.enteredLock.Unlock()
	if why != enteredHome {
		return heard.Silence()
	}
	if into.own == own {
		return nil
	}
	held := heard.labels.CurrentLabels()
	answering := newCollector(own, into.by)
	heard.keep(answering)
	heard.hold(answering)
	return held
}

// record records a read into into, whose lock the caller holds, on a silenced goroutine.
func (heard *listener) record(into *collector, kind string, read types.Type, name string) {
	switch read := read.(type) {
	case *types.Named:
		typeName := read.Origin().Obj()
		if typeName.Pkg() == nil || typeName.Pkg() == into.own {
			return
		}
		into.add(readKey{kind: kind, of: typeName, name: name})
		if kind == kindUnderlying && read.Origin() != read {
			heard.origins.Store(read.Underlying(),
				origin{under: read.Origin().Underlying(), declaring: typeName.Pkg()})
		}
	case *types.TypeParam:
		if typeName := read.Obj(); typeName.Pkg() != nil && typeName.Pkg() != into.own {
			into.add(readKey{kind: kind, of: typeName})
		}
	case *types.Alias:
		heard.recordAlias(into, read)
	default:
		heard.recordContent(into, read)
	}
}

// recordAlias records a read of what each alias of another package on read's chain stands for, when read is one. A
// verdict's line writes what the first stands for alone.
func (heard *listener) recordAlias(into *collector, read types.Type) {
	for alias, isAlias := read.(*types.Alias); isAlias; alias, isAlias = alias.Rhs().(*types.Alias) {
		typeName := alias.Origin().Obj()
		if typeName.Pkg() != nil && typeName.Pkg() != into.own {
			into.add(readKey{kind: kindAlias, of: typeName})
		}
		if into.verdict != nil {
			return
		}
	}
}

// recordContent records a read of read when it is the underlying type of a type name, or by the type checker, which
// reads before any package's type names are learned: which it is is asked of what it read once they are (nameOf).
func (heard *listener) recordContent(into *collector, read types.Type) {
	under := read
	if stored, _ := heard.origins.Load(read); stored != nil {
		if from, isOrigin := stored.(origin); isOrigin {
			under = from.under
		}
	}
	if into.by == byChecker || len(heard.ownersOf(under)) > 0 {
		into.add(readKey{kind: kindContent, under: under})
	}
}

// ownersOf are the type names with under as their underlying type.
func (heard *listener) ownersOf(under types.Type) []*types.TypeName {
	heard.ownersLock.RLock()
	defer heard.ownersLock.RUnlock()
	return heard.owners[under]
}

// isItsKind reports whether under, an underlying type, is said whole by its kind: a basic type, and the universe's any,
// which is every package's.
func isItsKind(under types.Type) bool {
	_, isBasic := under.(*types.Basic)
	return isBasic || under == types.Universe.Lookup("any").Type().Underlying()
}

// learn learns which type names of declaring each underlying type is of, but for one that is its kind, a read of which
// is no read of a type name declared as it.
func (heard *listener) learn(declaring *types.Package) {
	heard.ownersLock.Lock()
	defer heard.ownersLock.Unlock()
	for _, name := range declaring.Scope().Names() {
		typeName, isTypeName := declaring.Scope().Lookup(name).(*types.TypeName)
		if !isTypeName || typeName.IsAlias() {
			continue
		}
		under := typeName.Type().Underlying()
		if !isItsKind(under) {
			heard.owners[under] = append(heard.owners[under], typeName)
		}
	}
}

// forget forgets all that was learned of declaring, the packages of one tree that is judged, so what a run holds is
// what the trees it runs now do. release forgets the collectors.
func (heard *listener) forget(declaring map[*types.Package]bool) {
	heard.origins.Range(func(under any, stored any) bool {
		if from, isOrigin := stored.(origin); isOrigin && declaring[from.declaring] {
			heard.origins.Delete(under)
		}
		return true
	})
	heard.contextsLock.Lock()
	maps.DeleteFunc(heard.contexts, func(of contextOf, _ *types.Context) bool { return declaring[of.reader] })
	heard.contextsLock.Unlock()
	heard.ownersLock.Lock()
	defer heard.ownersLock.Unlock()
	for each := range declaring {
		for _, name := range each.Scope().Names() {
			typeName, isTypeName := each.Scope().Lookup(name).(*types.TypeName)
			if !isTypeName || typeName.IsAlias() {
				continue
			}
			// One underlying type may be every tree's, as `error`'s is, and keeps the owners of the others, in a list
			// of its own: whoever asked for this one may be reading it still (ownersOf).
			under := typeName.Type().Underlying()
			var kept []*types.TypeName
			for _, owner := range heard.owners[under] {
				if owner != typeName {
					kept = append(kept, owner)
				}
			}
			if len(kept) == 0 {
				delete(heard.owners, under)
			} else {
				heard.owners[under] = kept
			}
		}
	}
}

// release forgets the labels of spent, whose actions have ended, and of the walks they made, so nothing more is heard
// as theirs.
func (heard *listener) release(spent ...*collector) {
	for _, each := range spent {
		heard.collectors.Delete(each.labels)
		for _, walked := range each.walks {
			heard.collectors.Delete(walked.labels)
		}
	}
}

// kept is how many collectors, underlying types, origins and contexts heard still holds: none once every tree is
// judged.
func (heard *listener) kept() int {
	count := func(held *sync.Map) int {
		entries := 0
		held.Range(func(any, any) bool {
			entries++
			return true
		})
		return entries
	}
	heard.ownersLock.RLock()
	defer heard.ownersLock.RUnlock()
	heard.contextsLock.Lock()
	defer heard.contextsLock.Unlock()
	return count(&heard.collectors) + count(&heard.origins) + len(heard.owners) + len(heard.contexts)
}

// hold gives the running goroutine labels of into's own, which each goroutine it starts inherits.
//
// Mutates: into gains its labels
func (heard *listener) hold(into *collector) {
	pprof.SetGoroutineLabels(pprof.WithLabels(context.Background(), pprof.Labels("reads", into.by)))
	into.labels = heard.labels.CurrentLabels()
	heard.collectors.Store(into.labels, into)
}

// hear runs run with every read its goroutines make gathered, as own's by the analyzer named by.
func (heard *listener) hear(own *types.Package, by string, run func()) *collector {
	into := newCollector(own, by)
	before := heard.labels.CurrentLabels()
	defer heard.labels.HoldLabels(before)
	heard.hold(into)
	run()
	return into
}

// hearCompared runs a verdict on own's reads and returns what of other packages it compares: the reads behind each line
// that reaches a digest it compares (verdictReads), and none it makes on the way.
func (heard *listener) hearCompared(own *types.Package, verdict func()) map[readKey][]uintptr {
	before := heard.labels.CurrentLabels()
	defer heard.labels.HoldLabels(before)
	judging := newCollector(own, "verdict")
	judging.verdict = newVerdictReads()
	heard.hold(judging)
	verdict()
	heard.release(judging)
	return judging.verdict.compared
}

// wrap has each of analyzers, and each it requires at any depth, run heard, once each.
//
// Mutates: analyzers have their Run replaced, and so has each they require, for the rest of the process
func (heard *listener) wrap(analyzers []*analysis.Analyzer) {
	seen := map[*analysis.Analyzer]bool{}
	var visit func(analyzer *analysis.Analyzer)
	visit = func(analyzer *analysis.Analyzer) {
		if seen[analyzer] {
			return
		}
		seen[analyzer] = true
		for _, required := range analyzer.Requires {
			visit(required)
		}
		run := analyzer.Run
		if run == nil {
			return
		}
		analyzer.Run = func(pass *analysis.Pass) (result any, runError error) {
			heard.keep(heard.hear(pass.Pkg, analyzer.Name, func() { result, runError = run(pass) }))
			return result, runError
		}
	}
	for _, analyzer := range analyzers {
		visit(analyzer)
	}
}
