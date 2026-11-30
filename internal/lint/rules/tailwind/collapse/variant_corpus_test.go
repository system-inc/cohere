package tailwind

import (
	"encoding/json"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/repository"
)

// The fixture is what the shipped Tailwind 4.3.3 answered about variant ordering, captured
// by internal/lint/rules/tailwind/tools/generate_variant and checked in next to this test.
//
// Measured rather than transcribed, because the two are different claims and `getVariantOrder` is
// where they part. Reading `variants.ts` shows every variant holding an `order` number and invites
// a static table of variant to position; cohere has shipped exactly that table, 145 entries. Asking
// Tailwind says the number a consumer sees is a dense rank assigned per run over only the
// variants that run parsed, with ties collapsed. A transcribed table agrees with Tailwind on any
// corpus whose variant set matches the one it was generated from, which is why a table generated
// from this repository passed on this repository for as long as it did.
//
// The corpus has three halves and needs all three. The repository half is the exit criterion: 2,400
// class lists from two repositories written in cohere, each a theme under testdata and a source tree
// tools/generate_planted_repository draws from it, sorted by Tailwind and compared class by class. One
// of them, the planted theme, adds variants and breakpoints of its own, the per-repository fact this
// port exists to respect. They replaced the lists two consumer repositories wrote when cohere's tests
// stopped reading other repositories (#5wj23dd, #pg78xtp). The synthetic half reaches the pairs a class
// list rarely writes, and one of those pairs is what answers this component's open question. The
// `@custom-variant` half separates a custom variant that appends a new position from one that
// overwrites a framework name in place, which look the same in a stylesheet and behave differently
// in the sort.

type variantOrderCorpus struct {
	TailwindVersion     string             `json:"tailwindVersion"`
	SyntheticCaseCount  int                `json:"syntheticCaseCount"`
	RepositoryCaseCount int                `json:"repositoryCaseCount"`
	Cases               []variantOrderCase `json:"cases"`
}

type variantOrderCase struct {
	Name       string                         `json:"name"`
	Source     string                         `json:"source"`
	Input      string                         `json:"input"`
	EntryPath  string                         `json:"entryPath"`
	Registry   *variantOrderRegistryFixture   `json:"registry"`
	VariantOrd *variantOrderIndicesFixture    `json:"variantOrder"`
	ClassOrder *variantOrderClassOrderFixture `json:"classOrder"`
	ClassLists []variantOrderClassListFixture `json:"classLists"`
}

type variantOrderRegistryFixture struct {
	Entries []struct {
		Name  string            `json:"name"`
		Order int               `json:"order"`
		Kind  ParsedVariantKind `json:"kind"`
	} `json:"entries"`
	CompareFnOrders []int `json:"compareFnOrders"`
}

type variantOrderIndicesFixture struct {
	Size      int `json:"size"`
	Positions []struct {
		Raw     string                    `json:"raw"`
		Variant *variantOrderShapeFixture `json:"variant"`
		Index   *int                      `json:"index"`
	} `json:"positions"`
}

type variantOrderClassOrderFixture struct {
	Ranks []struct {
		ClassName string  `json:"className"`
		Rank      *string `json:"rank"`
	} `json:"ranks"`
	Masks []struct {
		ClassName string  `json:"className"`
		Mask      *string `json:"mask"`
		Variants  []struct {
			Variant *variantOrderShapeFixture `json:"variant"`
			Index   *int                      `json:"index"`
		} `json:"variants"`
	} `json:"masks"`
	Sorted []string `json:"sorted"`
}

type variantOrderClassListFixture struct {
	Name       string                        `json:"name"`
	Classes    []string                      `json:"classes"`
	ClassOrder variantOrderClassOrderFixture `json:"classOrder"`
}

// variantOrderShapeFixture is Tailwind's own description of a parsed variant.
//
// Read into the port's ParsedVariant by variantOrderVariantFromFixture rather than compared field by field,
// because what is under test here is the ordering of variants and not the parsing of them. The
// candidate parser is a sibling component with its own fixture; taking its answers from this
// fixture instead of re-deriving them keeps a parser defect from reading as an ordering defect.
type variantOrderShapeFixture struct {
	Kind     ParsedVariantKind         `json:"kind"`
	Root     string                    `json:"root"`
	Selector string                    `json:"selector"`
	Relative bool                      `json:"relative"`
	Value    *variantOrderValueFixture `json:"value"`
	Modifier *variantOrderValueFixture `json:"modifier"`
	Variant  *variantOrderShapeFixture `json:"variant"`
}

