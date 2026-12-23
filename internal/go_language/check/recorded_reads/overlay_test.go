package recorded_reads

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// typesPath is go/types' import path.
const typesPath = "go/types"

// heardFields are the fields of go/types' own types whose read is a read of what a type is, by the type's name and
// then the field's, each with the function that tells the listener of it. A read of one anywhere in the package is
// heard, so an accessor a later Go release adds is too, and so is a read a helper of go/types makes for its caller.
// An alias keeps what it stands for in actual as well, read in unalias alone, which tells of the alias itself
// (silencings). A package's name and the names its scope holds are read of no type, and heard of the package.
var heardFields = map[string]map[string]string{
	"Struct":    {"fields": "heardContent", "tags": "heardContent"},
	"Interface": {"methods": "heardContent", "embeddeds": "heardContent", "tset": "heardContent"},
	"Signature": {"params": "heardContent", "results": "heardContent", "variadic": "heardContent"},
	"Pointer":   {"base": "heardContent"},
	"Slice":     {"elem": "heardContent"},
	"Array":     {"elem": "heardContent", "len": "heardContent"},
	"Map":       {"key": "heardContent", "elem": "heardContent"},
	"Chan":      {"elem": "heardContent", "dir": "heardContent"},
	"Alias":     {"fromRHS": "heardAlias"},
	"Named":     {"methods": "heardMethods", "underlying": "heardUnderlying", "tparams": "heardParameters"},
	"TypeParam": {"bound": "heardConstraint"},
	"Package":   {"name": "heardPackageName"},
	"Scope":     {"elems": "heardNames"},
}

// silencing is how one function of go/types is silenced: what it hears of its call before it is, and the text in it the
// silence starts at, its start when that is empty. Instead is a line planted in the silence's place, for a function
// whose call is a read of its own and is silenced only of another package's type, or one silenced nowhere.
type silencing struct {
	hearing string
	from    string
	instead string
}

// silencings are the functions of go/types that fill in or derive a type the first time it is asked for, or ask what
// every tree that type-checks answers alike, each a read the type checker makes for itself, by the function's name
// after its receiver's: what the caller then reads of the answer is heard where it reads it.
var silencings = map[string]silencing{
	"Named.unpack":            {from: "n.mu.Lock()"},
	"Named.resolveUnderlying": {},
	"Named.expandMethod":      {},
	"Named.Method":            {hearing: "heardMethods(t)"},
	"Named.lookupMethod":      {hearing: "heardMethodNamed(n, name)"},
	"Named.cleanup":           {},
	"Alias.cleanup":           {},
	"unalias":                 {hearing: "heardAlias(a0)"},
	"computeInterfaceTypeSet": {hearing: "heardContent(ityp)"},
	// What the type checker reads of other packages as it checks one decides that one's type errors, so they are the
	// package's reads as a rule's are.
	"Checker.checkFiles": {instead: "if listener != nil { defer listener.Resume(listener.Check(check.pkg)) }"},
	// Each asks an imported package's name for the words of an error, or whether it is one at all.
	"Checker.importPackage": {},
	"Checker.qualifier":     {},
	"Checker.markImports":   {},
	"Scope.Lookup":          {hearing: "heardNameIn(s, name)"},
	"Named.methodIndex":     {},
	// Asked when a method is missing: whether an embedded field's type is invalid, which none is in a tree that
	// type-checks.
	"hasInvalidEmbeddedFields": {},
	// Hands back the first of two identical instances it made (ownProgramPlacings).
	"Instantiate":             {instead: "if listener != nil { ctxt = listener.ContextOf(ctxt) }"},
	"lookupFieldOrMethod":     {instead: answeredWhole(`heardOf("lookup", T, name)`)},
	"lookupFieldOrMethodImpl": {instead: answeredWhole(`heardOf("lookup", T, name)`)},
	// Each asks a type for a part of its own that only a type parameter could bring in: one of the package being
	// checked, so that a type holds itself, or one whose size no build knows.
	"Checker.validType":  {instead: walked("closed", "typ")},
	"Checker.hasVarSize": {instead: walked("closed", "t")},
	// Each asks a type what a hidden field's written properties answer, and its own fields in turn.
	"Config.offsetsof": {instead: walked("properties", "T")},
	"comparableType":   {instead: walked("properties", "T")},
	"gcSizes.Sizeof":   {instead: walked("properties", "T")},
	"gcSizes.Alignof":  {instead: walked("properties", "T")},
	"NewMethodSet":     {instead: answeredWhole(`heardOf("methodset", T, "")`)},
}

