package guard

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/go_types"
	"github.com/system-inc/cohere/internal/testing/guard_overlay"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/test_log"
)

// lintTree is a tree of rule packages the guards load and scan: pattern names its packages from the module root, and
// rulesDirectory, a fragment of an absolute path, the directory below which every non-test file is a rule's.
type lintTree struct {
	pattern        string
	rulesDirectory string
}

// rulesTree is cohere's own: the rules, the rule interface, and every shelf a rule calls. The guards judge it.
var rulesTree = lintTree{
	pattern:        "./internal/typescript_language/...",
	rulesDirectory: "/internal/typescript_language/rules/",
}

// overlayFixtureTree is testdata/guard_overlay, a few rules beside the rule interface, which the probes that prove a
// guard reads its overlay plant into. Each probe is a load of its own, and a load of this costs a fraction of one of
// rulesTree (#3tz0apw). It imports nothing the rules do not, so lintTypes serves it, and a load that reached past
// lintTypes would refuse rather than read a package from source.
var overlayFixtureTree = lintTree{
	pattern:        "./internal/testing/guard/testdata/guard_overlay",
	rulesDirectory: "/internal/testing/guard/testdata/guard_overlay/",
}

// lintTypes is the export data of every package outside cohere that ./internal/typescript_language/... imports: the
// standard library, the TypeScript checker and its shims, the modules they need. The guards read cohere's own
// packages from source, overlay and all, and those from this product, which the first guard that asks builds
// in this process's own temporary directory, and TestMain removes once the tests have run (#aceh84x).
var lintTypes = go_types.Product{
	Name:      "lint",
	Directory: "../../..",
	Patterns:  []string{rulesTree.pattern},
}

// TestMain keeps the machine's Go configuration from every go command the tests start, the lint types product's build
// and every load's go list among them: a Go cache of the process's own with no cache program, no `GOFLAGS` and no go
// env file (own_go_cache). First it refuses a run whose `GOFLAGS` names an overlay guard_overlay.Variable doesn't,
// since the seal drops it and the guards would check the working tree while the run said the overlay. And it removes
// the lint types product once the tests have run, since a plain `go test` has a temporary directory that outlives the
// process.
func TestMain(suite *testing.M) {
	if overlay := overlayNamedOnlyInGoFlags(os.Getenv("GOFLAGS"), os.Getenv(guard_overlay.Variable)); overlay != "" {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintf(os.Stderr, "GOFLAGS names the overlay %s, which the guards never read; run them through "+
			"`steward test -overlay %s`, which names it in %s\n", overlay, overlay, guard_overlay.Variable)
		os.Exit(2)
	}
	goCacheError := own_go_cache.Seal()
	if goCacheError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, goCacheError)
		os.Exit(2)
	}
	code := test_log.End(suite.Run(), os.Stderr)
	fixtureCopiesError := fixture_copy.Remove()
	if fixtureCopiesError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, fixtureCopiesError)
		os.Exit(2)
	}
	if removeProductsError := go_types.RemoveProducts(); removeProductsError != nil {
		// Ignored: the exit code below says the run failed whether or not this line reaches standard error.
		fmt.Fprintln(os.Stderr, removeProductsError)
		code = max(code, 1)
	}

	os.Exit(code)
}

// lintExports is lintTypes found once per test binary.
var lintExports = sync.OnceValues(lintTypes.Find)

var lintLoads = struct {
	sync.Mutex
	byTreeAndOverlay map[string]*lintLoad
}{byTreeAndOverlay: map[string]*lintLoad{}}

// lintPackages is tree's packages less the host packages, loaded with their syntax and types, read with overlay in
// place of the files it names: cohere's own packages from source, and every other from lintTypes. The creating-getter
// and TypeReach guards all read rulesTree, and each loaded it for itself: six loads of the whole lint tree from
// source, about 21s of CPU in a package run, where few distinct inputs ever occur (#nxgt2ca). So each distinct tree
// and overlay is loaded once per test binary and shared. The guards only read what they are handed.
//
// The packages it returns are the named roots, each with its syntax and type information, so the scans see
// the same calls they saw when every dependency was type-checked from source too: a dependency's types are
// the same read either way, and no scan reads a dependency's syntax.
func lintPackages(test *testing.T, tree lintTree, overlay map[string][]byte) []*go_types.Package {
	test.Helper()

	key := tree.pattern + "\x00" + overlayKey(overlay)
	lintLoads.Lock()
	load := lintLoads.byTreeAndOverlay[key]
	if load == nil {
		load = &lintLoad{}
		lintLoads.byTreeAndOverlay[key] = load
	}
	lintLoads.Unlock()

	load.once.Do(func() { load.packages, load.failure = loadLintPackages(tree, overlay) })
	if load.failure != "" {
		test.Fatal(load.failure)
	}
	return load.packages
}

