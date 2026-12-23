package recorded_reads

import (
	"context"
	"go/types"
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
)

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
)

// speaker is go/types as the overlay leaves it, by a method the toolchain's own lacks, so this package compiles and is
// linted without the overlay.
type speaker interface {
	ListenToReads(heard interface {
		Heard(kind string, read types.Type, name string)
		Of(kind string, read types.Type, name string) unsafe.Pointer
		Enter(why string, own *types.Package) unsafe.Pointer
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

	// keep is handed each collector whose reads are an action's, an answer's before its reads are made.
	keep func(gathered *collector)

	// entered is how many times each reason was entered.
	enteredLock sync.Mutex
	entered     map[string]int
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
		entered: map[string]int{}}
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
			into.origins[read.Underlying()] = read.Origin().Underlying()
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

// recordAlias records a read of what each alias of another package on read's chain stands for, when read is one.
func (heard *listener) recordAlias(into *collector, read types.Type) {
	for alias, isAlias := read.(*types.Alias); isAlias; alias, isAlias = alias.Rhs().(*types.Alias) {
		typeName := alias.Origin().Obj()
		if typeName.Pkg() != nil && typeName.Pkg() != into.own {
			into.add(readKey{kind: kindAlias, of: typeName})
		}
	}
}

// recordContent records a read of read when it is the underlying type of a type name. An interface's is its type set,
// made of each interface it embeds too.
func (heard *listener) recordContent(into *collector, read types.Type) {
	under := read
	if origin := into.origins[read]; origin != nil {
		under = origin
	}
	if len(heard.ownersOf(under)) > 0 {
		key := readKey{kind: kindContent, under: under}
		if _, known := into.reads[key]; known {
			return
		}
		into.add(key)
	}
	composite, isInterface := under.(*types.Interface)
	if !isInterface {
		return
	}
	for embedded := range composite.EmbeddedTypes() {
		named, isNamed := types.Unalias(embedded).(*types.Named)
		if !isNamed {
			continue
		}
		if inner, embedsInterface := named.Underlying().(*types.Interface); embedsInterface {
			heard.recordContent(into, inner)
		}
	}
}

// ownersOf are the type names with under as their underlying type.
func (heard *listener) ownersOf(under types.Type) []*types.TypeName {
	heard.ownersLock.RLock()
	defer heard.ownersLock.RUnlock()
	return heard.owners[under]
}

// learn learns which type names of declaring each underlying type is of. A basic type is its kind, and the universe's
// any is every package's, so a read of either is no read of a type name declared as it.
func (heard *listener) learn(declaring *types.Package) {
	heard.ownersLock.Lock()
	defer heard.ownersLock.Unlock()
	anyInterface := types.Universe.Lookup("any").Type().Underlying()
	for _, name := range declaring.Scope().Names() {
		typeName, isTypeName := declaring.Scope().Lookup(name).(*types.TypeName)
		if !isTypeName || typeName.IsAlias() {
			continue
		}
		under := typeName.Type().Underlying()
		if _, isBasic := under.(*types.Basic); !isBasic && under != anyInterface {
			heard.owners[under] = append(heard.owners[under], typeName)
		}
	}
}

// forget forgets all that was learned of declaring, the packages of one tree that has run, so what a run holds is
// what the trees it runs now do. release forgets the collectors.
func (heard *listener) forget(declaring map[*types.Package]bool) {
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

// release forgets the labels of spent, whose actions have ended, so nothing more is heard as theirs.
func (heard *listener) release(spent ...*collector) {
	for _, each := range spent {
		heard.collectors.Delete(each.labels)
	}
}

// kept is how many collectors and underlying types heard still holds: none once every tree has run.
func (heard *listener) kept() int {
	heard.ownersLock.RLock()
	defer heard.ownersLock.RUnlock()
	held := len(heard.owners)
	heard.collectors.Range(func(any, any) bool {
		held++
		return true
	})
	return held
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
