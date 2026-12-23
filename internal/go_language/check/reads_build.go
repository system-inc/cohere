package check

import (
	"fmt"
	"go/types"
	"reflect"
	"slices"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/objectpath"
	"honnef.co/go/tools/analysis/facts/deprecated"

	"github.com/system-inc/cohere/internal/go_language/build_reads"
	"github.com/system-inc/cohere/internal/go_language/cache"
)

// FactLookup is one build's facts as a verdict asks them: the fact of type factType on the object at path in the
// package at owner, or on that package itself when path is empty, and whether there is one.
type FactLookup func(owner string, path objectpath.Path, factType reflect.Type) (analysis.Fact, bool)

// ClosureLookup is the types of the package at path among those a judged package reaches in a build through its
// imports, nil when it reaches none there: load.ClosureTypes read at path, asked of a map (closureLookupOf) or of the
// build's closure index (closureIndex.typesOf).
type ClosureLookup func(path string) *types.Package

// closureLookupOf is closure, load.ClosureTypes's map, asked as a ClosureLookup.
func closureLookupOf(closure map[string]*types.Package) ClosureLookup {
	return func(path string) *types.Package { return closure[path] }
}

// ReadsBuild is what the verdicts on packages' reads compute of one build's types, the host's or an extra build's
// (linux, windows, freebsd), memoized for the build, so every package's verdict renders each object once (#b2t9xmf).
// Which packages a verdict asks of is the judged package's own (see TypesHold), since a test variant sees its
// package's test variant at that package's path. Verdicts run on several goroutines, so its memos are written once
// and read many times without a lock (sync.Map), and only the method index, appended to, is under its lock: the
// verdicts deciding a load at once never queue on each other's hits (#b2t9xmf).
type ReadsBuild struct {
	// lock guards methodIndex and whole, and orders each package's entries in the index before it reads as indexed.
	lock sync.Mutex

	// digests are each object's closure digest, a cache.Key by types.Object, and graph the named types they are made
	// of (typeGraph).
	digests sync.Map
	graph   *typeGraph

	// paths are each object's objectpath, an objectPathResult by types.Object, and encoder the encoder that found them,
	// which keeps what it learns of each package for the next object of it, under its own lock.
	paths       sync.Map
	encoder     objectpath.Encoder
	encoderLock sync.Mutex

	// closures are each root's import closure, a []*types.Package by root, the root and every package it reaches,
	// walked once (closureOf), indexedRoots the roots whose whole closure is in the method index (indexedClosureOf),
	// and methodIndex the type names of every package indexed with a method of each name, both as the rules index them
	// and by their whole method sets (indexPackage), by the name, each package's methods read once, when it is first
	// indexed (indexed, a package read as indexed only once its entries are in methodIndex). So no Interface or Method
	// lookup walks a closure or a method set again.
	closures     sync.Map
	indexedRoots sync.Map
	methodIndex  map[string][]packageMethods
	indexed      sync.Map

	// whole is the memo's twin told no build, which renders every field of every type whole, for a package with
	// assembly files (Restoring.Assembly), made the first time one is judged (wholeTwin).
	whole *ReadsBuild

	// uses are each object's digest as a use of each kind but the whole judges it, a cache.Key by useKey (useDigest),
	// and wholeTypeNames each type name's digest of its whole lines, a cache.Key by *types.TypeName
	// (NamedTypesWritten).
	uses           sync.Map
	wholeTypeNames sync.Map

	// candidates are each type name's candidate for a Method or Interface lookup of a query and name, a
	// memoizedCandidate by candidateKey (candidate).
	candidates sync.Map

	// methodReads are what a method set reads of each method, a methodRead by *types.Func.
	methodReads sync.Map

	// embeddedReads are what a type that embeds others reads of each, an embeddedRead by *types.TypeName.
	embeddedReads sync.Map

	// useReaches are what each use but a whole one adds to a dependence set, a useReach by useKey, worked out once for
	// every package that makes the use (dependenceReach.use).
	useReaches sync.Map

	// dependences are each package's dependence set, a DependenceSet by the package's *build_reads.Reads, asked of
	// the host's memo alone, which every build shares (Dependence), and reaches the packages each type name's closure
	// reaches, which the sets are gathered from (typeReach).
	dependences sync.Map
	reaches     typeReach

	// walking, indexing and computing, nil outside tests, are told of each root as its closure is walked, of each
	// package as it is indexed, and of each package whose dependence set is computed (dependenceOf), so a test can
	// count them.
	walking   func(*types.Package)
	indexing  func(*types.Package)
	computing func(Restoring)
}

// packageMethods are the type names of owner with a method of one name, as indexPackage indexes them: ruleTypeNames
// as the rules that record a Method or Interface lookup index them, which the one-bit judgment reads
// (methodLookupHolds), and methodSetTypeNames by their whole method sets, which the closure judgment reads where that
// bit can flip with nothing the rules read changing (lookupHolds).
type packageMethods struct {
	owner              *types.Package
	ruleTypeNames      []*types.TypeName
	methodSetTypeNames []*types.TypeName
}

