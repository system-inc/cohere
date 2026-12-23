package rule_test

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"testing"
)

// Embedding fails unexpected Program reads rather than supplying permissive defaults.
type metadataLibraryProgram struct {
	rule.Program
	library tspath.PathKey
}

func (program metadataLibraryProgram) IsSourceFileDefaultLibrary(path tspath.PathKey) bool {
	return path == program.library
}
func (program metadataLibraryProgram) Options() *core.CompilerOptions {
	return &core.CompilerOptions{Lib: []string{}}
}
func (program metadataLibraryProgram) UseCaseSensitiveFileNames() bool { return true }

func TestDefaultLibraryReadersPreserveAnyAndVacuousAll(test *testing.T) {
	test.Parallel()
	shared, first, _, global := declarationsProbe(test)
	source := rule.DeclarationsIn(first, shared)[0]
	library := global.Declarations()[0]
	program := metadataLibraryProgram{library: ast.GetSourceFileOfNode(library).PathKey()}
	for _, tc := range []struct {
		name     string
		symbol   *ast.Symbol
		any, all bool
	}{
		{"nil", nil, false, true},
		{"empty", symbolDeclaring(), false, true},
		{"missing file", symbolDeclaring(nil), false, true},
		{"source", shared, false, false},
		{"library", global, true, true},
		{"library then source", symbolDeclaring(library, source), true, false},
		{"source then library", symbolDeclaring(source, library), true, false},
	} {
		// The any reader historically requires a file for every declaration it reaches; do not widen
		// its input contract while testing the all reader's deliberate missing-file exemption.
		if tc.name != "missing file" {
			if got := rule.IsSymbolFromDefaultLibrary(program, tc.symbol); got != tc.any {
				test.Errorf("%s any: got %v, want %v", tc.name, got, tc.any)
			}
		}
		if got := rule.IsDeclaredOnlyInDefaultLibraries(program, tc.symbol); got != tc.all {
			test.Errorf("%s all: got %v, want %v", tc.name, got, tc.all)
		}
	}
	// An arbitrary declaration file is neither the default library nor an installed dependency test.
	first.IsDeclarationFile = true
	if rule.IsSymbolFromDefaultLibrary(program, shared) || rule.IsDeclaredOnlyInDefaultLibraries(program, shared) {
		test.Error("non-library declaration file accepted")
	}
}

// IsDeclaredByLibrary is an any query over both kinds of library file, the default library and an installed
// package's, in either order beside the program's own declarations, and a declaration with no file counts for
// nothing.
func TestIsDeclaredByLibraryAnswersAnyLibraryDeclaration(test *testing.T) {
	test.Parallel()
	shared, first, second, global := declarationsProbe(test)
	source := rule.DeclarationsIn(first, shared)[0]
	external := rule.DeclarationsIn(second, shared)[0]
	library := global.Declarations()[0]
	program := externalLibraryProgram{
		metadataLibraryProgram: metadataLibraryProgram{library: ast.GetSourceFileOfNode(library).PathKey()},
		external:               second,
	}
	for _, tc := range []struct {
		name   string
		symbol *ast.Symbol
		want   bool
	}{
		{"nil", nil, false},
		{"empty", symbolDeclaring(), false},
		{"missing file", symbolDeclaring(nil), false},
		{"source", symbolDeclaring(source), false},
		{"default library", global, true},
		{"installed package", symbolDeclaring(external), true},
		{"source then default library", symbolDeclaring(source, library), true},
		{"default library then source", symbolDeclaring(library, source), true},
		{"source then installed package", symbolDeclaring(source, external), true},
	} {
		if got := rule.IsDeclaredByLibrary(program, tc.symbol); got != tc.want {
			test.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

// IsDeclaredOnlyByLibraries is an every query over the same two kinds of library file: one declaration of the
// program's own, or one with no file, answers false wherever it stands. A symbol declared nowhere is the checker's own,
// as `globalThis` is, and answers true.
func TestIsDeclaredOnlyByLibrariesAnswersEveryDeclaration(test *testing.T) {
	test.Parallel()
	shared, first, second, global := declarationsProbe(test)
	source := rule.DeclarationsIn(first, shared)[0]
	external := rule.DeclarationsIn(second, shared)[0]
	library := global.Declarations()[0]
	program := externalLibraryProgram{
		metadataLibraryProgram: metadataLibraryProgram{library: ast.GetSourceFileOfNode(library).PathKey()},
		external:               second,
	}
	for _, tc := range []struct {
		name   string
		symbol *ast.Symbol
		want   bool
	}{
		{"nil", nil, false},
		{"declared nowhere", symbolDeclaring(), true},
		{"missing file", symbolDeclaring(library, nil), false},
		{"source", symbolDeclaring(source), false},
		{"default library", symbolDeclaring(library), true},
		{"installed package", symbolDeclaring(external), true},
		{"default library and installed package", symbolDeclaring(library, external), true},
		{"default library then source", symbolDeclaring(library, source), false},
		{"source then installed package", symbolDeclaring(source, external), false},
	} {
		if got := rule.IsDeclaredOnlyByLibraries(program, tc.symbol); got != tc.want {
			test.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
