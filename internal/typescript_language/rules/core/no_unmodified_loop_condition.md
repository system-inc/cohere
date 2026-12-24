# `no-unmodified-loop-condition`

|                        |                |
| ---------------------- | -------------- |
| **Recommendation**     | **Strong Yes** |
| Plugin                 | `eslint core`  |
| Auto-fixable           | no             |
| Needs type information | yes            |

## What it checks

Disallow unmodified loop conditions

## Where cohere is deliberately quieter than ESLint

### An object that the loop changes

ESLint asks whether the name is assigned. `day` never is here, and the loop ends all the same:

```ts
while(day < departure) {
    nights.push(formatDay(day));
    day.setUTCDate(day.getUTCDate() + 1);
}
```

cohere leaves such a loop alone when all three hold (`changesInPlace`):

- **The condition reads what the object holds:** `<`, `>`, `<=`, `>=`, arithmetic, `+day`, a template, or `key in taken`.
  `===`, `!==`, `==`, `!=`, `instanceof`, `!node` and a bare `node` ask which object it is, so they are still reported.
- **The loop does something to it:** it writes or deletes a field, or makes a call whose value nobody reads,
  `day.setDate(4);`, `advance(day);` or `travel({ day, nights });`. A call whose value is read counts only where the
  change can be seen: a `set...` method of the default library, or a function of the same file that changes its
  parameter.
- **Its type leaves room for an object.** `log(count);` can't change a number.

So a loop that forgot its step, with only `nights.push(formatDay(day));` left in it, is still reported. A function of the
default library doesn't change what it's handed, so `days.push(day);` and `console.log(day);` don't count either.
`Object.assign`, `Reflect.set` and their like do, for their first argument, and so does one that hands the object to a
function of yours, `advance.call(null, day)`.

A function of the same file is read, along with the ones it hands the object to. `printHours` changes nothing, so this
loop is reported too:

```ts
function printHours(day: Date): void {
    console.log(day.getHours());
}

while(day < departure) {
    printHours(day);
}
```

That goes for a function declaration, a function in a `const` and a private method. One that only gives its parameter a
new value, `day = addDays(day, 1);`, is no step either: the loop's own `day` stays as it was. Where the body gives the
object another name, `const next = day;`, or hands it on inside another object, the call still counts as a step.

**Loops it misses:**

- A condition that reads a field or calls something isn't judged at all, as in ESLint, whatever the loop does:
  `while(cursor.line < lines.length)`, `while(day.getTime() <= last.getTime())`, `while(!deck.isEmpty())`. This is the
  largest limit. Beside `&&` or `||`, only the part that does so is left out. If bare names say the same, write those:
  the rule can see `while(day <= last)`.
- `day.add(1, 'day');` is taken as a step, since Moment's `add` changes the day. Day.js, Luxon and date-fns leave it alone
  and give back a new one, so there the loop never ends and nothing is reported. If your library does that, look for a
  call whose result is dropped, and write `day = day.add(1, 'day');`.
- `printHours(day);` is taken as a step where the function can't be read: it's imported or declared elsewhere, handed in
  as a parameter, held in a `let` or a field, or a method that can be overridden or replaced. `printHours({ day });` is
  always taken for one. If a loop hangs there, look for the line that should move the day on.
- A step counts wherever it stands and whatever it does: in an `if` that's never true, after a `continue`, or setting the
  same day again.

**Loops it still reports though they end:**

- An imported function changes the object and its value is read, `rows.push(takeRow(day))`. That goes for a short arrow
  function too, `guests.forEach(() => advance(day))` with an imported `advance`.
- A function that the loop calls gives back what a call answers, `const nextDay = () => advance(day);` before
  `nextDay();`. The value counts as read, so `advance` counts only where the change can be seen.
- The object is changed through another name for it.
- A flag is cleared by a function that an object of the loop calls back, `deck.onFull(() => { isFull = true; })` before
  `while(!isFull) { deck.load(card); }`.

### A step in a function kept in a `const`

ESLint looks for the write in a `function` declaration that the loop names. It reports this loop, which ends:

```ts
let page = 1;
const nextPage = () => {
    page += 1;
};
while(page < last) {
    nextPage();
}
```

cohere takes an arrow function or a function expression in a `const` as it takes a declaration
(`unmodifiedLoopNamesConstantAround`), and that goes for a step like `day.setDate(...)` too. What holds for a
declaration, in ESLint as well, holds here:

- Any mention of the name in the loop counts, so `queue.push(nextPage);` is taken for a step. If nothing calls it, the
  loop never ends and nothing is reported.
- The loop has to name the function itself. When it calls `turn()`, and `turn` calls `nextPage()`, it is still reported
  though it ends.

A `let`, a `var` or a field may hold another function by the time the loop runs, and `const nextPage = once(...)` holds
whatever `once` gives back. A loop that calls one of those is still reported.

### A write while the loop waits

Upstream credits a write only when it sits in the loop, or in a function declaration whose name the
loop references. A loop that awaits hands the thread to whatever else is queued, so a flag set by a
signal handler or an abort callback ends it between iterations, and upstream reports exactly that
shape. cohere counts such a write as modifying (`unmodifiedLoopWriterRunsWhileSuspended`) when both
hold:

- the loop suspends: an `await` or `yield` in its test, body or update that belongs to the loop's own
  function, not to a function nested in it (a `for` initializer runs once and does not count);
- the write is in a different function activation from the loop's own, one that can exist before the
  loop could finish. A closure the loop's own function creates must be a function or arrow written
  before the loop's end, or a hoisted declaration whose name is referenced before the loop's end. A
  hoisted declaration further out must be referenced somewhere. A write in an enclosing function's own
  body counts as it stands.

The shapes it goes silent on: a flag set by a hoisted SIGINT handler, a flag set by a `cancel`
closure beside the async IIFE that runs the loop, and a flag set by a helper reached only through
the registered handler. None of ESLint's 37 imported cases moved.

Fixtures: `TestNoUnmodifiedLoopConditionSeesAWriterThatRunsWhileTheLoopIsSuspended` in
`no_unmodified_loop_condition_test.go`. Ten silent rows (those three, a generator `yield`, an
enclosing function's own write, a hoisted handler declared after the loop and registered before it,
an `await` in the update clause, a closure registered by an enclosing function after starting the
loop, a hoisted handler further out registered after the loop starts, one that `export { halt }`
hands to other files) and ten reporting rows that
keep the detector alive (an awaiting loop with no writer, a handler beside a loop that never
suspends, an `await` in a nested function, an `await` only in a `for` initializer, a write in the
loop's own activation, a closure created after the loop, hoisted writers never registered or
registered too late, and a closure writing a shadowing binding). A flag held as an
AbortController needs none of this: its `signal.aborted` is a member read both linters treat as
dynamic, so neither reports it (#cn8sthd).

## Why this recommendation

Catches a defect rather than a preference, and the cleanup is small enough to do in one pass.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.
