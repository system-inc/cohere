Five places where cohere refused code that was right are mended (#avh69dg). A comment that turned one of these findings
off has nothing left to turn off, so it's reported as unused until it goes.

- `nexus/performance-no-independent-await-in-loop` judges no loop in test material. In a test one after another is
  nearly always meant.
- `adamic/no-optional-widening`, and every rule that walks two types side by side as it does, passes over a member of a
  union that no value can be. `AskType & { outcome: 'Failure' }` was judged as if it could still be a success.
- `nexus/correctness-require-environment-variable` and `nexus/correctness-require-working-directory` leave alone a file
  of Nexus's own that Node loads before the loader that resolves aliases. It's told by its imports: one of Nexus's files
  by a relative path with its ending, and nothing through an alias.
- Structure's own set leaves React's `propTypes` and `displayName` unjudged under `adamic/no-optional-widening`, as the
  set for projects built on it did, and both leave `React.UntrackedReactPromise.status`, which React writes itself on a
  promise handed to `React.use`. All three hold for @types/react 19.3.4.
- Structure's own set lets its code read `keyCode`, which is still the only sign Safari gives of the key that ends a
  word written with an input method. A project built on Structure still hears that it's deprecated.