// ruleTypeNames and methodSetTypeNames pick one of an index entry's two lists, for a reader of the index that takes
// either (verdict.buildCandidates).
func ruleTypeNames(indexed packageMethods) []*types.TypeName      { return indexed.ruleTypeNames }
func methodSetTypeNames(indexed packageMethods) []*types.TypeName { return indexed.methodSetTypeNames }

// useKey is one object judged as one kind of use.
type useKey struct {
	object types.Object
	kind   build_reads.UseKind
}

// objectPathResult is an object's objectpath, and whether it has one.
type objectPathResult struct {
	path  objectpath.Path
	found bool
}

// NewReadsBuild is an empty memo of one build's closure digests, objectpaths, closures and method names.
func NewReadsBuild() *ReadsBuild {
	return &ReadsBuild{graph: newTypeGraph(), methodIndex: map[string][]packageMethods{}}
}

// wholeTwin is the memo's twin told no build, which renders every field whole, made once.
func (build *ReadsBuild) wholeTwin() *ReadsBuild {
	build.lock.Lock()
	defer build.lock.Unlock()
	if build.whole == nil {
		build.whole = NewReadsBuild()
	}
	return build.whole
}

// measureBy has the memo render another package's unexported field by its properties under sizes, the build's
// (typeGraph.measureBy), asked before the build's first verdict; a memo never told renders every field whole.
func (build *ReadsBuild) measureBy(sizes types.Sizes) {
	if sizes != nil {
		build.graph.measureBy(sizes)
	}
}

// nodeCounts are how many nodes of the memo and its whole twin took the host's lines, how many were rendered, and how
// many of those were of a restored package the host had no node of the same path and name for (typeGraph.nodeCounts).
func (build *ReadsBuild) nodeCounts() (int, int, int) {
	reused, rendered, unmatched := build.graph.nodeCounts()
	build.lock.Lock()
	whole := build.whole
	build.lock.Unlock()
	if whole != nil {
		wholeReused, wholeRendered, wholeUnmatched := whole.graph.nodeCounts()
		reused, rendered, unmatched = reused+wholeReused, rendered+wholeRendered, unmatched+wholeUnmatched
	}
	return reused, rendered, unmatched
}

// measuredSizes are the word size and the maximum alignment of the sizes the memo measures another package's unexported
// fields by (measureBy), and false for a memo never told its build, which renders every field whole. The maximum
// alignment is int64's, which the gc compiler's sizes, the only ones a load gives, cap at it, and which no target
// aligns past 8.
func (build *ReadsBuild) measuredSizes() (int64, int64, bool) {
	sizes := build.graph.measuredSizes()
	if sizes == nil {
		return 0, 0, false
	}
	wordSize, maximumAlignment := MeasureOf(sizes)
	return wordSize, maximumAlignment, true
}

// MeasureOf are the word size and the maximum alignment of sizes, which are all a load's sizes, the gc compiler's
// (types.SizesFor), are made of: what hostSizesDiffer compares, and the body reach's sizes rule too (#w72zxtq).
func MeasureOf(sizes types.Sizes) (int64, int64) {
	return sizes.Sizeof(types.Typ[types.Uintptr]), sizes.Alignof(types.Typ[types.Int64])
}

// closureDigest is object's closure digest (typeGraph.closureDigest), memoized: what an importer can observe of
// object, another package's, its own line and every named type its type reaches, each type as exportRendering writes
// it, unexported fields included, and unexported methods only where an importer sees them (importerSeesMethod), so two
// builds whose types render alike for it digest it alike, and a struct two levels down whose unexported field differs
// by target changes the digest of every object that reaches it.
// It errs wide, as exportRendering does: a digest that changes when it need not costs the reading package a recheck,
// while one that stays the same when it should change restores a stale analysis.
func (build *ReadsBuild) closureDigest(object types.Object) cache.Key {
	if known, isKnown := build.digests.Load(object); isKnown {
		digest, isDigest := known.(cache.Key)
		if !isDigest {
			// Invariant: closureDigest stores only a cache.Key.
			panic(fmt.Sprintf("check: the closure digest of %s is a %T", object.Name(), known))
		}
		return digest
	}
	digest := build.graph.closureDigest(object)
	build.digests.Store(object, digest)
	return digest
}

// useDigest is object's digest as a use of kind judges it (#mjdf7ah), memoized: a whole use's closure digest
// (closureDigest), and for every other kind the lines of the object that kind reads (useLines), so two builds digest a
// use alike exactly when what the use read of the object renders alike in both.
func (build *ReadsBuild) useDigest(object types.Object, kind build_reads.UseKind) cache.Key {
	if kind == build_reads.UseWhole {
		return build.closureDigest(object)
	}
	key := useKey{object: object, kind: kind}
	if known, isKnown := build.uses.Load(key); isKnown {
		digest, isDigest := known.(cache.Key)
		if !isDigest {
			// Invariant: useDigest stores only a cache.Key.
			panic(fmt.Sprintf("check: the use digest of %s is a %T", object.Name(), known))
		}
		return digest
	}
	lines := build.useLines(object, kind)
	parts := make([][]byte, 0, len(lines)+1)
	parts = append(parts, []byte(kind))
	for _, line := range lines {
		parts = append(parts, []byte(line))
	}
	digest := cache.DigestOf(parts...)
	build.uses.Store(key, digest)
	return digest
}

