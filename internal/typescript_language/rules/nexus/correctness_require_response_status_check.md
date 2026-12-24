# `nexus/correctness-require-response-status-check`

|                        |                                                                                                                                                                                           |
| ---------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at `error`                                                                                                                                                                       |
| Measured precision     | every finding read was true: the Response's status is never read on the reported path. Most are real bugs; the rest are harmless, because an error envelope in the body is tested instead |
| Plugin                 | cohere-native, `nexus`                                                                                                                                                                    |
| Auto-fixable           | no                                                                                                                                                                                        |
| Needs type information | yes, to resolve `fetch` and `networkService.request` to their declarations; without a checker the rule registers nothing                                                                  |

## What it checks

A fetch Response whose body is read (`.json()`, `.text()`, `.arrayBuffer()`, `.blob()`, `.formData()`,
`.bytes()`, `.body`) on a path that never reads `.ok`, `.status` or `.statusText` and goes on to a normal
exit, and a fetch Response awaited and dropped. Tracked producers are the platform's global `fetch` and
Structure's `networkService.request` / `baseApiRequest`, both read and confirmed not to throw on an HTTP
error. The doc comment carries the precise version: what counts as a check, an escape and a body read,
and why checking after the read is accepted.

## Where it came from

Two sites in one tree: a read hook that parsed the body without reading the status, so a 401 or 500
parsed into an object with no list on it and was cached as the list, and a write whose Response was
awaited and dropped, so a 400 or 500 reported success. The tests model both as a library's catalog, a
hold-queue read and a circulation desk's two writes. Found by the cross-language pass of the new-rules
sweep (`#tevhg3f`), built as `#3twjf7k`.

## Why the rule asks per path

A search that silences a response when `.status` is read anywhere in the function misses the one
that reads it only on an error branch: the status read only inside a throw for another failure, or
the Response escaping to a helper only when a flag is set. The rule asks about each path.
`baseApiRequest` delegates to the same executor as `networkService.request`, so both are producers.

Wrappers are out of scope by design: a signing helper, a client's own `get` and `post` methods, a
`Response` taken as a parameter. The rule tracks producers, and a wrapper may already throw on
`!ok`.

## What the findings look like

Every finding on several projects was read in context. None was false, and about four in five were
bugs:

| Shape                                                                   | Reading                                                                                       |
| ----------------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| Read hook returning the parsed body as its data, the most common by far | **Bug**: an error body is cached as the read's data, and the surface fails far from the cause |
| Write request or handler parsing the result into state                  | **Bug**: a rejected write shows `undefined` counts or a wrong status line                     |
| Upload hooks through `baseApiRequest`                                   | **Bug**: a 401 crashes on `.map` of an error object, or returns it as the upload result       |
| Device and service clients                                              | **Bug**: an error page parsed as a value, or written into the file being downloaded           |
| Admin writes that log the body and return success whatever the status   | **Bug**                                                                                       |
| Discarded `await networkService.request(...)` / `await fetch(...)`      | **Bug**: a failed write reports success                                                       |

**True but harmless**, the rest: the status is never read, but the body's own error envelope is
tested and the API sets it on every failure. That is an `error` field a project's own routes set
(though a middleware 401 without the field still slips through), GraphQl `errors`, an OAuth `error`,
a vendor's `success`, `code` or `result` field, a missing token that throws, or a parser that
rejects any other body so verification fails closed.

**Recall check**: a file that calls a tracked producer, never spells `.ok` or `.status`, and has no
finding hands its Response to its caller: correctly an escape.

## Verification

- Fixtures both ways for the two shapes: the hold-queue read before (one finding on `response.json()`)
  and after (`if(!response.ok) throw`, silent); the circulation desk's two actions before (two discards)
  and after (kept and checked, silent). 13 firing shapes, 21 silent shapes, the `@types/node`
  `declare global` declaration, and an ambient namespaced `fetch` that must not count.
- Mutation check, each mutant a copy through `go test -overlay`, and each killed but one:
  global fetch accepting any symbol (local `fetch`); the global-scope container test (namespaced fetch);
  NetworkService accepting any method, and accepting any file (another `NetworkService` class);
  status members read as neutral (checked before the parse, and nine more); a non-access use read as
  neutral (stored in an object); an unknown member read as neutral (a clone handed on); an uncalled
  `.json` read as a body read (the parse method handed on uncalled); closures not dropping the binding;
  no zero-reference discard; no discard statement (the circulation desk); no inline read; no `.then`
  binding; the first walk passing checks (checked before the parse); no second walk, and the second walk
  passing checks (parsed, then checked); thrown exits counted as exits (read to be thrown); the next
  loop turn not ending the Response (a loop that never leaves). **Survived**: removing the unvisited
  reference guard. A probe reporting whenever the guard fires counted nothing in four projects, and no shape
  was found that reaches it; the doc comment says why it stays.
