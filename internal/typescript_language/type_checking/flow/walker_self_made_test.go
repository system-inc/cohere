package flow

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// widensAMutableSlot is a judge that finds a slot wrong where the wider type can write what the narrower can't read, as
// invariant-mutable's does, and goes into everything.
func widensAMutableSlot(walker *Walker) Judge {
	return func(pair Pair) (bool, bool) {
		return pair.Mutable && !walker.IsAssignable(pair.Target, pair.Source), true
	}
}

// eachOf is line once for each of count, with a number in place of every #.
func eachOf(count int, line string) string {
	var text strings.Builder
	for number := range count {
		text.WriteString(strings.ReplaceAll(line, "#", strconv.Itoa(number)))
	}
	return text.String()
}

// TestAWalkOfATypeThatMakesItselfEnds: eight methods that hand back their own type around another take a walk that goes
// on over ten thousand pairs. One that stops at the third in a row judges a pair for each way there and no more. Each
// row says how many a walk that goes on judges at least, so a bound that nothing would pass shows. They are counts, so
// no machine's speed is in them.
func TestAWalkOfATypeThatMakesItselfEnds(test *testing.T) {
	test.Parallel()
	const methods = 8
	// The first shape has a held value, a pair for each method and one for each method's return. A shape one of them
	// gives has one more, the value inside the wrapping.
	const first = 1 + 2*methods
	const chained = 1 + first + methods*(first+1)
	const wraps = "    wrap#(): Shape<{ readonly in#: Held }>;\n"
	const uses = "    readonly use#: (shape: "
	const wrapped = "<{ readonly in#: Held }>) => void;\n"
	const ringOf = 8
	for name, row := range map[string]struct {
		declarations   string
		source, target string
		atMost         int
		goingOn        int
	}{
		"an interface": {
			"interface Shape<Held> {\n    readonly held: Held;\n" + eachOf(methods, wraps) + "}", "Shape", "Shape",
			chained, 10000,
		},
		"a type literal under an alias": {
			"type Shape<Held> = {\n    readonly held: Held;\n" + eachOf(methods, wraps) + "};", "Shape", "Shape",
			chained, 10000,
		},
		// A step into a parameter swaps the two sides, so there the class is the target and the interface the source.
		"a class seen as an interface, by its parameters": {
			"interface Shape<Held> {\n" + eachOf(methods, uses+"Shape"+wrapped) +
				"}\ndeclare class Made<Held> {\n" + eachOf(methods, uses+"Made"+wrapped) + "}",
			"Made", "Shape", 1 + 2*methods + 2*methods*methods, 5000,
		},
		// Each is met by many ways, and going into it by every one would take several times the pairs.
		"a ring that holds itself": {
			eachOf(ringOf, "interface Ring#<Held> {\n    readonly held: Held;\n"+
				"    readonly wrapped: Ring#<{ readonly in#: Held }>;\n"+
				eachOf(ringOf, "    readonly to#: Ring#<Held>;\n")+"}\n"),
			"Ring0", "Ring0", 3500, 2000,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			withTypes(test, row.declarations, map[string]string{
				"source": row.source + "<{ readonly value: T; readonly more: 1 }>",
				"target": row.target + "<{ readonly value: T }>",
			}, func(typeChecker *checker.Checker, named func(name string) *checker.Type) {
				judges := func(options WalkOptions) int {
					judged := 0
					NewWalker(typeChecker).WalkWith(Site{Source: named("source"), Target: named("target")},
						func(Pair) (bool, bool) { judged++; return false, true }, options)
					return judged
				}
				if judged := judges(WalkOptions{Methods: true, StopsAtSelfMade: true}); judged > row.atMost {
					test.Errorf("the walk judged %d pairs, want %d at most", judged, row.atMost)
				}
				if judged := judges(WalkOptions{Methods: true}); judged < row.goingOn {
					test.Errorf("a walk that goes on judged %d pairs, want %d at least", judged, row.goingOn)
				}
			})
		})
	}
}