type variantOrderValueFixture struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

func variantOrderVariantFromFixture(fixture *variantOrderShapeFixture) *ParsedVariant {
	if fixture == nil {
		return nil
	}
	variant := &ParsedVariant{
		Kind:     fixture.Kind,
		Root:     fixture.Root,
		Selector: fixture.Selector,
		Relative: fixture.Relative,
		Variant:  variantOrderVariantFromFixture(fixture.Variant),
	}
	if fixture.Value != nil {
		variant.Value = &ParsedVariantValue{Kind: ParsedValueKind(fixture.Value.Kind), Value: fixture.Value.Value}
	}
	if fixture.Modifier != nil {
		variant.Modifier = &ParsedModifier{
			Kind:  ParsedModifierKind(fixture.Modifier.Kind),
			Value: fixture.Modifier.Value,
		}
	}
	return variant
}

func loadVariantOrderCorpus(test *testing.T) variantOrderCorpus {
	test.Helper()

	path := filepath.Join("testdata", "variant_fixtures")
	contents := oracleFixture(test, "variant_fixtures.json")

	var corpus variantOrderCorpus
	if decodeError := json.Unmarshal(contents, &corpus); decodeError != nil {
		test.Fatalf("parse %s: %v", path, decodeError)
	}
	if corpus.TailwindVersion != "4.3.3" {
		test.Fatalf("the fixture was captured from Tailwind %s and this port targets 4.3.3", corpus.TailwindVersion)
	}
	if len(corpus.Cases) == 0 {
		test.Fatal("the fixture holds no cases, so every assertion below would pass vacuously")
	}
	return corpus
}

// variantOrderRegistryFrom rebuilds Tailwind's registry from a fixture.
//
// The order numbers are taken from the fixture rather than reproduced by replaying registrations,
// because replaying them would mean porting the 1,000 lines of `variants.ts` that build CSS in
// order to reach the `variants.static(...)` calls buried in them. What this component owns is what
// the registry does with those numbers, so the numbers are input and the comparison is the test.
//
// The comparison functions are attached here, keyed by order, because the fixture records which
// orders carry one but cannot record the function itself. All four are breakpoint comparisons in a
// default build, and their directions come from `variants.ts`: `max` and `@max` descend, the
// breakpoint group and `@`/`@min` ascend.
func variantOrderRegistryFrom(
	test *testing.T,
	fixture *variantOrderRegistryFixture,
	resolveBreakpoint func(ParsedVariant) (string, bool),
) *VariantRegistry {
	test.Helper()

	registry := NewVariantRegistry()
	descending := map[int]bool{}
	for _, entry := range fixture.Entries {
		registry.registrations[entry.Name] = VariantRegistration{Name: entry.Name, Order: entry.Order, Kind: entry.Kind}
		if entry.Order > registry.lastOrder {
			registry.lastOrder = entry.Order
		}
		if entry.Name == "max" || entry.Name == "@max" {
			descending[entry.Order] = true
		}
	}

	for _, order := range fixture.CompareFnOrders {
		ascending := !descending[order]
		registry.comparisons[order] = func(left ParsedVariant, right ParsedVariant) int {
			leftValue, leftResolves := resolveBreakpoint(left)
			if !leftResolves {
				if ascending {
					return -1
				}
				return 1
			}
			rightValue, rightResolves := resolveBreakpoint(right)
			if !rightResolves {
				if ascending {
					return 1
				}
				return -1
			}
			return CompareBreakpoints(leftValue, rightValue, ascending)
		}
	}

	return registry
}

