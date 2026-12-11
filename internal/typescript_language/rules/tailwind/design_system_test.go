package tailwind

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	tailwindcollapse "github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/collapse"
)

// The suite that makes "built once per run" a fact rather than a comment.
//
// Every helper here is prefixed `designSystem` on purpose. Several agents work in this tree at once
// and two of them independently defining `describeCandidate` blocked the whole package's tests for
// a while tonight, so a helper whose name does not say which component owns it is a collision
// waiting to happen.

const designSystemTestConfiguration = `{
    "compilerOptions": {
        "target": "ES2022",
        "module": "esnext",
        "moduleResolution": "bundler",
        "jsx": "react-jsx",
        "strict": true,
        "noEmit": true
    },
    "include": ["./**/*.ts", "./**/*.tsx"]
}`

// designSystemStylesheet is a miniature `@import` graph exercising every directive the collector
// handles: a nested import, an `@theme` with a prefix-free block, an `@utility` of each arity, a
// `@custom-variant` that reuses a framework name and one that does not, and a `@config` that must
// be reported rather than swallowed.
const designSystemStylesheet = `@import "tailwindcss";
@import "./tokens.css";
@config "./Tailwind.ts";

@custom-variant dark (&:where(.dark *));
@custom-variant pointer-coarse (@media (pointer: coarse));

@utility scrollbar-none {
    scrollbar-width: none;
}

@utility fade-in-* {
    --enter-opacity: --value(--percentage-*, integer);
}
`

const designSystemTokensStylesheet = `@theme {
    --color-brand: oklch(0.7 0.2 250);
    --color-brand-muted: oklch(0.5 0.1 250);
    --percentage-0: 0;
    --spacing-gutter: 1.25rem;
}
`

// designSystemFrameworkStylesheet stands in for the installed `tailwindcss` package's index.css.
//
// Small on purpose. This suite is about when the design system is built, not about what the
// framework's own theme resolves to, and that question already has 22,521 Tailwind-compared answers
// in `internal/tailwind`. A test that pulled in the real framework stylesheet here would be slower
// and would fail for reasons belonging to another component.
//
// The `@layer theme { @theme default { ... } }` nesting is not decoration. It is exactly how the
// framework writes its own index.css, and a collector that handled only a top-level `@theme` would
// drop the entire framework theme on every real repository while passing a fixture that wrote the
// block flat. That defect escaped an earlier version of this constant, which is why the nesting is
// here and why this paragraph is.
const designSystemFrameworkStylesheet = `@layer theme {
    @theme default {
        --color-red-500: oklch(0.637 0.237 25.331);
        --spacing: 0.25rem;
    }
}
`

// designSystemProject writes a project on disk and returns its root.
//
// A real directory rather than an in-memory host, because the whole component under test reaches
// the filesystem: entry-point discovery, package-root discovery and the `@import` walk are three of
// the four things that can go wrong, and none of them is reachable through a fake.
func designSystemProject(test *testing.T, sourceFileCount int) string {
	test.Helper()

	root := test.TempDir()
	write := func(relativePath, contents string) {
		full := filepath.Join(root, relativePath)
		if createDirectoryError := os.MkdirAll(filepath.Dir(full), 0o755); createDirectoryError != nil {
			test.Fatalf("creating %s: %v", filepath.Dir(full), createDirectoryError)
		}
		if writeError := os.WriteFile(full, []byte(contents), 0o644); writeError != nil {
			test.Fatalf("writing %s: %v", full, writeError)
		}
	}

	write("tsconfig.json", designSystemTestConfiguration)
	write(filepath.Join("app", "_theme", "styles", "theme.css"), designSystemStylesheet)
	write(filepath.Join("app", "_theme", "styles", "tokens.css"), designSystemTokensStylesheet)
	write(filepath.Join("node_modules", "tailwindcss", "index.css"), designSystemFrameworkStylesheet)

	// Enough files that a per-file rebuild would be unmistakable in the counter rather than a
	// coincidence, and enough that the walk actually uses more than one worker.
	for index := range sourceFileCount {
		write(
			filepath.Join(
				"app",
				"components",
				"Component"+string(rune('A'+index%26))+string(rune('0'+index/26))+".tsx",
			),
			"export function Component() {\n    return <div className=\"flex items-center\" />;\n}\n",
		)
	}

	return root
}

