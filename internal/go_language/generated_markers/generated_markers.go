package generated_markers

import (
	"bytes"

	"golang.org/x/tools/go/analysis"
	"honnef.co/go/tools/analysis/facts/generated"
)

// generatedPrefix and generatedSuffix bound the marker `go generate`'s convention writes, and legacyCgoMarker is the
// line cgo wrote before Go 1.11, each as staticcheck spells them.
var (
	generatedPrefix = []byte("// Code generated ")
	generatedSuffix = []byte(" DO NOT EDIT.")
	legacyCgoMarker = []byte("// Created by cgo - DO NOT EDIT")
)

// ReadGeneratedMarkers is what generated.Analyzer's Run answers for pass: each file of the pass that holds a marker,
// by the name the file was parsed from, to the generator the marker names, as staticcheck's Run answers it. A file
// that cannot be read is no generated file, as staticcheck reads it, so there is no error to answer.
//
// It reads each file through pass.ReadFile, where staticcheck opens it on disk: an editor's save lints a buffer the
// disk does not hold yet and keeps the findings under the buffer's digest, so a marker read from the disk would decide
// what every later run over the saved file finds (#vam74sb).
func ReadGeneratedMarkers(pass *analysis.Pass) map[string]generated.Generator {
	generators := map[string]generated.Generator{}
	for _, file := range pass.Files {
		path := pass.Fset.PositionFor(file.Pos(), false).Filename
		contents, readError := pass.ReadFile(path)
		if readError != nil {
			continue
		}
		if generator, marked := scanGeneratedMarker(contents); marked {
			generators[path] = generator
		}
	}
	return generators
}

// scanGeneratedMarker reads source a line at a time for the first marker, as staticcheck's isGenerated does, and
// answers its generator, or false when no line is one. Each line is a slice of source, and nothing of it is kept.
func scanGeneratedMarker(source []byte) (generated.Generator, bool) {
	for line := range bytes.Lines(source) {
		// Both trims, in staticcheck's order, so a carriage return is dropped only before a newline.
		line = bytes.TrimSuffix(line, []byte("\r\n"))
		line = bytes.TrimSuffix(line, []byte("\n"))
		if generator, marked := generatorOfLine(line); marked {
			return generator, true
		}
	}
	return generated.Unknown, false
}

// generatorOfLine is the generator a line, its line ending trimmed, names when it is a marker, as staticcheck's
// isGenerated judges one: the generated prefix and suffix around a known generator's name, any other name being
// Unknown, or the legacy cgo line.
func generatorOfLine(line []byte) (generated.Generator, bool) {
	if bytes.HasPrefix(line, generatedPrefix) && bytes.HasSuffix(line, generatedSuffix) {
		// The prefix and suffix overlap in a line too short to hold both, which staticcheck marks with no name.
		if len(line)-len(generatedSuffix) < len(generatedPrefix) {
			return generated.Unknown, true
		}
		name := line[len(generatedPrefix) : len(line)-len(generatedSuffix)]
		// A conversion compared in a switch is not allocated.
		switch string(name) {
		case "by goyacc.":
			return generated.Goyacc, true
		case "by cmd/cgo;":
			return generated.Cgo, true
		case "by protoc-gen-go.":
			return generated.ProtocGenGo, true
		}
		if bytes.HasPrefix(name, []byte(`by "stringer `)) {
			return generated.Stringer, true
		}
		if bytes.HasPrefix(name, []byte("by goyacc ")) {
			return generated.Goyacc, true
		}
		return generated.Unknown, true
	}
	if bytes.Equal(line, legacyCgoMarker) {
		return generated.Cgo, true
	}
	return generated.Unknown, false
}
