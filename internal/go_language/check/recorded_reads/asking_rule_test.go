package recorded_reads

import (
	"go/ast"
	"go/types"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/rule"
)

// askedTree is a module whose reader calls a function of platform's for a value of each kind of type another package's
// can be behind, and names none of those types.
var askedTree = map[string]string{
	"go.mod": "module example.com/asked\n\ngo 1.27\n",
	"reader/reader.go": `package reader

import "example.com/asked/platform"

var Limited platform.Limited[int]

func Read() {
	platform.Pointer()
	platform.Slice()
	platform.Array()
	platform.Channel()
	platform.Map()
	platform.Function()
	platform.Structure()
	platform.Interface()
	platform.Several()
	platform.Instance()
	platform.AliasInstance()
	platform.Methods()
	platform.Promoting()
	platform.Constrained()
	platform.PromotingConstrained()
	platform.AliasConstrained()
	platform.AliasIgnoring()
	platform.Compare(platform.Comparable())
	_ = platform.Selected().Promoted
	platform.Infer(platform.Inferred())
	platform.Infer(platform.InferredPointer())
	platform.Infer(platform.InferredInterface())
}
`,
	"wider/wider.go": `package wider

import "example.com/asked/wide"

type runner interface{ Run() }

var Pointed *wide.Limited[int]

func Copy(passed wide.Passed) { _ = passed.Count }

type own wide.Bound

func compare[Held comparable](Held) {}

func Constrain[Held own](passed Held) { compare(passed) }

func Read() runner {
	wide.CompareEach(wide.EachNesting())
	var each runner
	for _, each = range wide.Array() {
	}
	for _, each = range wide.Second() {
	}
	for _, each = range wide.Pointers() {
	}
	for _, outer := range wide.Outers() {
		_ = outer.Count
	}
	return each
}
`,
	"wide/wide.go": `package wide

import "sync"

type Small interface{ ~int }

type Limited[Size Small] struct{ Field Size }

type Passed struct {
	Inner PassedInner
	Count int
}

type PassedInner struct{ Mutex sync.Mutex }

type Nesting struct{ Field Nested }

type Nested struct{ Field int }

type InArray struct{}

func (InArray) Run() {}

type Pair [2]InArray

type InSecond struct{}

func (InSecond) Run() {}

type Yield func(index int, item InSecond) bool

type Numbered func(yield Yield)

type InPointer struct{}

func (*InPointer) Run() {}

type Pointed []*InPointer

type Outer struct {
	Inner OuterInner
	Count int
}

type OuterInner struct{ Mutex sync.Mutex }

type AllOuters []Outer

type InTerm struct{ Field int }

type Listed interface{ [1]InTerm }

type Bound interface{ Listed }

func CompareEach[Held comparable]([]Held) {}

func EachNesting() []Nesting { return nil }
func Array() Pair            { return Pair{} }
func Second() Numbered       { return nil }
func Pointers() Pointed      { return nil }
func Outers() AllOuters      { return nil }
`,
	"hider/hider.go": `package hider

import "example.com/asked/hidden"

func Copy(passed hidden.Passed) { _ = passed.Count }
`,
	"hidden/hidden.go": `package hidden

import "sync"

type Passed struct {
	inner inner
	Count int
}

type inner struct{ mutex sync.Mutex }
`,
	"platform/platform.go": `package platform

type (
	BehindPointer   struct{ Field int }
	BehindSlice     struct{ Field int }
	BehindArray     struct{ Field int }
	BehindChannel   struct{ Field int }
	BehindKey       struct{ Field int }
	BehindValue     struct{ Field int }
	BehindParameter struct{ Field int }
	BehindResult    struct{ Field int }
	BehindField     struct{ Field int }
	BehindMethod    struct{ Field int }
	BehindEmbedded  interface{ Embedded() }
	First           struct{ Field int }
	Second          struct{ Field int }
	Argument        struct{ Field int }
	AliasArgument   struct{ Field int }
	Behind          struct{ Field int }
	BehindBehind    struct{ Field int }
	Asker           interface{ Ask() }
)

type (
	InField               = int
	InMethod              = int
	InPromoted            = int
	InPromotedMethod      = int
	InPromoting           = int
	InConstraint          = interface{ ~int }
	InPromotingConstraint = interface{ ~int }
	InAliasConstraint     = interface{ ~int }
)

type Box[Held any] struct{ Value Held }

type Aliased[Held any] = Box[Held]

type WithMethods struct{ Field InField }

func (WithMethods) Method(InMethod) {}

type Embedded struct{ Promoted InPromoted }

func (Embedded) PromotedMethod(InPromotedMethod) {}

type Promotes struct {
	Embedded
	Own InPromoting
}

type Bounded[Held InConstraint] struct{ Value Held }

type PromotesBounded[Held InPromotingConstraint] struct {
	Embedded
	Value Held
}

type AliasBounded[Held InAliasConstraint] = Box[Held]

type IgnoredArgument struct{ Field int }

type Ignores[Held any] = int

type Limit interface{ ~int }

type Limited[Held Limit] struct{ Value Held }

type Names struct{ Promoted int }

type Comparing struct{ Field Compared }

type Compared struct{ Field int }

func Pointer() *BehindPointer                      { return nil }
func Slice() []BehindSlice                         { return nil }
func Array() [2]BehindArray                        { return [2]BehindArray{} }
func Channel() chan BehindChannel                  { return nil }
func Map() map[BehindKey]BehindValue               { return nil }
func Function() func(BehindParameter) BehindResult { return nil }
func Structure() struct{ Field BehindField }       { return struct{ Field BehindField }{} }
func Interface() interface {
	BehindEmbedded
	Method(BehindMethod)
} {
	return nil
}
func Several() (First, Second)         { return First{}, Second{} }
func Instance() Box[Argument]          { return Box[Argument]{} }
func AliasInstance() Aliased[AliasArgument] { return Aliased[AliasArgument]{} }
func Methods() WithMethods             { return WithMethods{} }
func Promoting() Promotes              { return Promotes{} }
func Constrained() Bounded[int]        { return Bounded[int]{} }
func PromotingConstrained() PromotesBounded[int] { return PromotesBounded[int]{} }
func AliasConstrained() AliasBounded[int] { return AliasBounded[int]{} }
func AliasIgnoring() Ignores[IgnoredArgument] { return 0 }
func Selected() Names { return Names{} }
func Comparable() Comparing { return Comparing{} }
func Compare[Held comparable](Held) {}
func Inferred() Behind                 { return Behind{} }
func InferredPointer() *BehindBehind   { return nil }
func InferredInterface() Asker         { return nil }
func Infer[Held any](Held)             {}
`,
}