// requireEveryRulePackage fails unless loaded, the packages a guard is about to scan, hold every directory below
// rulesTree's rules that holds a non-test Go file, as a walk of the working tree finds them. A guard over the rules is
// handed its packages by an argument, which could as well be overlayFixtureTree's: then it would scan a few clean
// fixture rules and pass, a green over the real rules that never read them. So each guard that judges the rules
// checks the packages it scans against the tree itself before it scans them (#3tz0apw).
func requireEveryRulePackage(test *testing.T, loaded []*go_types.Package) {
	test.Helper()
	module, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	rules := filepath.Join(module, filepath.FromSlash(strings.Trim(rulesTree.rulesDirectory, "/")))
	wanted := map[string]bool{}
	walkError := filepath.WalkDir(rules, func(path string, entry os.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.IsDir() && (entry.Name() == "testdata" || strings.HasPrefix(entry.Name(), ".")) {
			return filepath.SkipDir
		}
		if !entry.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			wanted[filepath.Dir(path)] = true
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	if len(wanted) == 0 {
		test.Fatalf("no rule package found below %s, so no scan of the rules could be checked", rules)
	}
	for _, loadedPackage := range loaded {
		for _, file := range loadedPackage.Syntax {
			delete(wanted, filepath.Dir(loadedPackage.FileSet.Position(file.Pos()).Filename))
		}
	}
	if len(wanted) > 0 {
		missing := make([]string, 0, len(wanted))
		for directory := range wanted {
			missing = append(missing, directory)
		}
		sort.Strings(missing)
		test.Fatalf("the packages handed to this guard leave out %d of the rule packages, so it would judge rules it "+
			"never read, %s among them; hand it rulesTree's packages", len(missing), missing[0])
	}
}

type lintLoad struct {
	once     sync.Once
	packages []*go_types.Package

	// failure, when set, is what every caller fails with: one test cannot fail another, so the load
	// records it and each caller reports it.
	failure string
}

// overlayKey names an overlay by its paths and their contents.
func overlayKey(overlay map[string][]byte) string {
	paths := make([]string, 0, len(overlay))
	for path := range overlay {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	hash := sha256.New()
	for _, path := range paths {
		fmt.Fprintf(hash, "%d:%s:%d:", len(path), path, len(overlay[path]))
		hash.Write(overlay[path])
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}

func loadLintPackages(tree lintTree, overlay map[string][]byte) ([]*go_types.Package, string) {
	root, absolutePathError := filepath.Abs("../../..")
	if absolutePathError != nil {
		return nil, absolutePathError.Error()
	}
	exports, lintExportsError := lintExports()
	if lintExportsError != nil {
		return nil, lintExportsError.Error()
	}
	loaded, loadError := go_types.Load(
		go_types.Configuration{Directory: root, Overlay: overlay, Exports: exports},
		tree.pattern,
	)
	if loadError != nil {
		return nil, fmt.Sprintf("loading the rule packages: %v", loadError)
	}
	// Every package read from source, a dependency of the rule packages too: one that does not type-check
	// would hand the scans a partial tree.
	for _, sourcePackage := range loaded.Source {
		if len(sourcePackage.Errors) > 0 {
			return nil, fmt.Sprintf("loading %s: %v", sourcePackage.ImportPath, sourcePackage.Errors[0])
		}
	}
	var rulesSide []*go_types.Package
	for _, rootPackage := range loaded.Roots {
		if !isHostPackage(rootPackage.ImportPath) {
			rulesSide = append(rulesSide, rootPackage)
		}
	}
	return rulesSide, ""
}

// hostPackages are the shelf's packages that host the rules rather than run beside them or under them: the
// program, which builds the tree and calls the rules after, the rename and unused-export verbs built on it, and the
// shim generator. No rule imports one, so the guards here, which hold the rules and every shelf a rule calls, pass
// them by, as they did when the rules' half of the shelf was internal/lint.
var hostPackages = []string{"program", "rename", "unused_exports", "tools/generate_shims"}

// isHostPackage reports whether importPath, a package or a test variant of one (`p [p.test]`, `p_test [p.test]`), is
// one of hostPackages or under one.
func isHostPackage(importPath string) bool {
	packagePath, _, _ := strings.Cut(importPath, " ")
	packagePath = strings.TrimSuffix(packagePath, "_test")
	for _, host := range hostPackages {
		hostPath := "github.com/system-inc/cohere/internal/typescript_language/" + host
		if packagePath == hostPath || strings.HasPrefix(packagePath, hostPath+"/") {
			return true
		}
	}
	return false
}