// useLines are the lines of object a use of kind reads (build_reads.UseKind):
//   - a member, its own line (ownRendering), and the line of each field of an unnamed struct its own type holds that
//     the build renders by its properties, as its closure digest's own part writes them;
//   - a type name named, its path, name, type parameters and kind, and for an alias the type it names;
//   - what it declares, its underlying type, every named type in it by name, and every method of the type and of a
//     pointer to it an importer can see (importerSees), promoted ones included (declaredLines).
//
// A line writes an alias by its name, so each kind ends in a line for every alias its lines write, and every alias
// those stand for in turn (aliasLines): `func Get() platform.Word` reads otherwise where Word stands for another type.
//
// A kind about a type, asked of an object that is no type name, reads the object's closure, which reads the most.
func (build *ReadsBuild) useLines(object types.Object, kind build_reads.UseKind) []string {
	if kind == build_reads.UseMember {
		step := directTypeNames(rootTypes(object), build.graph.sizesForWalk())
		return slices.Concat([]string{ownRendering(object)}, step.observed, aliasLines(rootTypes(object)))
	}
	typeName, isTypeName := object.(*types.TypeName)
	if !isTypeName {
		closure := build.closureDigest(object)
		return []string{"closure " + string(closure[:])}
	}
	if kind == build_reads.UseDeclared {
		return build.declaredLines(typeName)
	}
	return append([]string{typeNameLine(typeName)}, aliasLines(typesNamed(typeName))...)
}

// declaredLines are what typeName declares, as a use of it reads them (UseDeclared). A type that promotes no method
// has its underlying type and its whole method set in its graph node's own lines, rendered once, and for a package the
// build restored taken from the host (typeGraph.ownLines). One that embeds another has its underlying type and its
// method set written out, since what it promotes is declared elsewhere, and each type it embeds at any depth: its name
// and kind, which a walk along the embedding asks at every step, and its exported fields, which a look by name finds
// promoted (embeddedLines). The properties of an unexported field are left out of both: they are a value's to read,
// which uses the type whole.
func (build *ReadsBuild) declaredLines(typeName *types.TypeName) []string {
	if !promotes(typeName.Type()) {
		node := build.graph.renderedNode(typeName, build.graph.sizesForWalk())
		return slices.Concat(node.lines[:node.ownLineCount], linesOfAliases(aliasesOfNode(node)))
	}
	underlying := typeName.Type().Underlying()
	return slices.Concat([]string{typeNameLine(typeName), "underlying " + writtenType(underlying)},
		aliasLines(append(typesNamed(typeName), underlying)), build.embeddedLines(typeName),
		build.methodSetLines(typeName))
}

// embeddedLines are what a type that embeds others reads of each, at any depth: its name and kind (typeNameLine), the
// own line of each field an importer selects or selects through, exported or embedded, the name of each exported
// method, and what an interface holds, which may be more than methods: one that holds `comparable` or type terms makes
// every interface that embeds it a constraint alone. Then what each alias those lines write stands for. The embedded
// fields say how deep and how often each type is embedded, and the methods which names it declares, since a name two
// types embedded at one depth both have is promoted from neither. Every other unexported field is left out, since no
// importer can select it, so a struct such as os.File's own, unexported but for what it embeds and laid out by target,
// reads alike.
func (build *ReadsBuild) embeddedLines(typeName *types.TypeName) []string {
	var lines []string
	var aliases []*types.TypeName
	for _, embedded := range embeddedTypeNames(typeName.Type()) {
		if embedded == typeName || embedded.Pkg() == nil {
			continue
		}
		read := build.embeddedRead(embedded)
		lines = append(lines, read.lines...)
		aliases = withEach(aliases, read.aliases)
	}
	return append(lines, linesOfAliases(aliases)...)
}

// embeddedRead is what a type reads of one it embeds: its lines, and the aliases those write (aliasesWritten).
type embeddedRead struct {
	lines   []string
	aliases []*types.TypeName
}

