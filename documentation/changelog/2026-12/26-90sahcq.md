`nexus/correctness-no-caller-data-mutation` lets a library's draft be written to (#90sahcq). A reducer in Redux
Toolkit's `createSlice`, `added(state, action) { state.tasks.push(action.payload); }`, was reported for doing what the
library's guide says. It's quiet now, whether `state` has a type written on it or not and whatever the state is. So are
a `CaseReducer`, an Immer `Producer`, a parameter typed `Draft<BoardType>`, a function put in by its name,
`produce(board, rename)`, reducers kept in an object of their own, and the `merge` of a Redux Toolkit query. No library
is known by its name: a draft's type takes `readonly` off, `{ -readonly [Key in keyof State]: ... }`, in a declaration
file, and `merge` takes back what it handed over, or `void`. What else the function is handed is judged as before.

A property that a project adds to a library's interface, in `declare module 'fastify'` or `declare global`, may be
written: `request.user = user`. It was reported as if the request were the project's own data.

What a place wants of a function is read from a type somebody wrote or from the declaration of the call, and not from
what TypeScript works out from the project's own functions, so moving a declaration doesn't change the finding. A
reducer that reaches the library only through a function of another kind, `createSlice(identity({ ... }))`, is still
reported.

The finding about a copy that still shares something says how `MutatedType` is declared, as the others do.
