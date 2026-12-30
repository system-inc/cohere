package rule

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// DeclarationsIn returns the declarations of symbol that sit in sourceFile, in the checker's order.
//
// A symbol's declarations can live in any file the checker reaches, and a rule keyed on the shapes of
// its imports must not read into another file's bodies (TypeReach). Most rules that ask for a
// declaration only want the one their own file holds: ESLint's core rules see a single file, and its
// scope manager knows no declaration outside it. Reading through this says so in a way the type-reach
// guard can check, since it trusts this function's result to be the rule's own file (#9bjjk4a).
//
// The common case, every declaration in the file, returns the checker's own slice without copying.
func DeclarationsIn(sourceFile *ast.SourceFile, symbol *ast.Symbol) []*ast.Node {
	if symbol == nil || sourceFile == nil {
		return nil
	}
	for index, declaration := range symbol.Declarations() {
		if ast.GetSourceFileOfNode(declaration) == sourceFile {
			continue
		}
		own := make([]*ast.Node, 0, len(symbol.Declarations())-1)
		own = append(own, symbol.Declarations()[:index]...)
		for _, later := range symbol.Declarations()[index+1:] {
			if ast.GetSourceFileOfNode(later) == sourceFile {
				own = append(own, later)
			}
		}
		return own
	}
	return symbol.Declarations()
}

// IsDeclaredOnlyInDeclarationFiles reports whether symbol has declarations and every one is in a
// declaration file: a global from a lib or an installed package, never a binding a source file
// declares. It answers about files and hands back no node, so a rule can ask it without reading another
// file's syntax, which the type-reach guard trusts.
func IsDeclaredOnlyInDeclarationFiles(symbol *ast.Symbol) bool {
	return symbol != nil && len(symbol.Declarations()) > 0 && !IsDeclaredInASourceFile(symbol)
}

// IsDeclaredInASourceFile reports whether any declaration of symbol is in a source file rather than a
// declaration file: something this program declares, where a symbol the checker made with no declaration
// at all, like `undefined`, is not. It answers about files and hands back no node, which the type-reach
// guard trusts.
func IsDeclaredInASourceFile(symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		sourceFile := ast.GetSourceFileOfNode(declaration)
		if sourceFile == nil || !sourceFile.IsDeclarationFile {
			return true
		}
	}
	return false
}

// IsDeclaredInADeclarationFile reports whether any declaration of symbol is in a declaration file, one of a library's
// that a source file adds to among them. Like IsDeclaredInASourceFile it answers about files and hands back no node.
func IsDeclaredInADeclarationFile(symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if sourceFile := ast.GetSourceFileOfNode(declaration); sourceFile != nil && sourceFile.IsDeclarationFile {
			return true
		}
	}
	return false
}

// IsFirstDeclaredInDeclarationFile reports the source-file kind of symbol's first declaration.
// It returns only file metadata, never syntax a caller could descend into. In particular this is
// not IsDeclaredOnlyInDeclarationFiles: a merged symbol can start in a declaration file and also
// have source declarations. Callers preserving an existing first-declaration query need that order.
func IsFirstDeclaredInDeclarationFile(symbol *ast.Symbol) bool {
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return false
	}
	file := ast.GetSourceFileOfNode(symbol.Declarations()[0])
	return file != nil && file.IsDeclarationFile
}

// IsDeclaredByADependency reports whether any declaration of symbol is a dependency's (see
// IsDependencyDeclaration): a type or value a framework or package names, which a rule about our own
// naming must leave alone, and a fix must never rename, since the name is not ours to change. One such
// declaration is enough, so a global our source merges into is still the dependency's. It answers about
// files and hands back no node, which the type-reach guard trusts. The rule declares ReadsModuleResolution.
func IsDeclaredByADependency(program Program, symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if IsDependencyDeclaration(program, declaration) {
			return true
		}
	}
	return false
}