// embeddedRead is embedded's, worked out once for the build, since many types may embed one.
func (build *ReadsBuild) embeddedRead(embedded *types.TypeName) embeddedRead {
	known, isKnown := build.embeddedReads.Load(embedded)
	if !isKnown {
		read := embeddedRead{lines: []string{typeNameLine(embedded)}}
		var written []types.Type
		if structure, isStruct := embedded.Type().Underlying().(*types.Struct); isStruct && !embedded.IsAlias() {
			for field := range structure.Fields() {
				if field.Exported() || field.Embedded() {
					read.lines = append(read.lines, ownRendering(field))
					written = append(written, field.Type())
				}
			}
		}
		if !embedded.IsAlias() && types.IsInterface(embedded.Type()) {
			held := embedded.Type().Underlying()
			read.lines = append(read.lines, "holds "+writtenType(held))
			written = append(written, held)
		}
		read.lines = append(read.lines, "methods "+strings.Join(exportedMethodNames(embedded), " "))
		read.aliases = aliasesWritten(written)
		known, _ = build.embeddedReads.LoadOrStore(embedded, read)
	}
	read, isRead := known.(embeddedRead)
	if !isRead {
		// Invariant: embeddedRead stores only an embeddedRead.
		panic(fmt.Sprintf("check: the embedded read of %s is a %T", embedded.Name(), known))
	}
	return read
}

// exportedMethodNames are the names of the exported methods declared on typeName's type, of either receiver, sorted:
// none for an interface, which holds its methods itself, nor for an alias, whose type is embedded by its own name.
func exportedMethodNames(typeName *types.TypeName) []string {
	named, isNamed := typeName.Type().(*types.Named)
	if !isNamed {
		return nil
	}
	var names []string
	for method := range named.Methods() {
		if method.Exported() {
			names = append(names, method.Name())
		}
	}
	slices.Sort(names)
	return names
}

// withEach is aliases with each of added it does not hold yet.
func withEach(aliases []*types.TypeName, added []*types.TypeName) []*types.TypeName {
	grown := aliases
	for _, alias := range added {
		if !slices.Contains(grown, alias) {
			grown = append(grown, alias)
		}
	}
	return grown
}

// promotes reports whether declared's method set can hold a method declared elsewhere: a struct with an embedded
// field, or an interface that embeds a type.
func promotes(declared types.Type) bool {
	switch underlying := declared.Underlying().(type) {
	case *types.Struct:
		for field := range underlying.Fields() {
			if field.Embedded() {
				return true
			}
		}
	case *types.Interface:
		return underlying.NumEmbeddeds() > 0
	}
	return false
}

// typesNamed are the types typeName's own line writes (typeNameLine): its type parameters' constraints, and for an
// alias the type it names.
func typesNamed(typeName *types.TypeName) []types.Type {
	var named []types.Type
	constraints := func(parameters *types.TypeParamList) {
		for parameter := range parameters.TypeParams() {
			named = append(named, parameter.Constraint())
		}
	}
	switch declared := typeName.Type().(type) {
	case *types.Named:
		constraints(declared.TypeParams())
	case *types.Alias:
		constraints(declared.TypeParams())
		named = append(named, declared.Rhs())
	}
	return named
}

// aliasesWritten are the aliases a line that writes each of written names, each once, in the order a walk meets them,
// and those the types they stand for name in turn, to the end of every chain. An alias of no package, the universe's
// any, is the same in every build.
func aliasesWritten(written []types.Type) []*types.TypeName {
	return aliasesAmong(closureWalkStep(written, nil, false).typeNames)
}

// aliasesAmong are the aliases of named, and those the types they stand for name in turn, each once (aliasesWritten).
func aliasesAmong(named []*types.TypeName) []*types.TypeName {
	var aliases []*types.TypeName
	for pending := named; len(pending) > 0; {
		var stoodFor []types.Type
		for _, typeName := range pending {
			if typeName.IsAlias() && !slices.Contains(aliases, typeName) {
				aliases = append(aliases, typeName)
				stoodFor = append(stoodFor, typesNamed(typeName)...)
			}
		}
		if len(stoodFor) == 0 {
			break
		}
		pending = closureWalkStep(stoodFor, nil, false).typeNames
	}
	return aliases
}

// aliasesOfNode are the aliases node's lines write, and those they stand for in turn (aliasesAmong): its edges' and
// those of the unexported fields its underlying type writes by name.
func aliasesOfNode(node *typeNode) []*types.TypeName {
	return aliasesAmong(withObserved(slices.Clone(node.edges), node.observedTypes))
}

// aliasLines are the lines of the aliases a line that writes each of written names (aliasesWritten), each saying what
// the alias stands for.
func aliasLines(written []types.Type) []string {
	return linesOfAliases(aliasesWritten(written))
}

// linesOfAliases are each of aliases' line, which says what it stands for.
func linesOfAliases(aliases []*types.TypeName) []string {
	var lines []string
	for _, alias := range aliases {
		lines = append(lines, typeNameLine(alias))
	}
	return lines
}

// typeNameLine is a type name as a use of its name reads it: its package's path, its name, its type parameters, its
// kind, and for an alias the type it names, written.
func typeNameLine(typeName *types.TypeName) string {
	line := "type name of " + typeName.Pkg().Path() + " " + typeName.Name()
	switch declared := typeName.Type().(type) {
	case *types.Named:
		line += renderedTypeParameters(declared.TypeParams())
	case *types.Alias:
		line += renderedTypeParameters(declared.TypeParams()) + " alias of " + writtenType(declared.Rhs())
	}
	return line + " kind " + kindOf(types.Unalias(typeName.Type()).Underlying())
}