// designSystemProbeRule is a rule that asks for the design system on every file it sees.
//
// It reports nothing and records what it saw. Reporting would make this test depend on a rule's
// findings, which is a different question owned by a different task; what is under test is how many
// times the build ran and whether every file got the same value.
type designSystemProbe struct {
	mutex   sync.Mutex
	results []DesignSystemResult
	files   int
}

// designSystemProgram is a program as a rule calling DesignSystemForProgram sees it, declaring what the
// design system reads.
func designSystemProgram(program *compiler.Program) rule.Program {
	return rule.ViewProgram(
		program,
		nil,
		rule.Traits{
			Name:         "test/design-system",
			ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDesignSystem,
		},
	)
}

func (probe *designSystemProbe) rule() rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name: "tailwind-design-system-probe",
		// What DesignSystemForProgram reads. ctx.Program refuses anything undeclared.
		ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDesignSystem,
		Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
			result := DesignSystemForProgram(ruleContext.Program)
			probe.mutex.Lock()
			probe.results = append(probe.results, result)
			probe.files++
			probe.mutex.Unlock()
			return nil
		},
	}
}

// designSystemWalk builds a program over a project and walks every file in it with one rule.
//
// The real `program.Graph.Walk` rather than a hand-rolled traversal, because the property under
// test is a concurrency property: the walk runs up to 16 goroutines striding over files, and a
// single-threaded harness would pass against a cache with no mutex at all.
func designSystemWalk(test *testing.T, root string, subject rule.Rule[rule.NoOptions]) *program.Graph {
	test.Helper()

	graph, buildError := program.Build(program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: root})
	if buildError != nil {
		test.Fatalf("building the program: %v", buildError)
	}

	files := graph.ProjectFiles()
	if len(files) == 0 {
		test.Fatal("the program holds no project files, so the walk would prove nothing")
	}

	_, walkError := graph.Walk(context.Background(), files, rule_testing.EntriesOf(test, subject))
	if walkError != nil {
		test.Fatalf("walking: %v", walkError)
	}
	return graph
}

// TestDesignSystemIsBuiltOncePerProgram is the assertion this whole component exists to make.
//
// A sibling rule in this tree measured 2,329ms of setup against 0.54ms of listening across 1,862
// files because its scan was redone per file, while its own comment claimed it happened once. That
// failure has no symptom other than time: every finding is correct, every test passes, and the run
// is twenty-five times slower. So the claim is a counter here rather than a sentence.
// Not parallel: it resets the package designSystemCache and asserts the process-wide
// tailwindcollapse.BuildsSoFar moved by exactly one, so a parallel test building a design system or walking
// another program (which evicts the cache's one slot) would add builds and hand later files a different
// pointer.
func TestDesignSystemIsBuiltOncePerProgram(test *testing.T) {
	resetDesignSystemCacheForTest()

	root := designSystemProject(test, 40)
	probe := &designSystemProbe{}

	before := tailwindcollapse.BuildsSoFar()
	graph := designSystemWalk(test, root, probe.rule())
	built := tailwindcollapse.BuildsSoFar() - before

	if probe.files < 40 {
		test.Fatalf("the probe saw %d files; fewer than the 40 written means a per-file rebuild "+
			"could hide inside the count", probe.files)
	}
	if built != 1 {
		test.Fatalf("the design system was built %d times across %d files; it must be built exactly "+
			"once per run. At the measured 0.68ms per build that is %v of pure waste on this tree "+
			"alone, and nothing else would fail",
			built, probe.files, time.Duration(built-1)*680*time.Microsecond)
	}

	// Same value on every file, not merely the same count. A cache that built once and then handed
	// out copies would pass the count and still break the immutability the parallel walk depends on.
	first := probe.results[0]
	if first.Error != nil {
		test.Fatalf("the fixture project should produce a design system and produced: %v", first.Error)
	}
	for index, result := range probe.results {
		if result.System != first.System {
			test.Fatalf("file %d received a different design system pointer than file 0; the cache is "+
				"handing out per-file values", index)
		}
		// The descriptor table rides the same cache entry, so it gets the same assertion. The
		// counter cannot cover it (it counts design system builds), and a table rebuilt per file
		// would be invisible to every check above while costing 959µs a file, which is more than the
		// design system build it sits behind.
		if result.Table != first.Table {
			test.Fatalf("file %d received a different descriptor table pointer than file 0; the table "+
				"is being rebuilt per file", index)
		}
	}
	if first.System.BuildCount == 0 {
		test.Fatal("BuildCount is zero, so the counter is not being set and every assertion above is vacuous")
	}
	if first.Table == nil {
		test.Fatal("the result carries no descriptor table, so a rule computing a sort key has nothing to look up in")
	}

	_ = graph
}