// walked is the line that has what the rest of a function reads heard as the walk of the type asked names, asking
// question.
func walked(question string, asked string) string {
	return "if listener != nil { if held := listener.Walk(\"" + question + "\", " + asked +
		"); held != nil { defer listener.Resume(held) } }"
}

// answeredWhole is the line that silences the rest of a function when heard, a call that tells the listener of a read
// of a whole type, says the listener took it.
func answeredWhole(heard string) string {
	return "if held := " + heard + "; held != nil { defer listener.Resume(held) }"
}

// placing is a line the overlay adds to a file of cohere's own under internal/go_language: added, after the text after,
// which the file must hold once, as it must each of stands: what the line says of the code is true only while the code
// holds them.
type placing struct {
	file   string
	after  string
	added  string
	stands []string
}

// placings are the lines of cohere's own whose reads are not the running action's.
var placings = []placing{
	// An answer is computed in the package that declares what it is about, whose own verdict its reads are held to.
	{file: "fact_resolver/resolver_store.go",
		after: "\t// made from a placeholder would answer a later question without asking again.\n",
		added: "\tleaveReads := types.EnterReads(\"home\", home.Types)\n"},
	{file: "fact_resolver/resolver_store.go", after: "\tanswer := compute(home)\n", added: "\tleaveReads()\n"},
	// An object's place in its package names the object, in every build that declares it, and decides nothing.
	{file: "fact_resolver/resolver_reads.go", after: ") pathOf(object types.Object) (objectpath.Path, bool) {\n",
		added: "\tdefer types.EnterReads(\"named\", nil)()\n"},
	{file: "intermediate_representation/package_members.go",
		after: "func declaresValue(packageTypes *types.Package, object types.Object) bool {\n",
		added: "\tdefer types.EnterReads(\"named\", nil)()\n"},
	// What fixes a method's name is recorded as a Method or Interface lookup, judged by the one bit its rule reads,
	// which rules_source_repository's methodLookupRules pin rule by rule: these are theirs, each answering one or
	// reading, once a load, what a package declares for it (load_memo). The helper itself is silenced nowhere, so a
	// rule that comes to read by it is heard.
	{file: "rules/declared_ownership/foreign_interfaces.go", after: ") fixedBy(method *types.Func) *types.TypeName {\n",
		added: "\tdefer types.EnterReads(\"lookup\", nil)()\n"},
	{file: "rules/consistency_no_abbreviated_identifier/analyzer.go",
		after: "func fixingMethod(reachable reach, method *types.Func) *types.Func {\n",
		added: "\tdefer types.EnterReads(\"lookup\", nil)()\n"},
	// Whether any package it reaches has a name is recorded as a PackageName lookup, of the one name it asks about.
	{file: "rules/consistency_no_abbreviated_identifier/analyzer.go",
		after: "\treachable := reach{packageNames: map[string]bool{}, reads: reads}\n",
		added: "\tdefer types.EnterReads(\"lookup\", nil)()\n"},
	{file: "rules/consistency_no_abbreviated_identifier/analyzer.go",
		after: "func declaredMethodsOf(declaring *types.Package) map[string][]foreignMethod {\n",
		added: "\tdefer types.EnterReads(\"lookup\", nil)()\n"},
	{file: "rules/consistency_no_any/foreign_methods.go",
		after: "func declaredMethodsOf(declaring *types.Package) *foreignMethods {\n",
		added: "\tdefer types.EnterReads(\"lookup\", nil)()\n"},
	{file: "rules/consistency_no_any/flow_analysis.go",
		after: ") matchingForeignMethod(method *types.Func) *types.Func {\n",
		added: "\tdefer types.EnterReads(\"lookup\", nil)()\n"},
	// A sealed interface's variants are recorded as a Variants lookup, whose question a verdict asks again.
	{file: "rules/correctness_require_every_sealed_variant/sealing_package.go",
		after: "func sealingPackageOf(declaring *types.Package) *sealingPackage {\n",
		added: "\tdefer types.EnterReads(\"lookup\", nil)()\n"},
	{file: "rules/correctness_require_every_sealed_variant/sealing_package.go",
		after: "func variantsAnswer(declaring *types.Package, name string) string {\n",
		added: "\tdefer types.EnterReads(\"lookup\", nil)()\n"},
	{file: "rules/correctness_require_every_sealed_variant/sealing_package.go",
		after: ") variantsOf(sealed *types.Named) ([]variant, bool) {\n",
		added: "\tdefer types.EnterReads(\"lookup\", nil)()\n"},
	// Whether a type holds a type parameter no argument fills: one declared at package level holds none past its own
	// arguments, which are searched before this, so what it declares answers no in every build.
	{file: "rules/vet/iface_assert/free_type_parameters.go",
		after: "\t\t// A type declared inside a generic function can hold the function's type parameters in its " +
			"underlying type.\n",
		added: "\t\tif declared := typed.Obj(); declared.Pkg() != nil && " +
			"declared.Parent() == declared.Pkg().Scope() {\n" +
			"\t\t\tdefer types.EnterReads(\"answered\", nil)()\n\t\t}\n"},
}

