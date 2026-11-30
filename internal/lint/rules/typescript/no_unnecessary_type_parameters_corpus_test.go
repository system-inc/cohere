package typescript

// The corpus below is typescript-eslint's own, extracted by executing its tester file with a
// stubbed rule tester rather than by reading it, so every case carries the bytes upstream wrote.
// Every extracted string was then checked byte for byte against the tester source; the one case
// that does not appear verbatim is upstream's `noFormat` template literal, whose backticks and
// `${` are escaped in the source and correctly cooked by the extractor.
const noUnnecessaryTypeParametersFile = "/repository/source/TypeParameters.ts"

type noUnnecessaryTypeParametersCase struct {
	name   string
	source string
	ids    []string
}

var noUnnecessaryTypeParametersValidCases = []noUnnecessaryTypeParametersCase{
	{name: "valid0", source: `
class ClassyArray<T> {
  arr: T[];
}
    `},
	{name: "valid1", source: `
class ClassyArray<T> {
  value1: T;
  value2: T;
}
    `},
	{name: "valid2", source: `
class ClassyArray<T> {
  arr: T[];
  constructor(arr: T[]) {
    this.arr = arr;
  }
}
    `},
	{name: "valid3", source: `
class ClassyArray<T> {
  arr: T[];
  workWith(value: T) {
    this.arr.indexOf(value);
  }
}
    `},
	{name: "valid4", source: `
abstract class ClassyArray<T> {
  arr: T[];
  abstract workWith(value: T): void;
}
    `},
	{name: "valid5", source: `
class Box<T> {
  val: T | null = null;
  get() {
    return this.val;
  }
}
    `},
	{name: "valid6", source: `
class Joiner<T extends string | number> {
  join(els: T[]) {
    return els.map(el => '' + el).join(',');
  }
}
    `},
	{name: "valid7", source: `
declare class Foo {
  getProp<T>(this: Record<'prop', T>): T;
}
    `},
	{name: "valid8", source: `type Fn = <T>(input: T) => T;`},
	{name: "valid9", source: `type Fn = <T extends string>(input: T) => T;`},
	{name: "valid10", source: "type Fn = <T extends string>(input: T) => `a${T}b`;"},
	{name: "valid11", source: `type Fn = new <T>(input: T) => T;`},
	{name: "valid12", source: `type Fn = <T>(input: T) => typeof input;`},
	{name: "valid13", source: `type Fn = <T>(input: T) => keyof typeof input;`},
	{name: "valid14", source: `type Fn = <T>(input: Partial<T>) => typeof input;`},
	{name: "valid15", source: `type Fn = <T>(input: Partial<T>) => input is T;`},
	{name: "valid16", source: `type Fn = <T>(input: T) => { [K in keyof T]: K };`},
	{name: "valid17", source: `type Fn = <T>(input: T) => { [K in keyof T as K]: string };`},
	{name: "valid18", source: "type Fn = <T>(input: T) => { [K in keyof T as `${K & string}`]: string };"},
	{name: "valid19", source: `type Fn = <T>(input: T) => Partial<T>;`},
	{name: "valid20", source: `type Fn = <T>(input: { [i: number]: T }) => T;`},
	{name: "valid21", source: `type Fn = <T>(input: { [i: number]: T }) => Partial<T>;`},
	{name: "valid22", source: `type Fn = <T>(input: { [i: string]: T }) => Partial<T>;`},
	{name: "valid23", source: `type Fn = <T>(input: T) => { [i: number]: T };`},
	{name: "valid24", source: `type Fn = <T>(input: T) => { [i: string]: T };`},
	{name: "valid25", source: `type Fn = <T extends unknown[]>(input: T) => Omit<T, 'length'>;`},
	{name: "valid26", source: `
interface I {
  <T>(value: T): T;
}
    `},
	{name: "valid27", source: `
interface I {
  new <T>(value: T): T;
}
    `},
	{name: "valid28", source: `
function identity<T>(arg: T): T {
  return arg;
}
    `},
	{name: "valid29", source: `
function printProperty<T>(obj: T, key: keyof T) {
  console.log(obj[key]);
}
    `},
	{name: "valid30", source: `
function getProperty<T, K extends keyof T>(obj: T, key: K) {
  return obj[key];
}
    `},
	{name: "valid31", source: `
function box<T>(val: T) {
  return { val };
}
    `},
	{name: "valid32", source: `
function doStuff<K, V>(map: Map<K, V>, key: K) {
  let v = map.get(key);
  v = 1;
  map.set(key, v);
  return v;
}
    `},
	{name: "valid33", source: `
function makeMap<K, V>() {
  return new Map<K, V>();
}
    `},
	{name: "valid34", source: `
function makeMap<K, V>(ks: K[], vs: V[]) {
  const r = new Map<K, V>();
  ks.forEach((k, i) => {
    r.set(k, vs[i]);
  });
  return r;
}
    `},
	{name: "valid35", source: `
function arrayOfPairs<T>() {
  return [] as [T, T][];
}
    `},
	{name: "valid36", source: `
function isNonNull<T>(v: T): v is Exclude<T, null> {
  return v !== null;
}
    `},
	{name: "valid37", source: `
function both<Args extends unknown[]>(
  fn1: (...args: Args) => void,
  fn2: (...args: Args) => void,
): (...args: Args) => void {
  return function (...args: Args) {
    fn1(...args);
    fn2(...args);
  };
}
    `},
	{name: "valid38", source: `
function lengthyIdentity<T extends { length: number }>(x: T) {
  return x;
}
    `},
	{name: "valid39", source: `
interface Lengthy {
  length: number;
}
function lengthyIdentity<T extends Lengthy>(x: T) {
  return x;
}
    `},
	{name: "valid40", source: `
function ItemComponent<T>(props: { item: T; onSelect: (item: T) => void }) {}
    `},
	{name: "valid41", source: `
interface ItemProps<T> {
  item: readonly T;
  onSelect: (item: T) => void;
}
function ItemComponent<T>(props: ItemProps<T>) {}
    `},
	{name: "valid42", source: `
function useFocus<T extends HTMLOrSVGElement>(): [
  React.RefObject<T>,
  () => void,
];
    `},
	{name: "valid43", source: `
function findFirstResult<U>(
  inputs: unknown[],
  getResult: (t: unknown) => U | undefined,
): U | undefined;
    `},
	{name: "valid44", source: `
function findFirstResult<T, U>(
  inputs: T[],
  getResult: (t: T) => () => [U | undefined],
): () => [U | undefined];
    `},
	{name: "valid45", source: `
function getData<T>(url: string): Promise<T | null> {
  return Promise.resolve(null);
}
    `},
	{name: "valid46", source: `
function getData<T>(url: string): Promise<T extends null ? T : null> {
  return Promise.resolve(null);
}
    `},
	{
		name:   "valid47",
		source: "\nfunction getData<T extends string>(url: string): Promise<`a${T}b`> {\n  return Promise.resolve(null);\n}\n    ",
	},
	{name: "valid48", source: `
async function getData<T>(url: string): Promise<T | null> {
  return null;
}
    `},
	{name: "valid49", source: `declare function get(): void;`},
	{name: "valid50", source: `declare function get<T>(param: T[]): T;`},
	{name: "valid51", source: `declare function box<T>(val: T): { val: T };`},
	{name: "valid52", source: `declare function identity<T>(param: T): T;`},
	{name: "valid53", source: `declare function compare<T>(param1: T, param2: T): boolean;`},
	{name: "valid54", source: `declare function example<T>(a: Set<T>): T;`},
	{name: "valid55", source: `declare function example<T>(a: Set<T>, b: T[]): void;`},
	{name: "valid56", source: `declare function example<T>(a: Map<T, T>): void;`},
	{name: "valid57", source: `declare function example<T, U extends T>(t: T, u: U): U;`},
	{name: "valid58", source: `declare function makeSet<K>(): Set<K>;`},
	{name: "valid59", source: `declare function makeSet<K>(): [Set<K>];`},
	{name: "valid60", source: `declare function makeSets<K>(): Set<K>[];`},
	{name: "valid61", source: `declare function makeSets<K>(): [Set<K>][];`},
	{name: "valid62", source: `declare function makeMap<K, V>(): Map<K, V>;`},
	{name: "valid63", source: `declare function makeMap<K, V>(): [Map<K, V>];`},
	{name: "valid64", source: `declare function makeArray<T>(): T[];`},
	{name: "valid65", source: `declare function makeArrayNullish<T>(): (T | null)[];`},
	{name: "valid66", source: `declare function makeTupleMulti<T>(): [T | null, T | null];`},
	{name: "valid67", source: `declare function takeTupleMulti<T>(input: [T, T]): void;`},
	{name: "valid68", source: `declare function takeTupleMultiNullish<T>(input: [T | null, T | null]): void;`},
	{name: "valid69", source: `declare function arrayOfPairs<T>(): [T, T][];`},
	{name: "valid70", source: `declare function fetchJson<T>(url: string): Promise<T>;`},
	{name: "valid71", source: `declare function fetchJsonTuple<T>(url: string): Promise<[T]>;`},
	{name: "valid72", source: `declare function fn<T>(input: T): 0 extends 0 ? T : never;`},
	{name: "valid73", source: `declare function useFocus<T extends HTMLOrSVGElement>(): [React.RefObject<T>];`},
	{name: "valid74", source: `
declare function useFocus<T extends HTMLOrSVGElement>(): {
  ref: React.RefObject<T>;
};
    `},
	{name: "valid75", source: `
interface TwoMethods<T> {
  a(x: T): void;
  b(x: T): void;
}

declare function two<T>(props: TwoMethods<T>): void;
    `},
	{name: "valid76", source: `
type Obj = { a: string };

declare function hasOwnProperty<K extends keyof Obj>(
  obj: Obj,
  key: K,
): obj is Obj & { [key in K]-?: Obj[key] };
    `},
	{name: "valid77", source: `
type AsMutable<T extends readonly unknown[]> = {
  -readonly [Key in keyof T]: T[Key];
};

declare function makeMutable<T>(input: T): MakeMutable<T>;
    `},
	{name: "valid78", source: `
type AsMutable<T extends readonly unknown[]> = {
  -readonly [Key in keyof T]: T[Key];
};

declare function makeMutable<T>(input: T): MakeMutable<typeof input>;
    `},
	{name: "valid79", source: `
type ValueNulls<U extends string> = {} & {
  [P in U]: null;
};

declare function invert<T extends string>(obj: T): ValueNulls<T>;
    `},
	{name: "valid80", source: `
interface Middle {
  inner: boolean;
}

type Conditional<T extends Middle> = {} & (T['inner'] extends true ? {} : {});

function withMiddle<T extends Middle = Middle>(options: T): Conditional<T> {
  return options;
}
    `},
	{name: "valid81", source: `

declare function forEachReturnStatement<T>(
  body: ts.Block,
  visitor: (stmt: ts.ReturnStatement) => T,
): T | undefined;
    `},
	{name: "valid82", source: `

declare const isNodeOfType: <NodeType extends AST_NODE_TYPES>(
  nodeType: NodeType,
) => node is Extract<TSESTree.Node, { type: NodeType }>;
    `},
	{name: "valid84", source: `

export const isNotTokenOfTypeWithConditions =
  <
    TokenType extends AST_TOKEN_TYPES,
    ExtractedToken extends Extract<TSESTree.Token, { type: TokenType }>,
    Conditions extends Partial<ExtractedToken>,
  >(
    tokenType: TokenType,
    conditions: Conditions,
  ): ((
    token: TSESTree.Token | null | undefined,
  ) => token is Exclude<TSESTree.Token, Conditions & ExtractedToken>) =>
  (token): token is Exclude<TSESTree.Token, Conditions & ExtractedToken> =>
    tokenType in conditions;
    `},
	{name: "valid85", source: `
type Foo<T, S> = S extends 'somebody'
  ? T extends 'once'
    ? 'told'
    : 'me'
  : never;

declare function foo<T>(data: T): <S>(other: S) => Foo<T, S>;
    `},
	{name: "valid86", source: `
type Foo<T, S> = S extends 'somebody'
  ? T extends 'once'
    ? 'told'
    : 'me'
  : never;

declare function foo<T>(data: T): <S>(other: S) => Foo<S, T>;
    `},
	{name: "valid87", source: `
declare function mapObj<K extends string, V>(
  obj: { [key in K]?: V },
  fn: (key: K, val: V) => number,
): number[];
    `},
	{name: "valid91", source: `
type Identity<T> = T;

type Mapped<T, Value> = Identity<{ [P in keyof T]: Value }>;

declare function sillyFoo<Data, Value>(
  c: Value,
): (data: Data) => Mapped<Data, Value>;
    `},
	{name: "valid92", source: `
type Silly<T> = { [P in keyof T]: T[P] };

type SillyFoo<T, Value> = Silly<{ [P in keyof T]: Value }>;

type Foo<T, Value> = { [P in keyof T]: Value };

declare function foo<T, Constant>(data: T, c: Constant): Foo<T, Constant>;
declare function foo<T, Constant>(c: Constant): (data: T) => Foo<T, Constant>;

declare function sillyFoo<T, Constant>(
  data: T,
  c: Constant,
): SillyFoo<T, Constant>;
declare function sillyFoo<T, Constant>(
  c: Constant,
): (data: T) => SillyFoo<T, Constant>;
    `},
	{name: "valid93", source: `
const f = <T,>(setValue: (v: T) => void, getValue: () => NoInfer<T>) => {};
    `},
	{name: "valid94", source: `
const f = <T,>(
  setValue: (v: T) => NoInfer<T>,
  getValue: (v: NoInfer<T>) => NoInfer<T>,
) => {};
    `},
}

