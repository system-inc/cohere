// The seam: one repository's whole design system, assembled once and then read-only.
//
// Nine components landed before this file and each answers one question well. None of them knows
// how to be assembled, and that is deliberate: a component that reached for a repository path would
// be untestable without one. This file is where the reaching happens, exactly once, and it is the
// only file in the package that reads the filesystem outside a test.
//
// # What "run-scoped" has to mean, and why it is a test rather than a comment
//
// `LoadDesignSystem` walks an `@import` graph, parses every stylesheet in it, and fills a Theme.
// That is cheap once and ruinous per file. The precedent is in this repository and it is not
// hypothetical: `boundary-no-project-theme-value` memoized nothing and rescanned the program per
// file, measured at 2,329ms of setup against 0.54ms of listening across 1,862 files, 64.5% of all
// rule time for a rule that reported nothing. Nothing failed. It was just slow, and its own comment
// said the scan happened once.
//
// Measured here: a full load of this repository's `theme.css` graph is 0.68ms warm, 9 stylesheets
// resolving 744 theme entries and 37 `@utility` blocks. Per-file across 1,862 files that is 1.27
// seconds of pure waste, and the shape of the failure is that every test still passes. So
// `BuildCount` exists on the loaded value and
// `internal/rules/tailwind` asserts it, because a counter is the only form of the build-once claim
// that cannot decay into a lie without something turning red.
//
// # Immutable after build
//
// `internal/program/walk.go` runs up to 16 goroutines striding over files with one mutex for the
// final merge only. A DesignSystem is therefore shared across all of them with no synchronization
// at all, which is safe only because nothing here is written after LoadDesignSystem returns. Every
// table this composes is already immutable (Theme, VariantRegistry and UtilityEvaluator each say
// so in their own doc comments), and this file keeps that property rather than introducing the
// package's first mutable one. `MarkUsedVariable` is the one method on Theme that writes, and the
// Theme accessor's own comment says so rather than the type enforcing it, because Go has no way to
// hand out a read-only view of a struct with pointer methods.
//
// # What is composed, and what is honestly still generated
//
// The end state of #twgo is a design system built entirely from the repository. This is not that
// yet, and the split is named rather than blurred:
//
//	from the repository   the Theme, its prefix, every `@utility` block, every `@custom-variant`
//	                      name. All of it parsed out of the repository's own stylesheet graph by
//	                      the components that landed tonight.
//	still generated       which roots the framework itself registers, carried as `KnownRoots` and
//	                      `KnownStatics`, and their readings, carried as `baseDescriptors` in
//	                      descriptor_base_table.go. Framework-invariant, and that was re-measured
//	                      rather than inherited: byte-identical `roots` arrays across the two corpus
//	                      repositories is *not* evidence, because they share the Structure submodule
//	                      and so share its `@theme` and its `@utility` blocks. Against a third,
//	                      synthetic design system sharing neither, 258 of 301 shared roots differ,
//	                      and every one differs only in its namespace maps. With those removed all
//	                      three agree exactly, which is the seam table_descriptor_live.go composes across.
//	also generated        the framework's own variant registrations, carried as
//	                      `FrameworkVariantRegistrations` and keyed on registration roots. Verified
//	                      repository-invariant across two installs and both corpus repositories
//	                      before being checked in, so a table is the correct shape for it. The
//	                      comparison functions those registrations reference are *not* generated:
//	                      they resolve breakpoint widths out of the live theme, because a repository
//	                      that redefines `--breakpoint-sm` reorders its own responsive classes.
//	                      `VariantOrder` in property_order_table.go is a different table, keyed on
//	                      composed prefixes (`group-hover:`) rather than on registration roots,
//	                      which is the shape variant_registry.go's file comment argues against.
//
// A reader should be able to see that boundary without running anything, which is why
// `RepositoryContributions` reports what the repository added on top of the framework rather than
// leaving it to be inferred.
//
// # Failing safe
//
// A design system that will not build is no opinion, never a clean tree. LoadDesignSystem returns
// an error and the caller declines; it never returns a half-built value. cohere exists to eliminate
// confident green over unchecked work, and a rule reporting zero findings because the CSS could not
// be read is exactly that failure wearing the right colour.
package tailwind

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/text"
)

