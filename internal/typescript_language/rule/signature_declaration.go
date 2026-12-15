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

// PackageDeclaration is a signature's declaration named as an installed package names it, a scalar pair the
// type-reach guard trusts as it trusts SignatureDeclaration.
type PackageDeclaration struct {
	// Package is the installed package whose file holds the declaration, read from the file's path as
	// IsDeclaredInPackage reads it: `drizzle-orm` for a file of a pnpm store's drizzle-orm.
	Package string

	// Name is the declaration's name after the names of the classes, interfaces and namespaces holding it, joined
	// by dots: `IndexBuilderOn.on` for the `on` method of `class IndexBuilderOn`, and a function's own name.
	Name string
}

// PackageDeclarationOf names signature's declaration (PackageDeclaration), so a rule's options can name a
// dependency's declaration by the package and the name its authors gave it, never by a callee's spelling at
// the call. found is false unless the declaration's file is one the compiler found by searching node_modules
// (Program.IsSourceFileFromExternalLibrary), so a program's own file, or a declaration file the tsconfig
// names, never answers for a package whatever its path. found is false too for a declaration with no name of
// its own, a function type or a computed name, or one inside anything but a class, an interface or a
// namespace, since no dotted name says where it is. The rule declares ReadsModuleResolution.
func PackageDeclarationOf(program Program, signature *checker.Signature) (described PackageDeclaration, found bool) {
	if program == nil || signature == nil || signature.Declaration() == nil {
		return PackageDeclaration{}, false
	}
	declaration := signature.Declaration()
	file := ast.GetSourceFileOfNode(declaration)
	if file == nil || !program.IsSourceFileFromExternalLibrary(file) {
		return PackageDeclaration{}, false
	}
	packageName := packageOfFileName(file.FileName().AsString())
	name, named := declarationOwnName(declaration)
	if packageName == "" || !named {
		return PackageDeclaration{}, false
	}
	for holder := declaration.Parent; holder != nil && holder.Kind != ast.KindSourceFile; holder = holder.Parent {
		switch holder.Kind {
		case ast.KindModuleBlock:
			// A namespace's body: the namespace above it is the holder that has the name.
			continue
		case ast.KindModuleDeclaration:
			if holder.AsModuleDeclaration().Name().Kind == ast.KindStringLiteral {
				// `declare module 'name'` is a module of its own, whose declarations are named from it as a
				// file's are.
				return PackageDeclaration{Package: packageName, Name: name}, true
			}
		case ast.KindClassDeclaration, ast.KindInterfaceDeclaration:
		default:
			return PackageDeclaration{}, false
		}
		holderName, holderNamed := declarationOwnName(holder)
		if !holderNamed {
			return PackageDeclaration{}, false
		}
		name = holderName + "." + name
	}
	return PackageDeclaration{Package: packageName, Name: name}, true
}

// declarationOwnName is the name a declaration is written with, when it is an identifier.
func declarationOwnName(declaration *ast.Node) (string, bool) {
	name := declaration.Name()
	if name == nil || name.Kind != ast.KindIdentifier {
		return "", false
	}
	return name.Text(), true
}
