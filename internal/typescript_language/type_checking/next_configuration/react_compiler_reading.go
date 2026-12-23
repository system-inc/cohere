package next_configuration

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// reactCompilerReading is one program's answer, with everything it rests on, which ReactCompilerFingerprint hashes.
type reactCompilerReading struct {
	answer ReactCompiler

	// files are the files the reader opened, next.config first, each once.
	files []*ast.SourceFile

	// facts are what else the answer rests on: each import it resolved and to which file, and a next.config it found
	// on disk outside the program.
	facts []string

	// uses are the functions the reader followed that their file uses at another place too, each with that place.
	uses map[*ast.Node]*ast.Node

	// taken are the import and export specifiers the reader followed.
	taken map[*ast.Node]bool

	// followed are the objects, lists and functions the names and exports the reader followed hold.
	followed map[*ast.Node]bool

	// handedBack are the names a function the reader followed reads from outside itself, whose object it could hand to
	// each of its callers.
	handedBack []handedBack

	// comparing says the reading is made only to tell which value a name holds (secondImports), so nothing is asked of
	// what else its file does with it.
	comparing bool
}

// handedBack is a name read inside function that is declared outside it.
type handedBack struct {
	name     *ast.Node
	function *ast.Node
}

// open records a file the reader opened, once.
func (reading *reactCompilerReading) open(file *ast.SourceFile) {
	if !slices.Contains(reading.files, file) {
		reading.files = append(reading.files, file)
	}
}

// noteUse records another place a function the reader followed is used, the first one met.
func (reading *reactCompilerReading) noteUse(function *ast.Node, use *ast.Node) {
	if reading.uses == nil {
		reading.uses = map[*ast.Node]*ast.Node{}
	}
	if reading.uses[function] == nil {
		reading.uses[function] = use
	}
}

// take records an import or export specifier the reader followed.
func (reading *reactCompilerReading) take(specifier *ast.Node) {
	if reading.taken == nil {
		reading.taken = map[*ast.Node]bool{}
	}
	reading.taken[specifier] = true
}

// follow records a value a name or an export holds, when a change to it, or another caller of it, could matter.
func (reading *reactCompilerReading) follow(value *ast.Node) {
	written := ast.SkipOuterExpressions(value, ast.OEKAll)
	if written.Kind == ast.KindIdentifier || (!canBeChanged(written) && !isFunction(written)) {
		return
	}
	if reading.followed == nil {
		reading.followed = map[*ast.Node]bool{}
	}
	reading.followed[written] = true
}

// followOut records a name declared in scope with each function around it there, which could hand its value back.
func (reading *reactCompilerReading) followOut(name *ast.Node, scope *ast.Node) {
	for function := name.Parent; function != nil && function != scope; function = function.Parent {
		if isFunction(function) {
			reading.handedBack = append(reading.handedBack, handedBack{name: name, function: function})
		}
	}
}

// absorb records what another reading rests on as resting this one too.
func (reading *reactCompilerReading) absorb(other *reactCompilerReading) {
	for _, file := range other.files {
		reading.open(file)
	}
	reading.facts = append(reading.facts, other.facts...)
}

// note records a fact the answer rests on beyond the files' text.
func (reading *reactCompilerReading) note(fact string) {
	reading.facts = append(reading.facts, fact)
}