// IsDependencyDeclaration reports whether declaration sits outside our source: in a declaration file,
// like Next's generated route types or a lib, or in a file the compiler found by searching node_modules
// (Program.IsSourceFileFromExternalLibrary), which an installed package may ship as plain TypeScript.
// Ownership is decided by where the type is declared, not by how it is spelled (#kk5kk04), and installed is
// the program's answer, never a folder in the file's name, so a project checked out under a folder named
// node_modules owns its own files (#cqzwpnc). With no program, a syntax-only harness's, only a declaration
// file is a dependency's. The rule declares ReadsModuleResolution.
func IsDependencyDeclaration(program Program, declaration *ast.Node) bool {
	file := ast.GetSourceFileOfNode(declaration)
	return file != nil && (file.IsDeclarationFile ||
		(program != nil && program.IsSourceFileFromExternalLibrary(file)))
}

// IsExternalContractName reports a type name that declares an outside contract: one ending in
// `ExternalType` or `ExternalInterface`, or the alias an External kind is paired with, an IsExternalKindName name
// and then `Type`, as `BaseRpcCallExternalKindType = 'request'` reads the wire's kind of call. `ExternalKindType`
// alone is the alias of a kind of the project's. Such a type writes down a shape whose spelling someone outside the
// project decides, a JSON API, a device's protocol, a file format, so the rules about names leave its members'
// spellings alone. The type's own name is still the project's, and is judged as any other.
func IsExternalContractName(name string) bool {
	kindName, isAlias := strings.CutSuffix(name, "Type")
	return strings.HasSuffix(name, "ExternalType") || strings.HasSuffix(name, "ExternalInterface") ||
		(isAlias && IsExternalKindName(kindName))
}

// isExternalValueName reports a variable name that declares an outside contract as a value: a schema, one
// ending in `ExternalSchema`, as `const SearchResponseExternalSchema = Schema.object({...})` reads a JSON API's
// response, or an External kind (IsExternalKindName), as `const HttpMethodExternalKind = { GET: 'GET' } as const`
// holds a protocol's spellings. It is the value-side twin of IsExternalContractName.
func isExternalValueName(name string) bool {
	return strings.HasSuffix(name, "ExternalSchema") || IsExternalKindName(name)
}

// ExternalKindSuffix ends the name of a kind whose keys and values another system spells. External goes right before
// the role word it describes, as it does in `ShopifyAddressExternalType` and `SearchResponseExternalSchema`, so the
// kind is `HttpMethodExternalKind = { GET: 'GET' } as const`, read as `HttpMethodExternalKindType`.
const ExternalKindSuffix = "ExternalKind"

// IsExternalKindName reports a kind's name that ends in ExternalKindSuffix after a word of its own, the name that says
// its keys and values are another system's spellings. nexus/consistency-no-uppercase-initialism leaves such a kind's
// members, and the name ends in `Kind`, the role suffix nexus/consistency-require-type-suffix asks of a kind, so one
// spelling satisfies both. `ExternalKind` alone names no outside system's thing, so it is a kind of the project's.
func IsExternalKindName(name string) bool {
	return len(name) > len(ExternalKindSuffix) && strings.HasSuffix(name, ExternalKindSuffix)
}

// IsExternalContractMember reports whether member is a contract's: a property, method, call or index
// signature in the declared shape of a type alias or interface whose name IsExternalContractName
// accepts, or a member of an object literal in the initializer of a const whose name
// isExternalValueName accepts, each at any depth.
//
// In a type, the climb is IsInExternalContractType's.
//
// In a schema, the keys of `Schema.object({...})` take a record as their contextual type, so no External
// type can reach them, and the const's name says it instead. The walk climbs only through the
// expressions a schema or a kind is built from: object literals and their property values, call arguments
// and callees, property accesses such as `.optional()`, array literals, parentheses, `satisfies` and an
// `as const` assertion. So a key nested in `Schema.array(Schema.object({...})).nullable()` is the contract's,
// and so is a key of `HttpMethodExternalKind = { GET: 'GET' } as const`, while a function or arrow the
// initializer holds ends the walk, an assertion to a type ends it, and a key the initializer reaches by calling a
// function declared elsewhere is that function's, judged as any other. The const's own name is the project's and is
// judged.
//
// It reads syntax alone, so a rule without the checker can ask it of a member it holds.
func IsExternalContractMember(member *ast.Node) bool {
	if member == nil {
		return false
	}
	if member.Parent != nil && member.Parent.Kind == ast.KindObjectLiteralExpression {
		return isExternalValueMember(member)
	}
	return IsInExternalContractType(member)
}

