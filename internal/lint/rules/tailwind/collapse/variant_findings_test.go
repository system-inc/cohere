package tailwind

import (
	"fmt"
	"math/big"
	"testing"
)

// TestVariantBitmaskIsNotDepthFirst is the answer to this component's open question, and it is a
// divergence.
//
// enforce_consistent_class_order.go compares variants segment by segment and applies an explicit
// rule before any segment is read: "Depth first: every single variant precedes every stacked one,
// whatever they start with." That rule was arrived at by fixture failure, and its comment names the
// evidence honestly as four real class lists.
//
// Tailwind implements no such rule. `compile.ts` sets one bit per variant in a mask and
// compares the masks numerically, so a class's position is decided by its highest-ranked variant
// and only ties on that are broken lower down. A stacked variant whose members all rank low
// therefore sorts before a single variant that ranks high.
//
// Measured on Tailwind: `group-hover:disabled:` carries bits 0 and 2, mask 5. `dark:` carries bit
// 3, mask 8. The stacked class sorts first, and the depth-first rule puts it second.
func TestVariantBitmaskIsNotDepthFirst(test *testing.T) {
	test.Parallel()
	corpus := loadVariantOrderCorpus(test)

	var probe *variantOrderCase
	for index, aCase := range corpus.Cases {
		if aCase.Name == "class-order/stacked-against-single" {
			probe = &corpus.Cases[index]
			break
		}
	}
	if probe == nil || probe.ClassOrder == nil {
		test.Fatal("the fixture no longer holds the stacked-against-single case, which is what this assertion measures")
	}

	if len(probe.ClassOrder.Sorted) != 2 {
		test.Fatalf("expected two classes, got %v", probe.ClassOrder.Sorted)
	}

	stacked := "group-hover:disabled:flex"
	single := "dark:flex"
	if probe.ClassOrder.Sorted[0] != stacked || probe.ClassOrder.Sorted[1] != single {
		test.Fatalf(
			"Tailwind no longer sorts the stacked variant first: got %v. If Tailwind changed this, "+
				"the divergence this test records has closed and the finding needs rewriting rather "+
				"than the assertion flipping",
			probe.ClassOrder.Sorted,
		)
	}

	// The mechanism, not just the outcome: the stacked class's mask must be numerically smaller
	// despite naming more variants. Asserting only the order would pass for a port that happened to
	// be depth-last rather than mask-ordered.
	masks := map[string]*big.Int{}
	for _, mask := range probe.ClassOrder.Masks {
		if mask.Mask == nil {
			continue
		}
		value, _ := new(big.Int).SetString(*mask.Mask, 10)
		masks[mask.ClassName] = value
	}
	if masks[stacked] == nil || masks[single] == nil {
		test.Fatal("both classes should have masks")
	}
	if masks[stacked].BitLen() >= masks[single].BitLen() {
		test.Errorf(
			"the stacked class should carry only lower bits: %s is %s and %s is %s",
			stacked, masks[stacked], single, masks[single],
		)
	}
	if CompareVariantBitmasks(masks[stacked], masks[single]) >= 0 {
		test.Errorf("mask comparison should place %s first", stacked)
	}
}