// TestVariantOrderMatchesTailwind is the differential: every variant order and every class order
// Tailwind reported, reproduced by the port.
//
// The counts are printed on success. A suite that compared twelve answers and one that compared
// twenty thousand look the same as a green line, and this component's whole claim is about a
// population rather than about a handful of cases.
func TestVariantOrderMatchesTailwind(test *testing.T) {
	test.Parallel()
	corpus := loadVariantOrderCorpus(test)

	comparedVariantOrders := 0
	comparedIndices := 0
	comparedClassLists := 0
	comparedMasks := 0
	comparedRanks := 0

	for _, aCase := range corpus.Cases {
		registryFixture := variantOrderRegistryForCase(test, corpus, aCase)
		if registryFixture == nil {
			continue
		}
		resolveBreakpoint := variantOrderBreakpointResolverFor(variantOrderScalesFor(test, aCase))
		registry := variantOrderRegistryFrom(test, registryFixture, resolveBreakpoint)

		if aCase.VariantOrd != nil {
			comparedVariantOrders++
			comparedIndices += checkVariantOrderIndices(test, aCase.Name, registry, aCase.VariantOrd)
		}

		if aCase.ClassOrder != nil {
			comparedClassLists++
			masks, ranks := checkVariantOrderClassOrder(test, aCase.Name, registry, *aCase.ClassOrder)
			comparedMasks += masks
			comparedRanks += ranks
		}

		for _, classList := range aCase.ClassLists {
			comparedClassLists++
			masks, ranks := checkVariantOrderClassOrder(test, classList.Name, registry, classList.ClassOrder)
			comparedMasks += masks
			comparedRanks += ranks
		}
	}

	if comparedIndices == 0 || comparedMasks == 0 {
		test.Fatal("the differential compared nothing, so it cannot have found agreement")
	}

	test.Logf(
		"tailwind %s: %d variant-order cases (%d indices), %d class lists (%d masks, %d ranks)",
		corpus.TailwindVersion, comparedVariantOrders, comparedIndices,
		comparedClassLists, comparedMasks, comparedRanks,
	)
}

// variantOrderRegistryForCase finds the registry a case should be compared under.
//
// A repository's class lists live in a case of their own, separate from the case carrying that
// repository's registry, so the lists are matched back to their repository by name prefix. Falling
// back to the framework registry rather than skipping is deliberate: a synthetic case is built on a
// default design system and has no registry of its own.
func variantOrderRegistryForCase(
	test *testing.T,
	corpus variantOrderCorpus,
	aCase variantOrderCase,
) *variantOrderRegistryFixture {
	test.Helper()

	if aCase.Registry != nil {
		return aCase.Registry
	}
	if aCase.VariantOrd == nil && aCase.ClassOrder == nil && len(aCase.ClassLists) == 0 {
		return nil
	}

	repositoryName := strings.TrimSuffix(aCase.Name, "/class-lists")
	for _, candidate := range corpus.Cases {
		if candidate.Registry != nil && candidate.Name == repositoryName {
			return candidate.Registry
		}
	}
	for _, candidate := range corpus.Cases {
		if candidate.Registry != nil && candidate.Name == "framework-default" {
			return candidate.Registry
		}
	}
	test.Fatalf("%s: no registry to compare under", aCase.Name)
	return nil
}

// variantOrderDefaultBreakpointScale is Tailwind 4.3.3's own `--breakpoint-*`, which every case in the
// fixture inherits, and which a repository case extends with the breakpoints its stylesheet declares.
//
// Hardcoded here and only here, in the test's resolver, never in variant_registry.go. The port reads
// breakpoints from the theme; this table exists so the differential can answer the same question
// without taking a dependency on a sibling component's port.
var variantOrderDefaultBreakpointScale = map[string]string{
	"sm": "40rem", "md": "48rem", "lg": "64rem", "xl": "80rem", "2xl": "96rem",
}

// variantOrderDefaultContainerScale is Tailwind 4.3.3's `--container-*`, for the `@` container-query variants.
var variantOrderDefaultContainerScale = map[string]string{
	"3xs": "16rem", "2xs": "18rem", "xs": "20rem", "sm": "24rem", "md": "28rem",
	"lg": "32rem", "xl": "36rem", "2xl": "42rem", "3xl": "48rem", "4xl": "56rem",
	"5xl": "64rem", "6xl": "72rem", "7xl": "80rem",
}

