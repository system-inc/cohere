package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"golang.org/x/tools/go/packages"
	"log"
	"maps"
	"os"
	"path"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

const tsgoInternalPrefix = "github.com/microsoft/TypeScript/tsc/internal/"

// lineWidth is the widest a generated line may be, the house's line limit, so a reason written at column zero, a
// re-export, a linked declaration or a mirror's field is never a long line of its own.
const lineWidth = 120

// deprecatedReexportSuppression goes on the line above a re-export of a deprecated upstream name, where the
// re-export's own reference to that name is a use SA1019 would report. The re-export carries upstream's Deprecated
// paragraph as its own doc, so SA1019 still reports every caller of the shim's name.
const deprecatedReexportSuppression = "//cohere:ignore SA1019 the shim re-exports upstream whole; " +
	"a caller of this name is judged where it uses it"

type ExtraShim struct {
	// ExtraFunctions and ExtraMethods name upstream's unexported functions and methods to re-export by
	// `//go:linkname`, with no mirror, so the risk is the signature rather than a layout. Upstream's exported,
	// non-generic functions need no name here and no linkname: each is re-exported as a `var` bound to upstream's
	// own, which the compiler checks like any other reference. A function's link takes its name with the first
	// letter upper-cased, and a method's the owner's name before it, as linkedMethodName writes CheckerGetTypeOfSymbol.
	//
	// # An upstream sync re-checks every name here
	//
	// A linkname binds by name and the declaration carries the signature it expects, so a sync that
	// renames one fails the link, and one that changes its parameters regenerates a new declaration
	// and fails at the caller. Before landing a sync, find each name on the new pin
	// (`git grep '^func (c \*Checker) <name>('`) and read its callers if the signature moved. The
	// newest, for lint's adamic rules: getNonMissingTypeOfSymbol (#sp4xwtj), instantiateType and
	// newTypeMapper (#ncheh9w), getCanonicalSignature and instantiateSignatureInContextOf (#bbtfx99), each
	// checked on d92d9bfee.
	ExtraFunctions []string
	ExtraMethods   map[string]([]string)

	// ExtraFields names unexported struct fields to generate a reader for, named as readerName writes FlagsOfType.
	//
	// # Adding a name here obliges a row in TestShimFieldAccessorsReadTheFieldsTheyName
	//
	// A generated reader dereferences a mirror by field offset through `unsafe.Pointer`, so an
	// accessor that reads the wrong field compiles, runs, and returns a plausible value. The only
	// thing that catches it is `internal/types/program/shim_layout_test.go`, which compares each
	// accessor's result against the checker's own name for what it should have returned.
	//
	// That test is a table, and a table does not fail because it is short. `StringTypeOfChecker` was
	// added and shipped with the table still listing three accessors beside four fields: the suite
	// stayed green, the guard read as covering the group, and the gap opened in silence. Closed at
	// `0fd5095`, by whoever noticed rather than by anything in the workflow.
	//
	// So the obligation is stated here, at the file somebody edits to add a field, because nothing
	// downstream prompts it. Add the name, regenerate, then add the row, and prove the row can fail
	// by pointing it at a different accessor before trusting it.
	ExtraFields     map[string]([]string)
	IgnoreFunctions []string

	// TypeSubstitutions rewrites a type expression in a mirrored struct body.
	//
	// A mirror exists to reproduce a struct's memory layout so `unsafe` can reach a field by offset;
	// it never calls anything on these types. So a field whose type is unexported cannot be named
	// across the module boundary, but any type with identical size and alignment stands in perfectly.
	//
	// This is configuration rather than a code change because the substitutions are upstream's private
	// vocabulary, and it drifts. Four were needed for the move from typescript-go to
	// microsoft/TypeScript alone.
	//
	// The contract is each field's offset. Identical size and alignment is the cheap proxy that catches
	// most violations of it, and verifyTypeSubstitutions below enforces that proxy, but the two are
	// not the same claim: a stand-in of the right width whose fields are in the wrong order passes
	// every size comparison and still moves the fields that follow it. That was measured, not
	// reasoned about: swapping two 8-byte pointer fields in a mirror survived a whole-struct size
	// check while breaking the read. `reflect` can enumerate all 319 of Checker's fields with their
	// names and offsets even though they are unexported, so a per-field guard is possible; it has
	// not been built, and this comment is the record of that gap.
	//
	// A substitution that violates the proxy fails silently in the worst available way.
	// `checker.symbolArenaLinkStore` was substituted with `core.PagedLinkStore`, which is the store
	// half of it and omits the arena half, leaving the mirror 24 bytes short at field 99 of 319.
	// Every field after it then read at the wrong offset: `NumberTypeOfChecker` returned the `null`
	// type and `BooleanTypeOfChecker` returned `false`. Nothing crashed, no test failed, and the one
	// rule that depended on it went silent on every input. Anything mirroring a struct with more
	// than one field needs ExtraDeclarations below rather than a bare rename.
	//
	// Where a substitution appears decides whether its width is load-bearing at all, and the four
	// here are not four equal risks. Three of them are only ever reached inside a map type
	// (`map[*ast.Symbol]int32`, `map[uint64][]*ast.Symbol`), and a Go map is one pointer word
	// whatever its key and value widths are, so those three cannot shift an offset at any size.
	// Only `nodeLinkStore` at field 91 and `symbolArenaLinkStore` at field 99 sit inline, where
	// width is what the layout is made of. Ask where a type lands in the mirror before asking
	// whether its stand-in is the right size.
	TypeSubstitutions map[string]string

	// ExtraDeclarations are emitted verbatim into the generated file, ahead of the mirrors.
	//
	// TypeSubstitutions can only rewrite the head of a rendered type expression, so a generic
	// upstream type keeps its `[V]` suffix and the stand-in has to be a generic named type too. An
	// inline anonymous struct cannot carry that suffix, and the shim packages are wholly generated,
	// so there is nowhere else in them to put such a declaration. This is that place.
	ExtraDeclarations []string
}