// TestDepthFirstDisagreesWithTailwindOnTheCorpus quantifies the divergence.
//
// The open question this component was dispatched to answer is whether the segment comparison that
// enforce_consistent_class_order.go used to carry and upstream's bitmask are the same rule. They are
// not, and a disagreement is only worth reporting with a population attached, so this walks every
// ordered pair in every class list in the corpus and counts the pairs on which a depth-first rule and
// the mask comparison disagree.
//
// The count is logged rather than asserted to be zero, because a nonzero count is the finding. What
// is asserted is that the corpus was actually walked and that the disagreement is real on at least
// the synthetic probes, so a future change that silently emptied the corpus could not read as
// agreement.
//
// # This measures a rule, not the shipped code, and that stayed true on purpose
//
// #4q5dsn3 swapped the rule onto the live design system, so the depth-first comparison this counts
// against no longer ships anywhere: `compareVariants`, `variantSegments` and the rest of that path
// were deleted with it. What this test compares is a depth-first rule reimplemented here, in the loop
// below, against Tailwind's masks from the fixture.
//
// It is kept in that form rather than repointed at the new code, because the two answer different
// questions and both are worth keeping. This one is the standing statement that depth-first is wrong
// and by how much: 15 pairs of 4,265, the number #nr3wtj1 filed. Repointing it at the live sort would
// turn it into a second copy of
// `internal/rules/tailwind`'s TestClassOrderLiveMatchesTailwindOverTheCorpus, which measures the
// shipped path over the same corpus and reports 0 of 28,133, and this file would lose the record of
// what the divergence was.
//
// So a nonzero count here is correct and expected forever. A zero would mean the corpus lost its
// stacked-variant cases, which is what the assertion at the bottom exists to catch.
func TestDepthFirstDisagreesWithTailwindOnTheCorpus(test *testing.T) {
	test.Parallel()
	corpus := loadVariantOrderCorpus(test)

	comparedPairs := 0
	disagreeingPairs := 0
	disagreeingLists := 0
	var examples []string

	for _, aCase := range corpus.Cases {
		classOrders := []struct {
			name    string
			fixture variantOrderClassOrderFixture
		}{}
		if aCase.ClassOrder != nil {
			classOrders = append(classOrders, struct {
				name    string
				fixture variantOrderClassOrderFixture
			}{aCase.Name, *aCase.ClassOrder})
		}
		for _, classList := range aCase.ClassLists {
			classOrders = append(classOrders, struct {
				name    string
				fixture variantOrderClassOrderFixture
			}{classList.Name, classList.ClassOrder})
		}

		for _, classOrder := range classOrders {
			depthByClass := map[string]int{}
			maskByClass := map[string]*big.Int{}
			for _, mask := range classOrder.fixture.Masks {
				if mask.Mask == nil {
					continue
				}
				value, isNumeric := new(big.Int).SetString(*mask.Mask, 10)
				if !isNumeric {
					continue
				}
				maskByClass[mask.ClassName] = value
				depthByClass[mask.ClassName] = len(mask.Variants)
			}

			listDisagrees := false
			ordered := classOrder.fixture.Sorted
			for left := 0; left < len(ordered); left++ {
				for right := left + 1; right < len(ordered); right++ {
					leftClass, rightClass := ordered[left], ordered[right]
					leftMask, leftHasMask := maskByClass[leftClass]
					rightMask, rightHasMask := maskByClass[rightClass]
					if !leftHasMask || !rightHasMask {
						continue
					}
					// Only pairs the mask actually separates are counted. A pair Tailwind ties on
					// is decided by properties, which is a different component's dimension, and
					// counting it here would dilute the measurement with pairs neither rule claims.
					if CompareVariantBitmasks(leftMask, rightMask) == 0 {
						continue
					}
					comparedPairs++

					// The depth-first rule as enforce_consistent_class_order.go states it: fewer
					// variant segments sorts first, whatever they are.
					leftDepth, rightDepth := depthByClass[leftClass], depthByClass[rightClass]
					if leftDepth == rightDepth {
						continue
					}
					depthFirstPutsLeftFirst := leftDepth < rightDepth
					// Tailwind put leftClass first, by construction of `ordered`.
					if !depthFirstPutsLeftFirst {
						disagreeingPairs++
						listDisagrees = true
						if len(examples) < 8 {
							examples = append(examples, fmt.Sprintf(
								"%s: Tailwind puts %q (mask %s, %d variants) before %q (mask %s, %d variants); depth-first reverses them",
								classOrder.name, leftClass, leftMask, leftDepth, rightClass, rightMask, rightDepth,
							))
						}
					}
				}
			}
			if listDisagrees {
				disagreeingLists++
			}
		}
	}

	if comparedPairs == 0 {
		test.Fatal("no separable pairs were compared, so this measured nothing")
	}

	test.Logf(
		"depth-first vs Tailwind's bitmask: %d disagreeing pairs of %d separable pairs (%.4f%%), across %d class lists",
		disagreeingPairs, comparedPairs, 100*float64(disagreeingPairs)/float64(comparedPairs), disagreeingLists,
	)
	for _, example := range examples {
		test.Log("  " + example)
	}

	if disagreeingPairs == 0 {
		test.Error(
			"depth-first agreed with Tailwind on every pair in the corpus, which contradicts the " +
				"synthetic probe in TestVariantBitmaskIsNotDepthFirst. Either the corpus lost its " +
				"stacked-variant cases or the mask comparison stopped being a mask comparison",
		)
	}
}