// A LoadedDesignSystem is what ParseCandidate asks its four questions through, so a signature that
// drifts from the interface must be a compile error rather than something the first rule to wire in
// discovers. Cheap to state and it fails at exactly the right moment: nothing calls ParseCandidate
// with one of these yet, so without this the drift would sit undetected until #4q5dsn3.
var _ DesignSystem = (*LoadedDesignSystem)(nil)

// frameworkFunctionalRoots is every functional root the framework registers.
//
// Built once from the ported registration tables plus the descriptor rows that carry the roots no
// registration shape expresses, which is the same union `Lookup` answers from. It replaces
// `KnownRoots` in collapse_table.go, and the reason is that the generated table was not describing
// Tailwind.
//
// Measured: `KnownStatics` held 895 names against the 890 the framework registers, and the 27 it
// carried beyond them are ahra's own `@utility` blocks. `markdown-content`, `prose`,
// `scrollbar-hide`, the `slide-in-from-*` family, `fade-in` and `zoom-in`. `fade-in` and `zoom-in`
// are declared by ahra and not by www-connected-app, so a table under a "Source: Tailwind 4.3.3"
// header was telling every other repository that two of ahra's animations were framework utilities.
//
// The repository's own blocks are answered before HasUtility's switch, from `system.utilityRoots`, so
// nothing is lost by dropping them here: a repository that declares `prose` still gets it, and one that
// does not no longer inherits ahra's.
var frameworkFunctionalRoots = func() map[string]bool {
	roots := make(
		map[string]bool,
		len(baseDescriptors)+len(FrameworkFunctionalUtilities)+len(FrameworkMultiDeclarationUtilities),
	)
	for root := range baseDescriptors {
		roots[root] = true
	}
	// A root that supports negation registers under both names, which is what upstream does.
	//
	// `functionalUtility` calls `utilities.functional('-' + classRoot, ...)` when `supportsNegative`
	// is set, so `-m` is a registered root rather than a sign applied to `m`. The parser reads
	// `-skew-3` as root `-skew`, and without the dashed name here it does not parse at all.
	for root, utility := range FrameworkFunctionalUtilities {
		roots[root] = true
		if utility.SupportsNegative {
			roots["-"+root] = true
		}
	}
	for root, utility := range FrameworkMultiDeclarationUtilities {
		roots[root] = true
		if utility.SupportsNegative {
			roots["-"+root] = true
		}
	}
	return roots
}()

// RepositoryContributions is what this repository added on top of the framework.
//
// Exists so the boundary in the file comment is measurable rather than described. A repository
// whose contributions come back empty is a repository whose theme.css did not resolve the way its
// author thought, and that is indistinguishable from a correct load in every other observable.
// #j2aac50 is the task that asserts these are non-empty on our own tree.
type RepositoryContributions struct {
	// ThemeEntries is how many keys the resolved theme holds in total.
	ThemeEntries int
	// UtilityBlocks is how many `@utility` blocks the graph declared.
	UtilityBlocks int
	// CustomVariants is how many `@custom-variant` names the graph declared.
	CustomVariants int
	// NewVariantNames is the `@custom-variant` names that were not already framework variants, so
	// they appended a registration order rather than updating one in place.
	NewVariantNames []string
	// StylesheetCount is how many files the `@import` graph reached.
	StylesheetCount int
}

// FrameworkVariant is one variant the framework itself registers, before the repository's
// `@custom-variant` blocks are applied.
//
// A separate type from VariantRegistration even though the fields coincide, because this is an
// *input* and that is a *record*. VariantRegistration carries an Order the registry assigned;
// these carry no order at all, since the registry assigns it by registration sequence and taking
// one from the caller would let a caller produce a registry Tailwind could never build.
type FrameworkVariant struct {
	// Name is the registered root, as written before the colon: `hover`, `group`, `@max`.
	Name string
	// Kind is the registration kind, which decides which branch of Compare applies.
	Kind ParsedVariantKind
}