func main() {
	packagesToShim := []string{
		"ast",
		"bundled",
		"checker",
		"compiler",
		"core",
		"scanner",
		"tsoptions",
		"tspath",
		"vfs",
		"vfs/cachedvfs",
		"vfs/osvfs",
	}

	packagesToShimFullNames := make([]string, len(packagesToShim))
	for index, packagePath := range packagesToShim {
		packagesToShimFullNames[index] = tsgoInternalPrefix + packagePath
	}

	packages, loadError := packages.Load(&packages.Config{
		// Relative to the directory the generator runs in, the repository root.
		Dir:  "./TypeScript-shim/compiler",
		Mode: packages.LoadSyntax,
	}, packagesToShimFullNames...)
	if loadError != nil {
		log.Fatalf("Error loading package: %v", loadError)
	}

	var shimBuilder strings.Builder
	var tempBuffer bytes.Buffer

	for _, goPackage := range packages {
		shimDirectoryPath := path.Join("./TypeScript-shim/", strings.TrimPrefix(goPackage.PkgPath, tsgoInternalPrefix))
		var extraShim ExtraShim
		extraShimFilePath := path.Join(shimDirectoryPath, "extra-shim.json")
		if data, readError := os.ReadFile(extraShimFilePath); readError == nil {
			if decodeError := json.Unmarshal(data, &extraShim); decodeError != nil {
				// Ignored: the generator runs by hand at a terminal, where a failed print has nowhere else to go.
				fmt.Printf("error parsing %v: %v", extraShimFilePath, decodeError)
				return
			}
		}
		if extraShim.ExtraMethods == nil {
			extraShim.ExtraMethods = map[string][]string{}
		}
		if extraShim.ExtraFunctions == nil {
			extraShim.ExtraFunctions = []string{}
		}
		if extraShim.ExtraFields == nil {
			extraShim.ExtraFields = map[string]([]string){}
		}
		if extraShim.TypeSubstitutions == nil {
			extraShim.TypeSubstitutions = map[string]string{}
		}

		// Refuse a bad substitution rather than emitting one. This runs before this package's own
		// shim is written, so a mirror whose stand-ins are the wrong width never reaches the tree.
		//
		// The abort is not transactional across packages: shims for packages processed earlier in this
		// loop are already on disk when it fires. That is deliberate rather than overlooked: making it
		// atomic would mean buffering every package before writing any, and the failure it would
		// prevent is a stale shim for a package unrelated to the bad one, which the next successful run
		// overwrites. What must never exist is the bad mirror itself, and that is what this stops.
		if problems := verifyTypeSubstitutions(goPackage, packages, extraShim); len(problems) > 0 {
			// Ignored: the generator runs by hand at a terminal, where a failed print has nowhere else to go.
			fmt.Printf("ERROR: %v declares type substitutions that do not preserve layout.\n",
				extraShimFilePath)
			for _, problem := range problems {
				// Ignored: the generator runs by hand at a terminal, where a failed print has nowhere else to go.
				fmt.Printf("  - %v\n", problem)
			}
			os.Exit(1)
		}

		// shimChunks is the shim's declarations in the order they are written, the ExtraDeclarations block and then one
		// per upstream name, so a shim too long for one file is split between declarations and never through one.
		shimChunks := []string{}
		endChunk := func() {
			if shimBuilder.Len() > 0 {
				shimChunks = append(shimChunks, shimBuilder.String())
				shimBuilder.Reset()
			}
		}

		declaredNames := &shimScope{origins: map[string]string{}}
		declaredNames.declareExtraDeclarations(extraShim.ExtraDeclarations)

		for _, declaration := range extraShim.ExtraDeclarations {
			shimBuilder.WriteString(declaration)
			shimBuilder.WriteString("\n")
		}
		endChunk()
		if extraShim.IgnoreFunctions == nil {
			extraShim.IgnoreFunctions = []string{}
		}

		// importedPackages is each package the shim's declarations name, by path. A file of the shim imports one by
		// name where its own declarations select from it, and blank where they don't but blankImports holds it: a
		// //go:linkname is allowed only in a file that imports unsafe, and binds a package the build must link.
		importedPackages := map[string]*types.Package{}
		blankImports := map[string]bool{}

		importPackage := func(importedPackage *types.Package, directly bool) {
			importedPackages[importedPackage.Path()] = importedPackage
			if !directly {
				blankImports[importedPackage.Path()] = true
			}
		}

		var qualifierOnlyPackageName types.Qualifier = func(typesPackage *types.Package) string {
			importPackage(typesPackage, true)
			return typesPackage.Name()
		}
		var qualifierEmptyPackageName types.Qualifier = func(typesPackage *types.Package) string {
			return ""
		}

		emitGoLinknameDirective := func(localName string, function *types.Func) {
			// //go:linkname only allowed in Go files that import "unsafe"
			importPackage(types.Unsafe, false)
			importPackage(goPackage.Types, false)
			writeComment(&shimBuilder, linknameReason(function)+" "+unnamedParametersNote(function.Signature()))
			shimBuilder.WriteString("//go:linkname ")
			shimBuilder.WriteString(localName)
			shimBuilder.WriteByte(' ')
			shimBuilder.WriteString(function.Pkg().Path())
			shimBuilder.WriteByte('.')
			if receiver := function.Signature().Recv(); receiver != nil {
				shimBuilder.WriteByte('(')
				shimBuilder.WriteString(types.TypeString(receiver.Type(), qualifierEmptyPackageName))
				shimBuilder.WriteByte(')')
				shimBuilder.WriteByte('.')
			}
			shimBuilder.WriteString(function.Name())
			shimBuilder.WriteByte('\n')
		}

		// emitLinkedDeclaration writes the bodyless declaration a //go:linkname above it binds to function, a method's
		// receiver first among its parameters. Every parameter and result is unnamed: upstream's names copied in are
		// upstream's spelling (`t`, `fn`, `ctx`), and a declaration with no body reads none of them, so the house's own
		// names would be invented ones. Go takes a list wholly named or wholly unnamed, so the receiver goes unnamed
		// too. A declaration too wide for one line takes one line per parameter, the break gofmt keeps.
		emitLinkedDeclaration := func(name string, function *types.Func) {
			signature := unnamedSignature(function.Signature())
			types.WriteSignature(&tempBuffer, signature, qualifierOnlyPackageName)
			shimBuilder.WriteString("func ")
			shimBuilder.WriteString(name)
			if len("func ")+len(name)+tempBuffer.Len() > lineWidth {
				wrapped := wrappedFunctionType(signature, qualifierOnlyPackageName)
				shimBuilder.WriteString(strings.TrimPrefix(wrapped, "func"))
			} else {
				shimBuilder.Write(tempBuffer.Bytes())
			}
			tempBuffer.Reset()
			shimBuilder.WriteString("\n")
		}

		emitLinkedFunction := func(function *types.Func) bool {
			if function.Signature().TypeParams() != nil {
				// https://github.com/golang/go/issues/60425
				// linking to functions with generics is not supported in go:linkname
				return false
			}
			name := cases.Title(language.English, cases.NoLower).String(function.Name())
			declaredNames.declare(name, "the link to upstream's unexported function "+function.Pkg().Name()+"."+
				function.Name())
			emitGoLinknameDirective(name, function)
			emitLinkedDeclaration(name, function)
			return true
		}

		matchedExtraFunctions := make(map[string]bool, len(extraShim.ExtraFunctions))
		for _, name := range extraShim.ExtraFunctions {
			matchedExtraFunctions[name] = false
		}
		matchedExtraMethods := make(map[string](map[string]bool), len(extraShim.ExtraMethods))
		for name, methods := range extraShim.ExtraMethods {
			matchedExtraMethods[name] = make(map[string]bool, len(methods))
			for _, method := range methods {
				matchedExtraMethods[name][method] = false
			}
		}
		matchedExtraFields := make(map[string]bool, len(extraShim.ExtraFields))
		for name := range extraShim.ExtraFields {
			matchedExtraFields[name] = false
		}

		deprecations := deprecatedDeclarations(goPackage.Syntax)

		scope := goPackage.Types.Scope()
		for _, name := range scope.Names() {
			endChunk()
			object := scope.Lookup(name)
			if !object.Exported() {
				function, isFunction := object.(*types.Func)
				if _, exists := matchedExtraFunctions[name]; isFunction && exists {
					if emitLinkedFunction(function) {
						matchedExtraFunctions[name] = true
					}
				}
				continue
			}

			reexportOrigin := func(kind string) string {
				return "the re-export of upstream's " + kind + " " + goPackage.Name + "." + name
			}
			printReexport := func(kind string) {
				declaredNames.declare(name, reexportOrigin(kind))
				importPackage(goPackage.Types, true)
				writeReexport(&shimBuilder, kind+" "+name, goPackage.Name, name)
			}

			// A function is re-exported as a variable bound to upstream's, which a generic one cannot be until it is
			// instantiated, so a generic function is skipped like an ignored one. Both are passed over here, before
			// the deprecation below, so a skipped function's Deprecated paragraph never lands on the next declaration.
			if function, isFunction := object.(*types.Func); isFunction &&
				(function.Signature().TypeParams() != nil || slices.Contains(extraShim.IgnoreFunctions, name)) {
				continue
			}

			// Every re-export names upstream in its own code, a type, constant, variable or function alike, and that
			// reference is a use SA1019 reports, so each deprecated one takes upstream's paragraph and the suppression.
			if deprecation, deprecated := deprecations[name]; deprecated {
				shimBuilder.WriteString("// ")
				shimBuilder.WriteString(deprecation)
				shimBuilder.WriteString("\n")
				shimBuilder.WriteString(deprecatedReexportSuppression)
				shimBuilder.WriteString("\n")
			}

			switch typedObject := object.(type) {
			case *types.TypeName:
				resolvedType := typedObject.Type()
				named, isNamed := resolvedType.(*types.Named)
				if isNamed {
					_, nameWithTypeParameters, _ := strings.Cut(types.TypeString(named, qualifierOnlyPackageName), ".")
					declaredNames.declare(name, reexportOrigin("type"))
					importPackage(goPackage.Types, true)

					// (*typeWriter)typeList
					var typeArguments strings.Builder
					typeParameters := slices.Collect(named.TypeParams().TypeParams())
					if len(typeParameters) > 0 {
						typeArguments.WriteByte('[')
						for index, typeParameter := range typeParameters {
							if index > 0 {
								typeArguments.WriteByte(',')
							}
							typeArguments.WriteString(typeParameter.String())
						}
						typeArguments.WriteByte(']')
					}

					writeReexport(&shimBuilder, "type "+nameWithTypeParameters, goPackage.Name,
						name+typeArguments.String())
				} else {
					printReexport("type")
				}

				if extraMethods, ok := matchedExtraMethods[name]; isNamed && ok {
					for method := range named.Methods() {
						methodName := method.Name()
						if _, exists := extraMethods[methodName]; !exists {
							continue
						}
						extraMethods[methodName] = true
						linkedName := linkedMethodName(name, methodName)
						declaredNames.declare(linkedName, "the link to upstream's unexported method "+name+"."+
							methodName)
						emitGoLinknameDirective(linkedName, method)
						emitLinkedDeclaration(linkedName, method)
					}
				}

				if _, ok := matchedExtraFields[name]; isNamed && ok {
					importPackage(types.Unsafe, true)

					matchedExtraFields[name] = true
					mirrorStructName := mirrorName(name)

					// emitExtraStruct writes the mirror of structType and the mirrors it points to, and says whether
					// any of its own fields took a stand-in from TypeSubstitutions. A pointed-to mirror's stand-ins
					// are not counted: a pointer is one word whatever it points to, so they move no offset here.
					//
					// A field in readFields, one a reader reads, keeps upstream's name. Every other field is blank,
					// with upstream's name in a comment beside it: a mirror is reached only by offset, so a name no
					// reader reads is upstream's spelling for nothing, and the blank field keeps its type, which is
					// all a layout is made of. Only the outermost mirror has readers, so a pointed-to one is all blank.
					var emitExtraStruct func(name string, structType *types.Struct, readFields []string) bool
					emitExtraStruct = func(name string, structType *types.Struct, readFields []string) bool {
						standsIn := false
						declaredNames.declare(mirrorName(name), "the mirror of upstream's struct "+goPackage.Name+"."+
							name)
						shimBuilder.WriteString("type ")
						shimBuilder.WriteString(mirrorName(name))
						shimBuilder.WriteString(" struct {")

						dependencies := [](struct {
							string
							*types.Struct
						}){}
						fields := []mirrorField{}
						for field := range structType.Fields() {
							mirrored := mirrorField{name: field.Name()}
							if !slices.Contains(readFields, field.Name()) {
								mirrored.name = "_"
								mirrored.comment = field.Name()
								if field.Embedded() {
									mirrored.comment += ", embedded"
								}
							} else if field.Embedded() {
								mirrored.name = ""
							}

							// A pointer to an unexported struct points to that struct's mirror. The pointer is one
							// word whatever it points to, so it is the field's width either way.
							pointerType, ok := field.Type().(*types.Pointer)
							if ok {
								named, ok := pointerType.Elem().(*types.Named)
								if ok && !named.Obj().Exported() {
									strct, ok := named.Underlying().(*types.Struct)
									if ok {
										dependencies = append(dependencies, struct {
											string
											*types.Struct
										}{named.Obj().Name(), strct})
										mirrored.fieldType = "*" + mirrorName(named.Obj().Name())
									}
								}
							}
							if mirrored.fieldType == "" {
								substitute := func(upstream string) string {
									substituted := upstream
									for from, to := range extraShim.TypeSubstitutions {
										substituted = strings.ReplaceAll(substituted, from, to)
									}
									return substituted
								}
								upstreamFieldType := types.TypeString(field.Type(), qualifierOnlyPackageName)
								mirrored.fieldType = substitute(upstreamFieldType)
								standsIn = standsIn || mirrored.fieldType != upstreamFieldType

								// A function type too wide for a line of its own takes one line per parameter, the
								// break gofmt keeps; the type is the same, so the field's width is too.
								signature, isSignature := field.Type().(*types.Signature)
								if isSignature && mirrorFieldWidth(mirrored) > lineWidth {
									mirrored.fieldType = substitute(wrappedFunctionType(signature,
										qualifierOnlyPackageName))
									mirrored.wrapped = true
								}
							}
							fields = append(fields, mirrored)
						}
						writeMirrorFields(&shimBuilder, fields)
						shimBuilder.WriteString("\n}\n")

						for _, dependency := range dependencies {
							emitExtraStruct(dependency.string, dependency.Struct, nil)
						}
						return standsIn
					}

					strct, ok := named.Underlying().(*types.Struct)
					if !ok {
						log.Fatalf("expected %v to be struct", name)
					}

					mirrorStandsIn := emitExtraStruct(name, strct, extraShim.ExtraFields[name])

					mappedFieldTypes := make(map[string]*types.Var, strct.NumFields())
					for field := range strct.Fields() {
						mappedFieldTypes[field.Name()] = field
					}

					for _, field := range extraShim.ExtraFields[name] {
						declaredNames.declare(readerName(name, field), "the reader of "+name+"."+field)
						writeComment(&shimBuilder, readerReason(name, field, mirrorStructName, mirrorStandsIn))
						shimBuilder.WriteString("func ")
						shimBuilder.WriteString(readerName(name, field))
						shimBuilder.WriteString("(receiver *")
						shimBuilder.WriteString(goPackage.Name)
						shimBuilder.WriteByte('.')
						shimBuilder.WriteString(name)
						shimBuilder.WriteString(") ")

						fieldVariable, ok := mappedFieldTypes[field]
						if !ok {
							log.Fatalf("expected struct %q to contain field %q", name, field)
						}
						shimBuilder.WriteString(types.TypeString(fieldVariable.Type(), qualifierOnlyPackageName))
						shimBuilder.WriteString(" {\n")
						shimBuilder.WriteString("  return ((*")
						shimBuilder.WriteString(mirrorStructName)
						shimBuilder.WriteString(")(unsafe.Pointer(receiver))).")
						shimBuilder.WriteString(field)
						shimBuilder.WriteString("\n")
						shimBuilder.WriteString("}\n")
					}
				}
			case *types.Const:
				printReexport("const")
			case *types.Var:
				printReexport("var")
			case *types.Func:
				// A variable rather than a linked declaration: the shim imports upstream's package for its other
				// re-exports already, so upstream's exported function is reachable by name and needs no linkname.
				printReexport("var")
			}
		}

		endChunk()

		exit := false
		for functionName, found := range matchedExtraFunctions {
			if found {
				continue
			}
			// Ignored: the generator runs by hand at a terminal, where a failed print has nowhere else to go.
			fmt.Printf("ERROR: couldn't find %v function\n", functionName)
			exit = true
		}
		for name, methods := range matchedExtraMethods {
			for methodName, found := range methods {
				if found {
					continue
				}
				// Ignored: the generator runs by hand at a terminal, where a failed print has nowhere else to go.
				fmt.Printf("ERROR: couldn't find %v.%v method\n", name, methodName)
				exit = true
			}
		}
		// Refused before this package's shim is written, so a shim declaring one name twice never reaches the tree.
		for _, collision := range declaredNames.collisions {
			// Ignored: the generator runs by hand at a terminal, where a failed print has nowhere else to go.
			fmt.Printf("ERROR: the shim in %v would declare a name twice: %v\n", shimDirectoryPath, collision)
			exit = true
		}
		if exit {
			os.Exit(1)
		}

		files, filesError := shimFiles(goPackage.Name, shimChunks, importedPackages, blankImports)
		if filesError != nil {
			log.Fatalf("error formatting the shim in %v, so it was not written: %v", shimDirectoryPath, filesError)
		}
		written := map[string]bool{}
		for _, file := range files {
			filePath := path.Join(shimDirectoryPath, file.name)
			if writeError := os.WriteFile(filePath, file.content, 0o644); writeError != nil {
				log.Fatalf("error writing %v: %v", filePath, writeError)
			}
			written[file.name] = true
		}
		removeStaleShimFiles(shimDirectoryPath, written)
	}
}

