`nexus/correctness-no-caller-data-mutation` lets a library's draft be written to (#90sahcq). A reducer in Redux
Toolkit's `createSlice`, `added(state, action) { state.tasks.push(action.payload); }`, was reported for doing what the
library's guide says. It's quiet now, whether `state` has a type written on it or not and whatever the state is, and so
are a `CaseReducer`, an Immer `Producer`, a parameter typed `Draft<BoardType>` and a reducer put in by its name. No
library is known by its name: a draft's type takes `readonly` off, `{ -readonly [Key in keyof State]: ... }`, in a
declaration file. What else the function is handed is judged as before.

What a place wants of a function is read from a type somebody wrote or from the declaration of the call, and not from
what TypeScript works out from the project's own functions, so moving a declaration doesn't change the finding. A
reducer that reaches the library only through a function of another kind, `createSlice(identity({ ... }))`, is still
reported.

The finding about a copy that still shares something says how `MutatedType` is declared, as the others do.