// recordedLookups are the lines that record the lookups placings leaves reads to (enteredLookup), each with nothing
// added: a silence is true only while its rule still records the question.
var recordedLookups = []placing{
	{file: "rules/declared_ownership/foreign_interfaces.go", after: "\tfixedBy := interfaces.fixedBy(method)\n" +
		"\tinterfaces.reads.AddLookup(build_reads.Lookup{\n\t\tQuery:   build_reads.QueryInterface,\n"},
	{file: "rules/consistency_no_abbreviated_identifier/analyzer.go", after: "\tfixing := fixingMethod(reachable, " +
		"method)\n\tcontext.Reads().AddLookup(build_reads.Lookup{\n\t\tQuery:   build_reads.QueryMethod,\n"},
	{file: "rules/consistency_no_abbreviated_identifier/analyzer.go",
		after: "\ttaken := reachable.packageNames[name]\n\treachable.reads.AddLookup(build_reads.Lookup{" +
			"Query: build_reads.QueryPackageName, "},
	{file: "rules/consistency_no_any/flow_analysis.go", after: "\tmatched := flows.matchingForeignMethod(method)\n" +
		"\tflows.context.Reads().AddLookup(build_reads.Lookup{\n\t\tQuery:   build_reads.QueryMethod,\n"},
	{file: "rules/correctness_require_every_sealed_variant/analyzer.go", after: "\tif reads := context.Reads(); " +
		"sealing != context.Package && reads != nil {\n\t\tname := sealed.Obj().Name()\n" +
		"\t\treads.AddLookup(build_reads.Lookup{Query: build_reads.QueryVariants, "},
}

// walkPlacings mark each walk of a type a rule makes that type_predicates.Observe writes the answer of for a hidden
// field, so what the walk reads behind such a field is told from what a rule reads any other way.
var walkPlacings = []placing{
	walkOf("type_predicates/locks/lock_path.go", "func Of(typed types.Type) Path {\n", "typed"),
	walkOf("type_predicates/binary_encodable.go",
		"func BinaryEncodable(judged types.Type, boolEncodable func() bool) bool {\n", "judged"),
	walkOf("type_predicates/may_hold_float.go", "func MayHoldFloat(valueType types.Type) bool {\n", "valueType"),
	walkOf("type_predicates/only_basic_values.go", "func OnlyBasicValues(valueType types.Type) bool {\n", "valueType"),
	walkOf("type_predicates/verbs/argument_matcher.go",
		"func Match(accepted Kinds, passedType types.Type) (string, bool) {\n", "passedType"),
	walkOf("type_predicates/verbs/argument_matcher.go",
		"func MatchNested(accepted Kinds, nestedType types.Type) (string, bool) {\n", "nestedType"),
	walkOf("type_predicates/verbs/argument_matcher.go", "func IsConvertibleToString(valueType types.Type) bool {\n",
		"valueType"),
}