// kindOf is the kind of an underlying type, as a use of a type's name reads it, a basic type's by which basic type it
// is: SA5008 judges a `json` tag's `string` option by the basic kind a field's pointer points to, through the pointed
// type's name alone.
func kindOf(underlying types.Type) string {
	switch underlying := underlying.(type) {
	case *types.Basic:
		return "basic " + underlying.Name()
	case *types.Pointer:
		return "pointer"
	case *types.Array:
		return "array"
	case *types.Slice:
		return "slice"
	case *types.Map:
		return "map"
	case *types.Chan:
		return "channel"
	case *types.Struct:
		return "struct"
	case *types.Signature:
		return "function"
	case *types.Interface:
		return "interface"
	default:
		return "other"
	}
}

// NamedTypesWritten are the named types and aliases typed names before a closure walk stops at each (directTypeNames),
// each once, written ` path.Name{digest}`, the digest of its whole lines as a use of what it declares reads them
// (useLines), as the object differential compares a type name (#wcwx8vf): the body differential writes them beside
// each expression's type (#w72zxtq), so two named types of one name whose layout or method set differ read apart.
// Empty when typed names none. Each type name's digest is computed once.
func (build *ReadsBuild) NamedTypesWritten(typed types.Type) string {
	var written strings.Builder
	for _, typeName := range directTypeNames([]types.Type{typed}, nil).typeNames {
		written.WriteString(" " + typeName.Pkg().Path() + "." + typeName.Name() + "{" +
			build.wholeTypeNameDigest(typeName).String() + "}")
	}
	return written.String()
}

// wholeTypeNameDigest is the digest of typeName's whole lines (NamedTypesWritten), memoized.
func (build *ReadsBuild) wholeTypeNameDigest(typeName *types.TypeName) cache.Key {
	if known, isKnown := build.wholeTypeNames.Load(typeName); isKnown {
		digest, isDigest := known.(cache.Key)
		if !isDigest {
			// Invariant: wholeTypeNameDigest stores only a cache.Key.
			panic(fmt.Sprintf("check: the whole lines digest of %s is a %T", typeName.Name(), known))
		}
		return digest
	}
	lines := build.useLines(typeName, build_reads.UseDeclared)
	parts := make([][]byte, 0, len(lines))
	for _, line := range lines {
		parts = append(parts, []byte(line))
	}
	digest := cache.DigestOf(parts...)
	build.wholeTypeNames.Store(typeName, digest)
	return digest
}

// methodSetLines are the methods of typeName's type, and of a pointer to it unless it is an interface, that an importer
// can see, each by the set it is in, its name, its index through embedded fields, whether it is reached through a
// pointer, and its own line, then what each alias those lines write stands for (aliasLines): what an interface's
// satisfaction, checked statically, reads of the type, promoted methods included.
func (build *ReadsBuild) methodSetLines(typeName *types.TypeName) []string {
	sets := []types.Type{typeName.Type()}
	if !types.IsInterface(typeName.Type()) {
		sets = append(sets, types.NewPointer(typeName.Type()))
	}
	var lines []string
	var aliases []*types.TypeName
	for _, set := range sets {
		head := "method of " + writtenType(set) + " "
		for selection := range types.NewMethodSet(set).Methods() {
			method, isMethod := selection.Obj().(*types.Func)
			if !isMethod || !build.graph.importerSees(method) {
				continue
			}
			read := build.methodRead(method)
			lines = append(lines, fmt.Sprintf("%s%s at %v indirect %t %s", head, method.Name(), selection.Index(),
				selection.Indirect(), read.line))
			aliases = withEach(aliases, read.aliases)
		}
	}
	return append(lines, linesOfAliases(aliases)...)
}

// methodRead is what a method set reads of one method: its own line and the aliases that line writes (aliasesWritten).
type methodRead struct {
	line    string
	aliases []*types.TypeName
}

// methodRead is method's, worked out once for the build: a method of a type many others embed is in each one's set.
func (build *ReadsBuild) methodRead(method *types.Func) methodRead {
	known, isKnown := build.methodReads.Load(method)
	if !isKnown {
		known, _ = build.methodReads.LoadOrStore(method,
			methodRead{line: ownRendering(method), aliases: aliasesWritten(rootTypes(method))})
	}
	read, isRead := known.(methodRead)
	if !isRead {
		// Invariant: methodRead stores only a methodRead.
		panic(fmt.Sprintf("check: the method read of %s is a %T", method.Name(), known))
	}
	return read
}

// pathOf is object's objectpath in its package, and whether it has one.
func (build *ReadsBuild) pathOf(object types.Object) (objectpath.Path, bool) {
	if known, isKnown := build.paths.Load(object); isKnown {
		result, isResult := known.(objectPathResult)
		if !isResult {
			// Invariant: pathOf stores only an objectPathResult.
			panic(fmt.Sprintf("check: the objectpath of %s is a %T", object.Name(), known))
		}
		return result.path, result.found
	}
	// Two verdicts may encode the same object at once; the encoder answers both alike, so either may store it.
	build.encoderLock.Lock()
	path, pathError := build.encoder.For(object)
	build.encoderLock.Unlock()
	build.paths.Store(object, objectPathResult{path: path, found: pathError == nil})
	return path, pathError == nil
}

