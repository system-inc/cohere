cohere knows our Base library when it keeps no `source/foundation` folder (#sf6ynwn). Base's own repository gets its set
by `source/module/BaseModule.ts` as well as by the old place, so it needs no `Cohere.ts` that names it.
`base/boundary-no-module-worker-import` still judges a project on such a Base, and the fix of
`nexus/correctness-require-environment-entered-first` writes the preload's new path,
`@base/source/worker/startup/WorkerPreload`. A Base of either layout is judged as before.

`base/consistency-no-bare-throw` now reports a bare throw in Base's `source/api`. Only `source/api/rpc`, an older Base's
client layer, is still left alone.