// variantOrderScaleDeclarationPattern finds a `--breakpoint-*` or `--container-*` declaration in a stylesheet.
var variantOrderScaleDeclarationPattern = regexp.MustCompile(`--(breakpoint|container)-([A-Za-z0-9_-]+)\s*:\s*([^;]+);`)

// variantOrderRelativeImportPattern finds an `@import` of a stylesheet beside the one importing it.
var variantOrderRelativeImportPattern = regexp.MustCompile(`@import\s+['"](\.[^'"]+)['"]`)

// variantOrderScalesFor is the breakpoint and container scales a case was sorted under: the framework's,
// and for a repository case the names its stylesheet adds (the planted theme's `tablet`, `desk` and
// `--container-column`).
//
// Read off the stylesheet's own text, following its relative imports, rather than through the theme port,
// for the reason the default scales are hardcoded: the differential stays independent of the sibling
// component it would otherwise be measuring as well. Text is enough here because a repository case's
// stylesheet is written in cohere and declares these as plain `@theme` keys.
func variantOrderScalesFor(test *testing.T, aCase variantOrderCase) (map[string]string, map[string]string) {
	test.Helper()

	breakpoints := maps.Clone(variantOrderDefaultBreakpointScale)
	containers := maps.Clone(variantOrderDefaultContainerScale)
	if aCase.Source != "repository" || aCase.EntryPath == "" {
		return breakpoints, containers
	}

	visited := map[string]bool{}
	var read func(path string)
	read = func(path string) {
		if visited[path] {
			return
		}
		visited[path] = true
		contents, readError := os.ReadFile(path)
		if readError != nil {
			test.Fatalf("%s: reading %s: %v", aCase.Name, path, readError)
		}
		for _, match := range variantOrderScaleDeclarationPattern.FindAllStringSubmatch(string(contents), -1) {
			scale := breakpoints
			if match[1] == "container" {
				scale = containers
			}
			scale[match[2]] = strings.TrimSpace(match[3])
		}
		for _, match := range variantOrderRelativeImportPattern.FindAllStringSubmatch(string(contents), -1) {
			read(filepath.Join(filepath.Dir(path), filepath.FromSlash(match[1])))
		}
	}
	read(repository.Path(test, aCase.EntryPath))
	return breakpoints, containers
}

// variantOrderBreakpointResolverFor answers what a breakpoint variant resolves to, from the fixture's own data.
//
// Tailwind resolves these through the theme's `--breakpoint` and `--container` namespaces, which
// is a sibling component. Rather than depend on it, the resolver reads the value straight off the
// variant when it is arbitrary and falls back to the case's scale by name, which variantOrderScalesFor
// reads. A name this cannot resolve reports false, which is upstream's own `null` branch and is ordered
// rather than skipped.
func variantOrderBreakpointResolverFor(
	breakpoints map[string]string,
	containers map[string]string,
) func(ParsedVariant) (string, bool) {
	return func(variant ParsedVariant) (string, bool) {
		switch variant.Kind {
		case ParsedVariantKindStatic:
			value, isNamed := breakpoints[variant.Root]
			return value, isNamed
		case ParsedVariantKindFunctional:
			if variant.Value == nil || variant.Modifier != nil && !strings.HasPrefix(variant.Root, "@") {
				return "", false
			}
			if variant.Value.Kind == ParsedValueKindArbitrary {
				if strings.Contains(variant.Value.Value, "var(") {
					return "", false
				}
				return variant.Value.Value, true
			}
			scale := breakpoints
			if strings.HasPrefix(variant.Root, "@") {
				scale = containers
			}
			value, isNamed := scale[variant.Value.Value]
			return value, isNamed
		default:
			return "", false
		}
	}
}