// TestDesignSystemCacheKeyIsTheProgram is the mutation the task asked for, run as a test.
//
// The precedent this file copies records the original bug: a module-level memo with no key, which
// is correct for a process that lints once and exits and wrong for anything that lints twice,
// because the second tree reads the first's data. Here that is executed rather than described. Two
// programs over two different projects are walked in sequence, and the second must see its own
// design system.
//
// Mutating the key to nothing (deleting the `designSystemCache.program == ctx.Program` comparison
// so any cached result is returned) makes this test fail on the entry-point assertion below, which
// is what makes the key load-bearing rather than decorative.
// Not parallel: it resets the package designSystemCache, the one slot every Tailwind rule's design system
// is cached in, and then asserts on what that slot holds, so it walks its two programs in turn with no
// other test's program taking the slot between them.
func TestDesignSystemCacheKeyIsTheProgram(test *testing.T) {
	resetDesignSystemCacheForTest()

	firstRoot := designSystemProject(test, 2)
	secondRoot := designSystemProject(test, 2)

	firstProbe := &designSystemProbe{}
	designSystemWalk(test, firstRoot, firstProbe.rule())

	secondProbe := &designSystemProbe{}
	designSystemWalk(test, secondRoot, secondProbe.rule())

	if len(firstProbe.results) == 0 || len(secondProbe.results) == 0 {
		test.Fatal("one of the two walks produced no results, so nothing is being compared")
	}

	firstEntry := firstProbe.results[0].EntryPoint
	secondEntry := secondProbe.results[0].EntryPoint
	if firstEntry == "" || secondEntry == "" {
		test.Fatalf("both walks must find an entry point; got %q and %q", firstEntry, secondEntry)
	}
	if firstEntry == secondEntry {
		test.Fatalf("both programs resolved the same entry point %q, so the second tree is reading the "+
			"first's data. This is the exact bug the program-pointer key exists to prevent",
			firstEntry)
	}
	if !strings.HasPrefix(firstEntry, firstRoot) {
		test.Fatalf("the first program's entry point %q is not inside its own project %q", firstEntry, firstRoot)
	}
	if !strings.HasPrefix(secondEntry, secondRoot) {
		test.Fatalf("the second program's entry point %q is not inside its own project %q", secondEntry, secondRoot)
	}
}

// TestDesignSystemBuildsAgainForASecondProgram is the other half of the key.
//
// The test above proves a second program does not read the first's data. This proves it actually
// gets one of its own, which a cache that returned an error on every miss would also pass the first
// test while failing every rule.
// Not parallel: it resets the package designSystemCache and asserts the process-wide
// tailwindcollapse.BuildsSoFar moved by exactly two, which any parallel test building a design system would
// inflate.
func TestDesignSystemBuildsAgainForASecondProgram(test *testing.T) {
	resetDesignSystemCacheForTest()

	before := tailwindcollapse.BuildsSoFar()

	firstProbe := &designSystemProbe{}
	designSystemWalk(test, designSystemProject(test, 2), firstProbe.rule())

	secondProbe := &designSystemProbe{}
	designSystemWalk(test, designSystemProject(test, 2), secondProbe.rule())

	if built := tailwindcollapse.BuildsSoFar() - before; built != 2 {
		test.Fatalf("two programs should produce exactly two builds, got %d", built)
	}
	if firstProbe.results[0].System == secondProbe.results[0].System {
		test.Fatal("the two programs share one design system pointer, so the second never built its own")
	}
}

