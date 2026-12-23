package go_types

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"go/version"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/go_language/type_expansion"
	"github.com/system-inc/cohere/modules/go_listing"
)

type loader struct {
	configuration Configuration
	fileSet       *token.FileSet
	sizes         types.Sizes
	// goLanguage is the language version of the go command that answered the listing, which a package in no module
	// is checked at (languageVersion).
	goLanguage  string
	listed      *listing
	roots       map[string]bool
	fromExports map[string]bool

	// exportImporter reads export data, and is not safe for concurrent use, so exportLock guards it, and exported
	// the types its packages' walks have expanded (type_expansion.ExpandFrom), under the same lock.
	exportImporter types.Importer
	exportLock     sync.Mutex
	exported       map[types.Type]bool

	checkedLock sync.Mutex
	checked     map[string]*Package
	done        map[string]chan struct{}
}

// slots holds a place for each package checked at once: the configuration's width, or as many as the process has cores.
func (loader *loader) slots() chan struct{} {
	if loader.configuration.Width > 0 {
		return make(chan struct{}, loader.configuration.Width)
	}
	return make(chan struct{}, runtime.GOMAXPROCS(0))
}

// load type-checks what was listed. Once stopping ends it begins no other package, waits for those being checked and
// returns why it stopped.
func (loader *loader) load(stopping context.Context) (*Loaded, error) {
	var sourcePackages []*go_listing.Package
	for _, listedPackage := range loader.listed.packages {
		if loader.fromExports[listedPackage.ImportPath] || listedPackage.ImportPath == "unsafe" {
			continue
		}
		sourcePackages = append(sourcePackages, listedPackage)
		loader.done[listedPackage.ImportPath] = make(chan struct{})
	}

	// Each source package is checked once its source imports are, as many at once as there are slots. go
	// list prints a package's dependencies before it, so a package waits only on those printed earlier: an
	// import cycle, which go list reports as the package's error, cannot leave two waiting on each other.
	order := map[string]int{}
	for index, listedPackage := range loader.listed.packages {
		order[listedPackage.ImportPath] = index
	}
	slots := loader.slots()
	var group sync.WaitGroup
	for _, listedPackage := range sourcePackages {
		group.Add(1)
		go func() {
			defer group.Done()
			defer close(loader.done[listedPackage.ImportPath])
			for _, dependency := range listedPackage.Imports {
				dependency = canonical(listedPackage, dependency)
				if waiting, ok := loader.done[dependency]; ok && order[dependency] < order[listedPackage.ImportPath] {
					<-waiting
				}
			}
			slots <- struct{}{}
			if stopping.Err() != nil {
				<-slots
				return
			}
			checked, _ := loader.check(
				listedPackage,
				listedPackage.ImportPath,
				listedPackage.ImportPath,
				listedPackage.GoFiles,
				nil,
			)
			<-slots
			loader.checkedLock.Lock()
			loader.checked[listedPackage.ImportPath] = checked
			loader.checkedLock.Unlock()
		}()
	}
	group.Wait()
	if stopping.Err() != nil {
		return nil, fmt.Errorf("the load was stopped: %w", context.Cause(stopping))
	}

	loaded := &Loaded{}
	for _, listedPackage := range sourcePackages {
		checked := loader.checked[listedPackage.ImportPath]
		loaded.Source = append(loaded.Source, checked)
		if loader.roots[listedPackage.ImportPath] {
			loaded.Roots = append(loaded.Roots, checked)
		}
	}
	if loader.configuration.Tests {
		loaded.Source = append(loaded.Source, loader.testVariants(stopping, sourcePackages, slots)...)
		if stopping.Err() != nil {
			return nil, fmt.Errorf("the load was stopped: %w", context.Cause(stopping))
		}
	}
	for _, listedPackage := range loader.listed.packages {
		if loader.roots[listedPackage.ImportPath] && loader.fromExports[listedPackage.ImportPath] {
			// A named package read from export data has its types and nothing else.
			imported, importExportedError := loader.importExported(listedPackage.ImportPath)
			if importExportedError != nil {
				return nil, importExportedError
			}
			loaded.Roots = append(loaded.Roots, &Package{
				ImportPath: listedPackage.ImportPath,
				Name:       listedPackage.Name,
				FileSet:    loader.fileSet,
				Types:      imported,
			})
		}
	}
	return loaded, nil
}

func (loader *loader) importExported(path string) (*types.Package, error) {
	loader.exportLock.Lock()
	defer loader.exportLock.Unlock()
	imported, importError := loader.exportImporter.Import(path)
	if importError != nil {
		return nil, importError
	}
	// Expanded before a checker is handed it, since importers checked beside each other share its instances.
	if loader.exported == nil {
		loader.exported = map[types.Type]bool{}
	}
	type_expansion.ExpandFrom(imported, loader.exported, type_expansion.StopNever)
	return imported, nil
}