// checkVariantOrderIndices compares the port's dense indices against Tailwind's, for one case.
func checkVariantOrderIndices(
	test *testing.T,
	name string,
	registry *VariantRegistry,
	fixture *variantOrderIndicesFixture,
) int {
	test.Helper()

	variants := make([]ParsedVariant, 0, len(fixture.Positions))
	for _, position := range fixture.Positions {
		if position.Variant == nil {
			continue
		}
		variants = append(variants, *variantOrderVariantFromFixture(position.Variant))
	}

	order := registry.BuildVariantOrder(variants)
	if order.Length() != fixture.Size {
		test.Errorf("%s: the port ordered %d variants and Tailwind ordered %d", name, order.Length(), fixture.Size)
	}

	compared := 0
	for _, position := range fixture.Positions {
		if position.Variant == nil || position.Index == nil {
			continue
		}
		got, hasIndex := order.IndexOf(*variantOrderVariantFromFixture(position.Variant))
		if !hasIndex {
			test.Errorf(
				"%s: the port assigned no index to %q, which Tailwind placed at %d",
				name,
				position.Raw,
				*position.Index,
			)
			continue
		}
		if got != *position.Index {
			test.Errorf("%s: %q is at %d in the port and %d in Tailwind", name, position.Raw, got, *position.Index)
		}
		compared++
	}
	return compared
}

// checkVariantOrderClassOrder compares the port's bitmasks and resulting order against Tailwind's.
//
// Both are compared because they answer different questions. The mask is the mechanism, and two
// ports can agree on every rank in a corpus while building the mask differently. The rank is the
// observable behaviour, and a mask that is right in a way that does not reach the sort is not
// worth much either.
func checkVariantOrderClassOrder(
	test *testing.T,
	name string,
	registry *VariantRegistry,
	fixture variantOrderClassOrderFixture,
) (int, int) {
	test.Helper()

	// Every variant Tailwind saw for this class list, which is the population its dense indices
	// were assigned over. Taking it from the fixture rather than re-parsing keeps this a test of
	// ordering rather than of the sibling parser.
	var population []ParsedVariant
	for _, mask := range fixture.Masks {
		for _, entry := range mask.Variants {
			if entry.Variant == nil {
				continue
			}
			population = append(population, *variantOrderVariantFromFixture(entry.Variant))
		}
	}
	order := registry.BuildVariantOrder(population)

	comparedMasks := 0
	masksByClass := map[string]*big.Int{}
	for _, maskFixture := range fixture.Masks {
		if maskFixture.Mask == nil {
			continue
		}
		variants := make([]ParsedVariant, 0, len(maskFixture.Variants))
		for _, entry := range maskFixture.Variants {
			if entry.Variant == nil {
				continue
			}
			variants = append(variants, *variantOrderVariantFromFixture(entry.Variant))
		}

		got, isComplete := order.VariantBitmask(variants)
		if !isComplete {
			test.Errorf("%s: the port could not build a mask for %q", name, maskFixture.ClassName)
			continue
		}
		want, isNumeric := new(big.Int).SetString(*maskFixture.Mask, 10)
		if !isNumeric {
			test.Fatalf(
				"%s: the fixture holds an unreadable mask %q for %q",
				name,
				*maskFixture.Mask,
				maskFixture.ClassName,
			)
		}
		if got.Cmp(want) != 0 {
			test.Errorf("%s: %q has mask %s in the port and %s in Tailwind", name, maskFixture.ClassName, got, want)
		}
		masksByClass[maskFixture.ClassName] = got
		comparedMasks++
	}

	// Tailwind's own sorted list, reproduced by sorting on the masks alone. Classes whose masks
	// tie keep their relative order from Tailwind's list, which is what isolates this comparison
	// to the variant dimension: the property dimensions that break those ties belong to sibling
	// components and are not under test here.
	sorted := make([]string, 0, len(fixture.Sorted))
	for _, className := range fixture.Sorted {
		if _, hasMask := masksByClass[className]; hasMask {
			sorted = append(sorted, className)
		}
	}
	sort.SliceStable(sorted, func(left int, right int) bool {
		return CompareVariantBitmasks(masksByClass[sorted[left]], masksByClass[sorted[right]]) < 0
	})

	// Tailwind's own list, restricted to the classes that have masks, is what the port's sorted
	// list is compared against position by position.
	expected := make([]string, 0, len(fixture.Sorted))
	for _, className := range fixture.Sorted {
		if _, hasMask := masksByClass[className]; hasMask {
			expected = append(expected, className)
		}
	}

	for index := range sorted {
		if index < len(expected) && expected[index] != sorted[index] {
			test.Errorf(
				"%s: position %d is %q in the port and %q in Tailwind",
				name,
				index,
				sorted[index],
				expected[index],
			)
		}
	}

	return comparedMasks, len(sorted)
}

