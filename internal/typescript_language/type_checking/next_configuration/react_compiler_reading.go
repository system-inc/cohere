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

	// comparing says the reader is following a second import only to compare it with the first (importedAgain), so
	// the first isn't compared with it in turn, and that one with the first again, without end.
	comparing bool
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

// setComparing says whether the reader is following a second import only to compare it with the first.
func (reading *reactCompilerReading) setComparing(comparing bool) {
	reading.comparing = comparing
}

// note records a fact the answer rests on beyond the files' text.
func (reading *reactCompilerReading) note(fact string) {
	reading.facts = append(reading.facts, fact)
}
