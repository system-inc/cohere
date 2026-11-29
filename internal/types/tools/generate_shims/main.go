package main

import (
	"bytes"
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

// deprecatedReexportSuppression goes on the line above a re-export of a deprecated upstream name, where the
// re-export's own reference to that name is a use SA1019 would report. The re-export carries upstream's Deprecated
// paragraph as its own doc, so SA1019 still reports every caller of the shim's name.
const deprecatedReexportSuppression = "//cohere:ignore SA1019 the shim re-exports upstream whole; " +
	"a caller of this name is judged where it uses it"

type ExtraShim struct {
	// ExtraFunctions and ExtraMethods name upstream's unexported functions and methods to re-export by
	// `//go:linkname`, with no mirror, so the risk is the signature rather than a layout. Upstream's exported,
	// non-generic functions need no name here and no linkname: each is re-exported as a `var` bound to upstream's
	// own, which the compiler checks like any other reference.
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

	// ExtraFields names unexported struct fields to generate a reader for.
	//
	// # Adding a name here obliges a row in TestShimFieldAccessorsReadTheFieldsTheyName
	//
	// A generated reader dereferences a mirror by field offset through `unsafe.Pointer`, so an
	// accessor that reads the wrong field compiles, runs, and returns a plausible value. The only
	// thing that catches it is `internal/types/program/shim_layout_test.go`, which compares each
	// accessor's result against the checker's own name for what it should have returned.
	//
	// That test is a table, and a table does not fail because it is short. `Checker_stringType` was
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
	// Every field after it then read at the wrong offset: `Checker_numberType` returned the `null`
	// type and `Checker_booleanType` returned `false`. Nothing crashed, no test failed, and the one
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

	var shimHeaderBuilder strings.Builder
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

		for _, declaration := range extraShim.ExtraDeclarations {
			shimBuilder.WriteString(declaration)
			shimBuilder.WriteString("\n")
		}
		if extraShim.IgnoreFunctions == nil {
			extraShim.IgnoreFunctions = []string{}
		}

		// true if directly used, false otherwise
		importedPackages := map[string]bool{}

		importPackage := func(packagePath string, directly bool) {
			if directly {
				importedPackages[packagePath] = true
			} else if _, ok := importedPackages[packagePath]; !ok {
				importedPackages[packagePath] = false
			}
		}

		var qualifierOnlyPackageName types.Qualifier = func(typesPackage *types.Package) string {
			importPackage(typesPackage.Path(), true)
			return typesPackage.Name()
		}
		var qualifierEmptyPackageName types.Qualifier = func(typesPackage *types.Package) string {
			return ""
		}

		emitGoLinknameDirective := func(localName string, function *types.Func) {
			// //go:linkname only allowed in Go files that import "unsafe"
			importPackage("unsafe", false)
			importPackage(goPackage.Types.Path(), false)
			writeComment(&shimBuilder, linknameReason(function))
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

		emitLinkedFunction := func(function *types.Func) bool {
			if function.Signature().TypeParams() != nil {
				// https://github.com/golang/go/issues/60425
				// linking to functions with generics is not supported in go:linkname
				return false
			}
			name := cases.Title(language.English, cases.NoLower).String(function.Name())
			emitGoLinknameDirective(name, function)
			shimBuilder.WriteString("func ")
			shimBuilder.WriteString(name)
			types.WriteSignature(&tempBuffer, function.Signature(), qualifierOnlyPackageName)
			shimBuilder.Write(tempBuffer.Bytes())
			tempBuffer.Reset()
			shimBuilder.WriteString("\n")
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

			printReexport := func(kind string) {
				importPackage(goPackage.Types.Path(), true)
				shimBuilder.WriteString(kind)
				shimBuilder.WriteString(" ")
				shimBuilder.WriteString(name)
				shimBuilder.WriteString(" = ")
				shimBuilder.WriteString(goPackage.Name)
				shimBuilder.WriteString(".")
				shimBuilder.WriteString(name)
				shimBuilder.WriteString("\n")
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
					importPackage(goPackage.Types.Path(), true)
					shimBuilder.WriteString("type ")
					shimBuilder.WriteString(nameWithTypeParameters)
					shimBuilder.WriteString(" = ")
					shimBuilder.WriteString(goPackage.Name)
					shimBuilder.WriteString(".")
					shimBuilder.WriteString(name)

					typeParameters := slices.Collect(named.TypeParams().TypeParams())
					if len(typeParameters) > 0 {
						// (*typeWriter)typeList
						shimBuilder.WriteByte('[')
						for index, typeParameter := range typeParameters {
							if index > 0 {
								shimBuilder.WriteByte(',')
							}
							shimBuilder.WriteString(typeParameter.String())
						}
						shimBuilder.WriteByte(']')
					}

					shimBuilder.WriteString("\n")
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
						prefix := name + "_"
						emitGoLinknameDirective(prefix+methodName, method)
						functionDeclString := types.ObjectString(method, qualifierOnlyPackageName)
						receiverStart := 0
						receiverEnd := 0
						parametersStart := 0
						for index, character := range functionDeclString {
							if character == '(' {
								if receiverStart == 0 {
									receiverStart = index + 1
								}
								if receiverEnd != 0 {
									parametersStart = index + 1
									break
								}
							}
							if character == ')' && receiverEnd == 0 {
								receiverEnd = index
							}
						}
						shimBuilder.WriteString("func ")
						shimBuilder.WriteString(prefix)
						shimBuilder.WriteString(functionDeclString[receiverEnd+2 : parametersStart])
						shimBuilder.WriteString("recv ")
						shimBuilder.WriteString(functionDeclString[receiverStart:receiverEnd])
						if method.Signature().Params() != nil {
							shimBuilder.WriteString(", ")
						}
						shimBuilder.WriteString(functionDeclString[parametersStart:])
						shimBuilder.WriteString("\n")
					}
				}

				if _, ok := matchedExtraFields[name]; isNamed && ok {
					importPackage("unsafe", true)

					matchedExtraFields[name] = true
					mirrorStructName := "extra_" + name

					// emitExtraStruct writes the mirror of structType and the mirrors it points to, and says whether
					// any of its own fields took a stand-in from TypeSubstitutions. A pointed-to mirror's stand-ins
					// are not counted: a pointer is one word whatever it points to, so they move no offset here.
					var emitExtraStruct func(name string, structType *types.Struct) bool
					emitExtraStruct = func(name string, structType *types.Struct) bool {
						standsIn := false
						shimBuilder.WriteString("type extra_")
						shimBuilder.WriteString(name)
						shimBuilder.WriteString(" struct {")

						dependencies := [](struct {
							string
							*types.Struct
						}){}
						for field := range structType.Fields() {
							shimBuilder.WriteString("\n  ")
							if !field.Embedded() {
								shimBuilder.WriteString(field.Name())
								shimBuilder.WriteByte(' ')
							}

							pointerType, ok := field.Type().(*types.Pointer)
							if ok {
								named, ok := pointerType.Elem().(*types.Named)
								if ok && !named.Obj().Exported() {
									strct, ok := named.Underlying().(*types.Struct)
									if ok {
										name := named.Obj().Name()
										dependencies = append(dependencies, struct {
											string
											*types.Struct
										}{name, strct})
										shimBuilder.WriteString("extra_")
										shimBuilder.WriteString(name)
										continue
									}
								}
							}

							upstreamFieldType := types.TypeString(field.Type(), qualifierOnlyPackageName)
							fieldType := upstreamFieldType
							for from, to := range extraShim.TypeSubstitutions {
								fieldType = strings.ReplaceAll(fieldType, from, to)
							}
							standsIn = standsIn || fieldType != upstreamFieldType
							shimBuilder.WriteString(fieldType)
						}
						shimBuilder.WriteString("\n}\n")

						for _, dep := range dependencies {
							emitExtraStruct(dep.string, dep.Struct)
						}
						return standsIn
					}

					strct, ok := named.Underlying().(*types.Struct)
					if !ok {
						log.Fatalf("expected %v to be struct", name)
					}

					mirrorStandsIn := emitExtraStruct(name, strct)

					mappedFieldTypes := make(map[string]*types.Var, strct.NumFields())
					for field := range strct.Fields() {
						mappedFieldTypes[field.Name()] = field
					}

					for _, field := range extraShim.ExtraFields[name] {
						writeComment(&shimBuilder, readerReason(name, field, mirrorStructName, mirrorStandsIn))
						shimBuilder.WriteString("func ")
						shimBuilder.WriteString(name)
						shimBuilder.WriteByte('_')
						shimBuilder.WriteString(field)
						shimBuilder.WriteString("(v *")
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
						shimBuilder.WriteString(")(unsafe.Pointer(v))).")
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
		if exit {
			os.Exit(1)
		}

		// https://pkg.go.dev/cmd/go#hdr-Generate_Go_files_by_processing_source
		shimHeaderBuilder.WriteString("\n// Code generated by internal/types/tools/generate_shims. DO NOT EDIT.\n\n")
		shimHeaderBuilder.WriteString("package ")
		shimHeaderBuilder.WriteString(goPackage.Name)
		shimHeaderBuilder.WriteString("\n\n")
		importsList := slices.Collect(maps.Keys(importedPackages))
		slices.Sort(importsList)
		for _, imported := range importsList {
			shimHeaderBuilder.WriteString("import ")
			if !importedPackages[imported] {
				shimHeaderBuilder.WriteString("_ ")
			}
			shimHeaderBuilder.WriteString("\"")
			shimHeaderBuilder.WriteString(imported)
			shimHeaderBuilder.WriteString("\"\n")
		}
		shimHeaderBuilder.WriteString("\n")

		// The shim is printed through gofmt's own printer before it is written, so what lands in the tree is
		// what gofmt would leave it as. The builders above emit declarations one per line with no grouping,
		// and the files they wrote went unformatted into the tree, where a gofmt guard over it would fail on
		// output nobody may edit by hand. A source that does not parse is refused rather than written: the
		// printer cannot format it, and a shim that does not compile is worse than the stale one it replaces.
		shimGoPath := path.Join(shimDirectoryPath, "shim.go")
		formatted, sourceError := format.Source([]byte(shimHeaderBuilder.String() + shimBuilder.String()))
		if sourceError != nil {
			log.Fatalf("error formatting %v, so it was not written: %v", shimGoPath, sourceError)
		}
		if writeError := os.WriteFile(shimGoPath, formatted, 0o644); writeError != nil {
			log.Fatalf("error writing %v: %v", shimGoPath, writeError)
		}

		shimHeaderBuilder.Reset()
		shimBuilder.Reset()
	}
}

// commentWidth is the widest a generated comment line may be, the house's line limit, so a reason written at column
// zero is never a long line of its own.
const commentWidth = 120

// writeComment writes text into builder as `//` lines at column zero, broken between words so no line is wider than
// commentWidth. A word wider than a line has one to itself.
func writeComment(builder *strings.Builder, text string) {
	line := "//"
	for _, word := range strings.Fields(text) {
		if line != "//" && len(line)+1+len(word) > commentWidth {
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