// walkOf is the placing that marks the function of file declared as the walk of the type its parameter asked is.
func walkOf(file string, declared string, asked string) placing {
	return placing{file: file, after: declared, added: "\tdefer types.EnterWalk(" + asked + ")()\n"}
}

// hearingSource is the file the overlay adds to go/types: the listener, how a test sets it by a method the toolchain's
// go/types lacks, and what each planted line calls.
const hearingSource = `package types

import "unsafe"

type readListener interface {
	Heard(kind string, read Type, name string)
	HeardIn(kind string, read *Scope, name string)
	Walk(question string, asked Type) unsafe.Pointer
	Entering() bool
	Judging() bool
	StartLine()
	FinishLine() string
	LineRead(kind string, object Object)
	Mark(kind string, object Object, asked Type) string
	Digested(digest []byte, parts [][]byte)
	Compared(digest []byte)
	ComparedRead(kind string, object Object, name string)
	ComparedIn(kind string, of *Scope, name string)
	Check(own *Package) unsafe.Pointer
	Silence() unsafe.Pointer
	Resume(unsafe.Pointer)
	Of(kind string, read Type, name string) unsafe.Pointer
	Enter(why string, own *Package) unsafe.Pointer
	Reader() *Package
	ContextOf(shared *Context) *Context
}

var listener readListener

// ListenToReads has each read of what a type is told to heard.
func (*StdSizes) ListenToReads(heard interface {
	Heard(kind string, read Type, name string)
	HeardIn(kind string, read *Scope, name string)
	Walk(question string, asked Type) unsafe.Pointer
	Entering() bool
	Judging() bool
	StartLine()
	FinishLine() string
	LineRead(kind string, object Object)
	Mark(kind string, object Object, asked Type) string
	Digested(digest []byte, parts [][]byte)
	Compared(digest []byte)
	ComparedRead(kind string, object Object, name string)
	ComparedIn(kind string, of *Scope, name string)
	Check(own *Package) unsafe.Pointer
	Silence() unsafe.Pointer
	Resume(unsafe.Pointer)
	Of(kind string, read Type, name string) unsafe.Pointer
	Enter(why string, own *Package) unsafe.Pointer
	Reader() *Package
	ContextOf(shared *Context) *Context
}) {
	listener = heard
}

// EnterReads has what the caller reads until the function it returns is called gathered as why says: own's, or not.
func EnterReads(why string, own *Package) func() {
	if listener == nil {
		return func() {}
	}
	held := listener.Enter(why, own)
	if held == nil {
		return func() {}
	}
	return func() { listener.Resume(held) }
}

// Reader is the package whose reads the running goroutine makes, nil for none.
func Reader() *Package {
	if listener == nil {
		return nil
	}
	return listener.Reader()
}

// EnterWalk has what the caller reads until the function it returns is called heard as the walk of asked.
func EnterWalk(asked Type) func() {
	if listener == nil {
		return func() {}
	}
	held := listener.Walk("properties", asked)
	if held == nil {
		return func() {}
	}
	return func() { listener.Resume(held) }
}

// Entering reports whether a verdict called a function that writes a line or makes a digest, which then calls itself.
func Entering() bool { return listener != nil && listener.Entering() }

// Judging reports whether a verdict is running.
func Judging() bool { return listener != nil && listener.Judging() }

// Written is what write writes, each line of it with the mark of what was read for them all.
func Written[Text string | []string](write func() Text) Text {
	listener.StartLine()
	text := write()
	mark := listener.FinishLine()
	switch text := any(text).(type) {
	case string:
		return any(text + mark).(Text)
	case []string:
		marked := make([]string, len(text))
		for index, line := range text {
			marked[index] = line + mark
		}
		return any(marked).(Text)
	}
	return text
}

// LineRead tells of a read of object for the line being written.
func LineRead(kind string, object Object) {
	if listener != nil {
		listener.LineRead(kind, object)
	}
}

// Mark is the mark of a read of object, or of the type asked, for a list whose every part is written.
func Mark(kind string, object Object, asked Type) string {
	if listener == nil {
		return ""
	}
	return listener.Mark(kind, object, asked)
}

// Digested tells what digest was made of.
func Digested(digest [32]byte, parts [][]byte) { listener.Digested(digest[:], parts) }

// ComparedDigest tells that a verdict compared digest with the other build's.
func ComparedDigest(digest [32]byte) {
	if listener != nil {
		listener.Compared(digest[:])
	}
}

// ComparedRead tells that a verdict asked both builds what name is in object, and compared the answers.
func ComparedRead(kind string, object Object, name string) {
	if listener != nil {
		listener.ComparedRead(kind, object, name)
	}
}

// ComparedIn tells that a verdict asked both builds the name of a package, or name of its scope.
func ComparedIn(kind string, of *Package, name string) {
	if listener != nil {
		listener.ComparedIn(kind, of.scope, name)
	}
}

func heardPackageName(read *Package) *Package {
	if listener != nil && read.scope != nil {
		listener.HeardIn("package", read.scope, "")
	}
	return read
}

func heardNames(read *Scope) *Scope {
	if listener != nil && read.parent == Universe {
		listener.HeardIn("names", read, "")
	}
	return read
}

func heardNameIn(read *Scope, name string) {
	if listener != nil && read.parent == Universe {
		listener.HeardIn("scope", read, name)
	}
}

func heardOf(kind string, read Type, name string) unsafe.Pointer {
	if listener == nil {
		return nil
	}
	return listener.Of(kind, read, name)
}

func heardContent[Read Type](read Read) Read {
	if listener != nil {
		listener.Heard("content", read, "")
	}
	return read
}

func heardAlias(read *Alias) *Alias {
	if listener != nil {
		listener.Heard("alias", read, "")
	}
	return read
}

func heardMethods(read *Named) *Named {
	if listener != nil {
		listener.Heard("methods", read, "")
	}
	return read
}

func heardParameters(read *Named) *Named {
	if listener != nil {
		listener.Heard("parameters", read, "")
	}
	return read
}

func heardConstraint(read *TypeParam) *TypeParam {
	if listener != nil {
		listener.Heard("constraint", read, "")
	}
	return read
}

func heardMethodNamed(read *Named, name string) {
	if listener != nil {
		listener.Heard("method", read, name)
	}
}

func heardUnderlying(read *Named) *Named {
	if listener != nil {
		listener.Heard("kind", read, "")
	}
	return read
}
`

