package go_types

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/system-inc/cohere/modules/go_listing"
)

// A Product is the export data of every package a set of tests reads that is outside the module it
// inspects: the standard library, the TypeScript checker and its shims, the modules they need. Export data
// comes only from compiling, so a test process builds each product once, the first time a test asks for it,
// and every other test of the process reads that build.
//
// It lives in a directory of the process's own under os.TempDir, named by its key, and RemoveProducts
// removes it once the tests have run (#aceh84x). So a test reads nothing a machine or another process left
// behind: no user cache directory, no build cache shared between runs, and no environment variable naming one.
//
// The key is a hash of what changes the export data and nothing else (#t37sw0f): the Go release, the target
// platform, `GOEXPERIMENT`, and for each package its import path and the files go list selects for it, by name
// for a standard package (the release fixes their contents), by module version for a module from the module
// cache (go.sum fixes theirs), and by repository-relative path and content for a package in the repository,
// with its module's go.mod. Never the -p a machine computes, nor any absolute path, nor which go.work file
// pointed at the tree, so a tree keys the same on every machine that has it. Build tags, CGO_ENABLED and a
// GOAMD64 level change export data only by changing which files go list selects, and those files are keyed.
type Product struct {
	// Name names it in its description and every message.
	Name string

	// Directory is where go list runs: the root of the module the tests inspect.
	Directory string

	// Patterns are the packages its readers load. The product holds every package outside the module that
	// they import, directly or not.
	Patterns []string

	// Environment is added to every go command's environment.
	Environment []string
}

// productState is everything Find computes before it builds: the listing and what the product keyed.
type productState struct {
	key, description string
	listed           *listing
	exported         map[string]bool
}

func (product Product) state() (*productState, error) {
	root, sourceModule, moduleAtError := moduleAt(product.Directory)
	if moduleAtError != nil {
		return nil, moduleAtError
	}
	listed, listError := list(context.Background(), product.Directory, product.Environment, product.Patterns)
	if listError != nil {
		return nil, listError
	}
	for _, listedPackage := range listed.packages {
		if listedPackage.Error != nil {
			return nil, fmt.Errorf(
				"listing the %s product's packages: %s: %s",
				product.Name,
				listedPackage.ImportPath,
				listedPackage.Error.Message,
			)
		}
	}
	environment, goEnvironmentValuesError := goEnvironmentValues(context.Background(), product.Directory,
		product.Environment)
	if goEnvironmentValuesError != nil {
		return nil, goEnvironmentValuesError
	}
	exported := exportSet(listed, sourceModule)
	key, description, productKeyError := productKey(product, root, environment, listed, exported)
	if productKeyError != nil {
		return nil, productKeyError
	}
	return &productState{key: key, description: description, listed: listed, exported: exported}, nil
}