// closureOf is root's import closure, root and every package it reaches, walked once for the build, none of it
// indexed by the walk. The build's side of a verdict indexes only the packages a lookup reads of it
// (verdict.indexBuildCandidates): on a platform build most of the closure is restored from the host, whose type names
// stand for it, and the method sets of thousands of packages nobody reads were most of the verdict's time (#yse6t59).
func (build *ReadsBuild) closureOf(root *types.Package) []*types.Package {
	if known, isKnown := build.closures.Load(root); isKnown {
		closure, isClosure := known.([]*types.Package)
		if !isClosure {
			// Invariant: closureOf stores only a []*types.Package.
			panic(fmt.Sprintf("check: the closure of %s is a %T", root.Path(), known))
		}
		return closure
	}
	if build.walking != nil {
		build.walking(root)
	}
	reached := slices.Collect(build_reads.ClosurePackages([]*types.Package{root}))
	build.closures.Store(root, reached)
	return reached
}

// indexedClosureOf is root's import closure (closureOf), every package of it indexed by its methods' names
// (indexPackage) before it is returned, as the host's side reads it: every host candidate of a lookup's closure is
// read, so the host indexes the whole of it. A root is told indexed once, so a later verdict that asks it again
// spends one load rather than a load per package.
func (build *ReadsBuild) indexedClosureOf(root *types.Package) []*types.Package {
	reached := build.closureOf(root)
	if _, known := build.indexedRoots.Load(root); known {
		return reached
	}
	for _, each := range reached {
		build.indexPackage(each)
	}
	// Stored once every package of it is indexed, so a verdict that skips the loop finds each in the method index.
	build.indexedRoots.Store(root, true)
	return reached
}

// indexPackage adds the type names declaring declares to the method index, once for the build, in two lists by each
// method's name.
//
//   - As the rules that record a Method or Interface lookup index them (rules_source_repository's methodLookupRules),
//     which the one-bit judgment reads: an interface by each method of its method set, embedded ones included, an
//     alias's too, since initialism reads every interface by its name; and any other named type by each method it
//     declares, of either receiver, never one an embedded field promotes, which no rule reads. An alias of a type that
//     is not an interface is no entry: abbreviated and no-any skip every alias, and initialism reads interfaces alone.
//   - By every type name's whole method set, a pointer's for a type that is not an interface, promoted methods and
//     aliases included, which the closure judgment reads: where it is kept, the bit can flip with nothing the rules
//     read changing, as when abbreviated validates a type argument against a constraint's method, which a method an
//     embedded field promotes satisfies (#swv3jbw).
func (build *ReadsBuild) indexPackage(declaring *types.Package) {
	if _, known := build.indexed.Load(declaring); known {
		return
	}
	byName := map[string]packageMethods{}
	// One namer reads every type name's method set by its names alone, never building the set (#5xzb4q2).
	namer := newMethodSetNamer()
	for _, name := range declaring.Scope().Names() {
		typeName, isTypeName := declaring.Scope().Lookup(name).(*types.TypeName)
		if !isTypeName {
			continue
		}
		setOf := typeName.Type()
		if !types.IsInterface(setOf) {
			setOf = types.NewPointer(setOf)
		}
		wholeSetNames := namer.methodNames(setOf)
		for _, methodName := range wholeSetNames {
			entry := byName[methodName]
			entry.methodSetTypeNames = append(entry.methodSetTypeNames, typeName)
			byName[methodName] = entry
		}
		if types.IsInterface(typeName.Type()) {
			for _, methodName := range wholeSetNames {
				entry := byName[methodName]
				entry.ruleTypeNames = append(entry.ruleTypeNames, typeName)
				byName[methodName] = entry
			}
			continue
		}
		named, isNamed := typeName.Type().(*types.Named)
		if typeName.IsAlias() || !isNamed {
			continue
		}
		for method := range named.Methods() {
			entry := byName[method.Name()]
			entry.ruleTypeNames = append(entry.ruleTypeNames, typeName)
			byName[method.Name()] = entry
		}
	}
	build.lock.Lock()
	defer build.lock.Unlock()
	// Another verdict may have indexed it meanwhile, and a package is indexed once. It reads as indexed only
	// once its entries are in the method index, so a verdict that skips it finds them there.
	if _, known := build.indexed.Load(declaring); known {
		return
	}
	if build.indexing != nil {
		build.indexing(declaring)
	}
	for methodName, entry := range byName {
		entry.owner = declaring
		build.methodIndex[methodName] = append(build.methodIndex[methodName], entry)
	}
	build.indexed.Store(declaring, true)
}

// methodsNamed are the packages indexed so far with a type name with a method named name, each with those type
// names. The slice is the index's as it stands: a later package's entry is appended past its end, never into it.
func (build *ReadsBuild) methodsNamed(name string) []packageMethods {
	build.lock.Lock()
	defer build.lock.Unlock()
	return build.methodIndex[name]
}