// check parses and type-checks the named files of one source package as packagePath, whose source imports
// are already checked, and returns it, named name, with the files it parsed: the package itself (its
// GoFiles, under its own path and name), or one of its test variants. overrides, when set, stands in for the
// packages it names, as a test variant does for the packages go test builds again.
func (loader *loader) check(
	listedPackage *go_listing.Package,
	packagePath, name string,
	names []string,
	overrides map[string]*types.Package,
) (*Package, []*ast.File) {
	variant := name != listedPackage.ImportPath
	checked := &Package{ImportPath: name, Name: listedPackage.Name, FileSet: loader.fileSet}
	loader.parse(listedPackage, names, !variant, checked)

	typeInformation := &types.Info{
		Types:        map[ast.Expr]types.TypeAndValue{},
		Defs:         map[*ast.Ident]types.Object{},
		Uses:         map[*ast.Ident]types.Object{},
		Implicits:    map[ast.Node]types.Object{},
		Instances:    map[*ast.Ident]types.Instance{},
		Scopes:       map[ast.Node]*types.Scope{},
		Selections:   map[*ast.SelectorExpr]*types.Selection{},
		FileVersions: map[*ast.File]string{},
	}
	configuration := &types.Config{
		Importer: importerFunction(
			func(path string) (*types.Package, error) { return loader.resolve(listedPackage, path, overrides) },
		),
		Sizes: loader.sizes,
		Error: func(typeCheckError error) { checked.Errors = append(checked.Errors, typeCheckError) },
	}
	configuration.GoVersion = loader.languageVersion(listedPackage)
	// Ignored: the error handler has every error, so Check's own return adds nothing.
	checked.Types, _ = configuration.Check(packagePath, loader.fileSet, checked.Syntax, typeInformation)
	// Expanded before an importer is handed it, since importers are checked beside each other (#v42qbm3).
	type_expansion.ExpandInstances(typeInformation.Instances, len(checked.Errors) > 0)
	parsed := checked.Syntax
	if !loader.roots[listedPackage.ImportPath] || variant {
		// A dependency's or a test variant's syntax and type information is read by no test, so it is not held.
		checked.Files, checked.Syntax = nil, nil
	} else {
		checked.TypeInformation = typeInformation
	}
	return checked, parsed
}

// defaultGoModuleVersion is the go version cmd/go gives a go.mod with no go line (gover.DefaultGoModVersion).
const defaultGoModuleVersion = "1.16"

// languageVersion is the language version listedPackage is type-checked at, as cohere's loader checks it
// (internal/go_language/load's languageVersion), so a test loading through here sees the versions production sees
// (#0dqtgdd): its module's go line; for a package in no module, the standard library's or one in `GOPATH` mode, the go
// command's own, as cmd/go compiles it at the toolchain's -lang; and for a module whose go.mod has no go line, go1.16,
// as cmd/go compiles and vets it.
func (loader *loader) languageVersion(listedPackage *go_listing.Package) string {
	switch {
	case listedPackage.Module == nil:
		return loader.goLanguage
	case listedPackage.Module.GoVersion == "":
		return "go" + defaultGoModuleVersion
	}
	return "go" + listedPackage.Module.GoVersion
}

// goLanguage is the language version a go command's `GOVERSION` names, "go1.27" for go1.27.4: the first field that
// names a version, since a development toolchain reports `devel go1.28-...` and one built with experiments adds
// ` X:...`, and empty when none does.
func goLanguage(goVersion string) string {
	for _, field := range strings.Fields(goVersion) {
		if language := version.Lang(field); language != "" {
			return language
		}
	}
	return ""
}

// testVariants type-checks each named package's tests as go test builds them, for every named package at once,
// as many at once as slots allows, and returns them in the named packages' order. Once stopping ends it begins no
// other, and what it returns is only part.
func (loader *loader) testVariants(
	stopping context.Context,
	sourcePackages []*go_listing.Package,
	slots chan struct{},
) []*Package {
	byRoot := make([][]*Package, len(sourcePackages))
	var group sync.WaitGroup
	for index, listedPackage := range sourcePackages {
		if !loader.roots[listedPackage.ImportPath] ||
			len(listedPackage.TestGoFiles)+len(listedPackage.XTestGoFiles) == 0 {
			continue
		}
		group.Add(1)
		go func() {
			defer group.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			if stopping.Err() == nil {
				byRoot[index] = loader.testVariantsOf(stopping, listedPackage)
			}
		}()
	}
	group.Wait()
	var variants []*Package
	for _, each := range byRoot {
		variants = append(variants, each...)
	}
	return variants
}

