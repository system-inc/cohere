A TypeScript config whose `include` matches no file, which the compiler refuses with TS18003, reads as a project with
no file of its language: `gaps.nothingToCheck`, the footer's `⚠ no files to check`, and a pass, where it once failed
before any phase ran. It passes only when no TypeScript, JavaScript or Adamic `.a` source (a static library, opening
with `!<arch>`, is none) is under the config's directory after cohere's own ignores, whatever `allowJs` says; otherwise it fails naming how many files the config left out. Any other config error, or TS18003 beside one, still fails. A Swift root on a platform
cohere-swift does not ship for still fails, and its summary says so in `gaps.engineUnavailable`, with the reason and
how many Swift files went unchecked, and the footer reads `⚠ 3 Swift files not checked: Swift is not available on
this platform (linux/amd64): cohere-swift ships only for macOS` (#k4qd3fx).

`gaps.engineUnavailable` also says how many `.swift` files sit under `testdata` directories, in `underTestdata`
(left out when there are none), which discovery never enters, so `files` is not the root's whole count: the footer reads
`⚠ 1 Swift file not checked: <reason> (5 more under testdata, not counted)`. The count is
taken only on that refusal, and leaves out what the root's `ignorePatterns` leave out, as `files` does. The refusal
says no Swift in the root was checked, not nothing, since the root's other projects still are. The testdata count
steps past a repository of its own, as discovery does, and the gap is written whatever its counts do: a count that
can't be taken is named in `countError`, never left to make the gap vanish (#k4qd3fx).

A tsconfig whose `files` names a file that is not there, absent at both reads of the build, fails as the config's
error, in the compiler's words: `the config names main.ts, which is not there (TS6053)`. Only a file that was there
and went is reported as disappearing while the tree changed (#k4qd3fx).