// IsInExternalContractType reports whether node sits in the declared shape of a type alias or interface
// whose name IsExternalContractName accepts, at any depth: a member of it, or a type written in one.
//
// A member of a type literal nested in another member's type, in an array or union, or in the parameter of
// a method the contract declares is the contract's too, and so is a string literal type anywhere in those
// types. The walk climbs only through type syntax, so a type literal annotating a variable, a parameter of
// a function, or a type parameter's constraint ends it, and a nested type with a name of its own is its own
// declaration, judged unless it is External too.
//
// It reads syntax alone, so a rule without the checker can ask it of a node it holds.
func IsInExternalContractType(node *ast.Node) bool {
	if node == nil {
		return false
	}
	for current := node.Parent; current != nil; current = current.Parent {
		switch {
		case current.Kind == ast.KindInterfaceDeclaration || current.Kind == ast.KindTypeAliasDeclaration:
			name := current.Name()
			return name != nil && IsExternalContractName(name.Text())
		case ast.IsTypeNode(current) || ast.IsTypeElement(current):
		case current.Kind == ast.KindParameter && current.Parent != nil &&
			(ast.IsTypeElement(current.Parent) || ast.IsTypeNode(current.Parent)):
			// A parameter of a method signature or a function type, whose type is part of the shape.
		default:
			return false
		}
	}
	return false
}

// IsExternalContractKeyType reports whether keyType, the keys a mapped type such as `Record<K, V>` makes, is another
// system's spelling: a type an alias names whose name IsExternalContractName accepts, as
// `type GraphQlTypeNameExternalType = 'Int' | 'Float'` is, or a union written of such aliases alone, as
// `GraphQlTypeNameExternalType | GraphQlDirectiveNameExternalType` is, whose aliases the checker keeps in the
// union's origin, or `keyof` an External type, `keyof SearchExternalInterface`, whose keys are its members' names,
// which the checker keeps in the union's origin as the index type it was read from. A union that mixes in a literal
// or an alias of the project's own is the project's, and so is a single string literal, since the checker shares one
// type per literal and hangs neither an alias nor an origin on it.
func IsExternalContractKeyType(keyType *checker.Type) bool {
	if keyType == nil {
		return false
	}
	if alias := keyType.Alias(); alias != nil && alias.Symbol() != nil &&
		IsExternalContractName(alias.Symbol().Name()) {
		return true
	}
	if keyType.Flags()&checker.TypeFlagsUnion == 0 {
		return false
	}
	origin := keyType.AsUnionType().Origin()
	if origin != nil && origin.Flags()&checker.TypeFlagsIndex != 0 {
		return isExternalContractObjectType(origin.AsIndexType().Target())
	}
	if origin == nil || origin.Flags()&checker.TypeFlagsUnion == 0 {
		return false
	}
	for _, constituent := range origin.Types() {
		if !IsExternalContractKeyType(constituent) {
			return false
		}
	}
	return true
}

// isExternalContractObjectType reports whether objectType, the type a `keyof` reads, is an External type's: an
// interface or a type an alias names, whose name IsExternalContractName accepts.
func isExternalContractObjectType(objectType *checker.Type) bool {
	if objectType == nil {
		return false
	}
	if alias := objectType.Alias(); alias != nil && alias.Symbol() != nil {
		return IsExternalContractName(alias.Symbol().Name())
	}
	return objectType.ObjectFlags()&checker.ObjectFlagsInterface != 0 && objectType.Symbol() != nil &&
		IsExternalContractName(objectType.Symbol().Name())
}