// TestWhatStoppedAWalkIsKnownOfAPairMetAsBuiltAndAsHeld: a pair just built and the same pair held are two entries, and
// the held one's parts are left as the built one's were. So what stopped the walk in the first stops it in the second,
// and in whatever holds the second, and each is walked again where it's met with nothing around it.
func TestWhatStoppedAWalkIsKnownOfAPairMetAsBuiltAndAsHeld(test *testing.T) {
	test.Parallel()
	const declarations = `interface Animal { readonly name: string }
interface Dog extends Animal { readonly bark: string }
interface DogPen { pet: Dog }
interface AnimalPen { pet: Animal }
type RestType<All extends readonly unknown[]> = All extends readonly [unknown, ...infer Later] ? Later : [];
interface Box<Kept> { readonly kept: Kept }
interface Both<Far, Near> { readonly far: Far; readonly near: Near }
class Steps<All extends readonly unknown[]> {
    declare readonly held: All[0];
    readonly next = (): Steps<RestType<All>> => new Steps<RestType<All>>();
    declare readonly kept: HOLDS;
}
`
	steps := func(calls int, pen string) string { return "Steps<[" + strings.Repeat("1, ", calls) + pen + "]>" }
	for name, row := range map[string]struct{ holds, near string }{
		"held as it is":   {"Steps<RestType<All>>", "NEAR"},
		"held in another": {"Box<Steps<RestType<All>>>", "Box<NEAR>"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			sideOf := func(pen string) string {
				return "Both<" + steps(2, pen) + ", " + strings.Replace(row.near, "NEAR", steps(1, pen), 1) + ">"
			}
			withTypes(test, strings.Replace(declarations, "HOLDS", row.holds, 1),
				map[string]string{"source": sideOf("DogPen"), "target": sideOf("AnimalPen")},
				func(typeChecker *checker.Checker, named func(name string) *checker.Type) {
					walker := NewWalker(typeChecker)
					site := Site{Source: named("source"), Target: named("target")}
					stopping := WalkOptions{StopsAtSelfMade: true}
					found, wrong := walker.WalkWith(site, widensAMutableSlot(walker), stopping)
					if !wrong || !strings.HasPrefix(PathText(found.Path), ".near") {
						test.Errorf("the walk finds %t at %q, want a hole behind .near", wrong, PathText(found.Path))
					}
				})
		})
	}
}

// TestAWalkAfterOnePanickedInsideATypeThatMakesItselfGoesAsFar: the pairs a panicking judge left the walk inside of are
// not around the next walk, which would stop short of the hole it's shown here.
func TestAWalkAfterOnePanickedInsideATypeThatMakesItselfGoesAsFar(test *testing.T) {
	test.Parallel()
	withTypes(test, `interface Deep<Held> { readonly held: Held; readonly next: Deep<{ held: Held }> }`,
		map[string]string{"source": `Deep<1>`, "target": `Deep<number>`},
		func(typeChecker *checker.Checker, named func(name string) *checker.Type) {
			walker := NewWalker(typeChecker)
			finds := func(isPanicking bool) (found string, hasPanicked bool) {
				defer func() { hasPanicked = recover() != nil }()
				pair, _ := walker.WalkWith(Site{Source: named("source"), Target: named("target")},
					func(pair Pair) (bool, bool) {
						if isPanicking && PathText(pair.Path) == ".next.held.held" {
							panic("the judge")
						}
						return pair.Mutable, true
					}, WalkOptions{StopsAtSelfMade: true})
				return PathText(pair.Path), false
			}
			if _, hasPanicked := finds(true); !hasPanicked {
				test.Fatal("the judge didn't panic, so the walk after it shows nothing")
			}
			if found, _ := finds(false); found != ".next.held.held" {
				test.Errorf("the walk after a panic finds %q, want .next.held.held", found)
			}
		})
}

// randomGenerics is a few interfaces that name one another, some by a field, some by a function and some by a method,
// each handing on what it was given in another order, wrapped, or as it was.
func randomGenerics(random *rand.Rand, generics int) string {
	parameters := []string{"A", "B", "C"}
	var text strings.Builder
	text.WriteString("interface Animal { readonly name: string }\n" +
		"interface Dog extends Animal { readonly bark: string }\n" +
		"interface DogPen { pet: Dog }\ninterface AnimalPen { pet: Animal }\n" +
		"interface Holder<Kept> { readonly kept: Kept }\n")
	for generic := range generics {
		_, _ = fmt.Fprintf(&text, "interface G%d<A, B, C> {\n    readonly own: A;\n", generic)
		for field := range 1 + random.IntN(3) {
			arguments := make([]string, len(parameters))
			for index := range arguments {
				parameter := parameters[random.IntN(len(parameters))]
				switch random.IntN(6) {
				case 0:
					arguments[index] = fmt.Sprintf("{ readonly in%d%d: %s }", generic, field, parameter)
				case 1:
					arguments[index] = "Holder<" + parameter + ">"
				case 2:
					// Itself as it stands, as a table's query is a query of that table.
					arguments[index] = fmt.Sprintf("G%d<A, B, C>", generic)
				default:
					arguments[index] = parameter
				}
			}
			next := fmt.Sprintf("G%d<%s>", random.IntN(generics), strings.Join(arguments, ", "))
			switch random.IntN(4) {
			case 0:
				_, _ = fmt.Fprintf(&text, "    f%d(): %s;\n", field, next)
			case 1:
				_, _ = fmt.Fprintf(&text, "    readonly f%d: () => %s;\n", field, next)
			case 2:
				_, _ = fmt.Fprintf(&text, "    readonly f%d: %s | undefined;\n", field, next)
			default:
				_, _ = fmt.Fprintf(&text, "    readonly f%d: %s;\n", field, next)
			}
		}
		text.WriteString("}\n")
	}
	return text.String()
}