// TestDesignSystemDeclinesRatherThanReportingClean is the failing-safe contract.
//
// A project with no Tailwind entry point must produce an error a rule can decline on, never a
// zero-valued design system. The distinction is the whole reason cohere exists: a rule reporting no
// findings because the CSS could not be read is indistinguishable from a clean tree, and it is the
// one failure mode a linter must not have.
// Not parallel: it resets the package designSystemCache, the one slot every Tailwind rule's design system
// is cached in, and then asserts on what that slot holds.
func TestDesignSystemDeclinesRatherThanReportingClean(test *testing.T) {
	resetDesignSystemCacheForTest()

	root := test.TempDir()
	if writeError := os.WriteFile(
		filepath.Join(root, "tsconfig.json"),
		[]byte(designSystemTestConfiguration),
		0o644,
	); writeError != nil {
		test.Fatalf("writing tsconfig: %v", writeError)
	}
	if writeError := os.WriteFile(
		filepath.Join(root, "Component.tsx"),
		[]byte("export const value = 1;\n"), 0o644,
	); writeError != nil {
		test.Fatalf("writing source: %v", writeError)
	}

	probe := &designSystemProbe{}
	designSystemWalk(test, root, probe.rule())

	if len(probe.results) == 0 {
		test.Fatal("the probe never ran, so the decline path was never reached")
	}
	result := probe.results[0]
	if result.System != nil {
		test.Fatal("a project with no stylesheet produced a design system, which means rules would " +
			"silently lint against an empty theme and report a clean tree")
	}
	if !errors.Is(result.Error, ErrorNoTailwindEntryPoint) {
		test.Fatalf("expected ErrNoTailwindEntryPoint so a caller can tell 'no Tailwind here' from "+
			"'the CSS would not parse'; got %v", result.Error)
	}

	message := DesignSystemDeclineMessage("tailwind-enforce-consistent-class-order", result)
	if !strings.Contains(message, "reporting nothing rather than reporting a clean tree") {
		test.Fatalf("the decline message must say the rule is silent rather than clean; got %q", message)
	}
}

// TestDesignSystemFailedBuildIsCachedToo asserts the failure path is not the slow path.
//
// A repository with no Tailwind would otherwise re-run entry-point discovery on every file, which
// is the per-file cost this component exists to refuse, in the case where there is not even a
// design system to show for it.
// Not parallel: it resets the package designSystemCache and asserts every file got the same cached error
// value, and a parallel test walking another program would evict the cache's one slot between files and
// force a fresh error.
func TestDesignSystemFailedBuildIsCachedToo(test *testing.T) {
	resetDesignSystemCacheForTest()

	root := test.TempDir()
	if writeError := os.WriteFile(
		filepath.Join(root, "tsconfig.json"),
		[]byte(designSystemTestConfiguration),
		0o644,
	); writeError != nil {
		test.Fatalf("writing tsconfig: %v", writeError)
	}
	for index := range 8 {
		if writeError := os.WriteFile(
			filepath.Join(root, "Component"+string(rune('A'+index))+".tsx"),
			[]byte("export const value = 1;\n"), 0o644,
		); writeError != nil {
			test.Fatalf("writing source: %v", writeError)
		}
	}

	probe := &designSystemProbe{}
	designSystemWalk(test, root, probe.rule())

	if probe.files < 8 {
		test.Fatalf("expected at least 8 files, saw %d", probe.files)
	}
	first := probe.results[0]
	for index, result := range probe.results {
		if result.Error != first.Error {
			test.Fatalf("file %d received a freshly-built error rather than the cached one, so "+
				"discovery is running per file", index)
		}
	}
}