// testVariantsOf is go test's packages for one package: "p [p.test]", its files and its in-package tests;
// each package the external tests reach that imports p, again against "p [p.test]"; and "p_test [p.test]". Those
// between can be hundreds, so it looks at stopping before each, and returns what it has once that ends.
func (loader *loader) testVariantsOf(stopping context.Context, listedPackage *go_listing.Package) []*Package {
	path := listedPackage.ImportPath
	testName := " [" + path + ".test]"
	var variants []*Package
	overrides := map[string]*types.Package{}
	if len(listedPackage.TestGoFiles) > 0 {
		inPackage, parsed := loader.check(
			listedPackage,
			path,
			path+testName,
			append(append([]string{}, listedPackage.GoFiles...), listedPackage.TestGoFiles...),
			nil,
		)
		inPackage.Errors = append(
			inPackage.Errors,
			testFunctionErrors(loader.fileSet, filesNamed(loader.fileSet, parsed, listedPackage.TestGoFiles))...,
		)
		variants = append(variants, inPackage)
		overrides[path] = inPackage.Types
	}
	if len(listedPackage.XTestGoFiles) == 0 {
		return variants
	}
	if len(overrides) > 0 {
		// go test builds again every package the external tests reach that imports p, against p's test
		// variant, so the external tests see one p: the order go list printed them in is dependencies first.
		reached := map[string]bool{}
		for _, imported := range listedPackage.XTestImports {
			imported = canonical(listedPackage, imported)
			reached[imported] = true
			if listedImport := loader.listed.byPath[imported]; listedImport != nil {
				for _, dependency := range listedImport.Deps {
					reached[dependency] = true
				}
			}
		}
		for _, between := range loader.listed.packages {
			if stopping.Err() != nil {
				return variants
			}
			if between.ImportPath == path ||
				!reached[between.ImportPath] ||
				loader.fromExports[between.ImportPath] ||
				!slices.Contains(between.Deps, path) {
				continue
			}
			rebuilt, _ := loader.check(
				between,
				between.ImportPath,
				between.ImportPath+testName,
				between.GoFiles,
				overrides,
			)
			variants = append(variants, rebuilt)
			overrides[between.ImportPath] = rebuilt.Types
		}
	}
	if overrides[path] == nil {
		overrides = nil
	}
	external, parsed := loader.check(
		listedPackage,
		path+"_test",
		path+"_test"+testName,
		listedPackage.XTestGoFiles,
		overrides,
	)
	external.Errors = append(external.Errors, testFunctionErrors(loader.fileSet, parsed)...)
	return append(variants, external)
}

// parse reads the named files of one package into read, each from the overlay when it names it, with what
// the parser reported, and with what go list reported when withListErrors, as the package's errors.
//
// Mutates: read gains the files, their syntax and their errors, as the package being loaded
func (loader *loader) parse(listedPackage *go_listing.Package, names []string, withListErrors bool, read *Package) {
	if withListErrors && listedPackage.Error != nil {
		read.Errors = append(read.Errors, errors.New(listedPackage.Error.Message))
	}
	if withListErrors {
		for _, dependencyError := range listedPackage.DepsErrors {
			read.Errors = append(read.Errors, errors.New(dependencyError.Message))
		}
	}
	for _, name := range names {
		path := filepath.Join(listedPackage.Directory, name)
		mode := parser.AllErrors | parser.ParseComments
		var file *ast.File
		var parseFileError error
		// The parser reads the file itself when handed a nil source, and a nil []byte is no nil source: it would
		// parse as an empty file. So the overlay's contents go in only when the overlay names the file.
		if replacement, ok := loader.configuration.Overlay[path]; ok {
			file, parseFileError = parser.ParseFile(loader.fileSet, path, replacement, mode)
		} else {
			file, parseFileError = parser.ParseFile(loader.fileSet, path, nil, mode)
		}
		if parseFileError != nil {
			read.Errors = append(read.Errors, parseFileError)
		}
		if file != nil {
			read.Files = append(read.Files, path)
			read.Syntax = append(read.Syntax, file)
		}
	}
}

// resolve is one source package's import of path: an override, a source package as checked, or export data.
func (loader *loader) resolve(
	importer *go_listing.Package,
	path string,
	overrides map[string]*types.Package,
) (*types.Package, error) {
	if path == "unsafe" {
		return types.Unsafe, nil
	}
	canonicalPath := canonical(importer, path)
	if overridden := overrides[canonicalPath]; overridden != nil {
		return overridden, nil
	}
	if loader.fromExports[canonicalPath] {
		return loader.importExported(canonicalPath)
	}
	loader.checkedLock.Lock()
	checked := loader.checked[canonicalPath]
	loader.checkedLock.Unlock()
	if checked == nil || checked.Types == nil {
		return nil, fmt.Errorf("%s imports %s, which this load did not type-check", importer.ImportPath, canonicalPath)
	}
	return checked.Types, nil
}
