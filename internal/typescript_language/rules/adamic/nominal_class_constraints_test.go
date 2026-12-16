package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// constrained is shelters with a Box<Dog> to hand on, and the plain function the task's report compares against: g
// takes a Box<Animal> as a parameter, and the shapes below take it through a type parameter's constraint (#gd0ytqw).
const constrained = shelters + `
declare const dogBox: Box<Dog>;
declare const animalBox: Box<Animal>;
function g(value: Box<Animal>): void { value.put(rex); }
`

// TestNominalClassJudgesAnInferredTypeArgumentAgainstItsConstraint: a constraint a type argument is inferred against is
// the parameter g's would be, so each shape reports where g does, on the argument the type was inferred from.
func TestNominalClassJudgesAnInferredTypeArgumentAgainstItsConstraint(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		id     string
		span   string
	}{
		"the task's function": {
			constrained + `function f<T extends Box<Animal>>(value: T): void { value.put(rex); }
f(dogBox);`,
			"constraintTypeArgumentsDiffer",
			"dogBox",
		},
		"a method's type parameter": {
			constrained + `class Kennel { admit<T extends Box<Animal>>(value: T): void { value.put(rex); } }
new Kennel().admit(dogBox);`,
			"constraintTypeArgumentsDiffer",
			"dogBox",
		},
		"an arrow's type parameter": {
			constrained + `const h = <T extends Box<Animal>>(value: T): void => { value.put(rex); };
h(dogBox);`,
			"constraintTypeArgumentsDiffer",
			"dogBox",
		},
		"a constructor's class type parameter": {
			constrained + `class Holder<T extends Box<Animal>> { constructor(readonly value: T) {} }
new Holder(dogBox);`,
			"constraintTypeArgumentsDiffer",
			"dogBox",
		},
		// Written, the type argument is the same hole: the argument meets a parameter of its own type again.
		"a written type argument the constraint's class refuses": {
			constrained + `function f<T extends Box<Animal>>(value: T): void { value.put(rex); }
f<Box<Dog>>(dogBox);`,
			"constraintTypeArgumentsDiffer",
			"Box<Dog>",
		},
		"another class of the same shape": {
			constrained + `function house<T extends AnimalShelter>(shelter: T): void { shelter.admit(rex); }
house(new DogShelter());`,
			"constraintNotAnInstance",
			"new DogShelter()",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NominalClass, fixture.source)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// The message names the type parameter, what the call inferred it as and the constraint.
func TestNominalClassNamesTheInferredTypeArgument(test *testing.T) {
	test.Parallel()
	result := runAdamic(test, NominalClass, constrained+`function f<T extends Box<Animal>>(value: T): void {}
f(dogBox);`)
	rule_testing.ExpectFindings(test, result, "constraintTypeArgumentsDiffer")
	description := result.Diagnostics[0].Message.Description
	for _, want := range []string{"takes `T` as 'Box<Dog>', at `dogBox`", "its constraint 'Box<Animal>'"} {
		if !strings.Contains(description, want) {
			test.Errorf("the message reads %q, without %q", description, want)
		}
	}
}

// TestNominalClassLeavesANamedDependencysConstraintsAlone: uncheckedCalls leaves a named declaration's type
// arguments as it leaves its arguments, and with the option unset the column is judged against the constraint.
func TestNominalClassLeavesANamedDependencysConstraintsAlone(test *testing.T) {
	test.Parallel()
	source := tablesCaller + `export const byName = index('by_name').onOne(name);
void unique; void builders;`
	options := NominalClassOptions{UncheckedCalls: []PackageAllowance{
		{Package: "tables", Version: "1.0.0", Declaration: "IndexBuilderOn.onOne"},
	}}
	rule_testing.ExpectClean(test, runTables(test, source, options, true))
	unset := runTables(test, source, options, false)
	rule_testing.ExpectFindings(test, unset, "constraintTypeArgumentsDiffer")
	expectSpans(test, source, unset, "name")
}

// TestNominalClassLeavesConstraintsItsSitesJudge: a type argument that is the constraint's class meets it, written or
// inferred, and the arguments it types are judged at their own sites; a type parameter with no constraint or an
// interface constraint gives the rule no class, and g is judged as before.
func TestNominalClassLeavesConstraintsItsSitesJudge(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		want   []string
	}{
		"an explicit type argument that meets the constraint by class": {
			constrained + `function f<T extends Box<Animal>>(value: T): void {}
f<Box<Animal>>(animalBox);`,
			nil,
		},
		"an inferred type argument that is the constraint's class": {
			constrained + `function f<T extends Box<Animal>>(value: T): void {}
f(animalBox);`,
			nil,
		},
		"an unconstrained type parameter": {
			constrained + `function f<T>(value: T): T { return value; }
f(dogBox);`,
			nil,
		},
		"an interface constraint": {
			constrained + `interface Holds { readonly get: () => Animal }
function f<T extends Holds>(value: T): void {}
f(dogBox);`,
			nil,
		},
		"g as today": {constrained + `g(dogBox);`, []string{"typeArgumentsDiffer"}},
		// A subclass's heritage clause gives the base its type arguments, so neither constructing the subclass nor its
		// super() chooses them at the call.
		"a subclass's construction": {
			constrained + `class Holder<T extends Box<Animal>> { constructor(readonly value?: T) {} }
class DogHolder extends Holder<Box<Dog>> {}
new DogHolder();`,
			nil,
		},
		"a subclass's super()": {
			constrained + `class Holder<T extends Box<Animal>> { constructor(readonly value?: T) {} }
class BuiltHolder extends Holder<Box<Dog>> { constructor() { super(); } }`,
			nil,
		},
		"an explicit type argument the argument breaks is the argument's site": {
			constrained + `function f<T extends Box<Animal>>(value: T): void {}
f<Box<Animal>>(dogBox);`,
			[]string{"typeArgumentsDiffer"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runAdamic(test, NominalClass, fixture.source), fixture.want...)
		})
	}
}
