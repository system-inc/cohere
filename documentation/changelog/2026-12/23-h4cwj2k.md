`no-global-assign` and `no-implicit-globals` read from the types which globals a program may set (#h4cwj2k).
`no-global-assign` no longer reports a write the page or worker allows, as in `onload = null` or
`location = '/'`: a property `Window` or `DedicatedWorkerGlobalScope` declares without `readonly`, or with a
setter. It still reports the rest, `name` among them, which the DOM library declares as a const.
`no-implicit-globals` now reports an assignment to a read-only global, `window = 1` or `Array = 1`, in a script or
a module, as ESLint does, unless the file declares the name itself.
