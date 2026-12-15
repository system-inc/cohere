package rule

import (
	"crypto/sha256"
	"encoding/json"
	"maps"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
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

// PackageDeclaration is a declaration named as an installed package names it, scalars the type-reach guard
// trusts as it trusts SignatureDeclaration.
type PackageDeclaration struct {
	// Package is the installed package whose file holds the declaration, read from the file's path as
	// IsDeclaredInPackage reads it: `drizzle-orm` for a file of a pnpm store's drizzle-orm.
	Package string

	// Name is the declaration's name after the names of the classes, interfaces and namespaces holding it, joined
	// by dots: `IndexBuilderOn.on` for the `on` method of `class IndexBuilderOn`, and a function's own name.
	Name string

	// Directory is the installed package's own directory, the one its package.json sits in: the file's path up to
	// and including the package's name, after the last `/node_modules/`. InstalledPackageVersion reads it.
	Directory string
}

// PackageDeclarationOf names signature's declaration (PackageDeclaration), so a rule's options can name a
// dependency's declaration by the package and the name its authors gave it, never by a callee's spelling at
// the call. found is false unless the declaration's file is one the compiler found by searching node_modules
// (Program.IsSourceFileFromExternalLibrary), so a program's own file, or a declaration file the tsconfig
// names, never answers for a package whatever its path. found is false too for a declaration with no name of
// its own, a function type or a computed name, or one inside anything but a class, an interface or a
// namespace, since no dotted name says where it is. The rule declares ReadsModuleResolution.
func PackageDeclarationOf(program Program, signature *checker.Signature) (described PackageDeclaration, found bool) {
	if signature == nil {
		return PackageDeclaration{}, false
	}
	return packageDeclarationOfNode(program, signature.Declaration())
}

// PackageDeclarationOfSymbol names a symbol's declaration as PackageDeclarationOf names a signature's: a property a
// rule reached through the checker, whose declarations an instantiated or inherited copy keeps. found is false
// unless the symbol has declarations and every one names the same declaration, so a property two declarations
// merge, from two interfaces an intersection joins, answers for neither. The rule declares ReadsModuleResolution.
func PackageDeclarationOfSymbol(program Program, symbol *ast.Symbol) (described PackageDeclaration, found bool) {
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return PackageDeclaration{}, false
	}
	for index, declaration := range symbol.Declarations() {
		each, named := packageDeclarationOfNode(program, declaration)
		if !named || (index > 0 && each != described) {
			return PackageDeclaration{}, false
		}
		described = each
	}
	return described, true
}

// packageDeclarationOfNode is PackageDeclarationOf for one declaration node.
func packageDeclarationOfNode(program Program, declaration *ast.Node) (PackageDeclaration, bool) {
	if program == nil || declaration == nil {
		return PackageDeclaration{}, false
	}
	file := ast.GetSourceFileOfNode(declaration)
	if file == nil || !program.IsSourceFileFromExternalLibrary(file) {
		return PackageDeclaration{}, false
	}
	fileName := file.FileName().AsString()
	packageName := packageOfFileName(fileName)
	name, named := declarationOwnName(declaration)
	if packageName == "" || !named {
		return PackageDeclaration{}, false
	}
	directory := packageDirectoryOfFileName(fileName)
	for holder := declaration.Parent; holder != nil && holder.Kind != ast.KindSourceFile; holder = holder.Parent {
		switch holder.Kind {
		case ast.KindModuleBlock:
			// A namespace's body: the namespace above it is the holder that has the name.
			continue
		case ast.KindModuleDeclaration:
			if holder.AsModuleDeclaration().Name().Kind == ast.KindStringLiteral {
				// `declare module 'name'` is a module of its own, whose declarations are named from it as a
				// file's are.
				return PackageDeclaration{Package: packageName, Name: name, Directory: directory}, true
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
	return PackageDeclaration{Package: packageName, Name: name, Directory: directory}, true
}

// InstalledPackageVersion is the `version` the package.json in an installed package's directory
// (PackageDeclaration.Directory) declares, read through the program's file system, and "" when the file is missing,
// unreadable or names none. A rule asking it declares ReadsOtherFiles, and keys its findings on what it read through
// InstalledPackageVersionsFingerprint, since a package.json is in no import closure.
func InstalledPackageVersion(program Program, directory string) string {
	if program == nil || directory == "" {
		return ""
	}
	path, rooted := tspath.TryRootedFilePathFromAbsolute(tspath.CombinePaths(directory, "package.json"))
	if !rooted {
		return ""
	}
	contents, read := program.FileSystem().ReadFile(path)
	if !read {
		return ""
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if json.Unmarshal([]byte(contents), &manifest) != nil {
		return ""
	}
	return manifest.Version
}

// InstalledPackageVersionsFingerprint hashes each package named with the version of every installed copy of it that
// the program loaded a file from, so a rule whose verdict reads InstalledPackageVersion replays its findings only
// while every version it could read is unchanged, and runs again when an install moves one. The copies are the
// directories of the files the compiler found by searching node_modules whose package is named. Their directories
// are not hashed: which copy a declaration comes from is in the import closure the findings cache keys on already,
// and a pnpm store's directory, reached through a link, need not sit under the program's directory at all. The rule
// declares ReadsModuleResolution and ReadsOtherFiles.
func InstalledPackageVersionsFingerprint(program Program, packageNames []string) [sha256.Size]byte {
	hash := sha256.New()
	if program != nil && len(packageNames) != 0 {
		directories := map[string]string{}
		for _, file := range program.SourceFiles() {
			fileName := file.FileName().AsString()
			packageName := packageOfFileName(fileName)
			if slices.Contains(packageNames, packageName) && program.IsSourceFileFromExternalLibrary(file) {
				directories[packageDirectoryOfFileName(fileName)] = packageName
			}
		}
		installed := map[string]bool{}
		for directory, packageName := range directories {
			installed[packageName+"\x00"+InstalledPackageVersion(program, directory)] = true
		}
		for _, each := range slices.Sorted(maps.Keys(installed)) {
			hash.Write([]byte(each + "\x00"))
		}
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}

// declarationOwnName is the name a declaration is written with, when it is an identifier.
func declarationOwnName(declaration *ast.Node) (string, bool) {
	name := declaration.Name()
	if name == nil || name.Kind != ast.KindIdentifier {
		return "", false
	}
	return name.Text(), true
}