// askingRule is a rule that asks everything a rule may of the type of every expression, and of every type argument the
// type checker inferred: what the recorder keeps whatever any rule we have today reads.
var askingRule = rule.Rule{
	Name:   "cohere-go/asks-of-every-expression",
	Origin: rule.OriginOwn,
	Analyzer: &analysis.Analyzer{
		Name: "asks_of_every_expression",
		Doc:  "reads every type of another package an expression's type reaches",
		Run: func(pass *analysis.Pass) (any, error) {
			asked := &asking{selected: map[string]bool{}, seen: map[*types.TypeName]bool{}}
			for _, file := range pass.Files {
				ast.Inspect(file, func(node ast.Node) bool {
					if selector, isSelector := node.(*ast.SelectorExpr); isSelector {
						asked.selected[selector.Sel.Name] = true
					}
					return true
				})
			}
			for _, typeAndValue := range pass.TypesInfo.Types {
				asked.ask(typeAndValue.Type)
			}
			for _, instance := range pass.TypesInfo.Instances {
				for argument := range instance.TypeArgs.Types() {
					asked.ask(argument)
				}
			}
			return nil, nil
		},
	},
}

// asking is one package's run of askingRule: the names its code selects by, and the types already asked of.
type asking struct {
	selected map[string]bool
	seen     map[*types.TypeName]bool
}