// fileLineLimit is the most lines a file of a shim may hold, the house's limit for a file.
const fileLineLimit = 2000

// singleFileName is the file a shim that fits in one is written to, and partPattern, as path.Match reads it, the name
// of each file of one split into parts, `shim_part_<n>.go` from 1.
const (
	singleFileName = "shim.go"
	partPattern    = "shim_part_*.go"
)

// shimFile is one file of a package's shim: its name in the shim's directory and its formatted source.
type shimFile struct {
	name    string
	content []byte
}

// shimFiles is packageName's shim as the files it is written to: shim.go alone while the whole fits in fileLineLimit
// lines, and otherwise the fewest parts that each fit, every part a run of whole chunks in upstream's name order, as
// even by lines as whole chunks allow. The parts are declarations of one package, so nothing joins them. A chunk too
// long for a file of its own is refused, since no split could keep the shim within the limit.
func shimFiles(
	packageName string,
	chunks []string,
	importedPackages map[string]*types.Package,
	blankImports map[string]bool,
) ([]shimFile, error) {
	for partCount := 1; ; partCount++ {
		parts := evenParts(chunks, partCount)
		files := make([]shimFile, 0, len(parts))
		for index, part := range parts {
			name := singleFileName
			if len(parts) > 1 {
				name = strings.Replace(partPattern, "*", strconv.Itoa(index+1), 1)
			}
			content, sourceError := shimSource(packageName, strings.Join(part, ""), importedPackages, blankImports)
			if sourceError != nil {
				return nil, fmt.Errorf("%v: %w", name, sourceError)
			}
			lines := bytes.Count(content, []byte("\n"))
			if lines > fileLineLimit && len(part) == 1 {
				return nil, fmt.Errorf("%v would hold one declaration in %d lines, past the %d a file may hold",
					name, lines, fileLineLimit)
			}
			if lines > fileLineLimit {
				break
			}
			files = append(files, shimFile{name: name, content: content})
		}
		if len(files) == len(parts) {
			return files, nil
		}
	}
}

