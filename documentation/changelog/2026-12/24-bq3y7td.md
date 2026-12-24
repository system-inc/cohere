`nexus/correctness-no-caller-data-mutation` sees a recursion handed on as `{ visit }`, or exported as `export { visit }`
(#bq3y7td). It leaves a visited set alone while the walk that fills it owns it, which it does only when the file shows
every caller. Written in those two ways the function was taken for one that nobody else could call, so a write into a
set somebody else may keep went unreported. `{ walk: visit }` and `export { visit as walk }` were already seen.
