`nexus/correctness-no-caller-data-mutation` lets a library's draft be written to (#90sahcq). A reducer in Redux
Toolkit's `createSlice`, `added(state, action) { state.tasks.push(action.payload); }`, was reported for doing what the
library's guide says. It's quiet now, whether `state` has a type written on it or not and whatever the state is, and so
are a `CaseReducer`, an Immer `Producer`, a parameter typed `Draft<BoardType>` and a reducer put in by its name. No
library is known by its name: a draft's type takes `readonly` off, `{ -readonly [Key in keyof State]: ... }`, in a
declaration file. What else the function is handed is judged as before.

The finding about a copy that still shares something says how `MutatedType` is declared, as the others do.