// LoadOptions is where a design system is loaded from.
type LoadOptions struct {
	// EntryPoint is the repository's root stylesheet, the file that `@import`s tailwindcss.
	EntryPoint string
	// TailwindPackageRoot is the installed `tailwindcss` package directory, which is what
	// `@import "tailwindcss"` resolves against.
	TailwindPackageRoot string
	// Resolve overrides import resolution entirely. Nil means NodeStylesheetResolver over
	// TailwindPackageRoot, which is what a real repository wants; a test that wants an in-memory
	// graph supplies its own.
	Resolve StylesheetResolver
	// ReadFile reads every stylesheet, the entry point among them, and nil reads the disk. A caller that caches what
	// the design system says gives its own, so it knows the text each answer came of (#nc01k2q).
	ReadFile func(path string) (string, error)

	// FrameworkVariants overrides the framework's variant registrations with a caller-supplied set.
	//
	// Nil, which is what every shipped caller passes, means the generated
	// FrameworkVariantRegistrations: the installed Tailwind's own 88 roots with the order numbers
	// Tailwind assigned them, plus the four comparison groups that order breakpoints by their
	// resolved widths. That table was verified repository-invariant before being checked in; see
	// framework_variant_table.go's header for the measurement.
	//
	// A non-nil value replaces the table entirely and is registered in sequence, so each root takes
	// its own order and no comparison groups are attached. That is the right shape for a test
	// building a small registry over a fixture stylesheet, and the wrong shape for a repository:
	// sequential registration cannot express the six roots that share order 64, and splitting them
	// apart means the breakpoints never reach a comparison function and fall through to a root-name
	// comparison, where `2xl` precedes `sm`.
	//
	// An explicitly empty non-nil slice is honoured rather than treated as absent, and it is not
	// silently degraded: HasVariant then answers false for `hover`, `ParseVariant` returns nil for
	// every framework root, and `Contributions().NewVariantNames` reports every repository variant
	// as new. That is a loud wrong answer rather than a quiet one, which is what a caller asking for
	// no framework variants at all should get.
	FrameworkVariants []FrameworkVariant
}