// evenParts divides chunks, in order, into at most count parts as even by lines as whole chunks allow: each chunk goes
// to the part its first line falls in when every line is cut into count equal runs, and a part a long chunk leaves
// empty is dropped. With no chunks it is one empty part, so an empty shim is still written.
func evenParts(chunks []string, count int) [][]string {
	total := 0
	for _, chunk := range chunks {
		total += strings.Count(chunk, "\n")
	}
	parts := make([][]string, count)
	before := 0
	for _, chunk := range chunks {
		index := 0
		if total > 0 {
			index = before * count / total
		}
		parts[index] = append(parts[index], chunk)
		before += strings.Count(chunk, "\n")
	}
	parts = slices.DeleteFunc(parts, func(part []string) bool { return len(part) == 0 })
	if len(parts) == 0 {
		return [][]string{nil}
	}
	return parts
}

// shimSource is the formatted source of one file of packageName's shim, holding body's declarations. Its imports are
// read from body itself: a package of importedPackages that a selector in body names is imported by name, and one
// blankImports holds that body names nothing of is imported blank, so each file imports what its own declarations
// use, wherever a split puts them. A selector is read by the name before its dot, which in the shim is always a
// package's, since the shim declares no local that takes a package's name.
//
// The file is printed through gofmt's own printer before it is written, so what lands in the tree is what gofmt would
// leave it as. The builders emit declarations one per line with no grouping, and the files they wrote went unformatted
// into the tree, where a gofmt guard over it would fail on output nobody may edit by hand. A source that does not
// parse is refused rather than written: the printer cannot format it, and a shim that does not compile is worse than
// the stale one it replaces.
func shimSource(
	packageName string,
	body string,
	importedPackages map[string]*types.Package,
	blankImports map[string]bool,
) ([]byte, error) {
	parsed, parseError := parser.ParseFile(token.NewFileSet(), "", "package "+packageName+"\n"+body,
		parser.SkipObjectResolution)
	if parseError != nil {
		return nil, parseError
	}
	selected := map[string]bool{}
	ast.Inspect(parsed, func(node ast.Node) bool {
		if selector, isSelector := node.(*ast.SelectorExpr); isSelector {
			if identifier, isIdentifier := selector.X.(*ast.Ident); isIdentifier {
				selected[identifier.Name] = true
			}
		}
		return true
	})

	var header strings.Builder
	// https://pkg.go.dev/cmd/go#hdr-Generate_Go_files_by_processing_source
	header.WriteString("\n// Code generated by internal/types/tools/generate_shims. DO NOT EDIT.\n\n")
	header.WriteString("package ")
	header.WriteString(packageName)
	header.WriteString("\n\n")
	for _, importPath := range slices.Sorted(maps.Keys(importedPackages)) {
		isSelected := selected[importedPackages[importPath].Name()]
		if !isSelected && !blankImports[importPath] {
			continue
		}
		header.WriteString("import ")
		if !isSelected {
			header.WriteString("_ ")
		}
		header.WriteString(strconv.Quote(importPath))
		header.WriteString("\n")
	}
	header.WriteString("\n")
	return format.Source([]byte(header.String() + body))
}