// TestRegistrationOrderIsSharedWithinAGroup pins the tie that `Variants.group` creates.
//
// In a default build `sm`, `md`, `lg`, `xl`, `2xl` and `min` all hold one order number, and four
// order numbers carry comparison functions. A port that gave each breakpoint its own position would
// pass every test built from a default theme and diverge on any repository that redefines a
// breakpoint, which is the per-repository failure this whole port exists to remove.
func TestRegistrationOrderIsSharedWithinAGroup(test *testing.T) {
	test.Parallel()
	corpus := loadVariantOrderCorpus(test)

	var framework *variantOrderRegistryFixture
	for _, aCase := range corpus.Cases {
		if aCase.Name == "framework-default" && aCase.Registry != nil {
			framework = aCase.Registry
			break
		}
	}
	if framework == nil {
		test.Fatal("the fixture no longer holds the framework-default registry")
	}

	orderByName := map[string]int{}
	namesByOrder := map[int][]string{}
	for _, entry := range framework.Entries {
		orderByName[entry.Name] = entry.Order
		namesByOrder[entry.Order] = append(namesByOrder[entry.Order], entry.Name)
	}

	breakpoints := []string{"sm", "md", "lg", "xl", "2xl", "min"}
	shared, isRegistered := orderByName["sm"]
	if !isRegistered {
		test.Fatal("`sm` is not registered, so the breakpoint group is gone")
	}
	for _, name := range breakpoints {
		order, isRegistered := orderByName[name]
		if !isRegistered {
			test.Errorf("%q is not registered", name)
			continue
		}
		if order != shared {
			test.Errorf(
				"%q holds order %d and `sm` holds %d, so the group no longer shares one number",
				name,
				order,
				shared,
			)
		}
	}

	if len(framework.CompareFnOrders) == 0 {
		test.Fatal("no order carries a comparison function, so every shared-order group would tie")
	}
	carriesComparison := false
	for _, order := range framework.CompareFnOrders {
		if order == shared {
			carriesComparison = true
		}
	}
	if !carriesComparison {
		test.Errorf(
			"the breakpoint group holds order %d and the comparison functions are registered against %v, "+
				"so the breakpoints would tie and their classes interleave",
			shared, framework.CompareFnOrders,
		)
	}
}

// TestCustomVariantOverridingAFrameworkNameKeepsItsOrder pins the per-repository behaviour, and it
// is the opposite of what the task description assumed.
//
// A `@custom-variant` under a new name appends a position past the framework's last, and genuinely
// changes what a repository's classes sort against. A `@custom-variant` that reuses a framework
// name overwrites the registration in place: `Variants.set` assigns kind, applyFn and compounds
// onto the existing record and never touches `order`.
//
// The fixture's `custom-variant/custom-variant-overrides-framework` case does the second kind: its
// `@custom-variant dark` completely replaces the CSS `dark:` emits, and leaves its sort position
// exactly where the framework put it. Its variant registry is therefore identical to the
// framework's, which is a real finding rather than a missing measurement: for ordering purposes an
// overriding custom variant is invisible.
func TestCustomVariantOverridingAFrameworkNameKeepsItsOrder(test *testing.T) {
	test.Parallel()
	corpus := loadVariantOrderCorpus(test)

	registries := map[string]*variantOrderRegistryFixture{}
	for index, aCase := range corpus.Cases {
		if aCase.Registry != nil {
			registries[aCase.Name] = corpus.Cases[index].Registry
		}
	}

	framework := registries["framework-default"]
	if framework == nil {
		test.Fatal("the fixture no longer holds the framework-default registry")
	}
	frameworkOrders := map[string]int{}
	for _, entry := range framework.Entries {
		frameworkOrders[entry.Name] = entry.Order
	}

	overriding := registries["custom-variant/custom-variant-overrides-framework"]
	if overriding == nil {
		test.Fatal("the fixture no longer holds the overriding-custom-variant case")
	}
	for _, entry := range overriding.Entries {
		frameworkOrder, isFramework := frameworkOrders[entry.Name]
		if !isFramework {
			test.Errorf("overriding `dark` should register no new name, but %q appeared", entry.Name)
			continue
		}
		if entry.Order != frameworkOrder {
			test.Errorf(
				"%q moved from order %d to %d when `dark` was overridden",
				entry.Name,
				frameworkOrder,
				entry.Order,
			)
		}
	}
	if len(overriding.Entries) != len(framework.Entries) {
		test.Errorf("overriding a framework variant changed the registry size from %d to %d",
			len(framework.Entries), len(overriding.Entries))
	}

	newName := registries["custom-variant/custom-variant-new-name"]
	if newName == nil {
		test.Fatal("the fixture no longer holds the new-name-custom-variant case")
	}
	if len(newName.Entries) != len(framework.Entries)+1 {
		test.Fatalf("a new custom variant should append exactly one registration, got %d against %d",
			len(newName.Entries), len(framework.Entries))
	}
	appended := ""
	appendedOrder := 0
	for _, entry := range newName.Entries {
		if _, isFramework := frameworkOrders[entry.Name]; !isFramework {
			appended = entry.Name
			appendedOrder = entry.Order
		}
	}
	if appended != "sidebar" {
		test.Fatalf("expected `sidebar` to be appended, got %q", appended)
	}
	highestFramework := 0
	for _, order := range frameworkOrders {
		if order > highestFramework {
			highestFramework = order
		}
	}
	if appendedOrder <= highestFramework {
		test.Errorf(
			"a new custom variant should append past the framework's last order %d, but `sidebar` took %d",
			highestFramework, appendedOrder,
		)
	}

	// The repositories, asserted rather than assumed: this is the claim that a per-repository port is
	// needed at all. The planted theme overrides `dark`, which stays where the framework put it, adds
	// `compact` and `pressed`, which append past the framework's last order, and adds the breakpoints
	// `tablet` and `desk`, which join the framework's breakpoint group rather than appending. The public
	// theme declares no variant, so its registry is the framework's.
	planted := registries["planted"]
	public := registries["public"]
	if planted == nil || public == nil {
		test.Fatal("the fixture no longer holds the planted and public repository registries")
	}
	plantedOrders := map[string]int{}
	for _, entry := range planted.Entries {
		plantedOrders[entry.Name] = entry.Order
	}
	for name, order := range frameworkOrders {
		if plantedOrders[name] != order {
			test.Errorf("the planted theme moved %q from order %d to %d", name, order, plantedOrders[name])
		}
	}
	for _, name := range []string{"compact", "pressed"} {
		if plantedOrders[name] <= highestFramework {
			test.Errorf("the planted theme's %q holds order %d, not past the framework's last %d",
				name, plantedOrders[name], highestFramework)
		}
	}
	for _, name := range []string{"tablet", "desk"} {
		if order, isRegistered := plantedOrders[name]; !isRegistered || order != frameworkOrders["sm"] {
			test.Errorf("the planted theme's breakpoint %q holds order %d, not the breakpoint group's %d",
				name, order, frameworkOrders["sm"])
		}
	}
	if len(planted.Entries) != len(framework.Entries)+4 || len(public.Entries) != len(framework.Entries) {
		test.Errorf("the planted theme registers %d variants and the public theme %d against the framework's %d; "+
			"want four more on the planted theme and none on the public one",
			len(planted.Entries), len(public.Entries), len(framework.Entries))
	}
}