// LoadDesignSystem builds one repository's design system from its stylesheet graph.
//
// One walk of the graph fills everything: the theme, the `@utility` blocks and the
// `@custom-variant` names all come out of the same parse rather than three. That is not only
// cheaper, it is the only way they can agree: a second walk that resolved imports differently
// would produce a theme and a utility set describing different graphs.
//
// Returns an error and no value when the graph cannot be read. Never a partial system: see the
// failing-safe note in the file comment.
func LoadDesignSystem(options LoadOptions) (*LoadedDesignSystem, error) {
	if options.EntryPoint == "" {
		return nil, fmt.Errorf(
			"no entry point given: a design system cannot be built without a stylesheet to build it from",
		)
	}

	resolve := options.Resolve
	if resolve == nil {
		if options.TailwindPackageRoot == "" {
			return nil, fmt.Errorf(
				"%s: no tailwindcss package root and no resolver, so `@import \"tailwindcss\"` cannot resolve",
				options.EntryPoint,
			)
		}
		resolve = NodeStylesheetResolver(options.TailwindPackageRoot)
	}

	entryPoint, absolutePathError := filepath.Abs(options.EntryPoint)
	if absolutePathError != nil {
		return nil, fmt.Errorf("resolve %s: %w", options.EntryPoint, absolutePathError)
	}

	readFile := options.ReadFile
	if readFile == nil {
		readFile = readStylesheetFromDisk
	}
	collector := &stylesheetCollector{
		theme:              NewTheme(),
		readFile:           readFile,
		resolve:            resolve,
		visiting:           map[string]bool{},
		staticUtilityNodes: map[string][]*Node{},
		utilityRoots:       map[string]map[UtilityKind]bool{},
		customVariants:     map[string]bool{},
		componentClasses:   map[string]bool{},
	}
	if loadFileError := collector.loadFile(entryPoint); loadFileError != nil {
		return nil, loadFileError
	}

	variants := NewVariantRegistry()
	// The framework registers first and the repository's `@custom-variant` names after, which is
	// upstream's sequencing and the reason a redefinition keeps its original position.
	//
	// The default path replays the generated table, carrying Tailwind's own order numbers rather
	// than recomputing them. That distinction is load-bearing: 88 registrations hold 82 distinct
	// orders, and a shared order is the only place a comparison function is consulted. See
	// RegisterFrameworkVariants.
	frameworkNames := map[string]bool{}
	if options.FrameworkVariants == nil {
		variants.RegisterFrameworkVariants(FrameworkVariantRegistrations)
		// A `@theme { --breakpoint-tablet: ... }` registers `tablet` as a static variant on
		// Tailwind, joining the breakpoint group rather than appending past it. Registered before the
		// repository's `@custom-variant` names for the same reason the framework is: it is
		// breakpoint machinery rather than a stylesheet-declared variant, and it must not consume
		// an appended position.
		registerThemeBreakpointVariants(variants, collector.theme)
		attachFrameworkVariantComparisons(variants, collector.theme)
		for _, registration := range FrameworkVariantRegistrations {
			frameworkNames[registration.Name] = true
		}
	} else {
		for _, variant := range options.FrameworkVariants {
			variants.Register(variant.Name, variant.Kind)
			frameworkNames[variant.Name] = true
		}
	}
	// The repository's `@custom-variant` names register after the framework's, which is upstream's
	// order and the reason a redefinition keeps its original position: Register updates in place
	// and never reassigns Order. In the order the stylesheets declared them, as upstream registers
	// them: two new names sort by declaration, so `sidebar` declared before `panel` sorts first. They
	// were registered alphabetically until #f598zk0 compared the synthetic case built to show it.
	for _, name := range collector.customVariantOrder {
		variants.Register(name, ParsedVariantKindStatic)
	}

	var evaluator *UtilityEvaluator
	if len(collector.utilityDefinitions) > 0 {
		evaluator = NewUtilityEvaluator(collector.theme, collector.utilityDefinitions)
	}

	return &LoadedDesignSystem{
		EntryPoint:             entryPoint,
		TailwindVersion:        TailwindVersion,
		Stylesheets:            collector.stylesheets,
		SkippedDirectives:      collector.skipped,
		BuildCount:             nextBuildCount(),
		theme:                  collector.theme,
		variants:               variants,
		utility:                evaluator,
		staticUtilityNodes:     collector.staticUtilityNodes,
		utilityRoots:           collector.utilityRoots,
		redeclaredUtilityRoots: collector.redeclaredUtilityRoots,
		customVariants:         collector.customVariants,
		frameworkVariants:      frameworkNames,
		componentClasses:       collector.componentClasses,
	}, nil
}

// builds counts how many design systems this process has built.
//
// A package-level counter under its own mutex rather than an atomic, because the read in
// LoadDesignSystem is a read-modify-write and an atomic add returning the new value would be
// equivalent but less obvious about it. Contention is nil by construction: this is incremented once
// per run in the shipped path, and the only caller that increments it in a loop is the test whose
// entire purpose is to count.
//
// Process-scoped rather than per-cache, and that is what makes it useful. A per-cache counter
// resets when a second cache is created, which is exactly the situation the run-scoped cache exists
// to get right, so a test asserting build-once could pass against a cache that rebuilt on every
// file as long as each file got its own counter.
var builds struct {
	sync.Mutex
	count int
}

func nextBuildCount() int {
	builds.Lock()
	defer builds.Unlock()
	builds.count++
	return builds.count
}