// removeStaleShimFiles removes each file in directory that a shim of an earlier run was written to, shim.go or a part,
// and that this run did not write, so a shim whose part count changed never holds a declaration twice over.
func removeStaleShimFiles(directory string, written map[string]bool) {
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		log.Fatalf("error reading %v for a stale part of its shim: %v", directory, readError)
	}
	for _, entry := range entries {
		isPart, matchError := path.Match(partPattern, entry.Name())
		if matchError != nil {
			log.Fatalf("error matching %v against %v: %v", entry.Name(), partPattern, matchError)
		}
		if entry.IsDir() || written[entry.Name()] || (entry.Name() != singleFileName && !isPart) {
			continue
		}
		stalePath := path.Join(directory, entry.Name())
		if removeError := os.Remove(stalePath); removeError != nil {
			log.Fatalf("error removing %v, a file of an earlier shim this run did not write: %v", stalePath,
				removeError)
		}
	}
}

// writeReexport writes `<head> = <packageName>.<target>` on one line, or, where that line is wider than lineWidth,
// broken after the selector's dot, the one break in it gofmt keeps: a break after the `=` it joins back. The right side
// stays one selector, the shape a rule reads as a re-export to judge the name where upstream declares it.
func writeReexport(builder *strings.Builder, head string, packageName string, target string) {
	builder.WriteString(head)
	builder.WriteString(" = ")
	builder.WriteString(packageName)
	builder.WriteString(".")
	if len(head)+len(" = ")+len(packageName)+len(".")+len(target) > lineWidth {
		builder.WriteString("\n\t")
	}
	builder.WriteString(target)
	builder.WriteString("\n")
}

// mirrorField is one field of a mirror as it is written: its name, `_` for a field no reader reads or empty for an
// embedded one a reader reads, its type, and upstream's name for a blank one, written in a comment beside it.
type mirrorField struct {
	name      string
	fieldType string
	comment   string
	// wrapped is a function type written across lines, one per parameter.
	wrapped bool
}

// mirrorFieldWidth is the most columns field's line takes alone, a tab counted as four, as gofmt writes it in a
// struct.
func mirrorFieldWidth(field mirrorField) int {
	width := 4 + len(field.name) + 1 + len(field.fieldType)
	if field.comment != "" {
		width += len(" // ") + len(field.comment)
	}
	return width
}

