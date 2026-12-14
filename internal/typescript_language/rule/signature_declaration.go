package rule

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// SignatureDeclaration is what a signature's declaration is, as scalars and never as syntax: its kind, whether it
// has a body, whether it is abstract, and whether it sits in one of the program's own source files rather than a
// declaration file, a default library or an installed package's file. A rule asks it of a call's resolved signature
// to tell a claim written in a type position from one a body makes, without a node it could descend into, which is
// why the type-reach guard trusts SignatureDeclarationOf.
type SignatureDeclaration struct {
	// Kind is the declaration's syntax kind, KindUnknown for a signature with no declaration, as the checker makes
	// for a union's or an intersection's.
	Kind     ast.Kind
	HasBody  bool
	Abstract bool

	// InProgramSource is whether the declaration's file is a source file of the program: not a declaration file,
	// not a default library, and not one the compiler found by searching node_modules (ReadsModuleResolution).
	InProgramSource bool
}

// SignatureDeclarationOf describes signature's declaration (SignatureDeclaration). The rule declares
// ReadsDefaultLibrary and ReadsModuleResolution, as isLibraryFile reads.
func SignatureDeclarationOf(program Program, signature *checker.Signature) SignatureDeclaration {
	if signature == nil || signature.Declaration() == nil {
		return SignatureDeclaration{Kind: ast.KindUnknown}
	}
	declaration := signature.Declaration()
	described := SignatureDeclaration{
		Kind: declaration.Kind,
		// The function flags say whether a body is there without handing it over.
		HasBody:  ast.IsFunctionLike(declaration) && ast.GetFunctionFlags(declaration)&ast.FunctionFlagsInvalid == 0,
		Abstract: ast.HasSyntacticModifier(declaration, ast.ModifierFlagsAbstract),
	}
	file := ast.GetSourceFileOfNode(declaration)
	described.InProgramSource = file != nil &&
		!file.IsDeclarationFile &&
		program != nil && !isLibraryFile(program, file)
	return described
}