var noUnnecessaryTypeParametersInvalidCases = []noUnnecessaryTypeParametersCase{
	{name: "invalid0", source: `const func = <T,>(param: T) => null;`, ids: []string{"sole"}},
	{name: "invalid1", source: `const func = <T,>(param: [T]) => null;`, ids: []string{"sole"}},
	{name: "invalid2", source: `const func = <T,>(param: T[]) => null;`, ids: []string{"sole"}},
	{name: "invalid4", source: `
interface I {
  <T>(value: T): void;
}
      `, ids: []string{"sole"}},
	{name: "invalid5", source: `
interface I {
  m<T>(x: T): void;
}
      `, ids: []string{"sole"}},
	{name: "invalid6", source: `
class Joiner<T extends string | number> {
  join(el: T, other: string) {
    return [el, other].join(',');
  }
}
      `, ids: []string{"sole"}},
	{name: "invalid7", source: `
declare class C<V> {}
      `, ids: []string{"sole"}},
	{name: "invalid8", source: `
declare class C<T, U> {
  method(param: T): U;
}
      `, ids: []string{"sole", "sole"}},
	{name: "invalid9", source: `
declare class C {
  method<T, U>(param: T): U;
}
      `, ids: []string{"sole", "sole"}},
	{name: "invalid11", source: `
declare class Foo {
  foo<T>(this: T): void;
}
      `, ids: []string{"sole"}},
	{name: "invalid12", source: `
function third<A, B, C>(a: A, b: B, c: C): C {
  return c;
}
      `, ids: []string{"sole", "sole"}},
	{name: "invalid13", source: `
function foo<T>(_: T) {
  const x: T = null!;
  const y: T = null!;
}
      `, ids: []string{"sole"}},
	{name: "invalid14", source: `
function foo<T>(_: T): void {
  const x: T = null!;
  const y: T = null!;
}
      `, ids: []string{"sole"}},
	{name: "invalid15", source: `
function foo<T>(_: T): <T>(input: T) => T {
  const x: T = null!;
  const y: T = null!;
  return null!;
}
      `, ids: []string{"sole"}},
	{name: "invalid16", source: `
function foo<T>(_: T) {
  function withX(): T {
    return null!;
  }
  function withY(): T {
    return null!;
  }
}
      `, ids: []string{"sole"}},
	{name: "invalid17", source: `
function parseYAML<T>(input: string): T {
  return input as any as T;
}
      `, ids: []string{"sole"}},
	{name: "invalid18", source: `
function printProperty<T, K extends keyof T>(obj: T, key: K) {
  console.log(obj[key]);
}
      `, ids: []string{"sole"}},
	{name: "invalid19", source: `
function fn<T>(param: string) {
  let v: T = null!;
  return v;
}
      `, ids: []string{"sole"}},
	{name: "invalid20", source: `
function both<
  Args extends unknown[],
  CB1 extends (...args: Args) => void,
  CB2 extends (...args: Args) => void,
>(fn1: CB1, fn2: CB2): (...args: Args) => void {
  return function (...args: Args) {
    fn1(...args);
    fn2(...args);
  };
}
      `, ids: []string{"sole", "sole"}},
	{name: "invalid21", source: `
function getLength<T extends { length: number }>(x: T) {
  return x.length;
}
      `, ids: []string{"sole"}},
	{name: "invalid22", source: `
interface Lengthy {
  length: number;
}
function getLength<T extends Lengthy>(x: T) {
  return x.length;
}
      `, ids: []string{"sole"}},
	{name: "invalid23", source: `declare function get<T>(): unknown;`, ids: []string{"sole"}},
	{name: "invalid26", source: `declare function take<T>(param: T): void;`, ids: []string{"sole"}},
	{name: "invalid27", source: `declare function take<T extends object>(param: T): void;`, ids: []string{"sole"}},
	{name: "invalid28", source: `declare function take<T, U = T>(param1: T, param2: U): void;`, ids: []string{"sole"}},
	{name: "invalid29", source: `declare function take<T, U extends T>(param: T): U;`, ids: []string{"sole"}},
	{name: "invalid30", source: `declare function take<T, U extends T>(param: U): U;`, ids: []string{"sole"}},
	{name: "invalid31", source: `declare function get<T, U = T>(param: U): U;`, ids: []string{"sole"}},
	{name: "invalid32", source: `declare function get<T, U extends T = T>(param: T): U;`, ids: []string{"sole"}},
	{
		name:   "invalid33",
		source: `declare function compare<T, U extends T>(param1: T, param2: U): boolean;`,
		ids:    []string{"sole"},
	},
	{
		name:   "invalid34",
		source: `declare function get<T>(param: <U, V>(param: U) => V): T;`,
		ids:    []string{"sole", "sole", "sole"},
	},
	{
		name:   "invalid35",
		source: `declare function get<T>(param: <T, U>(param: T) => U): T;`,
		ids:    []string{"sole", "sole", "sole"},
	},
	{name: "invalid39", source: `declare function takeArray<T>(input: T[]): void;`, ids: []string{"sole"}},
	{
		name:   "invalid40",
		source: `declare function takeArrayNullish<T>(input: (T | null)[]): void;`,
		ids:    []string{"sole"},
	},
	{name: "invalid41", source: `declare function takeTuple<T>(input: [T]): void;`, ids: []string{"sole"}},
	{
		name:   "invalid42",
		source: `declare function takeTupleMultiUnrelated<T>(input: [T, number]): void;`,
		ids:    []string{"sole"},
	},
	{name: "invalid43", source: `
declare function takeTupleMultiUnrelatedNullish<T>(
  input: [T | null, null],
): void;
      `, ids: []string{"sole"}},
	{name: "invalid45", source: `type Fn = <T>() => [];`, ids: []string{"sole"}},
	{name: "invalid46", source: `
type Other = 0;
type Fn = <T>() => Other;
      `, ids: []string{"sole"}},
	{name: "invalid47", source: `
type Other = 0 | 1;
type Fn = <T>() => Other;
      `, ids: []string{"sole"}},
	{name: "invalid48", source: `type Fn = <U>(param: U) => void;`, ids: []string{"sole"}},
	{name: "invalid52", source: `type Fn = <T>(value: unknown) => value is T;`, ids: []string{"sole"}},
	{name: "invalid54", source: `
declare function mapObj<K extends string, V>(
  obj: { [key in K]?: V },
  fn: (key: K) => number,
): number[];
      `, ids: []string{"sole"}},
	{name: "invalid55", source: `
declare function setItem<T>(T): T;
      `, ids: []string{"sole"}},
	{name: "invalid56", source: `
interface StorageService {
  setItem<T>({ key: string, value: T }): Promise<void>;
}
      `, ids: []string{"sole"}},
	// Upstream's invalid57, the `Equal<X, Y>` exact-equality idiom, reports twice upstream and is
	// deliberately silent here. It lives in TestNoUnnecessaryTypeParametersRecognizesTheExactEqualityIdiom,
	// verbatim, with the reasoning.
	{name: "invalid58", source: `
function f<T extends any>(x: T): void {
  // @ts-expect-error
  x.notAMethod();
}
      `, ids: []string{"sole"}},
	{name: "invalid59", source: `
class Joiner {
  join<T extends number>(els: T[]) {
    return els.map(el => '' + el).join(',');
  }
}
      `, ids: []string{"sole"}},
	{name: "invalid60", source: `
function join<T extends string | number>(els: T[]) {
  return els.map(el => '' + el).join(',');
}
      `, ids: []string{"sole"}},
	{name: "invalid61", source: `
function join<T extends string & number>(els: T[]) {
  return els.map(el => '' + el).join(',');
}
      `, ids: []string{"sole"}},
	{name: "invalid62", source: `
function join<T extends (string & number) | boolean>(els: T[]) {
  return els.map(el => '' + el).join(',');
}
      `, ids: []string{"sole"}},
	{name: "invalid63", source: `
function join<T extends (string | number)>(els: T[]) {
  return els.map(el => '' + el).join(',');
}
      `, ids: []string{"sole"}},
	{name: "invalid64", source: `
function join<T extends { hoge: string } | { hoge: number }>(els: T['hoge'][]) {
  return els.map(el => '' + el).join(',');
}
      `, ids: []string{"sole"}},
}