// isExternalValueMember climbs from member, a member of an object literal, through the expressions a
// schema or a kind is built from to the const whose initializer holds them, and reports whether its name is
// an External schema's or an External kind's. See IsExternalContractMember.
func isExternalValueMember(member *ast.Node) bool {
	for current := member.Parent; current.Parent != nil; current = current.Parent {
		switch current.Parent.Kind {
		case ast.KindObjectLiteralExpression, ast.KindPropertyAssignment, ast.KindArrayLiteralExpression,
			ast.KindCallExpression, ast.KindPropertyAccessExpression, ast.KindParenthesizedExpression,
			ast.KindSatisfiesExpression:
			// The walk enters each from an expression it holds. A name is never an object literal, so
			// it arrives at a property's value, never its key, and at a declaration's initializer. It
			// enters a `satisfies` from its expression too, since the type it names is no expression.
		case ast.KindAsExpression:
			// `as const` keeps the spellings the literal holds, where an assertion to a type says the
			// value is something else.
			if !ast.IsConstAssertion(current.Parent) {
				return false
			}
		case ast.KindVariableDeclaration:
			list := current.Parent.Parent
			name := current.Parent.Name()
			return list != nil && list.Flags&ast.NodeFlagsConst != 0 &&
				name.Kind == ast.KindIdentifier && isExternalValueName(name.Text())
		default:
			return false
		}
	}
	return false
}

// IsDeclaredByAContract reports whether any declaration of symbol is a contract's. A contract is a shape
// whose spelling someone outside the project decides: a dependency's declaration (IsDependencyDeclaration),
// or a member of a type the project names `...ExternalType`, `...ExternalInterface` or `...ExternalKindType`, or of
// a schema or a kind it names `...ExternalSchema` or `...ExternalKind` (IsExternalContractMember). "External"
// names those suffixes alone, and "contract" both kinds. A rule about
// names asks this of a property it reached through the checker, an inherited member or a constituent's,
// so the decision rests on where the member is declared, never on the name of the type it was read
// through: a type that extends, intersects or picks from an External type carries the members it took
// from it. The rule declares ReadsModuleResolution.
func IsDeclaredByAContract(program Program, symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if IsDependencyDeclaration(program, declaration) || IsExternalContractMember(declaration) {
			return true
		}
	}
	return false
}

// IsDeclaredInPackage reports whether any declaration of symbol sits in a file of the installed package
// named packageName, such as `@types/react` (InstalledPackageOf), so the whole name, and `@types/react-dom`
// is not `@types/react`. It answers about files and hands back no node, which the type-reach guard trusts.
// The rule declares ReadsModuleResolution.
func IsDeclaredInPackage(program Program, symbol *ast.Symbol, packageName string) bool {
	if symbol == nil {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if IsFileOfPackage(program, ast.GetSourceFileOfNode(declaration), packageName) {
			return true
		}
	}
	return false
}

// IsFileOfPackage reports whether file is one of the installed package named packageName (InstalledPackageOf), such
// as `@types/node`. The rule declares ReadsModuleResolution.
func IsFileOfPackage(program Program, file *ast.SourceFile, packageName string) bool {
	name, _, installed := InstalledPackageOf(program, file)
	return installed && name == packageName
}

// nodeModulesFolder is the folder an installed package sits in, as the compiler searches for it.
const nodeModulesFolder = "/node_modules/"

// InstalledPackageOf is the installed package a file belongs to, its name and its directory, the one its
// package.json sits in, and false for a file the compiler did not find by searching node_modules
// (Program.IsSourceFileFromExternalLibrary), whatever its path: a program's own file is no package's, even in a
// checkout under a folder named node_modules (#cqzwpnc).
//
// Which package is read from the path below the last `/node_modules/`, as the compiler's own
// modulespecifiers.GetPackageNameFromDirectory reads it, which the shim does not export, two segments when scoped.
// For a file the search found, that folder is the one the search found it in, wherever the checkout sits: the
// folders above it are where the search began, and a pnpm store's
// `node_modules/.pnpm/@types+react@19.3.0/node_modules/@types/react/index.d.ts` is `@types/react`. The compiler
// keeps no other map from a file to its package (see checking.typeDeclaredInDeclarationFile).
func InstalledPackageOf(program Program, file *ast.SourceFile) (string, string, bool) {
	if program == nil || file == nil || !program.IsSourceFileFromExternalLibrary(file) {
		return "", "", false
	}
	normalized := strings.ReplaceAll(file.FileName().AsString(), "\\", "/")
	index := strings.LastIndex(normalized, nodeModulesFolder)
	if index < 0 {
		return "", "", false
	}
	rest := normalized[index+len(nodeModulesFolder):]
	if rest == "" || rest[0] == '.' {
		return "", "", false
	}
	name, below, _ := strings.Cut(rest, "/")
	if name[0] == '@' {
		scope, _, _ := strings.Cut(below, "/")
		if scope == "" {
			return "", "", false
		}
		name += "/" + scope
	}
	return name, normalized[:index+len(nodeModulesFolder)] + name, true
}