// candidateKey is what one memoized candidate is asked by: a type name, for a lookup of query and name.
type candidateKey struct {
	typeName *types.TypeName
	query    string
	name     string
}

// memoizedCandidate is methodCandidateOf's answer for a candidateKey, asked with no answer, whether the type name is a
// candidate at all, and its name as a side's candidates are keyed (objectName).
type memoizedCandidate struct {
	candidate   methodCandidate
	isCandidate bool
	key         string
}

// candidate is methodCandidateOf of typeName for a lookup of query and name, rendered once per type name, query and
// name in the build, since every lookup of one name asks the same type names: on the reference tree hundreds of lookups
// of Clone rendered every type name with a Clone again for each (#8fbkkp4). answer, which only an interface's
// holdsAnswer reads, is read past the memo. It is the candidate, its name as a side's candidates are keyed, and false
// when typeName is no candidate.
func (build *ReadsBuild) candidate(
	typeName *types.TypeName,
	query string,
	name string,
	answer types.Object,
) (methodCandidate, string, bool) {
	key := candidateKey{typeName: typeName, query: query, name: name}
	stored, found := build.candidates.Load(key)
	if !found {
		candidate, isCandidate := methodCandidateOf(typeName, query, name, nil)
		stored, _ = build.candidates.LoadOrStore(key, memoizedCandidate{candidate: candidate,
			isCandidate: isCandidate, key: objectName(typeName)})
	}
	memoized, _ := stored.(memoizedCandidate)
	if memoized.isCandidate && memoized.candidate.isInterface && answer != nil {
		if interfaceType, isInterface := typeName.Type().Underlying().(*types.Interface); isInterface {
			memoized.candidate.holdsAnswer = holdsAnswer(interfaceType, answer)
		}
	}
	return memoized.candidate, memoized.key, memoized.isCandidate
}

// Restoring is one package of the host's run whose reads a verdict judges in another build.
type Restoring struct {
	// Path is the package's path, whose own objects a read never asks of the other build: its own inputs are the
	// host's there, which the portable digest compares (cache.Keyed.Portable).
	Path string

	// Imports are the paths of the packages it imports, the roots of its import closure in the other build, the same
	// as the host's while its own inputs are.
	Imports []string

	// Name is the package's name, which a PackageName lookup of an importer reads, the same in every build its own
	// inputs are the host's, and which tells the walk whether a package that changed in a build changed its closure's
	// names (untouchedOf).
	Name string

	// Reads are its reads on the host's run, for a package the host checked this run. A package with none is declined
	// (noReads).
	Reads *build_reads.Reads

	// Assembly is whether it has assembly files, whose frames vet's asmdecl lays out field by field: the name, offset,
	// size and kind of every field of each argument's type, another package's unexported ones too, which no property
	// stands for. Its types' reads are judged by every type they reach rendered whole, every field's type entered.
	Assembly bool
}

// noReads is why a package that holds no reads is declined: no verdict can judge it.
const noReads = "noReads: it holds no reads"

// listingsRead are the analyzers whose listings of every inherited fact are read one recorded question at a time
// (checker.Options.ListingsRead). It is no carve-out from the listing's rule but the rule's own soundness argument,
// met: the deprecated facts analyzer lists every deprecation of the import closure into its result (honnef.co/go/tools
// v0.8.1, analysis/facts/deprecated/deprecated.go:146-151), and the two that read the result, the rule deprecated_use
// and standing_facts, which compares deprecations (#7v2bzvd), record a Deprecated lookup for every question they ask of
// it of another package, found or not (deprecated_use's deprecationOf and packageDeprecationOf, standing_facts'
// pushedFacts.deprecation), so every read the listing could give is a recorded read. It cannot rot silently:
// rules_source_repository's TestOnlyDeprecatedUseAndStandingFactsImportTheDeprecatedFacts fails as soon as another
// source under rules imports the deprecated facts, where it would take the result, and
// TestOnlyTheDeprecatedFactsAreListed as soon as any other registered analyzer lists.
var listingsRead = map[*analysis.Analyzer]bool{deprecated.Analyzer: true}

// deprecatedFactType is the deprecated analyzer's fact, which its result gathers for SA1019 from every fact of the
// import closure, so a Deprecated lookup is that fact asked of the build.
var deprecatedFactType = reflect.TypeFor[*deprecated.IsDeprecated]()