// ask reads what each named type of an expression's type is, once a package, each as deep as it declares: what it is
// made of, its methods, what every alias in one of its own lines stands for, and what each name the package's code
// selects by finds in it.
func (asked *asking) ask(expressed types.Type) {
	reached(expressed, func(named *types.Named) {
		for argument := range named.TypeArgs().Types() {
			asked.ask(argument)
		}
		if asked.seen[named.Origin().Obj()] {
			return
		}
		asked.seen[named.Origin().Obj()] = true
		for name := range asked.selected {
			if found, _, _ := types.LookupFieldOrMethod(named, true, nil, name); found != nil {
				reached(found.Type(), func(*types.Named) {
					// A type its own is made of is named there, and asked of only where an expression reaches it.
				})
			}
		}
		declared := named.Origin()
		reached(declared.Underlying(), func(*types.Named) {
			// As above.
		})
		for parameter := range declared.TypeParams().TypeParams() {
			reached(parameter.Constraint(), func(*types.Named) {
				// As above.
			})
		}
		for _, receiver := range []types.Type{declared, types.NewPointer(declared)} {
			for selection := range types.NewMethodSet(receiver).Methods() {
				reached(selection.Obj().Type(), func(*types.Named) {
					// As above.
				})
			}
		}
	})
}

// reached calls named with each named type asked is made of, through every type of no name, and every alias with its
// type arguments and its type parameters' constraints.
func reached(asked types.Type, named func(*types.Named)) {
	switch asked := asked.(type) {
	case *types.Alias:
		for argument := range asked.TypeArgs().Types() {
			reached(argument, named)
		}
		for parameter := range asked.TypeParams().TypeParams() {
			reached(parameter.Constraint(), named)
		}
		reached(asked.Rhs(), named)
	case *types.Named:
		named(asked)
	case *types.Pointer:
		reached(asked.Elem(), named)
	case *types.Slice:
		reached(asked.Elem(), named)
	case *types.Array:
		reached(asked.Elem(), named)
	case *types.Chan:
		reached(asked.Elem(), named)
	case *types.Map:
		reached(asked.Key(), named)
		reached(asked.Elem(), named)
	case *types.Signature:
		reached(asked.Params(), named)
		reached(asked.Results(), named)
	case *types.Tuple:
		for variable := range asked.Variables() {
			reached(variable.Type(), named)
		}
	case *types.Struct:
		for field := range asked.Fields() {
			if field.Exported() || field.Embedded() {
				reached(field.Type(), named)
			}
		}
	case *types.Interface:
		for method := range asked.ExplicitMethods() {
			reached(method.Type(), named)
		}
		for embedded := range asked.EmbeddedTypes() {
			reached(embedded, named)
		}
	}
}

// unasked are the types of askedTree's own that askingRule has no way to: each is behind a type an expression reaches,
// named there and no expression's itself, and is there for what the type checker or a rule of ours reads past that
// step.
var unasked = []string{"platform.Compared", "platform.Embedded", "platform.Limit", "wide.InArray", "wide.InPointer",
	"wide.InSecond", "wide.InTerm", "wide.Listed", "wide.Nested", "wide.OuterInner", "wide.PassedInner", "wide.Small",
	"wide.Yield"}

// Whatever a rule asks of the type of any expression is held, though no rule we have today asks it: the recorder keeps
// every type an expression's type reaches, so the next rule's reads are held the day it is written. The rule is shown
// to have asked of every type its tree declares, so one that comes to ask less fails here and doesn't pass.
func TestWhatARuleMayAskOfAnyExpressionIsHeld(test *testing.T) {
	test.Parallel()
	heard := hear(test, request{Asking: true, Trees: []tree{writtenTree(test, askedTree)}})
	requireTypeChecked(test, heard)
	requireHeld(test, heard)
	declared := regexp.MustCompile(`(?m)^(?:type |\t)([A-Z]\w*)(?:\[[^\]]*\])? +(?:=|struct|interface|func|\[|\*)`)
	for _, file := range []string{"platform/platform.go", "wide/wide.go"} {
		packageName, _, _ := strings.Cut(file, "/")
		for _, matched := range declared.FindAllStringSubmatch(askedTree[file], -1) {
			name := packageName + "." + matched[1]
			if heard.Judged.Asked["example.com/asked/"+name] == slices.Contains(unasked, name) {
				test.Errorf("the asking rule read %s: %t, which isn't what its tree is for", name,
					heard.Judged.Asked["example.com/asked/"+name])
			}
		}
	}
}
