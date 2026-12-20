package adamic

import (
	"slices"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/phantom_brand"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * A mapped phantom brand's key is minted in the module that exports its format's type (Adamic's ruling on #9crvbxd),
 * so each format's maker sits beside its type, as Nexus keeps `emailAddressFrom` beside EmailAddressType:
 *
 *     export type IpAddressType = ValidatedType<string, 'IpAddress'>;                     owns IpAddress
 *     export type IpV4AddressType = ValidatedType<string, 'IpAddress' | 'IpV4Address'>;   owns IpV4Address
 *
 * An alias owns the keys no smaller alias it is built on names. An exported, non-generic type alias whose type is a
 * reference to a mapped phantom alias, resolved through the checker to that alias's declaration, never by its name or
 * path, and instantiated with a finite key set S, owns each key of S unless another such alias names it with a key
 * set strictly inside S, in a module S's module reaches by import, itself or one it imports transitively (Adamic's
 * ruling replacing the first, on #9crvbxd). So IpV4AddressType's module, importing ipAddressFrom's, gives IpAddress
 * to IpAddressType. A nested format depends on its parent, and a forger can't make the real format depend on it: a
 * narrower stray, `ValidatedType<string, 'IpV4Address'>` in a module importing IPv4's, takes nothing, and nor does a
 * stray naming a key beside one of its own, where neither set lies inside the other. Each such contest leaves the
 * key two owners, both reported and the key minted nowhere, failing closed: a stray can silence a format's mint until
 * it goes, never forge it. An alias naming another alias, a generic one, an unexported one, or one written as
 * `import('...')`, owns nothing and is no smaller alias for any other.
 *
 * A cast mints only the keys it adds, its target's keys less those its source's type already carries from the same
 * mapped type (carriedMappedKeys), and only in a module owning every key it adds. So IPv4's maker casts the value
 * ipAddressFrom made, adding IpV4Address alone, while a cast there from a plain string adds IpAddress too and is
 * refused. A key whose owners sit in two modules is minted in neither, and each owning alias is reported, so no file
 * order decides a mint. A key no alias owns is minted only in the mapped alias's own module, as before.
 *
 * Which aliases own a key is read from every file of the program, so the index is made once per program beside the
 * key seal's, and the fingerprint names each file that may hold an owner with its import closure
 * (brandOwnerCandidates), since the checker reads S and the reference's target through those imports, and whether
 * one owner's module reaches another's is read through them too, a barrel between them among them.
 */
type brandKeyOwners struct {
	// owners is, for each mapped phantom alias's mapped type node, each key and the aliases owning it, in the order
	// the walk met them.
	owners map[*ast.Node]map[string][]*ast.Node
}

// owningFiles is the sorted names of the files holding an alias that owns key of mapped's brand, each once.
func (ownership brandKeyOwners) owningFiles(mapped *ast.Node, key string) []string {
	var files []string
	for _, alias := range ownership.owners[mapped][key] {
		if file := ast.GetSourceFileOfNode(alias).FileName().AsString(); !slices.Contains(files, file) {
			files = append(files, file)
		}
	}
	slices.Sort(files)
	return files
}

// sharedKeys is each key alias owns whose owners sit in more than one module, sorted, with those modules' files.
func (ownership brandKeyOwners) sharedKeys(alias *ast.Node) ([]string, map[string][]string) {
	var keys []string
	files := map[string][]string{}
	for mapped, owned := range ownership.owners {
		for key, owners := range owned {
			if !slices.Contains(owners, alias) {
				continue
			}
			if owning := ownership.owningFiles(mapped, key); len(owning) > 1 {
				keys = append(keys, key)
				files[key] = owning
			}
		}
	}
	slices.Sort(keys)
	return keys, files
}

// brandKeyOwnerIndexes holds the ownership for one program. Each file's walk asks for it, and it reads every
// candidate alias through the checker, so it is made once per program, by the first checker that asks. What it holds
// is the aliases' declarations and their keys, which every checker of the program reads alike.
var brandKeyOwnerIndexes struct {
	sync.Mutex
	program rule.ProgramIdentity
	owners  brandKeyOwners
	made    bool
}

// brandKeyOwnersOf is who owns each key of every mapped phantom brand in program, read through typeChecker.
func brandKeyOwnersOf(program rule.Program, typeChecker *checker.Checker) brandKeyOwners {
	cache := &brandKeyOwnerIndexes
	cache.Lock()
	defer cache.Unlock()
	if cache.made && cache.program == program.Identity() {
		return cache.owners
	}
	type namingAlias struct {
		alias *ast.Node
		keys  []string
	}
	naming := map[*ast.Node][]namingAlias{}
	for _, alias := range phantomKeysOf(program).owners {
		if mapped, keys, names := mappedBrandNamedBy(typeChecker, alias); names {
			naming[mapped] = append(naming[mapped], namingAlias{alias: alias, keys: keys})
		}
	}
	ownership := brandKeyOwners{owners: map[*ast.Node]map[string][]*ast.Node{}}
	// importsReach is whether from is to, or imports it, transitively, by the compiler's module resolution, never by
	// path text, each file's import closure walked once.
	closures := map[string]map[string]bool{}
	importsReach := func(from *ast.SourceFile, to *ast.SourceFile) bool {
		closure, walked := closures[from.FileName().AsString()]
		if !walked {
			closure = map[string]bool{}
			for _, file := range importClosure(program, []*ast.SourceFile{from}) {
				closure[file.FileName().AsString()] = true
			}
			closures[from.FileName().AsString()] = closure
		}
		return closure[to.FileName().AsString()]
	}
	for mapped, aliases := range naming {
		owned := map[string][]*ast.Node{}
		for _, candidate := range aliases {
			for _, key := range candidate.keys {
				// A smaller alias is one whose keys lie strictly inside this one's, in a module this one's module
				// imports, so the larger format is built on it. One with fewer keys that aren't all here is no
				// smaller, so a stray naming the key beside one of its own takes nothing from it; and one this
				// module never reaches is no part of it, so a narrower stray downstream takes nothing either.
				smaller := slices.ContainsFunc(aliases, func(other namingAlias) bool {
					return len(other.keys) < len(candidate.keys) && slices.Contains(other.keys, key) &&
						!slices.ContainsFunc(other.keys, func(otherKey string) bool {
							return !slices.Contains(candidate.keys, otherKey)
						}) &&
						importsReach(ast.GetSourceFileOfNode(candidate.alias), ast.GetSourceFileOfNode(other.alias))
				})
				if !smaller {
					owned[key] = append(owned[key], candidate.alias)
				}
			}
		}
		ownership.owners[mapped] = owned
	}
	cache.program, cache.owners, cache.made = program.Identity(), ownership, true
	return ownership
}

// mappedBrandNamedBy is the mapped type node and the sorted keys alias, a candidate taking no type parameter
// (brandOwnerCandidates), instantiates, when alias may own them: it is exported from its module, and its type is a
// reference the checker resolves to a mapped phantom alias's own declaration, instantiated as a mapped phantom brand
// (mappedPhantomBrand).
func mappedBrandNamedBy(typeChecker *checker.Checker, alias *ast.Node) (*ast.Node, []string, bool) {
	if alias.Type() == nil || alias.Type().Kind != ast.KindTypeReference {
		return nil, nil, false
	}
	symbol := typeChecker.GetSymbolOfDeclaration(alias)
	if symbol == nil || !exportedFromItsModule(typeChecker, alias, symbol) {
		return nil, nil, false
	}
	mint, branded := phantomBrand(typeChecker, checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, symbol))
	if !branded || mint.mapped == nil {
		return nil, nil, false
	}
	// The alias's own reference must name the mapped alias itself: one naming another alias of it, which makes the
	// same type, instantiates nothing of its own.
	referenced := typeChecker.GetSymbolAtLocation(alias.Type().AsTypeReferenceNode().TypeName)
	if referenced != nil && referenced.Flags()&ast.SymbolFlagsAlias != 0 {
		referenced = checker.SkipAlias(referenced, typeChecker)
	}
	if referenced == nil || !slices.Contains(referenced.Declarations(), phantom_brand.MappedAlias(mint.mapped)) {
		return nil, nil, false
	}
	keys := slices.Clone(mint.keys)
	slices.Sort(keys)
	return mint.mapped, slices.Compact(keys), true
}