// BuildsSoFar is how many design systems this process has built.
//
// Exported for the assertion in internal/rules/tailwind. The build-once property is the one this
// component is most likely to lose silently (the sibling rule that lost it kept a comment claiming
// it had not, while costing 2,329ms), so the claim is a counter a test reads rather than a sentence
// a reader believes.
func BuildsSoFar() int {
	builds.Lock()
	defer builds.Unlock()
	return builds.count
}

// stylesheetCollector walks one `@import` graph and gathers everything a design system needs.
//
// Deliberately a second walker rather than a change to themeLoader. That type's file comment states
// its own boundary (theme only, with `@utility` and `@custom-variant` named as sibling tasks), and
// widening it would make a component that documents what it does not do into one that quietly does
// more. The duplicated part is import resolution and cycle detection, about thirty lines, and the
// alternative was a shared walker with a visitor interface that both callers would have had to be
// written against before either existed.
type stylesheetCollector struct {
	theme    *Theme
	resolve  StylesheetResolver
	readFile func(path string) (string, error)
	skipped  []SkippedDirective

	// visiting is the import stack, so a cycle is an error rather than a stack overflow. Not a
	// "seen" set: a file imported twice from different places is processed twice, matching
	// Tailwind, and that matters because the second pass can overwrite what the first set.
	visiting map[string]bool

	stylesheets        []string
	utilityDefinitions []*UtilityDefinition
	staticUtilityNodes map[string][]*Node
	utilityRoots       map[string]map[UtilityKind]bool
	// redeclaredUtilityRoots records a root met a second time under the same kind.
	redeclaredUtilityRoots map[string]bool
	customVariants         map[string]bool
	// customVariantOrder is customVariants in the order the walk first declared each, which is the
	// order upstream registers them in and so the order they sort in.
	customVariantOrder []string
	// componentClasses is every class a selector names under an outermost `components` layer. See
	// LoadedDesignSystem.IsComponentClass.
	componentClasses map[string]bool
	// layers is the `@layer` blocks open around the node being ingested, outermost first, in the
	// current file only: an imported file starts with none, as upstream reads each file's layers on
	// its own.
	layers []string
	// importLayers is the layers the `@import` chain put the current file in, outermost first: each
	// `layer(name)` on an import that led here, and an empty name for a bare `layer`. Tailwind wraps
	// such an import in `@layer name {}`, so these sit outside every block in the file.
	importLayers []string
}

// outermostLayer is the outermost layer around the node being ingested, empty under none.
func (collector *stylesheetCollector) outermostLayer() string {
	if len(collector.importLayers) > 0 {
		return collector.importLayers[0]
	}
	if len(collector.layers) > 0 {
		return collector.layers[0]
	}
	return ""
}

// readStylesheetFromDisk is how a design system is read for a caller that caches nothing.
func readStylesheetFromDisk(path string) (string, error) {
	content, readError := os.ReadFile(path)
	return string(content), readError
}

func (collector *stylesheetCollector) loadFile(path string) error {
	absolutePath, absolutePathError := filepath.Abs(path)
	if absolutePathError != nil {
		return fmt.Errorf("resolve %s: %w", path, absolutePathError)
	}

	if collector.visiting[absolutePath] {
		return fmt.Errorf("circular @import: %s imports itself", absolutePath)
	}
	collector.visiting[absolutePath] = true
	defer delete(collector.visiting, absolutePath)

	content, readError := collector.readFile(absolutePath)
	if readError != nil {
		return fmt.Errorf("read %s: %w", absolutePath, readError)
	}

	nodes, parseCssError := ParseCss(content)
	if parseCssError != nil {
		return fmt.Errorf("parse %s: %w", absolutePath, parseCssError)
	}

	collector.stylesheets = append(collector.stylesheets, absolutePath)
	importerLayers := collector.layers
	collector.layers = nil
	defer func() { collector.layers = importerLayers }()
	return collector.ingest(nodes, absolutePath)
}