// TestDesignSystemComposesTheRepositorysOwnContributions asserts the seam actually assembled
// something, rather than caching an empty value once and passing every timing assertion.
//
// This is the control for the whole suite. Every test above would pass against a design system that
// built nothing at all, which is the shape of a harness that has never returned a positive.
// Not parallel: it resets the package designSystemCache, the one slot every Tailwind rule's design system
// is cached in, and then asserts on what that slot holds.
func TestDesignSystemComposesTheRepositorysOwnContributions(test *testing.T) {
	resetDesignSystemCacheForTest()

	root := designSystemProject(test, 2)
	probe := &designSystemProbe{}
	designSystemWalk(test, root, probe.rule())

	result := probe.results[0]
	if result.Error != nil {
		test.Fatalf("the fixture project should build: %v", result.Error)
	}
	system := result.System

	contributions := system.Contributions()
	// Four tokens in tokens.css, two in the stand-in framework stylesheet.
	if contributions.ThemeEntries != 6 {
		test.Errorf("expected 6 theme entries from the fixture graph, got %d", contributions.ThemeEntries)
	}
	if contributions.UtilityBlocks != 2 {
		test.Errorf("expected the 2 `@utility` blocks the fixture declares, got %d", contributions.UtilityBlocks)
	}
	if contributions.CustomVariants != 2 {
		test.Errorf("expected the 2 `@custom-variant` names the fixture declares, got %d", contributions.CustomVariants)
	}
	if contributions.StylesheetCount != 3 {
		test.Errorf("expected the graph to reach theme.css, tokens.css and the framework's index.css, got %d",
			contributions.StylesheetCount)
	}

	// The `@config` is reported rather than swallowed, which is what keeps a theme that is quietly
	// short by a JavaScript config's worth of keys from looking complete.
	if len(system.SkippedDirectives) != 1 || system.SkippedDirectives[0].Name != "@config" {
		test.Errorf("expected exactly the one `@config` to be reported as skipped, got %#v", system.SkippedDirectives)
	}

	// Both arities of `@utility` are registered, under the kind their name declares.
	if !system.HasUtility("scrollbar-none", tailwindcollapse.UtilityKindStatic) {
		test.Error("`@utility scrollbar-none` should register a static utility")
	}
	if !system.HasUtility("fade-in", tailwindcollapse.UtilityKindFunctional) {
		test.Error("`@utility fade-in-*` should register a functional utility rooted at `fade-in`")
	}
	if system.HasUtility("fade-in", tailwindcollapse.UtilityKindStatic) {
		test.Error("`@utility fade-in-*` is functional; reading it as static would let `fade-in` bare compile")
	}

	// The framework's roots still answer, since the repository's blocks are consulted first and
	// then fall through rather than replacing the registry.
	if !system.HasUtility("bg", tailwindcollapse.UtilityKindFunctional) {
		test.Error("a framework root stopped resolving, so the repository's blocks are shadowing the registry")
	}

	// Only the functional block reaches the evaluator: a static `@utility` has no `--value()` to
	// resolve and would be a definition that can never compile.
	if system.Utilities() == nil {
		test.Fatal("the fixture declares a functional `@utility`, so an evaluator should exist")
	}
	if !system.Utilities().Has("fade-in") {
		test.Error("the evaluator should hold the functional block")
	}
	if system.Utilities().Has("scrollbar-none") {
		test.Error("the evaluator holds a static block, which can never satisfy Compile's first post-condition")
	}

	// The theme is the repository's, not the framework's alone.
	if value, found := system.Theme().Get([]string{"--color-brand"}); !found || value == "" {
		test.Errorf("the repository's own `--color-brand` did not resolve; got %q found=%v", value, found)
	}

	// Stylesheet reporting is project-relative, so a failure names a repository rather than a machine.
	relative := stylesheetsUnder(root, system)
	if len(relative) != 3 {
		test.Fatalf("expected 3 stylesheets, got %d: %v", len(relative), relative)
	}
	if filepath.IsAbs(relative[0]) {
		test.Errorf("the entry point should be reported relative to the project root, got %q", relative[0])
	}
}