// exportedFromItsModule is whether symbol, alias's, is among the exports of the module file declaring it, by an
// `export` modifier or an export list naming it.
func exportedFromItsModule(typeChecker *checker.Checker, alias *ast.Node, symbol *ast.Symbol) bool {
	sourceFile := ast.GetSourceFileOfNode(alias)
	if alias.Parent != sourceFile.AsNode() || !ast.IsExternalModule(sourceFile) {
		return false
	}
	module := typeChecker.GetSymbolOfDeclaration(sourceFile.AsNode())
	if module == nil {
		return false
	}
	for _, exported := range typeChecker.GetExportsOfModule(module) {
		if exported.Flags()&ast.SymbolFlagsAlias != 0 {
			exported = checker.SkipAlias(exported, typeChecker)
		}
		if exported == symbol {
			return true
		}
	}
	return false
}

// carriedMappedKeys is the keys value's type already carries as members mapped made: each a phantom member of an
// object it is intersected with, or of the value of such an object's member keyed by a symbol, a mark's (markedBrand),
// and for a union, the keys every member carries. Any other type carries none.
func carriedMappedKeys(typeChecker *checker.Checker, value *checker.Type, mapped *ast.Node) []string {
	if value.Flags()&checker.TypeFlagsUnion != 0 {
		var common []string
		for index, member := range value.Types() {
			carried := carriedMappedKeys(typeChecker, member, mapped)
			if index == 0 {
				common = carried
				continue
			}
			common = slices.DeleteFunc(common, func(key string) bool { return !slices.Contains(carried, key) })
		}
		return common
	}
	parts := []*checker.Type{value}
	if value.Flags()&checker.TypeFlagsIntersection != 0 {
		parts = value.Types()
	}
	var keys []string
	for _, part := range parts {
		if part.Flags()&checker.TypeFlagsObject == 0 {
			continue
		}
		for _, member := range checker.CheckerGetPropertiesOfType(typeChecker, part) {
			if phantomBrandMember(typeChecker, member) && mappedMemberDeclaration(typeChecker, member) == mapped {
				keys = append(keys, member.Name())
				continue
			}
			// Only the mapped type node made the members it finds, and that node is a mark's value only in its alias.
			if !checker.IsKnownSymbol(member) {
				continue
			}
			markValue := checker.CheckerGetTypeOfSymbol(typeChecker, member)
			if markValue.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 {
				continue
			}
			for _, marked := range checker.CheckerGetPropertiesOfType(typeChecker, markValue) {
				if phantomBrandMember(typeChecker, marked) && mappedMemberDeclaration(typeChecker, marked) == mapped {
					keys = append(keys, marked.Name())
				}
			}
		}
	}
	return keys
}