// silence is the line that silences the running goroutine for the rest of the function it is planted in.
const silence = "if listener != nil { if held := listener.Silence(); held != nil { defer listener.Resume(held) } }"

// labelsSource is the file the overlay adds to runtime/pprof, whose goroutine labels tell whose read a read is: each
// goroutine hands its own to the ones it starts.
const labelsSource = `package pprof

import "unsafe"

// CurrentLabels are the running goroutine's labels, by identity, nil for none.
func (LabelSet) CurrentLabels() unsafe.Pointer { return runtime_getProfLabel() }

// HoldLabels gives the running goroutine labels CurrentLabels returned.
func (LabelSet) HoldLabels(labels unsafe.Pointer) { runtime_setProfLabel(labels) }
`

// insertion is text planted at offset of a file.
type insertion struct {
	offset int
	text   string
}

// planted is what an overlay planted: how many reads of each of heardFields, by its type's name, a dot and its own, and
// which of silencings, each by its name.
type planted struct {
	reads    map[string]int
	silenced map[string]bool
}

// writeOverlay writes into directory the go command's overlay that has root's go/types tell a listener of each read of
// what a type is, and returns the overlay file's path and what it planted. languageDirectory is cohere's
// internal/go_language. It fails, naming it, when go/types no longer declares one of silencings or reads one of
// heardFields nowhere, as one it renamed, or a file no longer holds one of placings.
func writeOverlay(root string, languageDirectory string, directory string) (string, planted, error) {
	total := planted{reads: map[string]int{}, silenced: map[string]bool{}}
	replaced := map[string]string{}
	write := func(path string, name string, content []byte) error {
		written := filepath.Join(directory, name)
		replaced[path] = written
		return os.WriteFile(written, content, 0o600)
	}
	if typesError := plantTypes(root, &total, write); typesError != nil {
		return "", total, typesError
	}
	for name := range silencings {
		if !total.silenced[name] {
			return "", total, fmt.Errorf("go/types no longer declares %s, which the overlay silences", name)
		}
	}
	var unread []string
	for typeName, fields := range heardFields {
		for field := range fields {
			if total.reads[typeName+"."+field] == 0 {
				unread = append(unread, typeName+"."+field)
			}
		}
	}
	if len(unread) > 0 {
		slices.Sort(unread)
		return "", total, fmt.Errorf("go/types reads none of %v where the overlay hears it", unread)
	}
	if placeError := plantPlacings(languageDirectory, write); placeError != nil {
		return "", total, placeError
	}
	addedError := errors.Join(
		write(filepath.Join(languageDirectory, "intermediate_representation", "recorded_reads_own_program.go"),
			"own_program.go", []byte(ownProgramSource)),
		plantEarly(root, write),
		write(filepath.Join(root, "src", "go", "types", "recorded_reads_hearing.go"), "hearing.go",
			[]byte(hearingSource)),
		write(filepath.Join(root, "src", "runtime", "pprof", "recorded_reads_labels.go"), "labels.go",
			[]byte(labelsSource)),
	)
	if addedError != nil {
		return "", total, addedError
	}
	encoded, encodeError := json.Marshal(map[string]any{"Replace": replaced})
	if encodeError != nil {
		return "", total, encodeError
	}
	overlay := filepath.Join(directory, "overlay.json")
	return overlay, total, os.WriteFile(overlay, encoded, 0o600)
}