// ingest walks a parsed stylesheet, following imports at the point they appear.
//
// Explicit rather than a call to Walk for the same reason themeloader.go gives: a theme is
// order-sensitive, so an imported file's entries have to land between the entries written before
// and after the `@import` line, and Walk's visitor cannot express "load another file here, then
// continue" without the loader reentering itself mid-traversal.
func (collector *stylesheetCollector) ingest(nodes []*Node, path string) error {
	for _, node := range nodes {
		if node.Kind == KindRule && collector.outermostLayer() == "components" {
			for _, className := range selectorClasses(ParseSelector(node.Selector)) {
				collector.componentClasses[className] = true
			}
		}
		if node.Kind != KindAtRule {
			if node.IsContainer() {
				if ingestError := collector.ingest(node.Nodes, path); ingestError != nil {
					return ingestError
				}
			}
			continue
		}

		switch node.Name {
		case "@import":
			imported, resolveImportError := collector.resolveImport(node, path)
			if resolveImportError != nil {
				return resolveImportError
			}
			importerLayers := collector.importLayers
			if imported.layered {
				collector.importLayers = append(slices.Clone(importerLayers), imported.layer)
			}
			loadFileError := collector.loadFile(imported.path)
			collector.importLayers = importerLayers
			if loadFileError != nil {
				return loadFileError
			}

		case "@theme":
			if ingestThemeBlockError := collector.ingestThemeBlock(node, path); ingestThemeBlockError != nil {
				return ingestThemeBlockError
			}

		case "@utility":
			if ingestUtilityBlockError := collector.ingestUtilityBlock(node, path); ingestUtilityBlockError != nil {
				return ingestUtilityBlockError
			}

		case "@custom-variant":
			collector.ingestCustomVariant(node)

		case "@layer":
			collector.layers = append(collector.layers, text.TrimWhitespace(node.Parameters))
			ingestError := collector.ingest(node.Nodes, path)
			collector.layers = collector.layers[:len(collector.layers)-1]
			if ingestError != nil {
				return ingestError
			}

		case "@config", "@plugin":
			collector.skipped = append(collector.skipped, SkippedDirective{
				Name:       node.Name,
				Parameters: node.Parameters,
				Path:       path,
			})

		default:
			// `@layer theme { @theme default { ... } }` is how the framework's own index.css is
			// written, so descending into container at-rules is required rather than defensive.
			if node.IsContainer() {
				if ingestError := collector.ingest(node.Nodes, path); ingestError != nil {
					return ingestError
				}
			}
		}
	}
	return nil
}

// importedStylesheet is one `@import` read: the file it names and the layer it puts that file in.
type importedStylesheet struct {
	path string
	// layer is the name a `layer(name)` modifier gave, empty for a bare `layer`.
	layer string
	// layered marks an import with a `layer` modifier, so a bare `layer` is told from none.
	layered bool
}

// resolveImport turns one `@import` into the path it names and the layer it imports into.
//
// `source(...)` selects content files and is ignored. `layer` and `layer(name)` are Tailwind's way of
// wrapping the imported tree in `@layer name {}` (a bare `layer` is an anonymous layer), and that
// wrapper changes nothing this collector reads except which layer the file's rules sit in, which is
// what makes a class a component class. Every other modifier changes what the imported file means, so
// an unrecognized one is an error rather than a silently dropped qualifier: a `theme(reference)`
// import quietly treated as plain produces entries that all lack the reference bit, which is a wrong
// answer that looks exactly like a right one. Same judgement as themeloader.go's followImport, and
// deliberately the same error text so a repository hitting it finds one explanation rather than two.
func (collector *stylesheetCollector) resolveImport(node *Node, path string) (importedStylesheet, error) {
	parts := segment(text.TrimWhitespace(node.Parameters), ' ')
	if len(parts) == 0 || parts[0] == "" {
		return importedStylesheet{}, fmt.Errorf("%s: @import with no specifier", path)
	}

	specifier := strings.Trim(parts[0], `"'`)

	var imported importedStylesheet
	for _, modifier := range parts[1:] {
		modifier = text.TrimWhitespace(modifier)
		if modifier == "" {
			continue
		}
		if strings.HasPrefix(modifier, "source(") {
			continue
		}
		if layer, isLayer := importLayerOf(modifier); isLayer && !imported.layered {
			imported.layer = layer
			imported.layered = true
			continue
		}
		return importedStylesheet{}, fmt.Errorf(
			"%s: unsupported @import modifier %q on %q; see the boundary note in themeloader.go",
			path, modifier, specifier,
		)
	}

	resolved, resolveError := collector.resolve(specifier, filepath.Dir(path))
	if resolveError != nil {
		return importedStylesheet{}, fmt.Errorf("%s: resolve @import %q: %w", path, specifier, resolveError)
	}
	imported.path = resolved
	return imported, nil
}