// brandOwnerCandidates is every alias of aliases that may own a mapped brand's keys, read from what is written so the
// fingerprint can name its file: a top-level, non-generic alias of a module whose type is a reference taking as many
// type arguments as some mapped alias of mapped does, and whose first name the checker could resolve to one. That is
// a name in a file holding a mapped alias, a name its file imports from a module whose imports reach a file holding
// one, which a barrel between them may re-export, or any other name when a file declaring global types reaches one.
// The checker decides which really do (mappedBrandNamedBy); this is only every alias it could say yes to.
func brandOwnerCandidates(program rule.Program, aliases []*ast.Node, mapped []*ast.Node) []*ast.Node {
	if len(mapped) == 0 || len(aliases) == 0 {
		return nil
	}
	mappedFiles := map[string]bool{}
	global := false
	for _, node := range mapped {
		file := ast.GetSourceFileOfNode(node)
		mappedFiles[file.FileName().AsString()] = true
		// A module written `export as namespace Name` names its exports as a global, with no import.
		global = global || slices.ContainsFunc(file.Statements.Nodes, func(statement *ast.Node) bool {
			return statement.Kind == ast.KindNamespaceExportDeclaration
		})
	}
	reach := importReach{program: program, mappedFiles: mappedFiles, reaches: map[string]bool{}}
	for _, file := range globalDeclarationFiles(program) {
		global = global || reach.reachesMapped(file)
	}
	var candidates []*ast.Node
	for _, alias := range aliases {
		file := ast.GetSourceFileOfNode(alias)
		if !takesTypeArgumentsOf(alias.Type(), mapped) {
			continue
		}
		if mappedFiles[file.FileName().AsString()] {
			candidates = append(candidates, alias)
			continue
		}
		head := ast.GetFirstIdentifier(alias.Type().AsTypeReferenceNode().TypeName)
		specifier, bound := importBinding(file, head.Text())
		switch {
		case !bound && global, bound && specifier == nil:
			candidates = append(candidates, alias)
		case bound:
			resolved := program.ResolveModule(file, specifier)
			if !resolved.IsResolved() {
				continue
			}
			if target := program.GetSourceFileForResolvedModule(resolved.ResolvedFileName); target != nil &&
				reach.reachesMapped(target) {
				candidates = append(candidates, alias)
			}
		}
	}
	return candidates
}

// takesTypeArgumentsOf is whether reference passes as many type arguments as some mapped node's alias takes, its
// defaulted parameters left out or not.
func takesTypeArgumentsOf(reference *ast.Node, mapped []*ast.Node) bool {
	count := len(reference.TypeArguments())
	return slices.ContainsFunc(mapped, func(node *ast.Node) bool {
		parameters := phantom_brand.MappedAlias(node).TypeParameters()
		required := 0
		for _, parameter := range parameters {
			if parameter.AsTypeParameterDeclaration().DefaultType == nil {
				required++
			}
		}
		return count >= required && count <= len(parameters)
	})
}

// importBinding is the module specifier of the import in sourceFile binding name, and whether one binds it. An
// `import name = ...` binds it with no specifier read here, so the caller counts it as reaching any module. Read by
// name, since the file's own top-level scope is where its aliases' names are bound, and an import's name can't be
// declared again there.
func importBinding(sourceFile *ast.SourceFile, name string) (*ast.Node, bool) {
	for _, statement := range sourceFile.Statements.Nodes {
		switch statement.Kind {
		case ast.KindImportEqualsDeclaration:
			if statement.Name() != nil && statement.Name().Text() == name {
				return nil, true
			}
		case ast.KindImportDeclaration:
			specifier := statement.AsImportDeclaration().ModuleSpecifier
			if !ast.IsStringLiteralLike(specifier) {
				continue
			}
			bindings := imports.BindingsOf(statement)
			locals := slices.Clone(bindings.Named)
			if bindings.Default != nil {
				locals = append(locals, bindings.Default)
			}
			if bindings.Namespace != nil {
				locals = append(locals, bindings.Namespace)
			}
			for _, local := range locals {
				// A default import's binding is its name; a named or namespace one is a node holding its name.
				if local.Kind != ast.KindIdentifier {
					local = local.Name()
				}
				if local.Text() == name {
					return specifier, true
				}
			}
		}
	}
	return nil, false
}