// TestDesignSystemCustomVariantsRegisterWithoutMovingFrameworkOnes pins the one behaviour a reader
// is most likely to get wrong.
//
// Upstream's `Variants.set` assigns kind onto an existing record and never reassigns `order`, so a
// `@custom-variant dark (...)` changes the selector `dark:` emits and leaves its sort position
// exactly where the framework put it. Both corpus repositories do precisely that. Only a name the
// framework never registered appends a position.
func TestDesignSystemCustomVariantsRegisterWithoutMovingFrameworkOnes(test *testing.T) {
	test.Parallel()
	resolve := designSystemFixtureResolver(map[string]string{
		"tailwindcss": designSystemFrameworkStylesheet,
	})

	entryPoint := designSystemWriteStylesheet(test, `@import "tailwindcss";
@custom-variant dark (&:where(.dark *));
@custom-variant pointer-coarse (@media (pointer: coarse));
`)

	system, loadDesignSystemError := tailwindcollapse.LoadDesignSystem(tailwindcollapse.LoadOptions{
		EntryPoint: entryPoint,
		Resolve:    resolve,
		FrameworkVariants: []tailwindcollapse.FrameworkVariant{
			{Name: "hover", Kind: tailwindcollapse.ParsedVariantKindStatic},
			{Name: "dark", Kind: tailwindcollapse.ParsedVariantKindStatic},
			{Name: "group", Kind: tailwindcollapse.ParsedVariantKindCompound},
		},
	})
	if loadDesignSystemError != nil {
		test.Fatalf("loading: %v", loadDesignSystemError)
	}

	darkBefore, isRegistered := system.Variants().Get("dark")
	if !isRegistered {
		test.Fatal("`dark` should be registered by the framework")
	}
	hover, _ := system.Variants().Get("hover")
	if darkBefore.Order <= hover.Order {
		// `dark` registers after `hover` in the injected list, so its order must be higher. If the
		// re-registration had appended, it would be higher still and past `pointer-coarse`.
		test.Fatalf("`dark` order %d should follow `hover` order %d", darkBefore.Order, hover.Order)
	}

	coarse, isRegistered := system.Variants().Get("pointer-coarse")
	if !isRegistered {
		test.Fatal("a `@custom-variant` under a new name should append a registration")
	}
	if coarse.Order <= darkBefore.Order {
		test.Fatalf("a new `@custom-variant` should append past the framework's last, got order %d "+
			"against `dark` at %d", coarse.Order, darkBefore.Order)
	}

	contributions := system.Contributions()
	if len(contributions.NewVariantNames) != 1 || contributions.NewVariantNames[0] != "pointer-coarse" {
		test.Fatalf("only `pointer-coarse` is new; `dark` updated a framework registration in place. Got %v",
			contributions.NewVariantNames)
	}
}

// TestDesignSystemVariantRegistrationOrderIsDeterministic pins the ordering a map range would
// destroy.
//
// Registration order is a sort key: a `@custom-variant` under a new name appends past the
// framework's last, and where it lands decides where its classes sort. Ranging a map to register
// them assigns those positions in a different sequence on every run, which is nondeterminism that
// passes every test comparing sorted output and produces a different class order on each lint.
//
// This exists because a weaker version of it did not catch the mutation. With the two variants the
// main fixture declares, a map range agrees with declaration order often enough to look stable; twelve
// names make disagreement essentially certain, and ten loads make a single lucky ordering not
// enough to pass.
func TestDesignSystemVariantRegistrationOrderIsDeterministic(test *testing.T) {
	test.Parallel()
	names := []string{
		"zulu", "yankee", "xray", "whiskey", "victor", "uniform",
		"tango", "sierra", "romeo", "quebec", "papa", "oscar",
	}

	stylesheet := "@import \"tailwindcss\";\n"
	for _, name := range names {
		stylesheet += "@custom-variant " + name + " (&:where(." + name + " *));\n"
	}

	resolve := designSystemFixtureResolver(map[string]string{
		"tailwindcss": designSystemFrameworkStylesheet,
	})
	entryPoint := designSystemWriteStylesheet(test, stylesheet)

	orderOf := func() map[string]int {
		system, loadDesignSystemError := tailwindcollapse.LoadDesignSystem(tailwindcollapse.LoadOptions{
			EntryPoint: entryPoint,
			Resolve:    resolve,
			FrameworkVariants: []tailwindcollapse.FrameworkVariant{
				{Name: "hover", Kind: tailwindcollapse.ParsedVariantKindStatic},
			},
		})
		if loadDesignSystemError != nil {
			test.Fatalf("loading: %v", loadDesignSystemError)
		}
		orders := map[string]int{}
		for _, name := range names {
			registration, isRegistered := system.Variants().Get(name)
			if !isRegistered {
				test.Fatalf("`%s` should be registered", name)
			}
			orders[name] = registration.Order
		}
		return orders
	}

	// In declaration order, which is upstream's, and which a map range would not give. The names are
	// declared in reverse alphabetical order, so a registration that sorted them, as this did until
	// #f598zk0's synthetic class-order case caught it, fails here too.
	first := orderOf()
	for index := 1; index < len(names); index++ {
		earlier, later := names[index-1], names[index]
		if first[earlier] >= first[later] {
			test.Fatalf("`%s` (order %d) should register before `%s` (order %d): registration walks "+
				"the names in the order they were declared, and neither a map range nor a sort would",
				earlier, first[earlier], later, first[later])
		}
	}

	// Ten loads, because a single map range can agree with declaration order by luck and a test that
	// ran once would call that stability.
	for attempt := range 10 {
		again := orderOf()
		for _, name := range names {
			if again[name] != first[name] {
				test.Fatalf("load %d gave `%s` order %d where the first gave %d; registration order is "+
					"a sort key, so this is a different class order on every lint",
					attempt+2, name, again[name], first[name])
			}
		}
	}
}