// TypesHold reports whether what restoring read of other packages' types on the host's run, in host, reads the same in
// build, whose packages it reaches are closure, by path, restored those of them build restored from the host's run,
// each by the host's package it was restored from, nil when the host kept none, whose nodes build takes the host's
// lines of rather than render them (typeGraph.hostLines), and when it does not, the first read that differs, named by
// its row: T for an object its type check reached, judged by the kind of use it made of it, or a selection it made
// through another package's type, L for a rule's lookup of the types, and never or unknown for reads that cannot hold
// at all. It is the load's half of the verdict, decided once the package's imports are done in build and before
// anything of the package is read there (load.Restored.Holds); FactsHold is check's. A package whose own inputs are the
// host's and whose reads hold may take the host's results in build (#b2t9xmf).
//
// A package with assembly files is judged by the memos' whole twins (Restoring.Assembly), never by another package's
// unexported field rendered by its properties, and every read of it by the read object's closure, as is every read of
// a package whose reads say so (build_reads.Reads.ClosureOnly): its frames, laid out field by field, reach past what
// the type checker records.
//
// Every read fails closed: an object with no objectpath, a package the build lacks, and a lookup of a kind it does not
// know each fail it. A package with no reads is declined (noReads).
func TypesHold(
	restoring Restoring,
	closure map[string]*types.Package,
	restored map[*types.Package]*types.Package,
	host *ReadsBuild,
	build *ReadsBuild,
) (bool, string) {
	if restoring.Reads == nil {
		return false, noReads
	}
	if restorable, why := restoring.Reads.Restorable(); !restorable {
		if restoring.Reads.Never() != "" {
			return false, "never: " + why
		}
		return false, "unknown: " + why
	}
	judgedHost, judgedBuild := host, build
	if restoring.Assembly {
		judgedHost, judgedBuild = host.wholeTwin(), build.wholeTwin()
	}
	judgedBuild.graph.learnRestored(judgedHost.graph, restored)
	judged := verdict{host: judgedHost, build: judgedBuild, closure: closureLookupOf(closure), restored: restored,
		methods: &verdictClosures{host: map[*types.Package]*gatheredClosure{}}}
	closureOnly := restoring.Assembly || restoring.Reads.ClosureOnly() != ""
	for _, use := range restoring.Reads.Uses() {
		if holds, why := judged.useHolds(use, closureOnly); !holds {
			return false, "T " + why
		}
	}
	for _, selection := range restoring.Reads.Selections() {
		if holds, why := judged.selectionHolds(selection, closureOnly); !holds {
			return false, "T " + why
		}
	}
	for _, lookup := range restoring.Reads.Lookups() {
		if lookup.Query == build_reads.QueryDeprecated {
			continue
		}
		if holds, why := judged.lookupHolds(lookup, restoring); !holds {
			return false, "L " + why
		}
	}
	return true, ""
}

// FactsHold reports whether the fact reads restoring made on the host's run of the types among factTypes, and its
// deprecation lookups when the deprecated fact is among them, read the same in build, whose facts fact gives as one
// action on the package inherited them, and when they do not, the first that differs: F for a fact, D for a
// deprecation. It is check's half of the verdict, decided as each action on the package is restored, once every
// action it inherits from has finished; an action asks only the fact types its analyzer learns, so the caller tells
// which read types every action asked.
func FactsHold(
	restoring Restoring,
	closure ClosureLookup,
	host *ReadsBuild,
	build *ReadsBuild,
	fact FactLookup,
	factTypes map[reflect.Type]bool,
) (bool, string) {
	if restoring.Reads == nil {
		return false, noReads
	}
	judged := verdict{host: host, build: build, closure: closure, fact: fact}
	for _, read := range restoring.Reads.Facts() {
		if !factTypes[read.FactType] {
			continue
		}
		if holds, why := judged.factHolds(read); !holds {
			return false, "F " + why
		}
	}
	if !factTypes[deprecatedFactType] {
		return true, ""
	}
	for _, lookup := range restoring.Reads.Lookups() {
		if lookup.Query != build_reads.QueryDeprecated {
			continue
		}
		if holds, why := judged.deprecationHolds(lookup); !holds {
			return false, "D " + why
		}
	}
	return true, ""
}

// ReadFactTypes are the fact types restoring's fact reads asked, and the deprecated fact's when it looked up a
// deprecation, every type FactsHold must be asked of before its fact reads are all decided.
func ReadFactTypes(restoring Restoring) map[reflect.Type]bool {
	if restoring.Reads == nil {
		return map[reflect.Type]bool{}
	}
	asked := map[reflect.Type]bool{}
	for _, read := range restoring.Reads.Facts() {
		asked[read.FactType] = true
	}
	for _, lookup := range restoring.Reads.Lookups() {
		if lookup.Query == build_reads.QueryDeprecated {
			asked[deprecatedFactType] = true
		}
	}
	return asked
}

// objectName is object as a reason names it, its package's path and its name.
func objectName(object types.Object) string {
	if object.Pkg() == nil {
		return object.Name()
	}
	return object.Pkg().Path() + "." + object.Name()
}

// sortTypeNames sorts typeNames by package path and name.
//
// Mutates: typeNames is sorted in place
func sortTypeNames(typeNames []*types.TypeName) {
	slices.SortFunc(typeNames, func(left, right *types.TypeName) int {
		if order := strings.Compare(left.Pkg().Path(), right.Pkg().Path()); order != 0 {
			return order
		}
		return strings.Compare(left.Name(), right.Name())
	})
}
