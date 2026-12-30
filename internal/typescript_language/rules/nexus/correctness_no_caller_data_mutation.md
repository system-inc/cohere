# `nexus/correctness-no-caller-data-mutation`

|                        |                                                                                                                                                                             |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Recommendation**     | `error`                                                                                                                                                                     |
| Plugin                 | cohere-native, `nexus`                                                                                                                                                      |
| Auto-fixable           | no                                                                                                                                                                          |
| Needs type information | yes, to tie the written chain to a parameter by symbol and to say where each written property and mutating method is declared; without a checker the rule registers nothing |

## What it checks

A write through a parameter into data project code declares: an assignment (any operator), `++`, `--`,
`delete`, or a call of a mutating default-library collection method (`push`, `unshift`, `pop`, `shift`,
`splice`, `sort`, `reverse`, `fill`, `copyWithin`; a Map's or WeakMap's `set` and `delete`, a Set's or
WeakSet's `add` and `delete`, and `clear`), on a chain of property accesses, element accesses and
non-null assertions whose root is a parameter, or a name the parameter's own pattern takes from it,
`function shorten({ stops }: RouteType)`. Unreassigned local aliases and `for...of` bindings preserve that
origin too. In a function that only its own file calls, such a write is judged at the calls and not where it stands
(below).

Each parameter has one finding, at the first place in the file that changes what it holds, since one answer settles all
of them. The finding names the parameter and gives both answers. Where the change is meant, its type says so,
`stops: MutatedType<StopType[]>`. Where it isn't, change a copy, or give back what changed and let the caller write it.

A value may come from two parameters, `[...home, ...away]`, and each of them has a finding of its own, even at the same
place. Marking one leaves the other's.

A name that a pattern takes in the body is judged as its dotted form is. `const { stops } = route; stops.pop();` is
reported as `const stops = route.stops; stops.pop();` is, and so is `const [first] = route.list; first.note = '';`, and
a pattern in the head of a loop, `for (const { tags } of route.list) tags.push('new')`. These are quiet, as their dotted
forms are:

- a part with a default, `const { stops = [] } = route`, which may be the new list;
- what `...rest` makes, `const [first, ...others] = route.list; others.reverse();`, since that's a new list. It's as new
  in the parameter's own pattern, `function deal([first, ...rest]: StopType[])`, and so is the list of a parameter that
  takes every argument, `function newest(...stops: StopType[])`. A stop in any of them is still the caller's, so
  `others[0].note = ''` is reported;
- a host's own part, `const { dataset } = element; dataset.open = 'yes';`;
- a name that is written again, `let { stops } = route; stops = [...stops]; stops.pop();`.

A default in the function's head is different: `function lastStop({ stops = [] }: RouteType) { return stops.pop(); }` is
reported, and so is `function last(stops: StopType[] = []) { return stops.pop(); }`. A caller who hands over a list loses
a stop from it.

An array pattern is followed into a list or a tuple alone. `const [first] = route.marks`, where `marks` is a Set, isn't.

These are writes as well:

- **`Object.assign(member, patch)`** changes its first argument and gives it back, so the finding points at `member`.
  `Object.assign({}, member, patch)` makes a new object and is silent.
- **Any target in a pattern** that is assigned to, `[card.isSeen] = [true]`, or in the head of a loop,
  `for (card.name of names)`. Elements that only change places, `[cards[0], cards[1]] = [cards[1], cards[0]]`, aren't
  reported by themselves, in whatever list they stand.
- **The language's other ways to change an object it's handed**: `Object.defineProperty`, `Object.defineProperties` and
  `Object.setPrototypeOf`, and `Reflect.set`, `Reflect.defineProperty`, `Reflect.deleteProperty` and
  `Reflect.setPrototypeOf`.

### Array copies preserve element identity

A new array need not contain new objects. The rule follows existing elements through the default
library's `filter`, `slice`, `splice`, `concat`, and `map` when its inline callback returns its first
parameter unchanged (an expression body or a single `return`). Array literals preserve the identity
of their ordinary elements and spreads. `sort` and `reverse` return the same array; indexing, `find`, `at`,
`shift`, `pop`, and `for...of` select its elements. `splice` returns a new array containing the removed
original elements. These contracts also apply to `ReadonlyArray` where available.

The container and the elements are separate: sorting a `slice()` or replacing its slots is silent;
writing a shared element's fields or mutating a shared element collection reports. Known literal
positions (including concat prefixes and negative `at` positions) that select fresh objects stay
silent. A `map` callback that constructs an object, such as `entry => ({ ...entry })`, does not
establish element identity.
Unknown calls, project methods with array-method names and arbitrary callbacks are not followed.
A reassigned local element binding is followed when its initializer (if present) and every assignment
are `shift()` or `pop()` calls returning elements from the same caller origin. This includes
`for (let batch = queue.shift(); batch !== undefined; batch = queue.shift())` and a `while` loop
that assigns `queue.pop()` to its element binding. A fresh-object assignment or a removal call on a
fresh array invalidates that binding. Host-owned properties and the existing process-state and
out-parameter exemptions retain their boundaries through aliases.

Examples below assume `entries` is caller data and `queue` is a shallow copy of it:

| Kind                                       | Example reported write                                                                                              |
| ------------------------------------------ | ------------------------------------------------------------------------------------------------------------------- |
| Local alias of caller data                 | `const alias = entries; alias.push(entry)`                                                                          |
| Filtered elements                          | `entries.filter(keep)[0]!.status = 'done'`                                                                          |
| Sliced elements                            | `entries.slice()[0]!.status = 'done'`                                                                               |
| Identity-mapped elements                   | `entries.map(entry => entry)[0]!.status = 'done'`                                                                   |
| Spread or ordinary array elements          | `[...entries][0]!.status = 'done'`; `[entries[0]!][0]!.status = 'done'`                                             |
| Concatenated receiver or arguments         | `entries.concat([])[0]!.status = 'done'`; `for (const entry of local.concat(entries)) entry.status = 'done'`        |
| Copies sorted or reversed before selection | `entries.slice().sort(compare)[0]!.status = 'done'`; `entries.slice().reverse()[0]!.status = 'done'`                |
| Removed elements and arrays                | `queue.shift()!.status = 'done'`; `queue.pop()!.status = 'done'`; `queue.splice(i, 1)[0]!.status = 'done'`          |
| Found or positional elements               | `entries.find(keep)!.status = 'done'`; `entries.at(0)!.position++`                                                  |
| Aliased selection or iteration             | `const entry = entries.slice()[0]!; entry.status = 'done'`; `for (const entry of entries.slice()) entry.position++` |
| Record or collection elements              | `records.slice()[0]![key] = 1`; `arrays.slice().at(0)!.push(1)`                                                     |

For example, `shelveReturnBatches` builds a queue with `state.batches.filter(...).sort(...)`,
then repeatedly calls `queue.shift()` in a `for` header and update. Writes to `batch.itemsShelved`
and `batch.finished` still change the caller's progress record. Intentional writes can use disable
comments explaining that the progress record is saved after each batch.

The line between data and a host object is where the written property is declared. A property a source
file declares is the caller's data. A property a declaration file declares (`lib.*.d.ts`, the DOM,
`@types/*`, a package's own types) is a host object's API, and setting it is how that API works:
`context.fillStyle`, `port.onmessage`, `element.style.color`, `pattern.lastIndex`. A write with no
declared property (an array element, an index-signature key) counts when the receiver is itself the
caller's data and is an array, a tuple, a `Record`, `Partial`, `Required`, `Pick` or `Omit`, or a type a
source file declares.

## A helper is judged where it's called

A helper is a function that only its own file calls. Nothing is said where it writes, whether it gives something back,
prints or saves. Each of its calls is asked one thing instead: did what the helper changes come in from outside the
function that makes the call?

```ts
// Quiet: only this file calls it.
function strip(member: MemberType): MemberType {
    delete member.password;
    return member;
}

// Reported at the call: whoever asks for a public profile loses the password.
export function toPublicProfile(member: MemberType): MemberType {
    return strip(member);
}

// Silent: the copy is this function's own.
export function toPublicCopy(member: MemberType): MemberType {
    return strip({ ...member });
}
```

It came in from outside where it's a parameter of that function or lies in one, where a copy still shares it with one,
and where React holds it as state. Everything else is the function's own to have changed, so the call is quiet:

- what the function made, even if it reads it again afterwards or calls in a loop,
  `const kept = [...cards]; const deck = withJoker(kept);`;
- what the module holds, or a class through `this`;
- what a call gave it, `strip(findMember(id))`.

Where the function that makes the call is a helper too, its own calls are asked in turn, however many there are. The
finding stands at the first call in a function that isn't one.

A sort shows the difference. This one changes the caller's list, and is reported at `sort(list)`:

```ts
function sort(list: number[]): void {
    // ... puts the elements in order, in place
}

export function sorted(list: number[]): number[] {
    sort(list);
    return list;
}
```

With `const copy = [...list]; sort(copy); return copy;` it's silent.

### Which functions are helpers

- A function that isn't exported, however its export is spelled. So is one written inside another function, and an arrow
  or a function expression that a `const` holds, in parentheses, with `as` or with `satisfies` as well,
  `const mark = ((member) => { ... }) satisfies MarkType`.
- A `private` or a `#` method that the file only calls by a dot. One that's also reached by `hand['add']` or
  `const { add } = this` isn't. What another file does with `hand['add'](cards)` can't be seen, so `private` is taken at
  its word there. Nor is a call seen that goes round `private` by a cast, `(hand as unknown as AdderType).add(cards)`.
- The constructor of a class that isn't exported, judged at each `new`. The class may be one that a `const` holds,
  `const Stack = class { ... }`.

One with overloads is a helper like any other, and its implementation speaks for all of them: what it does and gives
back counts, and what a signature alone says doesn't. So `MutatedType` goes on the implementation's parameter.

A method of the language's that runs a helper, `members.forEach(strip)`, `map`, `filter`, `find` and their kin, `sort`
and `reduce`, is a call of it, judged as if the call were written there. It hands over the elements, and `reduce` what it
starts from: `names.reduce(count, {})` is quiet, and `names.reduce(count, kept)` is reported where `kept` is a parameter.

One that's handed on anywhere else, `listen(strip)`, can be called with anybody's data and is judged where it writes. So
are a method written in an object that others can reach, an arrow or a class kept in a `let` or a class property, a
class that another extends, a method or a class with a decorator, and a component that its own file shows by JSX, since
React hands it its properties. A function in a list or a record that the file keeps to itself,
`const steps = [addTax, addShipping]`, is quiet: nobody else calls it, and its calls can't be followed.

### What still belongs to the caller

A part that a pattern took is the caller's as well: `const { address } = member; moveOut(address);` is reported, and so is
`members.forEach(({ address }) => moveOut(address))`. More is followed to a helper than to a write: a part with a default,
`const { tags = [] } = member; addTag(tags);`, and an element of a Set.

A spread copies one level, and the objects inside stay the caller's. Where a helper writes `member.address.street`,
`moveOut({ ...member })` is reported, and so is a copy kept in a variable first. The finding names what the copy still
shares, and with what (`sharedInsideCopy`): its `address` here, or its elements for a list. A copy with an address of
its own is silent, `moveOut({ ...member, address: { ...member.address } })`, or one that's given it by
`copy.address = ...`.
`Object.assign({}, member)` copies as `{ ...member }` does, and `Array.from(members)`, `toSorted`, `toReversed`,
`toSpliced` and `with` as `[...members]` does: a new list, whose members are still the caller's. So are the members in
`Object.values(table)`, `lists.flat()`, `new Set(members)` and `new Map(table)`. A helper that only sorts such a list, or
adds to such a Set, changes nothing of the caller's, and neither does one that changes a pair of `Object.entries(table)`
and not the member in it.

A copy goes as deep as it's written. Where a helper changes the folders in a folder, and the folders in those, the copy
`{ ...folder, folders: folder.folders.map((one) => ({ ...one })) }` is quiet, and the folders one level further in are
still the caller's. For a type that holds itself, `structuredClone(folder)` copies all of it.

A table's copy, `{ ...members }`, shares every member too. Where a helper writes `members[id].name`, a copy with a new
member written in is silent, `rename({ ...members, [id]: { ...members[id] } }, id)`, and so is one that's given a member
by its key, `copy[id] = { ...copy[id] }`, in a table or in a list. Which member it was isn't asked.

A helper may make that copy itself, `member.address = { ...member.address }; member.address.street = '';`. It changes the
member it was handed and nothing further in, so `moveOut({ ...member })` is silent, and `moveOut(member)` is reported.
The copy has to come first, in a statement of its own that no `if` can pass by, and has to be new:
`cart.items = cart.items ?? []` may still be the caller's list. An element of the copied list, `cart.items[0].count = 1`,
is the caller's as well.

A name that's written again, a parameter among them, is followed where every value it may hold at the call is the
caller's, a value it takes from itself aside: `let stop = first; while (stop) { visit(stop); stop = stop.next; }`. What
it's only given once the call has run doesn't count, so `lines = expand(lines);` is reported, and so is
`expand(lines); lines = [];`. A name that may hold something of the function's own is silent,
`lines = [...lines]; expand(lines);`, and so is `expand(lines); lines = [];` in a loop, whose second turn hands over the
new list.

### React's state and a component's properties

What React holds as state is React's to change, by its setter. Where a helper changes it, the old state changes too, and
React may see nothing to draw again. So the call that hands it over is reported, once for each state:

```tsx
function addItem(cart: CartType, item: ItemType): void {
    cart.items.push(item);
}

const [cart, setCart] = useState<CartType>(emptyCart);
// Reported: it gives back the same object, so React sees no change.
setCart((current) => { addItem(current, item); return current; });
```

State is what React's own `useState` or `useReducer` gives back, by import, and what a `useState` setter hands its
function, where the setter is taken as well and the value is a plain object, a list, a Set or a Map. `useRef`'s `current`
is there to be changed, and so is an object of a class kept by `useState`. A copy made first is as good here as it is
above: `{ ...current }` still shares its `items`, and `{ ...current, items: [...current.items] }` doesn't.

No marker makes such a change right, so the finding asks for a copy, and for the setter. A component's properties belong
to the component that rendered it, and there it asks for a copy, or to call back with what should change.

### A function that's there for the change

An exported function, or a method that others can call, may be handed anybody's data, so what it changes is reported in
its own body, where it writes or where it hands the data to a helper. One kind is quiet: `addItem(cart, item)` and
`turn(game, heading)` give nothing back, so the change is all they can be there for, and whoever calls one asked for it.
Its calls in its own file are judged as a helper's are. Both of these hold for it:

- **It gives nothing back**: `void`, `undefined`, or a promise of either, written or worked out by the checker. One that
  asserts, `asserts parcel is SealedParcelType`, gives an answer: its caller goes on from there knowing something new.
  So does an arrow with no braces, by what its one expression gives: `(tags, tag) => tags.push(tag)` gives back a number,
  and `(tags, tag) => { tags.push(tag); }` nothing.
- **It does nothing more**, and neither does any function of the file it runs. These are something more:
    - a call that can't be read: `console.log`, `fetch`, an imported function, one it was handed, a `new` of a class
      from another file, of one that extends another or of one that a `const` holds, `import()`, a tagged template, or a
      method reached by brackets. The language's own `Math.max` or `names.map(...)` is fine, as long as each function
      handed to it can be read. Throwing is fine as well: `throw new RangeError(...)`, and `throw new OrderError(...)`
      where `class OrderError extends Error` is written in the same file. An error class from another file can't be
      read, and one that extends another of the project's isn't, so a function that throws one of those is reported;
    - a write to anything it wasn't handed and didn't make: `this`, a module's variable or what it holds, or a parameter
      whose default is a module's value. Handing a module's table to a function that only reads it is fine;
    - a write to a property a browser or a package declares, `element.textContent = total`;
    - a getter or a setter of the project's, `using`, a class, and a loop over an `Iterable` that isn't one of the
      language's own collections.

A function written inside another is asked by itself. One that changes what's around it does something more, and so does
the function around it, though that one only changes what it was handed:

```ts
export function wrap(words: string[], lines: string[]): void {
    let current = '';
    const flush = () => { lines.push(current); current = ''; }; // Reported: flush was handed neither.
    for (const word of words) {
        if (current.length + word.length > 80) flush();
        current += `${word} `;
    }
    flush();
}
```

Hand `flush` the list, and set `current` where it's declared, and nothing is reported:
`const flush = (into: string[]) => { into.push(current); };`, called as `flush(lines); current = '';`. Handing it the list
alone isn't enough, since `current` isn't `flush`'s own either. If the file keeps `wrap` to itself, it's a helper, and its
calls are judged.

### Where the change is meant

`MutatedType` (below) goes on the parameter of the function that makes the call, `member: MutatedType<MemberType>` in
`toPublicProfile`, or in the type of the pattern that takes the value. That answers for every call and every write of that
parameter, a copy that still shares something with it among them: `const top = cards.slice(0, 3); see(top);` keeps its
copy, and `cards` is marked. On the helper's own parameter it says more: every call of that helper is silent. A helper
needs none otherwise. Each quiet write is counted in `--coverage` under its helper.

`takeLine(words)` uses up a list line by line and gives an answer besides. It's quiet over a list the calling function
made, and where that function was handed `words` itself, `words: MutatedType<string[]>` says that it uses them up:

```ts
function takeLine(words: string[]): string {
    let line = '';
    while (words.length > 0 && line.length < 80) line += `${words.shift()} `;
    return line;
}

export function wrapped(text: string): string[] {
    const words = text.split(' ');
    const lines: string[] = [];
    while (words.length > 0) lines.push(takeLine(words));
    return lines;
}
```

### What this lets go

The promise is that somebody else's data doesn't change unasked. **A mistake in data the calling function owns itself is
let go**, however wrong the result. These seven days are one object, and what is noted on Monday shows on all of them:

```ts
const day: DayType = { notes: [] };
const days = Array.from({ length: 7 }, () => day);
note(days[0], 'Water the plants'); // Quiet.
```

So are these, where the data is somebody else's and the rule doesn't see it:

- a call from another file;
- what a module or `this` holds, by any road: a shared value, `fillCard(blankCard, name)`, an entry of a module's Map, or
  a list of the class's own. `splitIntoTeams(guests, red, blue)` may take each guest out of a module's `guests` as it
  deals them, and `guests.length` on the next line is then 0. A direct write to such a value isn't reported either;
- what a call gave back, `strip(findMember(members, name))`, even where it's the very thing the call was handed;
- a reducer that somebody also calls by hand with real data, `board.caseReducers.added(plan, action)`. It writes to
  `plan` as it writes to a draft;
- a method of a record the file keeps to itself, `selection.flip(chosen, id)`, React's state among what it's handed;
- a method reached by a key that's worked out, `hand[key](cards)`;
- a default inside a pattern that is the caller's, `function fill(rows: string[], { into = rows }: OptionsType)`, and an
  argument that turns out to be `undefined` where the parameter's default is the caller's;
- a new list filled with the caller's elements one by one, `for(const member of members) late.push(member)`, or made by a
  callback, `members.map((member) => ({ ...member }))` or `members.flatMap((member) => member.children)`;
- a copy made by `Object.fromEntries`, by `flat` with a depth of its own, `lists.flat(2)`, or by `flat` of a list whose
  elements aren't all lists;
- a direct write through a copy made by `Array.from`, `toSorted`, `toReversed`, `toSpliced`, `with`, `flat`, `new Set` or
  `new Map`, `members.toSorted()[0].name = ''`, or through `values` or `entries`,
  `for(const member of table.values()) member.name = ''`. Only what is handed to a helper is followed there;
- a direct write to a value that is one of two, `const own = lines ?? []; own.push('')`, whichever side of the `??` the
  caller's list stands on, and the same with `||` or a conditional, in a helper too. Handed to a helper, `end(own)`,
  it's followed;
- a name that may also hold something new, whichever it holds at the call, and one written by a pattern, by a loop's head,
  by `??=` or by `&&=`, `lines &&= expand(lines)`;
- a value that comes from very many names written from each other, sixty in one loop, which may be followed only in part;
- a copy given some new member, written in or by its key, where the helper changes another;
- a direct write to React's state, `cart.items.push(item)` in the component that holds it, where no helper is handed it;
- React's state from a hook that another file exports under a name of its own, neither `useState` nor `useReducer`;
- a copy that's given its own address only after the call, `moveOut(copy); copy.address = { ...member.address }`, since
  the rule doesn't ask which comes first;
- a copy that's given the caller's address again, `copy = { ...member }; copy.address = member.address; moveOut(copy)`;
- a value handed over through something else: `strip(held = member)`, `(log(name), member)`, `await member`,
  `Object.seal(member)`, `new Object(member)`, `new Proxy(member, {})` or `arguments[0]`;
- a method a subclass overrides, which is read as the class wrote it;
- a `toString` or a `toJSON` of the project's that `String(order)` or `JSON.stringify(order)` runs;
- a `Date`'s setter on a module's own value, which the rule doesn't read as a write;
- a helper that is generic over what it changes, `merge<Target extends object>(target: Target, patch: Partial<Target>)`,
  whether it writes `Object.assign(target, patch)` or `target[key] = patch[key]`. Its type says nothing of whose data
  that is, so neither the write nor a call that hands it a caller's data is reported. One that is generic over a type
  of the project's, `<Target extends MemberType>`, is judged as any other.

`cohere-go/correctness-no-caller-data-mutation` is stricter: it reports every such write where it stands, and a Go
function whose contract is to fill a parameter says so in its doc comment.

## The contracts, said in the type

Three contracts let a declaration say once what would otherwise be a suppression at every write. Each is
a marker in the type where the contract applies, an identity alias declared once in Nexus that
TypeScript sees straight through: `MutatedType<Value>`, `ProcessStateType<Value>` and
`InstallsAccessorType<Value>`.

- **Read from the annotation as written.** The checker erases an identity alias from every type it
  produces, so the rule reads the type node, resolved through the checker to the alias's declaration.
- **Recognized by the declaration's name and shape**, never by the file declaring it: a type alias of
  the marker's name whose one type parameter is its whole body, `type MutatedType<Value> = Value`. A
  same-named alias of any other shape changes the type it marks and is no marker.
- **Reached through imports**: a renamed import, a namespace import (`Markers.MutatedType<...>`), a
  re-export, or one non-generic alias whose body names the marker, so a type can be declared as marked
  once. A generic alias wrapping the marker, and a union or an array holding it, are no marker.
- **No reason is required.** The reason is an ordinary comment beside the declaration.

### The tags the markers replaced

Each contract was a doc tag first: `@processState <why>`, `@mutates <parameter> <why>` and
`@installsAccessor <why>`. A tag is invisible to TypeScript and names its subject as text, so a renamed
parameter silently turned its `@mutates` off (#6bjfem3). None is read now. Each is reported
(`contractTag`) wherever a doc comment in the file carries it, on any declaration or statement, with a
message naming the marker that replaced it, and it exempts nothing, so the write it once excused reports
too. The repair is the marker, with the tag's reason kept as an ordinary comment beside the declaration:

```ts
// Before: /** @mutates entity the scheduler persists the record after run returns */
// The scheduler persists the record after run returns.
protected abstract run(entity: MutatedType<JobRecordInterface>, context: ContextInterface): Promise<void>;
```

A mention of a tag in backticks, inside a word or in a string is no tag, since the JSDoc parser reads none
of them as one.

## Process state: `ProcessStateType<Value>`

Some objects are not a caller's data but state the whole process shares: a long-lived hub every helper
is handed, an observer, a registry. Writing through one is what it is for. Rather than a suppression at
every write, the parameter's type says so, once for the hub's type when an alias declares it:

```ts
// The live hub, one per process: every event and watcher keeps it current in place.
type LiveHubType = ProcessStateType<LiveHubInterface>;

function reconcile(hub: LiveHubType) { hub.count += 1; }
```

A write through a parameter whose own annotation names the marker is then exempt.

- **Only the marked parameter.** A name the parameter's own pattern takes, `function reconcile({ files }: LiveHubType)`,
  and an unmarked parameter of the same type (`hub: LiveHubInterface`), still report. In the body, `const { files } = hub`
  is exempt, as `hub.files` is.

## An out-parameter by contract: `MutatedType<Value>`

Some methods are handed a record to fill in, and that is their contract. A scheduled job's abstract
`run(entity, context)` in Base is the case: the scheduler persists `entity` after
`run` returns, so every job's override writes its outcome onto it. The method that defines the
contract can state it once for all overrides, on the parameter:

```ts
// The scheduler persists the record after run returns.
protected abstract run(entity: MutatedType<JobRecordInterface>, context: ContextInterface): Promise<void>;
```

A write through that parameter is then exempt in the marked method and in every method that overrides or
implements it, at any depth. The marker goes on a parameter of a method, of an interface's method signature or
of any other function (below).

- **Overrides are found through the checker**, from the class's and interface's base types and its
  implemented interfaces, never by name. A method that shares the marked method's name, or its
  parameter's name, without overriding it still reports.
- **The parameter is matched by position** in the marked declaration, since an override may rename it.
  Every other parameter of the method still reports, and so does a plain function's, since a method's
  contract reaches only methods. A destructured parameter can carry the marker too.
- Each write a contract excuses is counted in `--coverage`, under the contract's method or function, its
  parameter and the file declaring them.

### On any other function

Any other function declares its own parameters and overrides nothing, so its own parameter may carry the
marker too, as a kernel handed a buffer to fill does, however it's written:

```ts
function times(into: MutatedType<number[]>, vector: number[]): void { ... }
const times = (into: MutatedType<number[]>, vector: number[]): void => { ... };
```

That exempts writes through the marked parameter in that function alone: every other parameter of it
still reports, and so does every other function in the file. It is the same contract
`cohere-go/correctness-no-caller-data-mutation` reads from a Go function's doc comment,
`// Mutates: <parameter> <why>`. A method in an object, a constructor and a setter are read too. So is a
callback written in place: `rows.forEach((row: MutatedType<RowType>) => strip(row))` hands `strip` a row to
change, and is quiet.

## A property written through an accessor: `InstallsAccessorType<Value>`

Some decorators install a getter and a setter on the property they decorate when the object is built, and
the checker can't see them. Base's ORM is the case: `@OrmColumn(...) declare status` becomes an accessor
whose setter records the field as changed, so the repository writes back only the fields that changed.
Assigning such a property calls that setter, as assigning a declared `set value()` does. The decorator's
return type says so once:

```ts
// Every column gets a setter that records it as changed.
export function OrmColumn(type: OrmColumnType, options?: OrmColumnOptions): InstallsAccessorType<PropertyDecorator> { ... }
```

An assignment (any operator), `++` or `--` of a property one of whose declarations carries a decorator
that resolves to a marked function is then declined, and counted in `--coverage` under the decorator.

- **The decorator is resolved by symbol**, written as a call (`@OrmColumn(...)`) or a reference
  (`@Tracked`), through any import alias, never by its name. An overloaded function counts when any of
  its declarations is marked. A decorator bound to a variable is not read.
- **Only the decorated property itself.** A write into its value (`entity.meta.reason = 'x'`), a
  collection call on it (`entity.tags.push(tag)`) and a `delete` of it reach no setter, so each still
  reports. So does a property whose decorators are all unmarked: a relation, a label.

## What it declines

Each is a missed finding, never a false one.

- **A callback's parameter**: a function expression or arrow handed straight to a call or `new`, or
  invoked on the spot. A reduce accumulator is the reduce's own value, and an element `forEach` hands
  over belongs to the code iterating it, on the same page. The cost: `Object.entries(byGroup).map(function([group, items]) { return items.sort(...); })`
  reorders the caller's arrays and is not reported.
- **A trap of a `Proxy`**, `new Proxy(order, { set(target, key, value) { return Reflect.set(target, key, value); } })`:
  carrying out the write is what a trap is for, however it's written. It's known by the language's own
  `ProxyHandler`, in an object that is typed as one or a class that implements it.
- **A library's draft**, which is there to be written to. Redux Toolkit hands one to each reducer of a slice, and Immer
  to each recipe:

    ```ts
    const board = createSlice({
        name: 'board',
        initialState,
        reducers: {
            added(state, action: PayloadAction<TaskType>) {
                state.tasks.push(action.payload); // quiet
            },
            tagged(state, { payload }: PayloadAction<TaskType>) {
                payload.tags.push('new'); // reported: this is no draft
                state.tasks.push(payload);
            },
        },
    });
    ```

    No library is known by its name. A draft's type says it by taking `readonly` off what the value holds,
    `{ -readonly [Key in keyof State]: ... }`, in a declaration file. A library can also say it by what it takes back:
    Redux Toolkit's `merge(current: Result, response: Result): Result | void` takes a new result or nothing, and nothing
    means that `current` was changed. The rule reads the type as it's written,
    `state: Draft<State>`, since the finished one doesn't always show it: a draft of a list is a plain list. It reads the
    parameter's own annotation, a type somebody wrote where the function stands (`CaseReducer`, `Producer`), and the
    declaration of the call the function is handed to. A slice needs the last: TypeScript works out what `createSlice`
    wants of its reducers from the reducers themselves, so a `state: BoardType` written by hand hides the draft
    everywhere else.

    What TypeScript works out from the project's own functions doesn't count, since that can change with the order they
    stand in. So a reducer is reported where it reaches the library through a function that says nothing of drafts,
    `createSlice(identity({ ... }))`, after a spread, `run(...given, { change(state) { ... } })`, and where the function
    that's called is one of two, `(isLocal ? localStore : store).change({ run(state) { ... } })`. A choice made inside a
    function, `getStore().change(...)`, isn't seen, and there the finding may still come and go with which of the two is
    declared first.

    A function put in by its name, `reducers: { added }` or `produce(board, rename)`, counts where its name stands nowhere
    but in such places, or in calls that hand on another draft, `produce(board, (draft) => rename(draft))`. So do the
    functions in an object under a `const`, `reducers` or `reducers: { ...kept }`, where the object's name does. An
    exported one is reported, since another file may hand it real data, and so is one that a function gives back,
    `const toggles = (key) => (state) => { ... }` with `reducers: { toggled: toggles('isOpen') }`. Give the parameter the library's type, `state: Draft<BoardType>`. A type of
    the project's own that takes `readonly` off is no draft, since `MutatedType` says it there.

    A package's helper type for this, `type Writable<T> = { -readonly [Key in keyof T]: T[Key] }`, counts as well, though
    no library made a draft: `close(order: Writable<OrderType>)` says of its caller's order that it'll be written to, as
    `MutatedType` does. Only where the function is a helper are its calls still judged.

- **A property that the project adds to a library's interface**, in `declare module 'fastify' { ... }` or
  `declare global { ... }`: `request.user = user`. The object is the library's, which knows nothing of `user`, and the
  property is there to pass something along in. What it holds is quiet with it, `request.trace.push(step)`. That lets go
  a change to something that others hold too, `request.user.roles.push('admin')` where every request of a user is given
  the same one. By its own name, `user.roles.push('admin')`, it's reported. An interface of the project's own that
  extends the library's, `interface OwnRequest extends Request { owner: UserType }`, is the project's data.
- **A setter** on a project class: assigning it calls code written to be called that way. So does
  assigning a property a marked decorator installs an accessor on (above).
- **A parameter the function gives another value** anywhere, `stops = stops ?? []`: a write may land in the new one. A
  default in the function's head, `stops = []`, is no such thing, and the write is reported. This is for a write where it
  stands. A name that's handed to a helper is asked what it holds at the call (above).
- **A chain through `this`, an unknown call's result, or a cast**, and a target typed `any`.
  The array contracts above are the supported call results.
- **`list.length = 0`**: `length` is declared by the default library, so the truncation of a caller's
  array is silent.
- **A default-library typed array** (`buffer[offset] = 0` on a `Uint8Array`): declared by the default
  library, and a buffer handed in to be filled is that API's shape.
- **An accumulator a recursion owns**: a visited set, a memo or a counter that one walk threads through
  itself. A write through the parameter is declined when all three hold, read from the file:
    1. The function is on a cycle of calls resolved by symbol: it calls itself, or a partner that calls it
       back, a method called on another instance of its class included, and a `#` method followed as its
       TypeScript-private twin is, by the symbol the call resolves to. A call written inside an arrow
       (`children.map((child) => walk(child, seen))`) belongs to the function around it. A call through a
       function value the checker can't tie to a declaration is no edge, so a recursion through one is no
       cycle.
    2. Every call from one function of the cycle to another passes the parameter on as the binding itself,
       not a copy or another value, and no function of the cycle reassigns it.
    3. The value is fresh where the cycle is entered: every call into it from outside passes a `new`
       expression, an object or array literal, or a `const` the calling function declares with one, and a
       call that leaves it out takes a default that is one. Where callers can't all be seen (an exported
       function, one handed on as a value, a method that is neither `private` nor `#`), the parameter's
       fresh default is what makes it fresh.

    ```ts
    function walk(node: NodeType, seen = new Set<NodeType>()): void {
        if (seen.has(node)) return;
        seen.add(node);
        for (const child of node.children) walk(child, seen);
    }
    ```

    Each declined write is counted in `--coverage` under the function and its parameter. A caller outside
    the cycle passing a set it keeps, a module-level `const`, or its own parameter keeps the write reported,
    since the set it hands in is then its data.
