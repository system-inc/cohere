package tailwind

import (
	"fmt"
	"testing"
)

// TestTiedVariantsShareAnIndex pins the tie collapse in `getVariantOrder`.
//
// Upstream advances the index only when `compare` says the next variant differs from the previous
// one, so two variants that compare equal share a bit. A port that assigned an index per variant
// would produce masks one bit too wide for every tie, which shifts every higher variant's bit and
// reorders classes that have nothing to do with the tie.
//
// Reaching an actual tie takes more than a shared registration order, and this test asserted the
// wrong thing before it was measured against Tailwind. `Variants.group` gives its members one
// order number, but `compare` continues past the order to the root name, so two differently-named
// roots in one group still separate. Measured on Tailwind, `sm` through `2xl` share order 64 and
// receive five distinct indices. A tie needs two variants that compare equal all the way down,
// which is what a group whose comparison function returns zero produces.
func TestTiedVariantsShareAnIndex(test *testing.T) {
	test.Parallel()
	registry := NewVariantRegistry()
	// A comparison function that ties every member, which is what a real tie looks like. Upstream
	// reaches this state through `compareBreakpointVariants` when two breakpoints resolve to the
	// same value.
	registry.Group(func() {
		registry.Register("alpha", ParsedVariantKindStatic)
		registry.Register("beta", ParsedVariantKindStatic)
	}, func(ParsedVariant, ParsedVariant) int { return 0 })
	registry.Register("gamma", ParsedVariantKindStatic)

	alpha, _ := registry.Get("alpha")
	beta, _ := registry.Get("beta")
	gamma, _ := registry.Get("gamma")
	if alpha.Order != beta.Order {
		test.Fatalf("a group should share one order, got %d and %d", alpha.Order, beta.Order)
	}
	if gamma.Order <= alpha.Order {
		test.Fatalf("a registration after a group should append past it, got %d against %d", gamma.Order, alpha.Order)
	}

	order := registry.BuildVariantOrder([]ParsedVariant{
		{Kind: ParsedVariantKindStatic, Root: "alpha"},
		{Kind: ParsedVariantKindStatic, Root: "beta"},
		{Kind: ParsedVariantKindStatic, Root: "gamma"},
	})

	alphaIndex, _ := order.IndexOf(ParsedVariant{Kind: ParsedVariantKindStatic, Root: "alpha"})
	betaIndex, _ := order.IndexOf(ParsedVariant{Kind: ParsedVariantKindStatic, Root: "beta"})
	gammaIndex, _ := order.IndexOf(ParsedVariant{Kind: ParsedVariantKindStatic, Root: "gamma"})

	if alphaIndex != betaIndex {
		test.Errorf(
			"variants whose comparison returns zero should share an index, got %d and %d",
			alphaIndex,
			betaIndex,
		)
	}
	if gammaIndex != alphaIndex+1 {
		test.Errorf(
			"the index should advance by one past a tie, so `gamma` should be %d and it is %d",
			alphaIndex+1, gammaIndex,
		)
	}
}

// TestReRegisteringAVariantKeepsItsOrder pins `Variants.set`'s update branch directly.
//
// The fixture cannot reach this. It supplies order numbers Tailwind already computed, so every
// differential assertion in variant_corpus_test.go passes whether Register preserves an order or
// reassigns one. Only a unit test exercises the branch, and the branch is what makes
// `@custom-variant dark (...)` change the selector `dark:` emits without moving where `dark:` sorts.
//
// Upstream is explicit: the update path is `Object.assign(existing, { kind, applyFn, compounds })`
// and `order` is not among the assigned keys. A port that re-derived the order on every
// registration would push every overridden framework variant to the end of the sort, which is a
// reordering of the whole class list for a stylesheet that only meant to restyle one variant.
func TestReRegisteringAVariantKeepsItsOrder(test *testing.T) {
	test.Parallel()
	registry := NewVariantRegistry()
	registry.Register("first", ParsedVariantKindStatic)
	registry.Register("second", ParsedVariantKindStatic)
	registry.Register("third", ParsedVariantKindStatic)

	first, _ := registry.Get("first")
	originalOrder := first.Order

	// The `@custom-variant first (...)` case: same name, re-registered.
	registry.Register("first", ParsedVariantKindStatic)

	updated, isRegistered := registry.Get("first")
	if !isRegistered {
		test.Fatal("re-registering should not remove the variant")
	}
	if updated.Order != originalOrder {
		test.Errorf(
			"re-registering moved `first` from order %d to %d, so overriding a framework variant "+
				"would reorder every class that uses it",
			originalOrder, updated.Order,
		)
	}

	third, _ := registry.Get("third")
	if updated.Order >= third.Order {
		test.Errorf(
			"`first` should still precede `third`, but holds order %d against %d",
			updated.Order, third.Order,
		)
	}
	if len(registry.Registrations()) != 3 {
		test.Errorf("re-registering should not add a registration, got %d", len(registry.Registrations()))
	}

	// The kind is updated even though the order is not, which is the other half of the assignment.
	registry.Register("second", ParsedVariantKindFunctional)
	second, _ := registry.Get("second")
	if second.Kind != ParsedVariantKindFunctional {
		test.Errorf("re-registering should update the kind, got %q", second.Kind)
	}
}