// importLayerOf reads a `layer` modifier: `layer` is the anonymous layer, named here by the empty
// string, and `layer(name)` is the layer `name`. Anything else, `layer()` with no name included, is
// not a layer modifier.
func importLayerOf(modifier string) (string, bool) {
	if modifier == "layer" {
		return "", true
	}
	inner, isLayer := strings.CutPrefix(modifier, "layer(")
	if !isLayer {
		return "", false
	}
	inner, isClosed := strings.CutSuffix(inner, ")")
	name := text.TrimWhitespace(inner)
	if !isClosed || name == "" {
		return "", false
	}
	return name, true
}

// ingestThemeBlock records every custom property in one `@theme` block.
//
// The `@keyframes` skip and the reject-anything-else branch are upstream's, reproduced for the
// reason themeloader.go states: a stylesheet Tailwind rejects must not quietly produce a theme
// here, since any theme built from input Tailwind refuses is one no repository can be using.
func (collector *stylesheetCollector) ingestThemeBlock(node *Node, path string) error {
	options, prefix := parseThemeOptions(node.Parameters)

	if prefix != "" {
		if !isValidThemePrefix(prefix) {
			return fmt.Errorf(
				"%s: the prefix %q is invalid. Prefixes must be lowercase ASCII letters (a-z) only",
				path, prefix,
			)
		}
		collector.theme.Prefix = prefix
	}

	var walkError error
	Walk(node.Nodes, func(child *Node) WalkAction {
		if child.Kind == KindAtRule && child.Name == "@keyframes" {
			return WalkSkip
		}
		if child.Kind == KindComment {
			return WalkContinue
		}
		if child.Kind == KindDeclaration && strings.HasPrefix(child.Property, "--") {
			if addError := collector.theme.Add(
				unescapeCssIdentifier(child.Property),
				child.Value,
				options,
			); addError != nil {
				walkError = fmt.Errorf("%s: %w", path, addError)
				return WalkStop
			}
			return WalkContinue
		}
		if child.IsContainer() {
			return WalkContinue
		}

		walkError = fmt.Errorf(
			"%s: `@theme` blocks must only contain custom properties or `@keyframes`, found %s %q",
			path, child.Kind, child.Property,
		)
		return WalkStop
	})

	return walkError
}