// TestDesignSystemRefusesRatherThanHalfBuilding covers the three ways a graph can be unreadable.
//
// Each must be an error and no value. A half-built design system is worse than none: it produces a
// theme that is quietly short, and every rule reading it reports confidently against tokens the
// repository does not have.
func TestDesignSystemRefusesRatherThanHalfBuilding(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name       string
		stylesheet string
		wants      string
	}{
		{
			name:       "unparseable css",
			stylesheet: "@theme {\n    --color-a: red;\n",
			wants:      "",
		},
		{
			name:       "an @import modifier that changes what the file means",
			stylesheet: "@import \"tailwindcss\" theme(reference);\n",
			wants:      "unsupported @import modifier \"theme(reference)\"",
		},
		{
			name:       "a modifier beside a layer, which the layer does not excuse",
			stylesheet: "@import \"tailwindcss\" layer(base) supports(display:grid);\n",
			wants:      "unsupported @import modifier \"supports(display:grid)\"",
		},
		{
			name:       "a layer with an empty name",
			stylesheet: "@import \"tailwindcss\" layer();\n",
			wants:      "unsupported @import modifier \"layer()\"",
		},
		{
			name:       "two layers on one import",
			stylesheet: "@import \"tailwindcss\" layer(base) layer(components);\n",
			wants:      "unsupported @import modifier \"layer(components)\"",
		},
		{
			name:       "a non-custom-property inside @theme",
			stylesheet: "@theme {\n    color: red;\n}\n",
			wants:      "must only contain custom properties",
		},
		{
			name:       "an @utility with no name",
			stylesheet: "@utility {\n    display: flex;\n}\n",
			wants:      "`@utility` with no name",
		},
	}

	resolve := designSystemFixtureResolver(map[string]string{
		"tailwindcss": designSystemFrameworkStylesheet,
	})

	for _, aCase := range cases {
		test.Run(aCase.name, func(test *testing.T) {
			test.Parallel()
			entryPoint := designSystemWriteStylesheet(test, aCase.stylesheet)
			system, loadDesignSystemError := tailwindcollapse.LoadDesignSystem(tailwindcollapse.LoadOptions{
				EntryPoint: entryPoint,
				Resolve:    resolve,
			})
			if loadDesignSystemError == nil {
				test.Fatalf("expected a refusal; got a design system with %d theme entries",
					system.Contributions().ThemeEntries)
			}
			if system != nil {
				test.Fatal("a failed load must return no value at all, never a partial one")
			}
			if aCase.wants != "" && !strings.Contains(loadDesignSystemError.Error(), aCase.wants) {
				test.Fatalf("expected the error to name %q, got %v", aCase.wants, loadDesignSystemError)
			}
		})
	}
}