// InstalledPackageDirectories is where each installed package the program loaded a file of sits, by its name
// (InstalledPackageOf), one installed twice under both directories, each package's sorted, so no answer follows the
// order the files loaded in. It is the one list of the packages whose package.json a rule may read
// (InstalledPackageDependencies) and a fingerprint hashes (InstalledPackageManifestsFingerprint), so none is read that
// isn't hashed. The rule declares ReadsModuleResolution and ReadsOtherFiles.
func InstalledPackageDirectories(program Program) map[string][]string {
	directories := map[string][]string{}
	if program == nil {
		return directories
	}
	for _, file := range program.SourceFiles() {
		if name, directory, installed := InstalledPackageOf(program, file); installed &&
			!slices.Contains(directories[name], directory) {
			directories[name] = append(directories[name], directory)
		}
	}
	for _, each := range directories {
		slices.Sort(each)
	}
	return directories
}

// HasDeclarations reports whether the checker supplied any declarations, without exposing syntax.
func HasDeclarations(symbol *ast.Symbol) bool {
	return symbol != nil && len(symbol.Declarations()) != 0
}

// IsDeclaredInANonDeclarationFile reports whether any declaration with a source file is non-ambient.
// Unlike IsDeclaredInASourceFile it ignores missing files, preserving identifierIsShadowed's query.
func IsDeclaredInANonDeclarationFile(symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		file := ast.GetSourceFileOfNode(declaration)
		if file != nil && !file.IsDeclarationFile {
			return true
		}
	}
	return false
}

// IsDeclaredInANonDeclarationFileOutside is IsDeclaredInANonDeclarationFile with the declarations that
// lie inside within left out, where within is a node in the caller's own file: a declaration a rule is
// about to move is not a collision with itself. Positions are compared only for declarations in within's
// file. An offset in another file says nothing about a range in this one, and it moves when that file's
// bodies are edited, so a declaration elsewhere is judged by its file's kind alone. It hands back no node
// and reads no other file's syntax, which the type-reach guard trusts.
func IsDeclaredInANonDeclarationFileOutside(symbol *ast.Symbol, within *ast.Node) bool {
	if symbol == nil {
		return false
	}
	var withinFile *ast.SourceFile
	if within != nil {
		withinFile = ast.GetSourceFileOfNode(within)
	}
	for _, declaration := range symbol.Declarations() {
		file := ast.GetSourceFileOfNode(declaration)
		if file == nil || file.IsDeclarationFile {
			continue
		}
		if file == withinFile && declaration.Pos() >= within.Pos() && declaration.End() <= within.End() {
			continue
		}
		return true
	}
	return false
}

// IsResolvedSymbol reports whether a name resolves to a declaration. An absent symbol,
// an unresolved import's unknown symbol, and synthetic symbols without declarations
// establish no ownership: naming rules must neither report nor rename them. Follow
// aliases first, since an import declaration alone does not prove its target exists.
// This scalar query exposes no foreign syntax to a type-reach caller.
func IsResolvedSymbol(typeChecker *checker.Checker, symbol *ast.Symbol) bool {
	if typeChecker == nil || symbol == nil {
		return false
	}
	resolved := symbol
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		resolved = checker.SkipAlias(symbol, typeChecker)
	}
	return resolved != nil && !typeChecker.IsUnknownSymbol(resolved) && HasDeclarations(resolved)
}

// IsUnresolvedType recognizes the checker's error recovery type for a missing
// contract. It is distinct from explicit any, unknown, and an absent contextual
// type (an unconstrained literal). Type queries may have already lost the missing
// name's symbol; naming rules still cannot infer ownership from that error.
func IsUnresolvedType(valueType *checker.Type) bool {
	return valueType != nil &&
		valueType.Flags()&checker.TypeFlagsAny != 0 &&
		valueType.AsIntrinsicType().IntrinsicName() == "error"
}