// ingestUtilityBlock records one `@utility` block as a definition the evaluator can compile.
//
// The name carries the arity. Upstream's `@utility foo-*` registers a functional utility rooted at
// `foo` and `@utility foo` registers a static one, and the `-*` suffix is the only thing that
// distinguishes them. That is why the suffix is stripped for the Name and remembered as the kind:
// UtilityDefinition.Name is documented as the root without its suffix, and HasUtility has to be
// able to answer which kind a root was declared under.
//
// A block whose name is neither shape is an error rather than a skip. Upstream throws on it, and a
// silently dropped `@utility` is a repository utility every rule then treats as an unknown class.
func (collector *stylesheetCollector) ingestUtilityBlock(node *Node, path string) error {
	name := text.TrimWhitespace(node.Parameters)
	if name == "" {
		return fmt.Errorf("%s: `@utility` with no name", path)
	}

	kind := UtilityKindStatic
	root := name
	if strings.HasSuffix(name, "-*") {
		kind = UtilityKindFunctional
		root = strings.TrimSuffix(name, "-*")
	}
	if root == "" || strings.Contains(root, "*") {
		return fmt.Errorf(
			"%s: `@utility %s` is not a valid utility name; expected `name` or `name-*`",
			path, name,
		)
	}

	if collector.utilityRoots[root] == nil {
		collector.utilityRoots[root] = make(map[UtilityKind]bool, 2)
	}
	if collector.utilityRoots[root][kind] {
		if collector.redeclaredUtilityRoots == nil {
			collector.redeclaredUtilityRoots = map[string]bool{}
		}
		collector.redeclaredUtilityRoots[root] = true
	}
	collector.utilityRoots[root][kind] = true
	// Only functional blocks reach the evaluator. A static `@utility` takes no value, so it has no
	// `--value()` to resolve and Compile would reject it by its own first post-condition; its
	// reading is a constant that PropertySort answers directly from the block body. Registering it
	// here anyway would put a definition in the evaluator that can never compile, which reads to a
	// caller as a defect in the evaluator rather than as a shape it does not handle.
	//
	// The body is kept either way, and for the static case that is the whole point: the constant
	// PropertySort answers is the only place a repository's own static utility can get a reading
	// from. `markdown-content` and `typing-dots` are ahra's, they are not in the framework's static
	// table, and NewTable reads them from here.
	//
	// The two kinds are recorded independently, and they must be. `@utility fade-in` and `@utility
	// fade-in-*` are both declared in this repository and they are two different utilities that
	// share a name, not a redefinition: the static reads `[]#1` and the functional resolves a value.
	// Sixteen roots here are that shape. Letting the functional block clear the static body would
	// lose the static reading entirely, which is a class an author can write going unanswered.
	//
	// `utilityRoots` records both kinds for such a root. It used to map a root to one kind, so the
	// second block overwrote the first and the static form was lost: `fade-in` read as functional
	// only, which left it answerable by neither the table nor the evaluator and unanswered on the
	// corpus.
	if kind == UtilityKindFunctional {
		collector.utilityDefinitions = append(collector.utilityDefinitions, &UtilityDefinition{
			Name:  root,
			Nodes: node.Nodes,
		})
		return nil
	}
	collector.staticUtilityNodes[root] = node.Nodes
	return nil
}

// ingestCustomVariant records one `@custom-variant` name.
//
// The name is the first space-separated word of the params: `@custom-variant dark (&:where(.dark
// *))` names `dark`. The selector is deliberately not recorded, because nothing in this port emits
// CSS and a variant's sort position does not depend on what it emits. See the file comment in
// variant_registry.go, where both corpus repositories redefine `dark` and keep the framework's position.
func (collector *stylesheetCollector) ingestCustomVariant(node *Node) {
	parts := segment(text.TrimWhitespace(node.Parameters), ' ')
	if len(parts) == 0 {
		return
	}
	name := text.TrimWhitespace(parts[0])
	// A functional custom variant is written `@custom-variant foo-*`, and the root is the name
	// without the suffix, the same split `@utility` uses.
	name = strings.TrimSuffix(name, "-*")
	if name == "" {
		return
	}
	if !collector.customVariants[name] {
		collector.customVariantOrder = append(collector.customVariantOrder, name)
	}
	collector.customVariants[name] = true
}

// selectorClasses is every class a parsed selector names, at any depth: in a list, a compound, a
// complex selector, or the arguments of `:not(...)` and its kin.
//
// The name is kept as written, escapes and all, which is how upstream's CSS parser reads a class
// selector: `.md\:flex` is the class `md\:flex`, which only a class written with that backslash matches.
func selectorClasses(nodes []SelectorNode) []string {
	var classes []string
	for _, node := range nodes {
		if IsClassSelector(node) {
			classes = append(classes, node.Value[1:])
		}
		classes = append(classes, selectorClasses(node.Nodes)...)
	}
	return classes
}