// TestDesignSystemIsSafeUnderTheParallelWalk exercises the cache from many goroutines at once.
//
// `internal/program/walk.go` runs up to 16 workers striding over files with one mutex only for the
// final merge, so the cache is reached concurrently by construction. This is the assertion that
// holds under `-race`; without it the mutex is a claim rather than a tested property.
// Not parallel: it resets the package designSystemCache and asserts the process-wide
// tailwindcollapse.BuildsSoFar moved by exactly one across its 64 goroutines, which any parallel test
// building a design system would inflate.
func TestDesignSystemIsSafeUnderTheParallelWalk(test *testing.T) {
	resetDesignSystemCacheForTest()

	root := designSystemProject(test, 2)
	graph, buildError := program.Build(program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: root})
	if buildError != nil {
		test.Fatalf("building the program: %v", buildError)
	}

	before := tailwindcollapse.BuildsSoFar()

	var waitGroup sync.WaitGroup
	systems := make([]*tailwindcollapse.LoadedDesignSystem, 64)
	for index := range systems {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			systems[index] = DesignSystemForProgram(designSystemProgram(graph.Program)).System
		}()
	}
	waitGroup.Wait()

	if built := tailwindcollapse.BuildsSoFar() - before; built != 1 {
		test.Fatalf("64 concurrent asks produced %d builds; the mutex is not covering the whole "+
			"read-modify-write", built)
	}
	for index, system := range systems {
		if system == nil {
			test.Fatalf("goroutine %d got no design system", index)
		}
		if system != systems[0] {
			test.Fatalf("goroutine %d got a different design system pointer, so two builds raced", index)
		}
	}
}

// TestDesignSystemLoadCost measures what one build costs and prints it.
//
// Printed rather than bounded. A threshold here would fail on a loaded machine and teach everyone
// to rerun it, and the number that matters is the ratio against a per-file rebuild rather than any
// absolute. What is asserted is only that the measurement happened at all, since a timing test that
// measured nothing and a fast one look identical in a green line.
func TestDesignSystemLoadCost(test *testing.T) {
	test.Parallel()
	resolve := designSystemFixtureResolver(map[string]string{
		"tailwindcss": designSystemFrameworkStylesheet,
	})
	entryPoint := designSystemWriteStylesheet(test, designSystemStylesheet)
	tokensPath := filepath.Join(filepath.Dir(entryPoint), "tokens.css")
	if writeError := os.WriteFile(tokensPath, []byte(designSystemTokensStylesheet), 0o644); writeError != nil {
		test.Fatalf("writing tokens: %v", writeError)
	}

	const iterations = 50
	start := time.Now()
	for range iterations {
		if _, loadDesignSystemError := tailwindcollapse.LoadDesignSystem(tailwindcollapse.LoadOptions{
			EntryPoint: entryPoint,
			Resolve:    resolve,
		}); loadDesignSystemError != nil {
			test.Fatalf("loading: %v", loadDesignSystemError)
		}
	}
	perBuild := time.Since(start) / iterations

	if perBuild <= 0 {
		test.Fatal("the measurement came back at zero, so nothing was actually built")
	}
	test.Logf("one design system build: %v (%d iterations). Per-file across 1,862 files that would be %v",
		perBuild, iterations, perBuild*1862)
}

// designSystemWriteStylesheet writes one stylesheet in a temporary directory and returns its path.
func designSystemWriteStylesheet(test *testing.T, contents string) string {
	test.Helper()

	path := filepath.Join(test.TempDir(), "theme.css")
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		test.Fatalf("writing %s: %v", path, writeError)
	}
	return path
}

// designSystemFixtureResolver resolves named specifiers to stylesheets written on demand.
//
// Lets a test supply an in-memory `@import` graph without writing a node_modules tree, which
// keeps the failure cases above readable. A specifier this map does not name resolves relative to
// the importing file, matching NodeStylesheetResolver's default arm.
func designSystemFixtureResolver(bySpecifier map[string]string) tailwindcollapse.StylesheetResolver {
	directory := ""
	return func(specifier, base string) (string, error) {
		contents, isNamed := bySpecifier[specifier]
		if !isNamed {
			path := filepath.Join(base, specifier)
			if !strings.HasSuffix(path, ".css") {
				path += ".css"
			}
			return path, nil
		}

		if directory == "" {
			created, temporaryDirectoryError := os.MkdirTemp("", "design-system-fixture")
			if temporaryDirectoryError != nil {
				return "", temporaryDirectoryError
			}
			directory = created
		}
		path := filepath.Join(directory, strings.ReplaceAll(specifier, "/", "-")+".css")
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			return "", writeError
		}
		return path, nil
	}
}