// TestSharedRegistrationOrderStillSeparatesByRoot is the known-dirty control for the tie above.
//
// Without it, a port that collapsed every shared-order group into one index would pass
// TestTiedVariantsShareAnIndex and be wrong about all five breakpoints. Tailwind gives `sm`
// through `2xl` five distinct indices despite one shared order, because `compare` continues to the
// root name when no comparison function is registered.
func TestSharedRegistrationOrderStillSeparatesByRoot(test *testing.T) {
	test.Parallel()
	registry := NewVariantRegistry()
	registry.Group(func() {
		registry.Register("alpha", ParsedVariantKindStatic)
		registry.Register("beta", ParsedVariantKindStatic)
	}, nil)

	order := registry.BuildVariantOrder([]ParsedVariant{
		{Kind: ParsedVariantKindStatic, Root: "alpha"},
		{Kind: ParsedVariantKindStatic, Root: "beta"},
	})

	alphaIndex, _ := order.IndexOf(ParsedVariant{Kind: ParsedVariantKindStatic, Root: "alpha"})
	betaIndex, _ := order.IndexOf(ParsedVariant{Kind: ParsedVariantKindStatic, Root: "beta"})
	if alphaIndex == betaIndex {
		test.Errorf(
			"a shared order with no comparison function should still separate by root, but both took "+
				"index %d, which would collapse the five breakpoints onto one bit",
			alphaIndex,
		)
	}
}

// TestCompareBreakpointsBucketsByUnit pins the two behaviours of compareBreakpoints a reader would
// not predict.
//
// Bucketing strips digits and dots, so values in different units never compare numerically at all:
// `40rem` and `1024px` bucket as `rem` and `px` and sort alphabetically. And a value that parses to
// no number falls back to a string comparison, which is upstream's `Number.isNaN` branch.
func TestCompareBreakpointsBucketsByUnit(test *testing.T) {
	test.Parallel()
	testCases := []struct {
		name      string
		left      string
		right     string
		ascending bool
		wantFirst string
		why       string
	}{
		{
			name: "same unit ascending", left: "40rem", right: "64rem", ascending: true,
			wantFirst: "40rem", why: "same bucket, so the numbers decide",
		},
		{
			name: "same unit descending", left: "40rem", right: "64rem", ascending: false,
			wantFirst: "64rem", why: "`max-*` descends",
		},
		{
			name: "different units sort by unit name", left: "1024px", right: "40rem", ascending: true,
			wantFirst: "1024px", why: "`px` < `rem` alphabetically, and the numbers are never compared",
		},
		{
			name: "unit name beats magnitude", left: "9999px", right: "1rem", ascending: true,
			wantFirst: "9999px", why: "bucketing happens before any numeric comparison",
		},
		{
			name: "css functions fall back to text", left: "calc(100%-1rem)", right: "calc(100%-2rem)", ascending: true,
			wantFirst: "calc(100%-1rem)", why: "neither parses to a number, so upstream compares the strings",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			order := CompareBreakpoints(testCase.left, testCase.right, testCase.ascending)
			if order == 0 {
				test.Fatalf(
					"%q and %q tied, which Tailwind does not do for distinct values",
					testCase.left,
					testCase.right,
				)
			}
			first := testCase.left
			if order > 0 {
				first = testCase.right
			}
			if first != testCase.wantFirst {
				test.Errorf("expected %q first because %s, got %q", testCase.wantFirst, testCase.why, first)
			}
			// Antisymmetry, because a comparator that is not antisymmetric makes sort.Slice's
			// behaviour undefined rather than merely wrong.
			if reversed := CompareBreakpoints(testCase.right, testCase.left, testCase.ascending); reversed != -order {
				test.Errorf("the comparison is not antisymmetric: %d one way and %d the other", order, reversed)
			}
		})
	}
}

// TestBitmaskExceedsSixtyFourBits is the known-dirty control for the mask's width.
//
// A `uint64` mask is the obvious choice and it is wrong. The dense index counts distinct variants
// in one class list's population, and a large repository reaches well past 64. A `uint64` port
// would shift past the word width, which in Go silently yields zero rather than trapping, so the
// class would carry no bit at all and sort as though it had no variants.
func TestBitmaskExceedsSixtyFourBits(test *testing.T) {
	test.Parallel()
	registry := NewVariantRegistry()
	var variants []ParsedVariant
	for index := 0; index < 100; index++ {
		name := fmt.Sprintf("variant%03d", index)
		registry.Register(name, ParsedVariantKindStatic)
		variants = append(variants, ParsedVariant{Kind: ParsedVariantKindStatic, Root: name})
	}

	order := registry.BuildVariantOrder(variants)
	if order.Length() != 100 {
		test.Fatalf("expected 100 distinct variants, got %d", order.Length())
	}

	highest := variants[len(variants)-1]
	mask, isComplete := order.VariantBitmask([]ParsedVariant{highest})
	if !isComplete {
		test.Fatal("the highest variant should have an index")
	}
	if mask.BitLen() <= 64 {
		test.Errorf("the mask should exceed 64 bits, got %d bits for %s", mask.BitLen(), mask)
	}
	if mask.Sign() == 0 {
		test.Error("the mask is zero, which is what a uint64 shift past the word width would produce")
	}
}