// plantTypes writes, by write, each file of root's go/types that a read or a silence is planted in.
//
// Mutates: total gains what it planted
func plantTypes(root string, total *planted, write func(path string, name string, content []byte) error) error {
	fileSet := token.NewFileSet()
	library := newLibraryImporter(root, fileSet)
	names, files, parseError := library.parse(typesPath)
	if parseError != nil {
		return parseError
	}
	information := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}}
	configuration := types.Config{Importer: library}
	if _, checkError := configuration.Check(typesPath, fileSet, files, information); checkError != nil {
		return fmt.Errorf("type-checking go/types: %w", checkError)
	}
	for index, file := range files {
		content, readError := os.ReadFile(names[index])
		if readError != nil {
			return readError
		}
		insertions, plantError := insertionsIn(fileSet, file, content, information, total)
		if plantError != nil {
			return plantError
		}
		if len(insertions) == 0 {
			continue
		}
		if writeError := write(names[index], "types_"+filepath.Base(names[index]),
			inserted(content, insertions)); writeError != nil {
			return writeError
		}
	}
	return nil
}

// insertionsIn is what is planted in file, whose bytes are content: silencings' lines in the functions they name, and
// around the operand of each read of heardFields anywhere else, the call that tells of it.
//
// Mutates: total gains what is planted
func insertionsIn(
	fileSet *token.FileSet,
	file *ast.File,
	content []byte,
	information *types.Info,
	total *planted,
) ([]insertion, error) {
	var insertions []insertion
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Body == nil {
			continue
		}
		name := functionName(function)
		silenced, isSilenced := silencings[name]
		if isSilenced {
			start := fileSet.Position(function.Body.Lbrace).Offset + 1
			found := bytes.Index(content[start:fileSet.Position(function.Body.Rbrace).Offset], []byte(silenced.from))
			if found < 0 {
				return nil, fmt.Errorf("go/types' %s no longer holds %q, where the overlay silences it", name,
					silenced.from)
			}
			insertions = append(insertions, insertion{offset: start + found, text: silenced.line()})
			total.silenced[name] = true
		}
		if isSilenced && silenced.instead == "" {
			continue
		}
		written := map[ast.Expr]bool{}
		ast.Inspect(function.Body, func(node ast.Node) bool {
			if assignment, isAssignment := node.(*ast.AssignStmt); isAssignment {
				for _, target := range assignment.Lhs {
					written[ast.Unparen(target)] = true
				}
			}
			selector, isSelector := node.(*ast.SelectorExpr)
			// A field the type checker writes is one of a type it is making, and no read.
			if !isSelector || written[selector] {
				return true
			}
			if heard, field := heardBy(information.Selections[selector]); heard != "" {
				insertions = append(insertions,
					insertion{offset: fileSet.Position(selector.X.Pos()).Offset, text: heard + "("},
					insertion{offset: fileSet.Position(selector.X.End()).Offset, text: ")"})
				total.reads[field]++
			}
			return true
		})
	}
	return insertions, nil
}