// randomSite is one of the generics seen as a wider instantiation of itself, as the source's text and the target's. One
// argument in five has a slot the wider side can write, and one in three is another of the generics.
func randomSite(random *rand.Rand, generics int) (string, string) {
	leaves := [][2]string{{"Dog", "Animal"}, {"string", "string"}, {"number", "number"}, {"Dog", "Animal"}}
	var argument func(nested int) [2]string
	instantiation := func(nested int) [2]string {
		var sides [2][]string
		for range 3 {
			given := argument(nested)
			sides[0], sides[1] = append(sides[0], given[0]), append(sides[1], given[1])
		}
		name := "G" + strconv.Itoa(random.IntN(generics))
		return [2]string{
			name + "<" + strings.Join(sides[0], ", ") + ">", name + "<" + strings.Join(sides[1], ", ") + ">",
		}
	}
	argument = func(nested int) [2]string {
		switch {
		case nested > 0 && random.IntN(3) == 0:
			return instantiation(nested - 1)
		case random.IntN(5) == 0:
			return [2]string{"DogPen", "AnimalPen"}
		}
		return leaves[random.IntN(len(leaves))]
	}
	site := instantiation(1)
	return site[0], site[1]
}

// TestAWalkThatStopsFindsWhatOneThatKeepsNothingFinds: what a walk remembers of a pair it stopped inside may be told
// again only where it would stop there again, so over random types a walk that remembers finds a hole wherever one that
// remembers nothing does. The types are the same on every run, and the checker meets them in another order on each.
//
// The plain walk has three steps past a rule's own, since it goes everywhere and every step doubles it. The other has
// enough never to run out, so what it misses it missed by what it remembered.
func TestAWalkThatStopsFindsWhatOneThatKeepsNothingFinds(test *testing.T) {
	test.Parallel()
	const programs = 150
	const sitesOfEach = 40
	plainly, remembering := oracle{keepsNothing: true, moreSteps: 3}, oracle{moreSteps: 32}
	stopping, notStopping := WalkOptions{Methods: true, StopsAtSelfMade: true}, WalkOptions{Methods: true}
	type counts struct{ sites, wrong, letGo int }
	counted := make([]counts, programs)
	// Once every program is done. With few holes found, or none let go by the stop, the two walks would agree and
	// nothing would be shown. A run narrowed to some of the programs isn't held to it.
	test.Cleanup(func() {
		var total counts
		for _, each := range counted {
			total.sites += each.sites
			total.wrong += each.wrong
			total.letGo += each.letGo
		}
		if total.sites == programs*sitesOfEach && (total.wrong < total.sites/5 || total.letGo == 0) {
			test.Errorf("of %d sites, %d were found wrong and %d let go by the stop", total.sites, total.wrong,
				total.letGo)
		}
	})
	for program := range programs {
		test.Run(strconv.Itoa(program), func(test *testing.T) {
			test.Parallel()
			random := rand.New(rand.NewPCG(uint64(program), 20261226))
			generics := 1 + random.IntN(3)
			declarations := randomGenerics(random, generics)
			types := map[string]string{}
			for site := range sitesOfEach {
				source, target := randomSite(random, generics)
				types["source"+strconv.Itoa(site)], types["target"+strconv.Itoa(site)] = source, target
			}
			withTypes(test, declarations, types,
				func(typeChecker *checker.Checker, named func(name string) *checker.Type) {
					finds := func(site Site, options WalkOptions, held oracle) bool {
						walker := NewWalker(typeChecker)
						walker.oracle = held
						_, wrong := walker.WalkWith(site, widensAMutableSlot(walker), options)
						return wrong
					}
					for number := range sitesOfEach {
						index := strconv.Itoa(number)
						site := Site{Source: named("source" + index), Target: named("target" + index)}
						counted[program].sites++
						if !finds(site, stopping, plainly) {
							if finds(site, notStopping, oracle{}) {
								counted[program].letGo++
							}
							continue
						}
						counted[program].wrong++
						if !finds(site, stopping, remembering) {
							test.Errorf("%s seen as %s is found wrong by a walk that keeps nothing alone, in\n%s",
								types["source"+index], types["target"+index], declarations)
						}
					}
				})
		})
	}
}