// writeMirrorFields writes fields into builder, a blank line between two of them wherever gofmt's alignment would
// otherwise take a line past lineWidth. gofmt aligns the names, types and trailing comments of a run of fields into
// columns as wide as the run's widest, so one long type beside a long comment pushes every comment in the run out. A
// blank line ends a run, as a field written across lines does. A run is bounded here by its widest name, type and
// comment together, which no line of it can pass.
func writeMirrorFields(builder *strings.Builder, fields []mirrorField) {
	widestName, widestType, widestComment := 0, 0, 0
	for _, field := range fields {
		// A wrapped field's first line joins the run before it by its name alone, and its last line starts a new one.
		nextName := max(widestName, len(field.name))
		nextType, nextComment := widestType, widestComment
		if !field.wrapped {
			nextType = max(widestType, len(field.fieldType))
			nextComment = max(widestComment, len(field.comment))
		}
		bound := 4 + nextName + 1 + nextType
		if nextComment > 0 {
			bound += len(" // ") + nextComment
		}
		if bound > lineWidth && widestName > 0 {
			builder.WriteString("\n")
			nextName, nextType, nextComment = len(field.name), len(field.fieldType), len(field.comment)
		}
		widestName, widestType, widestComment = nextName, nextType, nextComment
		if field.wrapped {
			widestName, widestType, widestComment = 0, 0, 0
		}

		builder.WriteString("\n  ")
		if field.name != "" {
			builder.WriteString(field.name)
			builder.WriteByte(' ')
		}
		builder.WriteString(field.fieldType)
		if field.comment != "" {
			builder.WriteString(" // ")
			builder.WriteString(field.comment)
		}
	}
}

// wrappedFunctionType is signature written as a function type with each parameter on a line of its own, its names and
// types as types.TypeString writes them, so it reads as upstream's type does on one line.
func wrappedFunctionType(signature *types.Signature, qualifier types.Qualifier) string {
	var wrapped strings.Builder
	wrapped.WriteString("func(\n")
	for index, parameter := range slices.Collect(signature.Params().Variables()) {
		parameterType := types.TypeString(parameter.Type(), qualifier)
		if signature.Variadic() && index == signature.Params().Len()-1 {
			slice, isSlice := parameter.Type().(*types.Slice)
			if isSlice {
				parameterType = "..." + types.TypeString(slice.Elem(), qualifier)
			}
		}
		if parameter.Name() != "" {
			wrapped.WriteString(parameter.Name())
			wrapped.WriteByte(' ')
		}
		wrapped.WriteString(parameterType)
		wrapped.WriteString(",\n")
	}
	wrapped.WriteString(")")
	results := signature.Results()
	if results.Len() == 1 && results.At(0).Name() == "" {
		wrapped.WriteString(" ")
		wrapped.WriteString(types.TypeString(results.At(0).Type(), qualifier))
	} else if results.Len() > 0 {
		wrapped.WriteString(" ")
		wrapped.WriteString(types.TypeString(results, qualifier))
	}
	return wrapped.String()
}

// mirrorName is the name of the mirror of upstream's struct typeName: `mirror` and typeName in MixedCaps, unexported
// since a mirror is the shim's own, as mirrorChecker is Checker's.
func mirrorName(typeName string) string {
	return "mirror" + cases.Title(language.English, cases.NoLower).String(typeName)
}

// readerName is the name of the reader of typeName's field: the field, its first letter upper-cased, `Of` and
// typeName, as FlagsOfType reads Type.flags. A reader is named for what it returns, so it never reads as a call.
func readerName(typeName string, field string) string {
	return cases.Title(language.English, cases.NoLower).String(field) + "Of" + typeName
}

// linkedMethodName is the name of the declaration linked to typeName's unexported method: typeName and the method, its
// first letter upper-cased, as CheckerGetTypeOfSymbol calls Checker.getTypeOfSymbol. The owner comes first, so the
// name reads as the call it makes, and never as a reader's.
func linkedMethodName(typeName string, methodName string) string {
	return typeName + cases.Title(language.English, cases.NoLower).String(methodName)
}

// shimScope is every name a package's shim declares at package scope, each with what declares it, and every name
// declared twice. Two declarations of one name are a shim that does not compile, and a naming scheme for links and
// readers that meets a re-export is the likeliest way to get one, so a second declaration is a collision the generator
// refuses, naming both, rather than one it resolves by picking either.
type shimScope struct {
	origins    map[string]string
	collisions []string
}

// declare records that the shim declares name, by origin, the declaration in words, or a collision with the
// declaration that took name first.
func (declaredNames *shimScope) declare(name string, origin string) {
	if earlier, declared := declaredNames.origins[name]; declared {
		declaredNames.collisions = append(declaredNames.collisions,
			fmt.Sprintf("`%v`, %v, is also %v", name, earlier, origin))
		return
	}
	declaredNames.origins[name] = origin
}

// declareExtraDeclarations records each name declarations, extra-shim.json's ExtraDeclarations, declares at package
// scope. They are source text, so they are parsed for their names; a block that does not parse names nothing here,
// and is refused when the shim it lands in fails to parse.
func (declaredNames *shimScope) declareExtraDeclarations(declarations []string) {
	parsed, parseError := parser.ParseFile(token.NewFileSet(), "",
		"package extradeclarations\n"+strings.Join(declarations, "\n"), parser.SkipObjectResolution)
	if parseError != nil {
		return
	}
	origin := "declared in extra-shim.json's ExtraDeclarations"
	for _, declaration := range parsed.Decls {
		switch typedDeclaration := declaration.(type) {
		case *ast.FuncDecl:
			if typedDeclaration.Recv == nil {
				declaredNames.declare(typedDeclaration.Name.Name, origin)
			}
		case *ast.GenDecl:
			for _, specification := range typedDeclaration.Specs {
				switch typedSpecification := specification.(type) {
				case *ast.ValueSpec:
					for _, identifier := range typedSpecification.Names {
						declaredNames.declare(identifier.Name, origin)
					}
				case *ast.TypeSpec:
					declaredNames.declare(typedSpecification.Name.Name, origin)
				}
			}
		}
	}
}

// unnamedSignature is signature with every parameter and result unnamed and a method's receiver first among its
// parameters, the shape of the bodyless declaration a //go:linkname binds to a method or a function.
func unnamedSignature(signature *types.Signature) *types.Signature {
	parameters := []*types.Var{}
	if receiver := signature.Recv(); receiver != nil {
		parameters = append(parameters, types.NewParam(token.NoPos, nil, "", receiver.Type()))
	}
	for parameter := range signature.Params().Variables() {
		parameters = append(parameters, types.NewParam(token.NoPos, nil, "", parameter.Type()))
	}
	results := []*types.Var{}
	for result := range signature.Results().Variables() {
		results = append(results, types.NewParam(token.NoPos, nil, "", result.Type()))
	}
	return types.NewSignatureType(nil, nil, nil, types.NewTuple(parameters...), types.NewTuple(results...),
		signature.Variadic())
}

