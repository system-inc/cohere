package intermediate_representation_test

import (
	"go/types"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/intermediate_representation"
)

// spelledSource declares variables whose types spelledPairs compare, and calls whose instances spelledCalls do.
const spelledSource = `package spelled

type Point struct{ X int }

type P = Point

type Set[T comparable] = map[T]bool

type Box[T any] struct{ value T }

func (box Box[T]) Get() T { return box.value }

func Use[T any](value T) {}

var (
	point         Point
	aliased       P
	pointer       *P
	pointerAgain  *P
	pointerPlain  *Point
	slice         []P
	sliceAgain    []P
	slicePlain    []Point
	array         [2]P
	arrayAgain    [2]P
	arrayPlain    [2]Point
	arrayLonger   [3]P
	mapped        map[P]P
	mappedAgain   map[P]P
	mappedKey     map[Point]P
	mappedElement map[P]Point
	channel       <-chan P
	channelAgain  <-chan P
	channelPlain  <-chan Point
	channelBoth   chan P
	set           Set[P]
	setAgain      Set[P]
	setPlain      Set[Point]
	setExpanded   map[P]bool
	box           Box[*P]
	boxAgain      Box[*P]
	boxPlain      Box[*Point]
	bytes         []byte
	bytesAgain    []byte
	integers      []uint8
	runes         []rune
	numbers       []int32
	function      func(a int)
	functionNamed func(b int)
	functionAgain func(a int)
	structure     struct{ X P }
	structured    struct{ X P }
	empty         interface{}
	anything      any
)

func oneLocal() { type Local = Point; Use[Local](Local{}) }

func anotherLocal() { type Local = Point; Use[Local](Local{}) }

func firstPointer() { Use[*P](nil) }

func secondPointer() { Use[*P](nil) }

func plainPointer() { Use[*Point](nil) }

func firstMethod() { Box[*P]{}.Get() }

func secondMethod() { Box[*P]{}.Get() }

func plainMethod() { Box[*Point]{}.Get() }
`

// spelledPairs are two of spelledSource's variables each, and whether their types are spelled the same.
var spelledPairs = []struct {
	left, right string
	same        bool
}{
	{"point", "point", true}, {"point", "aliased", false},
	{"pointer", "pointerAgain", true}, {"pointer", "pointerPlain", false}, {"pointer", "slice", false},
	{"slice", "sliceAgain", true}, {"slice", "slicePlain", false},
	{"array", "arrayAgain", true}, {"array", "arrayPlain", false}, {"array", "arrayLonger", false},
	{"mapped", "mappedAgain", true}, {"mapped", "mappedKey", false}, {"mapped", "mappedElement", false},
	{"channel", "channelAgain", true}, {"channel", "channelPlain", false}, {"channel", "channelBoth", false},
	{"set", "setAgain", true}, {"set", "setPlain", false}, {"set", "setExpanded", false},
	{"box", "boxAgain", true}, {"box", "boxPlain", false},
	{"bytes", "bytesAgain", true}, {"bytes", "integers", false}, {"runes", "numbers", false},
	{"function", "function", true}, {"function", "functionNamed", false}, {"function", "functionAgain", false},
	{"structure", "structure", true}, {"structure", "structured", false}, {"empty", "anything", false},
}

// Two types are spelled the same when nothing written tells them apart, and then they print alike and are identical,
// which the canonizer's hash leans on.
func TestTypesAreSpelledTheSameOnlyWhenWrittenTheSame(test *testing.T) {
	test.Parallel()
	scope := differentialCheck(test, "spelled", spelledSource).types.Scope()
	for _, pair := range spelledPairs {
		left, right := scope.Lookup(pair.left).Type(), scope.Lookup(pair.right).Type()
		for _, asked := range [][2]types.Type{{left, right}, {right, left}} {
			if same := intermediate_representation.SameSpellingForTest(asked[0], asked[1]); same != pair.same {
				test.Errorf("%s and %s, spelled %s and %s, are the same spelling: %t, want %t", pair.left, pair.right,
					asked[0], asked[1], same, pair.same)
			}
		}
		if pair.same && (!types.Identical(left, right) || left.String() != right.String()) {
			test.Errorf("%s and %s are to be spelled the same, and aren't one type in one spelling", pair.left,
				pair.right)
		}
	}
}

// Calls that spell a generic function's type arguments alike share its instance, and calls that don't have one each,
// whose signature is spelled as the call is, whichever is built first.
func TestCallsShareAnInstanceOnlyWhenTheySpellItTheSame(test *testing.T) {
	test.Parallel()
	unit := differentialCheck(test, "spelled", spelledSource)
	names := []string{"firstPointer", "plainPointer", "secondPointer", "firstMethod", "plainMethod", "secondMethod",
		"oneLocal", "anotherLocal"}
	reversed := []string{"anotherLocal", "oneLocal", "secondMethod", "plainMethod", "firstMethod", "secondPointer",
		"plainPointer", "firstPointer"}
	for _, order := range [][]string{names, reversed} {
		built := differentialCreateOurs(unit)
		callees := map[string]*intermediate_representation.Function{}
		for _, name := range order {
			built.Function(name).Build()
			for _, call := range callsOf(built.Function(name)) {
				callees[name] = call.StaticCallee()
			}
		}
		for _, pair := range []struct {
			left, right string
			shared      bool
		}{
			{"firstPointer", "secondPointer", true}, {"firstPointer", "plainPointer", false},
			{"firstMethod", "secondMethod", true}, {"firstMethod", "plainMethod", false},
			{"oneLocal", "anotherLocal", false},
		} {
			if shared := callees[pair.left] == callees[pair.right]; shared != pair.shared {
				test.Errorf("built %v, %s and %s call one instance: %t, want %t", order, pair.left, pair.right, shared,
					pair.shared)
			}
		}
		for name, want := range map[string]string{
			"firstPointer": "func(value *spelled.P)", "plainPointer": "func(value *spelled.Point)",
			"firstMethod": "func() *spelled.P", "plainMethod": "func() *spelled.Point",
		} {
			if signature := callees[name].Signature.String(); signature != want {
				test.Errorf("built %v, %s calls a %s, want %s", order, name, signature, want)
			}
		}
	}
}