// variantOrderCorpusSourceTrees are the source trees the repository cases were harvested from, by case name,
// each holding the planted.json tools/generate_planted_repository wrote beside it.
var variantOrderCorpusSourceTrees = map[string]string{
	"planted": filepath.Join("testdata", "planted_repository", "source"),
	"public":  filepath.Join("testdata", "public_repository", "source"),
}

// variantOrderPlantedManifest is what tools/generate_planted_repository records about a tree it wrote.
type variantOrderPlantedManifest struct {
	EntryPoint  string   `json:"entryPoint"`
	Lists       int      `json:"lists"`
	Classes     int      `json:"classes"`
	DeadClasses []string `json:"deadClasses"`
}

// TestCorpusHoldsTheRepositoryClassLists guards the population every count above is a count of.
//
// A fixture that regenerated to zero repository class lists would leave every differential passing
// vacuously and every logged percentage a percentage of nothing. The repositories are generated, so the
// population is known exactly: each repository case holds every list and every class its tree's
// planted.json records, from the theme it records, dead classes included. A fixture harvested from a
// stale tree, or truncated by the harvester's limit, fails here by name.
func TestCorpusHoldsTheRepositoryClassLists(test *testing.T) {
	test.Parallel()
	corpus := loadVariantOrderCorpus(test)

	classListsByRepository := map[string]int{}
	classesByRepository := map[string]int{}
	writtenByRepository := map[string]map[string]bool{}
	entryPathByRepository := map[string]string{}
	for _, aCase := range corpus.Cases {
		if aCase.Source != "repository" || len(aCase.ClassLists) == 0 {
			continue
		}
		repositoryName := strings.TrimSuffix(aCase.Name, "/class-lists")
		entryPathByRepository[repositoryName] = aCase.EntryPath
		writtenByRepository[repositoryName] = map[string]bool{}
		for _, classList := range aCase.ClassLists {
			classListsByRepository[repositoryName]++
			classesByRepository[repositoryName] += len(classList.Classes)
			for _, className := range classList.Classes {
				writtenByRepository[repositoryName][className] = true
			}
		}
	}

	if len(classListsByRepository) != len(variantOrderCorpusSourceTrees) {
		test.Fatalf("the corpus holds class lists from %d repositories and the generated corpus is %d",
			len(classListsByRepository), len(variantOrderCorpusSourceTrees))
	}
	for repositoryName, sourceTree := range variantOrderCorpusSourceTrees {
		path := filepath.Join(sourceTree, "planted.json")
		contents, readError := os.ReadFile(path)
		if readError != nil {
			test.Fatalf("read %s: %v", path, readError)
		}
		var manifest variantOrderPlantedManifest
		if decodeError := json.Unmarshal(contents, &manifest); decodeError != nil {
			test.Fatalf("parse %s: %v", path, decodeError)
		}

		test.Logf("%s: %d class lists, %d classes", repositoryName, classListsByRepository[repositoryName],
			classesByRepository[repositoryName])
		if manifest.Lists < 1000 {
			test.Errorf("%s records only %d class lists, which is too few to measure agreement on",
				path, manifest.Lists)
		}
		if classListsByRepository[repositoryName] != manifest.Lists ||
			classesByRepository[repositoryName] != manifest.Classes {
			test.Errorf("%s holds %d class lists and %d classes, and its tree holds %d and %d",
				repositoryName, classListsByRepository[repositoryName], classesByRepository[repositoryName],
				manifest.Lists, manifest.Classes)
		}
		if entryPathByRepository[repositoryName] != manifest.EntryPoint {
			test.Errorf("%s was sorted against %s, and its tree was drawn from %s",
				repositoryName, entryPathByRepository[repositoryName], manifest.EntryPoint)
		}
		for _, dead := range manifest.DeadClasses {
			if !writtenByRepository[repositoryName][dead] {
				test.Errorf("%s planted the dead class %q and the fixture never harvested it", repositoryName, dead)
			}
		}
	}
}