// unnamedParametersNote is the sentence closing a linked declaration's comment that names upstream's parameters in
// order, since the declaration leaves them unnamed: two parameters of one type, as isTypeAssignableTo's source and
// target are, read apart only by their names. It is empty for a signature with none past its receiver.
func unnamedParametersNote(signature *types.Signature) string {
	names := []string{}
	for parameter := range signature.Params().Variables() {
		names = append(names, cmp.Or(parameter.Name(), "_"))
	}
	if len(names) == 0 {
		return ""
	}
	after := ""
	if signature.Recv() != nil {
		after = ", after the receiver"
	}
	return "Its parameters are unnamed, since a declaration with no body reads none. Upstream names them" + after +
		": " + strings.Join(names, ", ") + "."
}

// writeComment writes text into builder as `//` lines at column zero, broken between words so no line is wider than
// lineWidth. A word wider than a line has one to itself.
func writeComment(builder *strings.Builder, text string) {
	line := "//"
	for _, word := range strings.Fields(text) {
		if line != "//" && len(line)+1+len(word) > lineWidth {
			builder.WriteString(line)
			builder.WriteString("\n")
			line = "//"
		}
		line += " " + word
	}
	builder.WriteString(line)
	builder.WriteString("\n")
}

// linknameReason is the `Unsafe:` reason above function's //go:linkname directive, saying only what the generator
// knows as it writes the link: the unexported name of upstream's it binds, that extra-shim.json lists it, and that the
// declaration below carries upstream's signature at the pin the shim is generated from. Nothing checks that signature
// again when the pin moves, so the reason claims no guard. Rechecking it on a sync is the step by hand that
// ExtraShim's doc describes.
func linknameReason(function *types.Func) string {
	bound := function.Pkg().Name() + "." + function.Name()
	list := "ExtraFunctions"
	if receiver := function.Signature().Recv(); receiver != nil {
		unqualified := func(*types.Package) string { return "" }
		receiverName := strings.TrimPrefix(types.TypeString(receiver.Type(), unqualified), "*")
		bound = "method " + receiverName + "." + function.Name()
		list = "ExtraMethods"
	}
	return "Unsafe: binds upstream's unexported " + bound + ", which extra-shim.json lists under " + list +
		". The signature below is upstream's at the pin this shim was generated from."
}

// readerReason is the `Unsafe:` reason above the reader of typeName's field, which converts through unsafe.Pointer to
// mirror. It says what the generator knows as it writes the reader: the mirror is written from upstream's struct, and
// verifyTypeSubstitutions measured each stand-in in it for size and alignment before anything was written, or there
// was none. The row ExtraFields obliges in shim_layout_test.go is what holds the reader to the field it names.
func readerReason(typeName string, field string, mirror string, standsIn bool) string {
	standIns := "with no stand-ins"
	if standsIn {
		standIns = "whose stand-ins verifyTypeSubstitutions checked for size and alignment"
	}
	return "Unsafe: reads " + typeName + "." + field + " through " + mirror + ", mirrored from upstream's struct " +
		standIns + ". internal/types/program/shim_layout_test.go holds the field."
}

// deprecatedDeclarations maps each package-level name in files whose doc comment holds a Deprecated paragraph to
// that paragraph, joined onto one line. A spec inside a parenthesized group has its own doc; an ungrouped one is
// documented by its declaration's.
func deprecatedDeclarations(files []*ast.File) map[string]string {
	deprecations := map[string]string{}
	record := func(name string, documentation *ast.CommentGroup) {
		if documentation == nil {
			return
		}
		for paragraph := range strings.SplitSeq(documentation.Text(), "\n\n") {
			if strings.HasPrefix(paragraph, "Deprecated: ") {
				deprecations[name] = strings.Join(strings.Fields(paragraph), " ")
				return
			}
		}
	}
	for _, file := range files {
		for _, declaration := range file.Decls {
			switch typedDeclaration := declaration.(type) {
			case *ast.FuncDecl:
				if typedDeclaration.Recv == nil {
					record(typedDeclaration.Name.Name, typedDeclaration.Doc)
				}
			case *ast.GenDecl:
				for _, specification := range typedDeclaration.Specs {
					documentation := typedDeclaration.Doc
					if typedDeclaration.Lparen.IsValid() {
						documentation = nil
					}
					switch typedSpecification := specification.(type) {
					case *ast.ValueSpec:
						if typedSpecification.Doc != nil {
							documentation = typedSpecification.Doc
						}
						for _, identifier := range typedSpecification.Names {
							record(identifier.Name, documentation)
						}
					case *ast.TypeSpec:
						if typedSpecification.Doc != nil {
							documentation = typedSpecification.Doc
						}
						record(typedSpecification.Name.Name, documentation)
					}
				}
			}
		}
	}
	return deprecations
}