// line is the line silenced's function is planted with.
func (silenced silencing) line() string {
	if silenced.instead != "" {
		return "\n" + silenced.instead + "\n"
	}
	if silenced.hearing != "" {
		return "\n" + silenced.hearing + "; " + silence + "\n"
	}
	return "\n" + silence + "\n"
}

// heardBy is the function that tells of selection, a read of one of heardFields through a pointer, and the field, by
// its type's name, a dot and its own; both are empty for any other selection.
func heardBy(selection *types.Selection) (heard string, field string) {
	if selection == nil || selection.Kind() != types.FieldVal {
		return "", ""
	}
	pointer, isPointer := selection.Recv().(*types.Pointer)
	if !isPointer {
		return "", ""
	}
	receiver, isNamed := pointer.Elem().(*types.Named)
	if !isNamed || receiver.Obj().Pkg().Path() != typesPath {
		return "", ""
	}
	typeName, fieldName := receiver.Obj().Name(), selection.Obj().Name()
	return heardFields[typeName][fieldName], typeName + "." + fieldName
}

// functionName is function's name, after its receiver's type's and a dot for a method.
func functionName(function *ast.FuncDecl) string {
	if function.Recv == nil {
		return function.Name.Name
	}
	receiver := function.Recv.List[0].Type
	if pointer, isPointer := receiver.(*ast.StarExpr); isPointer {
		receiver = pointer.X
	}
	if identifier, isIdentifier := receiver.(*ast.Ident); isIdentifier {
		return identifier.Name + "." + function.Name.Name
	}
	return function.Name.Name
}

// inserted is content with insertions planted.
//
// Mutates: insertions is sorted by offset
func inserted(content []byte, insertions []insertion) []byte {
	slices.SortStableFunc(insertions, func(left, right insertion) int { return left.offset - right.offset })
	var written bytes.Buffer
	last := 0
	for _, each := range insertions {
		written.Write(content[last:each.offset])
		written.WriteString(each.text)
		last = each.offset
	}
	written.Write(content[last:])
	return written.Bytes()
}

// plantPlacings writes, by write, each file placings names under languageDirectory with its lines added.
func plantPlacings(languageDirectory string, write func(path string, name string, content []byte) error) error {
	contents := map[string]string{}
	for _, each := range slices.Concat(placings, ownProgramPlacings, recordedLookups, walkPlacings, comparedPlacings) {
		path := filepath.Join(languageDirectory, filepath.FromSlash(each.file))
		content, held := contents[path]
		if !held {
			read, readError := os.ReadFile(path)
			if readError != nil {
				return readError
			}
			content = string(read)
		}
		if count := strings.Count(content, each.after); count != 1 {
			return fmt.Errorf("%s holds %q %d times, want once: the overlay adds a line after it", each.file,
				each.after, count)
		}
		for _, stood := range each.stands {
			if strings.Count(content, stood) != 1 {
				return fmt.Errorf("%s no longer holds %q once, which a line the overlay adds stands on", each.file,
					stood)
			}
		}
		contents[path] = strings.Replace(content, each.after, each.after+each.added, 1)
	}
	for path, content := range contents {
		name := "cohere_" + filepath.Base(filepath.Dir(path)) + "_" + filepath.Base(path)
		if writeError := write(path, name, []byte(content)); writeError != nil {
			return writeError
		}
	}
	return nil
}
