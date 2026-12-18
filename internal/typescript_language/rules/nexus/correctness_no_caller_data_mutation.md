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
non-null assertions whose root is a parameter, or a name destructured from one. Unreassigned
local aliases and `for...of` bindings preserve that origin too.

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

Each contract was a doc tag first, and the tags are still read beside the markers until each house
has moved to them (#6bjfem3). A tag carries its reason after its name, and a bare tag is reported where
it is written and exempts nothing.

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

- **Only the marked parameter.** A name destructured from it, and an unmarked parameter of the same type
  (`hub: LiveHubInterface`), still report.
- **The tag** `@processState <why>` on an interface, a class or a type alias says the same, and exempts a
  write through a parameter whose declared type, after alias resolution, is the tagged type itself. The
  match is exact: a union containing it, `Partial<Hub>`, `Readonly<Hub>`, `Hub[]`, an interface extending
  it, and an optional parameter are each a different type and still report. A bare `@processState` is
  reported where it is written (`processStateWithoutReason`).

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
implements it, at any depth. The marker goes on a parameter of a method declaration, an interface's
method signature or a function declaration (below).

- **Overrides are found through the checker**, from the class's and interface's base types and its
  implemented interfaces, never by name. A method that shares the marked method's name, or its
  parameter's name, without overriding it still reports.
- **The parameter is matched by position** in the marked declaration, since an override may rename it.
  Every other parameter of the method still reports, and so does a plain function's, since a method's
  contract reaches only methods. A destructured parameter can carry the marker too.
- **The tag** `@mutates <parameter> <why>` in the declaration's doc says the same, naming the parameter
  as text. One without a reason (`mutatesWithoutReason`), or whose first word names none of its
  method's or function's parameters (`mutatesUnknownParameter`), is reported where it is written and
  exempts nothing.
- Each write a contract excuses is counted in `--coverage`, under the contract's method or function, its
  parameter and the file declaring them.

### On a function declaration

A function declaration declares its own parameters and overrides nothing, so its own parameter may
carry the marker too, as a kernel handed a buffer to fill does:

```ts
function times(into: MutatedType<number[]>, vector: number[]): void { ... }
```

That exempts writes through the marked parameter in that function alone: every other parameter of it
still reports, and so does every other function in the file. It is the same contract
`cohere-go/correctness-no-caller-data-mutation` reads from a Go function's doc comment,
`// Mutates: <parameter> <why>`. A function expression or an arrow bound to a variable is not read, as
its doc tag is not.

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
- **The tag** `@installsAccessor <why>` on the decorator's declaration says the same. A bare
  `@installsAccessor` is reported where it is written (`installsAccessorWithoutReason`), and it declines
  nothing.

## What it declines

Each is a missed finding, never a false one.

- **A callback's parameter**: a function expression or arrow handed straight to a call or `new`, or
  invoked on the spot. A reduce accumulator is the reduce's own value, and an element `forEach` hands
  over belongs to the code iterating it, on the same page. The cost: `Object.entries(byGroup).map(function([group, items]) { return items.sort(...); })`
  reorders the caller's arrays and is not reported.
- **A setter** on a project class: assigning it calls code written to be called that way. So does
  assigning a property a marked or tagged decorator installs an accessor on (above).
- **A parameter the function reassigns** anywhere, its defaults included: a write may land in the copy.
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