// verifyTypeSubstitutions refuses to emit a mirror whose stand-in types do not match the size and
// alignment of the upstream types they replace.
//
// This is the check that the `checker.symbolArenaLinkStore` defect needed and did not have. A
// mirror exists so `unsafe` can reach a field by offset, so a stand-in that is the wrong width
// shifts every field declared after it, and the read then returns a perfectly valid value of the
// right Go type that is simply not the field asked for. Nothing crashes and no test fails; the one
// rule downstream of it goes silent. The comment on TypeSubstitutions above has said that identical
// size is the whole contract since that defect was fixed, but a comment cannot enforce a contract, and
// the substitution that violated it was accepted by this generator without a word.
//
// So this runs before anything is written. A check here is worth more than a check in a test
// because it fails before the wrong code exists, and it covers substitutions no accessor reads
// today: a field read added later inherits a layout that was already proven rather than one that
// happened to be right.
//
// Alignment is checked alongside size because a stand-in can be the right width by accident and
// still place the fields after it wrong.
func verifyTypeSubstitutions(
	upstreamPackage *packages.Package,
	allPackages []*packages.Package,
	extraShim ExtraShim,
) []string {
	if len(extraShim.TypeSubstitutions) == 0 {
		return nil
	}

	sizes := types.SizesFor("gc", runtime.GOARCH)
	if sizes == nil {
		return []string{fmt.Sprintf("no go/types size model for GOARCH %q", runtime.GOARCH)}
	}

	packagesByPath := map[string]*types.Package{}
	packagesByName := map[string]*types.Package{}
	for _, loaded := range allPackages {
		packagesByPath[loaded.Types.Path()] = loaded.Types
		packagesByName[loaded.Types.Name()] = loaded.Types
	}

	// Stand-ins declared in ExtraDeclarations exist only as source text, so they are type-checked
	// into a synthetic package here in order to be measurable at all.
	declarationScope := typeCheckExtraDeclarations(extraShim.ExtraDeclarations, packagesByPath, sizes)

	// A generic stand-in must match for every instantiation, not one. These arguments differ in
	// width, alignment and pointer-ness, so a stand-in that only matches for one shape is caught.
	probeArguments := []types.Type{
		types.Typ[types.Int8],
		types.Typ[types.Int],
		types.NewPointer(types.Typ[types.Int]),
		types.NewArray(types.Typ[types.Int64], 5),
	}

	resolve := func(qualified string) types.Type {
		packageName, typeName, found := strings.Cut(qualified, ".")
		if !found {
			// An unqualified name is either a builtin or an ExtraDeclarations stand-in.
			if builtin := types.Universe.Lookup(qualified); builtin != nil {
				return builtin.Type()
			}
			if declarationScope != nil {
				if object := declarationScope.Lookup(qualified); object != nil {
					return object.Type()
				}
			}
			return nil
		}
		hostPackage, ok := packagesByName[packageName]
		if !ok {
			return nil
		}
		object := hostPackage.Scope().Lookup(typeName)
		if object == nil {
			return nil
		}
		return object.Type()
	}

	instantiate := func(base types.Type, argument types.Type) (types.Type, error) {
		named, ok := base.(*types.Named)
		if !ok || named.TypeParams().Len() == 0 {
			return base, nil
		}
		arguments := make([]types.Type, named.TypeParams().Len())
		for index := range arguments {
			arguments[index] = argument
		}
		return types.Instantiate(nil, named, arguments, false)
	}

	problems := []string{}
	for _, upstreamName := range slices.Sorted(maps.Keys(extraShim.TypeSubstitutions)) {
		standInName := extraShim.TypeSubstitutions[upstreamName]

		upstreamType := resolve(upstreamName)
		if upstreamType == nil {
			problems = append(problems, fmt.Sprintf(
				"substitution %q -> %q: could not resolve the upstream type, so its size was never "+
					"compared. An unresolvable substitution is not a passing one: if upstream renamed "+
					"or removed this type, the mirror is being built against a type that no longer "+
					"exists.", upstreamName, standInName))
			continue
		}
		standInType := resolve(standInName)
		if standInType == nil {
			problems = append(problems, fmt.Sprintf(
				"substitution %q -> %q: could not resolve the stand-in type. If it is declared in "+
					"ExtraDeclarations, that block failed to type-check; if it names a package, that "+
					"package is not among the ones loaded here.", upstreamName, standInName))
			continue
		}

		for _, argument := range probeArguments {
			upstreamInstance, instantiateError := instantiate(upstreamType, argument)
			if instantiateError != nil {
				continue
			}
			standInInstance, instantiateError := instantiate(standInType, argument)
			if instantiateError != nil {
				problems = append(problems, fmt.Sprintf(
					"substitution %q -> %q: the stand-in could not be instantiated at %s while the "+
						"upstream type could, so their shapes differ: %v",
					upstreamName, standInName, argument, instantiateError))
				break
			}

			upstreamSize := sizes.Sizeof(upstreamInstance)
			standInSize := sizes.Sizeof(standInInstance)
			upstreamAlign := sizes.Alignof(upstreamInstance)
			standInAlign := sizes.Alignof(standInInstance)
			if upstreamSize == standInSize && upstreamAlign == standInAlign {
				continue
			}
			problems = append(problems, fmt.Sprintf(
				"substitution %q -> %q at [%s]: upstream is size %d align %d, the stand-in is size "+
					"%d align %d (off by %d bytes).\n"+
					"    A mirror is read through unsafe.Pointer by field offset, so a stand-in of "+
					"the wrong width shifts every field declared after it and every accessor past "+
					"that point silently returns the wrong field.\n"+
					"    Fix the stand-in rather than this check: give it the same shape as "+
					"upstream, adding an ExtraDeclarations struct if upstream has more than one "+
					"field.",
				upstreamName, standInName, argument,
				upstreamSize, upstreamAlign, standInSize, standInAlign,
				upstreamSize-standInSize))
			break
		}
	}
	return problems
}

// typeCheckExtraDeclarations type-checks the ExtraDeclarations block on its own so the stand-ins
// declared there can be measured. It returns nil when there is nothing to check; a block that does
// not compile is reported by the caller as an unresolvable stand-in rather than silently skipped.
func typeCheckExtraDeclarations(
	declarations []string,
	packagesByPath map[string]*types.Package,
	sizes types.Sizes,
) *types.Scope {
	if len(declarations) == 0 {
		return nil
	}

	var sourceBuilder strings.Builder
	sourceBuilder.WriteString("package extradeclarations\n\n")
	// Named rather than blank imports: a blank import does not bind the package name, so a
	// declaration referring to `core.Arena` would not resolve.
	for _, path := range slices.Sorted(maps.Keys(packagesByPath)) {
		sourceBuilder.WriteString("import ")
		sourceBuilder.WriteString(packagesByPath[path].Name())
		sourceBuilder.WriteString(" ")
		sourceBuilder.WriteString(strconv.Quote(path))
		sourceBuilder.WriteString("\n")
	}
	sourceBuilder.WriteString("\n")
	for _, declaration := range declarations {
		sourceBuilder.WriteString(declaration)
		sourceBuilder.WriteString("\n")
	}

	fileSet := token.NewFileSet()
	parsed, parseFileError := parser.ParseFile(fileSet, "extra-declarations.go", sourceBuilder.String(), 0)
	if parseFileError != nil {
		return nil
	}
	configuration := types.Config{
		Sizes: sizes,
		Importer: importerFromMap(func(path string) (*types.Package, error) {
			if found, ok := packagesByPath[path]; ok {
				return found, nil
			}
			return nil, fmt.Errorf("package %q is not loaded", path)
		}),
		// The declarations reference imports the blank-import list above already covers; an
		// unused-import complaint would be noise rather than a layout problem.
		DisableUnusedImportCheck: true,
	}
	checked, checkError := configuration.Check("extradeclarations", fileSet, []*ast.File{parsed}, nil)
	if checkError != nil {
		return nil
	}
	return checked.Scope()
}

type importerFromMap func(string) (*types.Package, error)

func (importer importerFromMap) Import(path string) (*types.Package, error) { return importer(path) }