// productKey is the product's key and its description, one line per keyed fact, from a listing: a pure
// function of what go list and go env said, and of the repository's files, so the same tree keys the same
// wherever it sits.
func productKey(
	product Product,
	root string,
	environment map[string]string,
	listed *listing,
	exported map[string]bool,
) (string, string, error) {
	hash := sha256.New()
	field := func(writer io.Writer, kind, value string) {
		// Ignored: every writer handed here is a sha256 hash, whose Write never returns an error.
		fmt.Fprintf(writer, "%s %d\n%s\n", kind, len(value), value)
	}
	lines := []string{
		"name go types " + product.Name,
		"patterns " + strings.Join(product.Patterns, " "),
		fmt.Sprintf(
			"go %s %s/%s GOEXPERIMENT=%s",
			environment["GOVERSION"],
			environment["GOOS"],
			environment["GOARCH"],
			environment["GOEXPERIMENT"],
		),
	}
	field(hash, "name", product.Name)
	field(hash, "go", environment["GOVERSION"])
	field(hash, "target", environment["GOOS"]+"/"+environment["GOARCH"])
	field(hash, "experiment", environment["GOEXPERIMENT"])

	paths := make([]string, 0, len(exported))
	for path := range exported {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	relative := func(path string) (string, error) {
		within, relativePathError := filepath.Rel(root, path)
		if relativePathError != nil ||
			within == ".." ||
			strings.HasPrefix(within, ".."+string(filepath.Separator)) ||
			filepath.IsAbs(within) {
			return "", fmt.Errorf(
				"%s is outside the repository at %s, so nothing can key it the same on another machine",
				path,
				root,
			)
		}
		return filepath.ToSlash(within), nil
	}
	contentHash := func(path string) (string, error) {
		content, readError := os.ReadFile(path)
		if readError != nil {
			return "", readError
		}
		sum := sha256.Sum256(content)
		return hex.EncodeToString(sum[:]), nil
	}
	for _, path := range paths {
		listedPackage := listed.byPath[path]
		packageHash := sha256.New()
		field(packageHash, "package", path)
		field(
			packageHash,
			"files",
			strings.Join(append(append([]string{}, listedPackage.GoFiles...), listedPackage.CgoFiles...), " "),
		)
		origin := "standard"
		if !listedPackage.Standard && path != "unsafe" {
			module := listedPackage.Module
			if module == nil {
				return "", "", fmt.Errorf(
					"%s is in no module and not in the standard library, so it cannot be keyed",
					path,
				)
			}
			modulePath, version, directory := module.Path, module.Version, module.Directory
			if module.Replace != nil {
				modulePath, version = module.Replace.Path, module.Replace.Version
				if module.Replace.Directory != "" {
					directory = module.Replace.Directory
				}
			}
			if version != "" {
				origin = module.Path + " " + modulePath + "@" + version
				field(packageHash, "module", origin)
			} else {
				moduleDirectory, relativeError := relative(directory)
				if relativeError != nil {
					return "", "", fmt.Errorf("%s: %w", path, relativeError)
				}
				origin = module.Path + " " + moduleDirectory
				field(packageHash, "module", origin)
				goMod := filepath.Join(directory, "go.mod")
				sum, contentHashError := contentHash(goMod)
				if contentHashError != nil {
					return "", "", contentHashError
				}
				field(packageHash, "go.mod", sum)
				for _, name := range append(append([]string{}, listedPackage.GoFiles...), listedPackage.CgoFiles...) {
					file := filepath.Join(listedPackage.Directory, name)
					within, relativeError := relative(file)
					if relativeError != nil {
						return "", "", fmt.Errorf("%s: %w", path, relativeError)
					}
					sum, contentHashError := contentHash(file)
					if contentHashError != nil {
						return "", "", contentHashError
					}
					field(packageHash, "file", within+" "+sum)
				}
			}
		}
		packageSum := hex.EncodeToString(packageHash.Sum(nil))
		field(hash, "package", packageSum)
		lines = append(lines, fmt.Sprintf("package %s %s %s", path, origin, packageSum[:12]))
	}
	return hex.EncodeToString(hash.Sum(nil)), strings.Join(lines, "\n") + "\n", nil
}

// products is this process's products: the directory they are built in, made the first time one is built, and each
// product's build by key, so tests that ask for one at once build it once.
var products = struct {
	sync.Mutex
	directory string
	byKey     map[string]*builtProduct
}{byKey: map[string]*builtProduct{}}

// builtProduct is one product's build in this process. A build that failed fails every test that asks, with the same
// error: one test cannot fail another, so the build records it and each caller reports it.
type builtProduct struct {
	once       sync.Once
	exports    *Exports
	buildError error
}

// productsDirectory is the directory this process builds its products in, made the first time it is asked for.
func productsDirectory() (string, error) {
	products.Lock()
	defer products.Unlock()
	if products.directory == "" {
		directory, makeProductsDirectoryError := makeProductsDirectory()
		if makeProductsDirectoryError != nil {
			return "", makeProductsDirectoryError
		}
		products.directory = directory
	}
	return products.directory, nil
}

// makeProductsDirectory makes a directory of this process's own under os.TempDir, which a test runner hands each run
// fresh. It reads no other environment: never the user cache directory, nor adamic's build cache, nor a variable
// naming either, since what another process or the machine put there is not this test's to read (#aceh84x).
func makeProductsDirectory() (string, error) {
	return os.MkdirTemp(os.TempDir(), "cohere-go-types-products-")
}

// RemoveProducts removes the directory this process built its products in, and everything in it. A TestMain of a
// package whose tests read a product calls it once they have run, since a plain `go test` on a developer's machine
// has a temporary directory that outlives the process, and a product is large. A process that built none removes
// nothing.
func RemoveProducts() error {
	products.Lock()
	defer products.Unlock()
	if products.directory == "" {
		return nil
	}
	removeError := os.RemoveAll(products.directory)
	products.directory, products.byKey = "", map[string]*builtProduct{}
	return removeError
}

// Find returns the product, built the first time this process asks for it: the first test that asks pays the
// build, and every other test of the process, at once or later, reads that one.
func (product Product) Find() (*Exports, error) {
	state, stateError := product.state()
	if stateError != nil {
		return nil, stateError
	}
	products.Lock()
	built := products.byKey[state.key]
	if built == nil {
		built = &builtProduct{}
		products.byKey[state.key] = built
	}
	products.Unlock()
	built.once.Do(func() { built.exports, built.buildError = product.build(state) })
	return built.exports, built.buildError
}

// build compiles the product into a directory named by its key in this process's products directory. A build that
// fails says what it keyed, the description's first lines, so a failure on another Go release or platform says so.
func (product Product) build(state *productState) (*Exports, error) {
	directory, productsDirectoryError := productsDirectory()
	if productsDirectoryError != nil {
		return nil, productsDirectoryError
	}
	files, compileError := product.compile(state, filepath.Join(directory, state.key))
	if compileError != nil {
		lines := strings.SplitAfterN(state.description, "\n", 4)
		return nil, fmt.Errorf(
			"%w\nThe %s product %s keyed:\n%s",
			compileError,
			product.Name,
			state.key[:12],
			strings.Join(lines[:min(3, len(lines))], ""),
		)
	}
	return &Exports{name: product.Name, key: state.key, patterns: product.Patterns, files: files}, nil
}

// compile has go list compile the export data of every package the product holds, and copies each file
// into directory, returning each package's import path to the file it holds. It is the only thing here that
// compiles.
func (product Product) compile(state *productState, directory string) (map[string]string, error) {
	// The packages the source packages import from outside, and any named package outside: with -deps they
	// reach every package the product holds and none of the source module's, so nothing of it is compiled.
	frontier := map[string]bool{}
	for _, listedPackage := range state.listed.packages {
		if state.exported[listedPackage.ImportPath] {
			if !listedPackage.DepOnly {
				frontier[listedPackage.ImportPath] = true
			}
			continue
		}
		for _, imported := range listedPackage.Imports {
			if imported = canonical(listedPackage, imported); state.exported[imported] {
				frontier[imported] = true
			}
		}
	}
	patterns := make([]string, 0, len(frontier))
	for path := range frontier {
		patterns = append(patterns, path)
	}
	sort.Strings(patterns)
	// -trimpath, so the export data's positions name no checkout path and the product's bytes are the same
	// from any checkout.
	output, goCommandError := goCommand(
		context.Background(),
		product.Directory,
		product.Environment,
		append([]string{"list", "-export", "-trimpath", "-deps", "-json=ImportPath,Export,Error"}, patterns...)...,
	)
	if goCommandError != nil {
		return nil, fmt.Errorf("building the %s product: %w", product.Name, goCommandError)
	}
	compiled, decodeError := go_listing.Decode(output)
	if decodeError != nil {
		return nil, decodeError
	}
	exportFiles := map[string]string{}
	for _, listed := range compiled {
		if listed.Error != nil {
			return nil, fmt.Errorf(
				"building the %s product: %s: %s",
				product.Name,
				listed.ImportPath,
				listed.Error.Message,
			)
		}
		if !state.exported[listed.ImportPath] {
			return nil, fmt.Errorf(
				"building the %s product, go list reached %s, which the key does not cover",
				product.Name,
				listed.ImportPath,
			)
		}
		exportFiles[listed.ImportPath] = listed.Export
	}
	paths := make([]string, 0, len(state.exported))
	for path := range state.exported {
		if path != "unsafe" {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	files := map[string]string{}
	if createDirectoryError := os.MkdirAll(directory, 0o755); createDirectoryError != nil {
		return nil, createDirectoryError
	}
	for index, path := range paths {
		if exportFiles[path] == "" {
			return nil, fmt.Errorf(
				"building the %s product, go list compiled no export data for %s",
				product.Name,
				path,
			)
		}
		content, readError := os.ReadFile(exportFiles[path])
		if readError != nil {
			return nil, readError
		}
		var exportDataOnlyError error
		if content, exportDataOnlyError = exportDataOnly(content); exportDataOnlyError != nil {
			return nil, fmt.Errorf(
				"building the %s product, %s's export file %s: %w",
				product.Name,
				path,
				exportFiles[path],
				exportDataOnlyError,
			)
		}
		file := filepath.Join(directory, fmt.Sprintf("%04d.a", index))
		if writeError := os.WriteFile(file, content, 0o644); writeError != nil {
			return nil, writeError
		}
		files[path] = file
	}
	return files, nil
}

// exportDataOnly is a compiled package's archive cut to its export data: the archive's `__.PKGDEF` member,
// which is all go/importer reads. The object code beside it is the archive's bulk (215 MB of the checker's
// 216 MB, measured Oct 10) and no type checker reads it.
func exportDataOnly(archive []byte) ([]byte, error) {
	const magic = "!<arch>\n"
	const headerSize = 60
	if !bytes.HasPrefix(archive, []byte(magic)) {
		return nil, errors.New("it is not an archive")
	}
	offset := len(magic)
	for offset+headerSize <= len(archive) {
		header := archive[offset : offset+headerSize]
		var size int
		if _, scanError := fmt.Sscan(
			string(bytes.TrimSpace(header[48:58])),
			&size,
		); scanError != nil || size < 0 || offset+headerSize+size > len(archive) {
			return nil, fmt.Errorf("its member at %d has a malformed size", offset)
		}
		if string(bytes.TrimSpace(header[:16])) == "__.PKGDEF" {
			member := archive[offset : offset+headerSize+size]
			cut := append(append([]byte(magic), member...), make([]byte, size&1)...)
			if size&1 == 1 {
				cut[len(cut)-1] = '\n'
			}
			return cut, nil
		}
		offset += headerSize + size + size&1
	}
	return nil, errors.New("it holds no __.PKGDEF member")
}
