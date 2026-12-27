package adamic

import (
	"maps"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// besideClasses declare a class that tsc holds nominal, its subclass, an unrelated nominal class and a class with no
// private member, then one that holds anything, output, which takes a class or fields, and shown, whose marked type
// names its keys.
const besideClasses = `type FieldsType = Readonly<Record<string, number>>;
class Holder<Fields extends FieldsType> {
	readonly #made = true;
	readonly table: string = 'held';
	constructor(readonly fields: Fields) {}
	get isMade(): boolean { return this.#made; }
}
class EntityHolder<Fields extends FieldsType> extends Holder<Fields> { readonly owner: string = 'one'; }
class Stranger { readonly #own = true; readonly a: number = 1; get isOwn(): boolean { return this.#own; } }
class Plain { readonly a: number = 1; readonly hidden: string = 'x'; }
class BoxOf<Held> {
	readonly #own = true;
	readonly table: string = 'held';
	constructor(readonly held: Held) {}
	get isOwn(): boolean { return this.#own; }
}
declare const holder: Holder<{ a: number }>;
declare const entity: EntityHolder<{ a: number }>;
declare const stranger: Stranger;
declare const plain: Plain;
declare const box: BoxOf<{ a: number }>;
declare const anything: any;
function output<Fields extends FieldsType>(source: Holder<Fields> | ExactType<Fields>): Holder<Fields> {
	return new Holder(source instanceof Holder ? source.fields : source);
}
function shown(source: Holder<{ a: number }> | ExactType<{ a: number }>): boolean { return source instanceof Holder; }
`

// besideClassPrelude is what every row but the guard's stands after.
const besideClassPrelude = exactPrelude + besideClasses

// besideClassRows runs rows after besideClassPrelude.
func besideClassRows(test *testing.T, rows map[string]exactRow) {
	test.Helper()
	runExactRowsAfter(test, besideClassPrelude, exactMarkerFiles, rows)
}

// tableFunction is a function whose marked half names a key the class has too.
const tableFunction = `function table(source: Holder<{ a: number }> | ExactType<{ table: string }>): void {}
`

// receiverClass is a class whose own type parameter its method's class names, bound by the receiver.
const receiverClass = `class Receiver<Fields extends FieldsType> {
	take(source: Holder<Fields> | ExactType<{ table: string }>): Fields[] { return []; }
	tell<Kind>(source: Holder<Fields> | BoxOf<Kind> | ExactType<{ table: string }>, kind: Kind): Kind { return kind; }
}
declare const receiver: Receiver<{ a: number }>;
`

// TestExactMarkerBesideAClassTakesAnInstance: an instance of a class the union names passes, a subclass's and one a
// type parameter or an intersection says is one among them, and so does every value a marker's own parameter takes.
func TestExactMarkerBesideAClassTakesAnInstance(test *testing.T) {
	test.Parallel()
	besideClassRows(test, map[string]exactRow{
		"an instance or a literal": {source: `output(flag ? holder : { a: 1 });
declare const maybe: Holder<{ a: number }> | undefined;
output(maybe ?? { a: 1 }); output((maybe || { a: 1 })!);`},
		"an instance or a call that never returns": {source: `declare const maybe: Holder<{ a: number }> | undefined;
function fail(): never { throw new Error('none'); }
output(maybe ?? fail()); shown(flag ? holder : fail());`},
		"an instance or a falsy guard": {source: `declare const blank: Holder<{ a: number }> | '';
declare const none: Holder<{ a: number }> | 0 | false;
shown(blank || holder); shown(none || { a: 1 });`},
		"a value behind a guard": {source: `function open(source?: Plain | ExactType<{ a: number }>): void {}
function guarded(given?: Plain): void { open(given && new Plain()); open(given && { a: given.a }); }`},
		"an instance or undefined": {source: `function open(source?: Plain | ExactType<{ a: number }>): void {}
function wrapped(given?: Plain): void { open(given); open(flag ? given : undefined); }`},
		"a mixin's subclass": {source: `
function Stamped<Base extends new (...values: any[]) => Plain>(base: Base) { return class extends base { at = 0; }; }
class User extends Stamped(Plain) {}
class Admin extends User {}
function save(source: Plain | ExactType<{ a: number }>): void {}
save(new User()); save(new Admin()); save(new (Stamped(Plain))());`},
		"an instance read by a generic key": {source: `
interface KindsInterface { readonly first: Holder<{ a: number }>; readonly second: Holder<{ a: number }> }
function pick<Key extends keyof KindsInterface>(kinds: KindsInterface, key: Key): boolean {
	return shown(kinds[key]) && shown(same(kinds[key]));
}
function same<Value>(value: Value): Value { return value; }`},
		"beside an alias of two classes": {source: `type EitherType = Stranger | Plain;
function either(source: EitherType | ExactType<{ a: number }>): void {}
either(stranger); either(plain); either({ a: 1 });`},
		"an instance":           {source: `output(holder);`},
		"a subclass's instance": {source: `output(entity);`},
		"a fresh instance":      {source: `output(new EntityHolder({ a: 1 }));`},
		"an instance that fits the class": {source: tableFunction + `table(holder); table(entity);
table({ table: 'x' });`},
		"an instance of the receiver's class": {source: receiverClass + `receiver.take(holder);
receiver.take(entity);
receiver.tell(holder, 'x'); receiver.tell(box, { a: 1 });`},
		"either of two instances": {source: `output(flag ? holder : entity);`},
		"a fresh literal":         {source: `output({ a: 1 });`},
		"an exact const":          {source: `const First = { a: 1 }; output(First);`},
		"a marked parameter": {source: `function relay(outer: ExactType<{ a: number }>): boolean {
	return shown(outer);
}`},
		"a constrained parameter": {source: `function pass<Held extends Holder<{ a: number }>>(held: Held): boolean {
	return shown(held);
}`},
		"an instance intersected": {source: `declare const both: Holder<{ a: number }> & { extra: number };
shown(both);`},
		"the marker written first": {source: `
function first(source: ExactType<{ a: number }> | Holder<{ a: number }>): void {}
first(holder); first({ a: 1 });`},
		"in parentheses": {source: `
function wrapped(source: (Holder<{ a: number }> | (ExactType<{ a: number }>))): void {}
wrapped(holder);`},
		"beside two classes": {source: `
function two(source: Stranger | Holder<{ a: number }> | ExactType<{ a: number }>): void {}
two(stranger); two(holder); two({ a: 1 });`},
		"on every overload": {source: `function over(source: Plain | ExactType<{ a: number }>): void;
function over(source: Plain | ExactType<{ a: number }>, label?: string): void {}
over(plain);`},
		"a class the guard makes so": {source: `function guarded(source: Plain | ExactType<{ a: number }>): void {}
guarded(plain);`},
	})
}

// TestExactMarkerBesideAClassHoldsEveryOtherArgument: what isn't shown to be an instance is held exact, so a type that
// may hide a key is reported, with `any`, a value that may be either, another class's instance, and a key only the
// class declares.
func TestExactMarkerBesideAClassHoldsEveryOtherArgument(test *testing.T) {
	test.Parallel()
	inexact := []string{"inexactArgument"}
	besideClassRows(test, map[string]exactRow{
		"a type that may hide a key": {`output(wide);`, inexact, []string{"wide"}},
		"any":                        {`output(anything);`, inexact, []string{"anything"}},
		"an instance or a wide one": {`declare const either: Holder<{ a: number }> | { a: number };
output(either);`, inexact,
			[]string{"either"}},
		"a wide value folded into an instance's type": {`
function choose(source: Plain | ExactType<{ a: number }>): void {}
declare const same: { readonly a: number; readonly hidden: string };
choose(flag ? same : new Plain());`, inexact, []string{"same"}},
		"a folded value behind a guard": {`function open(source?: Plain | ExactType<{ a: number }>): void {}
declare const same: { readonly a: number; readonly hidden: string };
function guarded(given?: Plain): void { open(given && (flag ? same : new Plain())); }`, inexact, []string{"same"}},
		"a wide value where the instance is missing": {`declare const maybe: Holder<{ a: number }> | undefined;
output(maybe ?? wide);`, inexact, []string{"wide"}},
		"another class's instance": {`shown(stranger);`, inexact, []string{"stranger"}},
		"a key only the class declares": {`function other(source: Plain | ExactType<{ a: number }>): void {}
const Hiding = { a: 1, hidden: 'x' };
other(Hiding);`, []string{"hiddenKeyArgument"}, []string{"Hiding"}},
		"an instance that fits only the marked half": {tableFunction + `table(new Holder({ b: 1 }));`, inexact,
			[]string{"new Holder({ b: 1 })"}},
		"an instance under a written type argument": {`
function first<Fields extends { readonly table: string }>(source: BoxOf<Fields> | ExactType<Fields>): Fields[] {
	return [];
}
first<{ readonly table: string }>(box);`, inexact, []string{"box"}},
		"an instance where the marked half is the class": {`
function fieldsOf<Fields extends object>(source: BoxOf<Fields> | ExactType<Fields>): Fields[] { return []; }
fieldsOf<BoxOf<{ a: number }>>(box);`, inexact, []string{"box"}},
		"an instance of another receiver's class": {receiverClass + `receiver.take(new Holder({ b: 1 }));`, inexact,
			[]string{"new Holder({ b: 1 })"}},
		"an instance bound by neither the receiver nor the call": {
			receiverClass + `receiver.tell(new Holder({ b: 1 }), 'x');`, inexact, []string{"new Holder({ b: 1 })"}},
		"a spread argument list": {`declare const parts: [Holder<{ a: number }>]; shown(...parts);`,
			[]string{"spreadArgument"}, []string{"...parts"}},
	})
}

// TestExactMarkerBesideAClassNeedsANominalClass: an object with a class's members passes for an instance to tsc where
// the class has no private member, so with adamic/nominal-class off somewhere such a class's instance is no longer told
// from one, and is held exact.
func TestExactMarkerBesideAClassNeedsANominalClass(test *testing.T) {
	test.Parallel()
	guards := maps.Clone(heldGuardsOn)
	guards[NominalClass.Name] = rule_testing.GuardOnHereOffElsewhere
	const imported = "import type { ExactType } from './Markers.ts';\n" + besideClasses
	runExactRowsUnder(test, imported, exactMarkerFiles, guards, map[string]exactRow{
		"a class with a private member": {source: `shown(holder);`},
		"a class with none": {`function guarded(source: Plain | ExactType<{ a: number }>): void {}
guarded(plain);`,
			[]string{"inexactArgument"}, []string{"plain"}},
	})
}

// TestExactMarkerBesideAClassHoldsNothingInTheBody: the parameter may be an instance, whose subclass holds keys its
// type hides, so a spread of it isn't trusted, narrowed or not, and it isn't exact where another parameter asks it.
func TestExactMarkerBesideAClassHoldsNothingInTheBody(test *testing.T) {
	test.Parallel()
	besideClassRows(test, map[string]exactRow{
		"a spread": {`function spread(source: Plain | ExactType<{ a: number }>): object {
	return { ...base, ...source };
}`,
			[]string{"laterSpread"}, []string{"...source"}},
		"a spread past the instance": {`function spread(source: Plain | ExactType<{ a: number }>): object {
	if(source instanceof Plain) { return base; }
	return { ...base, ...source };
}`, []string{"laterSpread"}, []string{"...source"}},
		"passed on": {`function relay(source: Plain | ExactType<{ a: number }>): object { return strict(source); }`,
			[]string{"inexactArgument"}, []string{"source"}},
	})
}

// TestExactMarkerBesideAClassNeverStandsForTheWholeMarker: a body whose parameter is the marker's whole type trusts it,
// so a view, an overload or a slot that also takes an instance would hand that body one, and is reported as one that
// drops the marker is. The other way round, a view asking for more than the body needs, passes.
func TestExactMarkerBesideAClassNeverStandsForTheWholeMarker(test *testing.T) {
	test.Parallel()
	const looser = `interface LooserInterface { take(source: Plain | ExactType<{ a: number }>): object }
`
	const whole = `class Whole { take(source: ExactType<{ a: number }>): object { return { ...base, ...source }; } }
`
	const stricter = `interface StricterInterface { take(source: ExactType<{ a: number }>): object }
`
	besideClassRows(test, map[string]exactRow{
		"an implemented interface": {looser + `class Taker implements LooserInterface {
	take(source: ExactType<{ a: number }>): object { return { ...base, ...source }; }
}`, []string{"unmarkedHeritage"}, []string{"LooserInterface"}},
		"a base class": {`class Base { take(source: Plain | ExactType<{ a: number }>): object { return [source]; } }
class Taker extends Base {
	override take(source: ExactType<{ a: number }>): object { return { ...base, ...source }; }
}`,
			[]string{"unmarkedBase"}, []string{"take"}},
		"an overload": {`function over(source: Plain | ExactType<{ a: number }>): object;
function over(source: ExactType<{ a: number }>): object { return { ...base, ...source }; }`,
			[]string{"unmarkedHere"}, []string{"over"}},
		"an instance seen as an interface": {looser + whole + `const seen: LooserInterface = new Whole();`,
			[]string{"seenAsUnmarked"}, []string{"new Whole()"}},
		"a function put in a slot": {`interface SlotInterface {
	readonly run: (source: Plain | ExactType<{ a: number }>) => object;
}
const slot: SlotInterface = { run: strict };`, []string{"takenAsValue"}, []string{"strict"}},
		"a stricter interface": {source: stricter + `class Loose implements StricterInterface {
	take(source: Plain | ExactType<{ a: number }>): object { return [source]; }
}
const seen: StricterInterface = new Loose();`},
		"the same spelling": {source: looser + `class Same implements LooserInterface {
	take(source: Plain | ExactType<{ a: number }>): object { return [source]; }
}
const seen: LooserInterface = new Same();`},
	})
}

// TestExactMarkerBesideAClassSeenBesideAnother: a view, an overload or a slot that names a class the body doesn't, or
// the same class with other type arguments, lets an instance into the body's marked half with nothing checked, so it is
// reported. One naming fewer classes, a subclass of one, or none asks more than the body does.
func TestExactMarkerBesideAClassSeenBesideAnother(test *testing.T) {
	test.Parallel()
	const taker = `class Taker implements TakerInterface {
	take(source: Holder<{ a: number }> | Plain | ExactType<{ a: number }>): object { return [source]; }
}
`
	view := func(parameter string) string {
		return "interface TakerInterface { take(source: " + parameter + "): object }\n" + taker
	}
	besideClassRows(test, map[string]exactRow{
		"an interface naming another class": {view(`Stranger | ExactType<{ a: number }>`), []string{"unmarkedHeritage"},
			[]string{"TakerInterface"}},
		"an interface naming a class of the same members": {`
class Twin { readonly a: number = 1; readonly hidden: string = 'x'; }
` + view(`Twin | ExactType<{ a: number }>`), []string{"unmarkedHeritage"}, []string{"TakerInterface"}},
		"an interface naming another class too": {
			view(`Holder<{ a: number }> | Stranger | ExactType<{ a: number }>`), []string{"unmarkedHeritage"},
			[]string{"TakerInterface"}},
		"an interface naming other type arguments": {view(`Holder<{ b: number }> | ExactType<{ a: number }>`),
			[]string{"unmarkedHeritage"}, []string{"TakerInterface"}},
		"an overload": {`function over(source: Stranger | ExactType<{ a: number }>): object;
function over(source: Plain | ExactType<{ a: number }>, label?: string): object { return [source, label]; }`,
			[]string{"unmarkedHere"}, []string{"over"}},
		"a base class": {`class Base { take(source: Stranger | ExactType<{ a: number }>): object { return [source]; } }
class Taker extends Base {
	override take(source: Plain | ExactType<{ a: number }>): object { return [source]; }
}`, []string{"unmarkedBase"}, []string{"take"}},
		"a function in a slot": {`interface SlotInterface {
	readonly run: (source: Stranger | ExactType<{ a: number }>) => object;
}
function read(source: Plain | ExactType<{ a: number }>): object { return [source]; }
const slot: SlotInterface = { run: read };`, []string{"takenAsValue"}, []string{"read"}},
		"two generic signatures": {`interface GenericInterface {
	take<Fields extends FieldsType>(source: Holder<Fields> | ExactType<Fields>): Fields[];
}
class Generic implements GenericInterface {
	take<Fields extends FieldsType>(source: Holder<Fields> | ExactType<Fields>): Fields[] { return []; }
}`, []string{"unmarkedHeritage"}, []string{"GenericInterface"}},
		"an interface naming fewer classes": {source: view(`Holder<{ a: number }> | ExactType<{ a: number }>`)},
		"an interface naming a subclass":    {source: view(`EntityHolder<{ a: number }> | ExactType<{ a: number }>`)},
		"an interface naming none":          {source: view(`ExactType<{ a: number }>`)},
		"an overload for each class": {source: `function over(source: Plain | ExactType<{ a: number }>): object;
function over(source: Stranger | ExactType<{ a: number }>): object;
function over(source: Plain | Stranger | ExactType<{ a: number }>): object { return [source]; }`},
	})
}

// TestExactMarkerBesideAnythingButAClassIsMisplaced: only classes stand beside the marker, and only on a parameter.
func TestExactMarkerBesideAnythingButAClassIsMisplaced(test *testing.T) {
	test.Parallel()
	misplaced, marker := []string{"misplacedExactMarker"}, []string{"ExactType<{ a: number }>"}
	besideClassRows(test, map[string]exactRow{
		"null": {`function other(source: Plain | null | ExactType<{ a: number }>): void {}`,
			misplaced, marker},
		"an interface": {`interface LikeInterface { readonly b: number }
function other(source: Plain | LikeInterface | ExactType<{ a: number }>): void {}`,
			misplaced, marker},
		"an object type": {`function other(source: { b: number } | ExactType<{ a: number }>): void {}`,
			misplaced, marker},
		"two markers": {`function other(source: Plain | ExactType<{ a: number }> | ExactType<{ b: number }>): void {}`,
			[]string{"misplacedExactMarker", "misplacedExactMarker"},
			[]string{"ExactType<{ a: number }>", "ExactType<{ b: number }>"}},
		"a property": {`interface HeldInterface { readonly source: Plain | ExactType<{ a: number }> }`,
			misplaced, marker},
		"an arrow's parameter": {`const arrow = (source: Plain | ExactType<{ a: number }>): object => [source];`,
			misplaced, marker},
		"a result": {`function made(): Plain | ExactType<{ a: number }> { return { a: 1 }; }`,
			misplaced, marker},
	})
}