// TestVariantOrderIsRunScoped is the known-dirty control for the shipped table.
//
// A static variant-to-position table is the shape cohere ships today and the shape this component
// argues against. The argument is only sound if Tailwind's index genuinely moves, so this asserts
// it does: the same variant must receive different indices in two runs whose populations differ.
//
// Without this, every other assertion here would still pass against a port that memoized one
// global order and got lucky on a corpus.
func TestVariantOrderIsRunScoped(test *testing.T) {
	test.Parallel()
	corpus := loadVariantOrderCorpus(test)

	indicesByCase := map[string]int{}
	for _, aCase := range corpus.Cases {
		if aCase.VariantOrd == nil {
			continue
		}
		for _, position := range aCase.VariantOrd.Positions {
			if position.Raw == "hover" && position.Index != nil {
				indicesByCase[aCase.Name] = *position.Index
			}
		}
	}

	if len(indicesByCase) < 2 {
		test.Fatalf("`hover` appears in %d cases, which cannot show a difference", len(indicesByCase))
	}

	distinct := map[int]bool{}
	for _, index := range indicesByCase {
		distinct[index] = true
	}
	if len(distinct) < 2 {
		test.Errorf(
			"`hover` received index %v in every case, so the order would be expressible as a static "+
				"table and this component's premise is wrong",
			indicesByCase,
		)
	}

	// And the port reproduces the movement rather than only Tailwind exhibiting it.
	var framework *variantOrderRegistryFixture
	for _, aCase := range corpus.Cases {
		if aCase.Name == "framework-default" && aCase.Registry != nil {
			framework = aCase.Registry
		}
	}
	registry := variantOrderRegistryFrom(test, framework, func(ParsedVariant) (string, bool) { return "", false })

	small := registry.BuildVariantOrder([]ParsedVariant{
		{Kind: ParsedVariantKindStatic, Root: "hover"},
		{Kind: ParsedVariantKindStatic, Root: "focus"},
	})
	large := registry.BuildVariantOrder([]ParsedVariant{
		{Kind: ParsedVariantKindStatic, Root: "hover"},
		{Kind: ParsedVariantKindStatic, Root: "focus"},
		{
			Kind:    ParsedVariantKindCompound,
			Root:    "group",
			Variant: &ParsedVariant{Kind: ParsedVariantKindStatic, Root: "hover"},
		},
	})

	smallIndex, _ := small.IndexOf(ParsedVariant{Kind: ParsedVariantKindStatic, Root: "hover"})
	largeIndex, _ := large.IndexOf(ParsedVariant{Kind: ParsedVariantKindStatic, Root: "hover"})
	if smallIndex == largeIndex {
		test.Errorf(
			"the port gave `hover` index %d in both a two-variant and a three-variant run, so it is "+
				"not reproducing the dense reindex",
			smallIndex,
		)
	}
}
