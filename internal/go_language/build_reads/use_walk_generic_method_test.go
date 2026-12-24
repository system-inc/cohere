package build_reads

import (
	"slices"
	"testing"
	"time"
)

// optionDependency declares types whose methods have type parameters of their own (go 1.27), handing back their own
// type, a larger one and each other, so each instance's method leads to another instance, in code go/types takes.
const optionDependency = "package dependency\n\ntype Option[Value any] struct{ values []Value }\n\n" +
	"type List[Value any] []Value\n\n" +
	"func (Option[Value]) Map[Changed any](func(Value) Changed) (option Option[Changed]) { return }\n\n" +
	"func (Option[Value]) Group[Changed any](func(Value) Changed) (option Option[[]Changed]) { return }\n\n" +
	"func (Option[Value]) List[Changed any](func(Value) Changed) (list List[Changed]) { return }\n\n" +
	"func (List[Value]) Options[Changed any](func(Value) Changed) (options List[Option[Changed]]) { return }\n\n" +
	"func Get() (option Option[int]) { return }\n"

// optionUsers are users of optionDependency by which walk of the recorder's each has go through an Option, each with
// the uses of dependency it records.
var optionUsers = map[string]struct {
	source string
	want   []string
}{
	"reaches, a result nobody uses": {"func use() { dependency.Get() }\n", []string{"Get Member", "Option Declared"}},
	"reaches, a method's result": {
		"func use() { dependency.Get().Map(func(int) bool { return true }) }\n",
		[]string{"Get Member", "Map Member", "Option Declared"},
	},
	"lookThrough, a value given to any": {"var held any = dependency.Get()\n", []string{"Get Member", "Option Declared",
		"Option Whole"}},
	"deep, a constraint": {
		"func use[Values ~[]dependency.Option[int]](Values) {}\n",
		[]string{"Option Declared", "Option Name", "Option Whole"},
	},
}

// Every walk of the recorder ends on a type whose methods have type parameters of their own, since each reads a
// generic's methods where it is declared and never an instance's. A walk that doesn't end takes all the stack or
// memory there is, so the process is stopped by its own words well before that.
func TestTheRecordersWalksEndOnAMethodWithTypeParametersOfItsOwn(test *testing.T) {
	test.Parallel()

	for walk, user := range optionUsers {
		test.Run(walk, func(test *testing.T) {
			test.Parallel()

			stopped := time.AfterFunc(30*time.Second, func() { panic("the walk of " + walk + " doesn't end") })
			defer stopped.Stop()
			var got []string
			for use := range readsOver(test, optionDependency, "package user\n\nimport \""+unplacedDependency+"\"\n\n"+
				user.source).uses {
				got = append(got, use.Object.Name()+" "+string(use.Kind))
			}
			slices.Sort(got)
			if !slices.Equal(got, user.want) {
				test.Errorf("recorded %q, want %q", got, user.want)
			}
		})
	}
}
