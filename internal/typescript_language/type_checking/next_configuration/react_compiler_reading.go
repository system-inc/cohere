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
}

// open records a file the reader opened, once.
func (reading *reactCompilerReading) open(file *ast.SourceFile) {
	if !slices.Contains(reading.files, file) {
		reading.files = append(reading.files, file)
	}
}

// note records a fact the answer rests on beyond the files' text.
func (reading *reactCompilerReading) note(fact string) {
	reading.facts = append(reading.facts, fact)
}
