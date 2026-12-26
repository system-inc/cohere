# Contributing to cohere

How cohere is built, and why it is built that way. For installing and running it, see
[README.md](README.md).

## Why

Writing code is becoming free; knowing it is correct is not. A gate that is slow gets skipped, and
a skipped gate enforces nothing. The goal is unlimited rules checked in about a quarter second, so
that encoding a judgment stops needing justification.

Measured on a 3,416-file, 24.7 MB TypeScript codebase, the existing toolchain costs 9.3 seconds —
517x slower than running a regex over the same bytes. Almost none of that is compute. It is
boundaries: rules crossing into a JavaScript isolate, a Tailwind plugin making a blocking
cross-thread round trip per class literal, and a type checker rebuilding a 9,530-file program from
scratch on every run, once per shard.

`cohere` removes the boundaries by standing in the type checker's own language.

## The name

`cohere` is a transitive verb. You cohere something: it takes an object and changes it, which is
what this does. It lints, autofixes and formats, and `ReportNodeWithFixes` is the heart of the rule
system, so the most consequential surface here is the one that rewrites your source.

From _cohaerēre_, to stick together. The physics sense is the useful one: coherent light is not
light that is similar, it is light that is phase-locked, and nothing is added to make it so. The
photons stop cancelling each other. That is the problem this solves for a codebase written by many
hands at once.

## Coherent is not the same as correct, and `verify` is the program that will say so

Logic has the pair:

- **coherent** means the parts hang together, with no internal contradiction
- **correspondent** means the whole thing matches the world outside it

A perfectly coherent story can be entirely false. Coherence is a relation among the parts and says
nothing about whether they touch reality, which is why a green run over a probe that never fired
feels exactly like a green run over a clean tree.

Those are two jobs rather than two features of one program. `cohere` answers _is this well-formed
and in phase_, from the graph alone, which is what lets it be fast enough to leave on. A separate
`verify` will answer _did it actually do the thing_, which cannot be answered from inside the code
and needs running it and reading what came out. The oracles belong there: the fixture pairs, the
mutation sweeps, the known-dirty controls, the differential against the gate this replaces. Today
they live here, in `internal/typescript_language/rules/tools/` and beside the rules they hold.

## Built on

- [microsoft/typescript-go](https://github.com/microsoft/typescript-go) — Apache 2.0. The TypeScript
  compiler in Go. Vendored as a submodule and reached through generated shim modules.
- [typescript-eslint/tsgolint](https://github.com/typescript-eslint/tsgolint) — MIT. The shim
  generator and the type-aware rule catalog. We do not fork it: its architecture is one-shot and
  stateless by design, which is precisely what we are replacing.
- [web-infra-dev/rslint](https://github.com/web-infra-dev/rslint) — MIT, copyright Bytedance Inc and
  typescript-eslint contributors. Its `internal/utils/cfg` is vendored at
  `internal/typescript_language/ecmascript/control_flow_graph`: a basic-block control-flow graph with dominators, reachability, and
  correct `try`/`catch`/`finally` edges, built on the same typescript-go AST we use. Vendored rather
  than depended on, because it is a package rather than a library and we change it when we change a
  shared decision. The header on `internal/typescript_language/ecmascript/control_flow_graph/builder.go` names the commit and what was
  changed.

## Development

```sh
git submodule update --init libraries/typescript_go
go build ./...
go run ./command/cohere
```

`cohere` checks itself: a bare `cohere --no-fix` at the root runs cohere-go over this module and
cohere-swift over `swift_language/`, and both read 0. Go's own toolchain gates it too: `gofmt -l .`,
`go vet ./...`, `go test ./...`, `go build ./...`.

Code another repository pins by tag lives in `modules/`, one folder per Go module, each with its own
`go.mod` and tagged `modules/<name>/v...`. The rule is mechanical: a folder is in `modules/` if and only if
it has its own `go.mod`. Every one is a `use` of `go.work`, so the gate tests it, and one cohere imports is
a `replace` of the root `go.mod` too. `internal/testing/guard` refuses a `go.mod` anywhere else outside
`testdata/` and the TypeScript fork.

Heavy Go work goes through `steward`, which takes a token from the machine's pool and runs with Go
held to the token's share of the cores, niced (#qhg0ntb): `go run ./command/steward test ./...` for the
landing gate, `test <package>` or `verify --fast` while editing, `build` and `vet`, and `exec -- <command>`
for anything else heavy, a bench or a cohere run. A run that finds every token held waits its turn, commit gates
first and then in arrival order, and names who holds them; `steward status` shows the pool and the line. A freed token
goes to the front of the line, and only past a run there that leaves it untaken for five seconds, as a stopped one
does (`command/steward/line_turn.go`, #d2qqhsh). Plain `go test`,
`go build` and `go vet` run unbudgeted on every core, and a dozen of them at once held the machine at load
110 to 180, made a 27s gate take 7 to 10 minutes, and failed tests on their deadlines. Inside a token's run
nothing more is held back: its packages and `t.Parallel` tests use the whole share. The share's -p goes on the
command line of each go command steward starts itself, never in `GOFLAGS`, since a test that reads `GOFLAGS` would
rerun whenever a run borrowed idle tokens (#h99gvfj). A go started under `exec --`, or by a test, runs under the
share's `GOMAXPROCS`, and go's default -p follows it: the token's threads, never more than its packages.

A mutant or probe in code that starts processes runs bounded: `steward test --bounded <package>`, or
`steward exec --bounded -- <command>` (#fp1td9e). On macOS the run's process group may hold 512
processes at once (`--bounded-margin`), counted by a watchdog that stops the group the moment it holds more, behind a
wider account-wide backstop; and its whole process group is stopped after 15 minutes
(`--bounded-deadline`) and whenever its command ends. A review mutant with a guard removed forked its own
binary about 7,700 times on 2026-11-10 and filled the machine's process table (#excff9x). A fixed `ulimit -u`
is the wrong recipe: the kernel counts every process the account owns, about 900 on one Mac, so a limit
of 512 refuses every fork.

On Linux the watchdog alone falls behind a loaded box (116 sleeps under a margin of 32 on Home), so there a
bounded run's command runs in a systemd user scope of its own, and the kernel holds the group's tasks,
threads included, refusing forks and threads past the margin, one more, and the command's own threads
(#pvey02a). So on Linux the margin is counted in tasks, and its default is 4096, provisional until the peak
of `steward test --bounded ./internal/driver` is measured on Home; a `--bounded-margin` given is used as
given on both platforms. When the run ends it names every task the kernel refused, so a Go process that died
on "failed to create new OS thread" is explained. A box that can make no user scope, one with no user manager,
is bounded by the watchdog alone, and the run says so in one line.

A measurement holds the machine quiet with `steward quiet on --for <duration> --through <name> <why>`, and
releases it with `steward quiet off` (#1rh8dav). While the window is open no test, build, vet or exec
starts, exiting 75 with the window's close time, and no running job borrows an idle token. The one exception
is the run the window is for, started with `--through <name>`, and everything it starts. A job already
running finishes at its width, and `steward status` names it as running inside the window. To wait for a
window, run `steward quiet wait`. Broadcasts could not hold the machine: a Circle's hands never hear one, and
three times on 2026-11-11 a hand ran heavy work inside a hold, so its pairs were rerun.

Work reaches main through a pull request in GitHub's merge queue, judged by `steward verify` on Shackler or Sun1
(#etpnnw1). For each merge the queue makes, Loom runs an integrate job through its door, `go tool steward verify`,
which go builds from go.mod's tool line in the tree it judges, so a change is judged by its own steward (#yz8zhmj,
#2eac2mg), and one job runs at a time. What it judges the runner says in the steward contract's variables:
`STEWARD_RUN_REASON` is `Integrate` for a merge the queue made, `Preview` for a pull request proved ahead of its
integration, `Warm` for main's tip filling the cache, and `Local` when none is set; `STEWARD_CHANGE_COMMIT` is the
merge or pull request it judges, `STEWARD_BASE_COMMIT` the base it is judged against, `STEWARD_GIT_REPOSITORY` the
history holding both, `STEWARD_TASK` the task it finishes, and `STEWARD_PREVIOUS_BASELINE` the last landing's record.
Each is read from that one name alone, so `LOOM_JOB_HISTORY`, which the runner still sets, is never read. The names
the contract retired, `STEWARD_EVENT` and the rest, are refused by the steward library before any step. The tests
run on the runner's shared Go cache, `GOCACHE` with `LOOM_CACHE_GO_SHARED` naming the same folder, and what a job
keeps for the next is kept in `LOOM_CACHE_STEWARD_SHARED`. `STEWARD_CACHE_DIRECTORY` names that shared cache, so verify refuses one that
isn't the folder the runner's verdict-cache program serves, and refuses `COHERE_INTEGRATE_CACHE`, a cache of its
own, when set at all. An `Integrate` or a `Preview` the runner names no base for is refused, exit 2, since the
library's own FirstParent step, which refuses a change whose first parent isn't the base, runs only when a base is
named; the job's preflight holds the first parent to the base again beside it. An `Integrate` hands the library what
the merge integrates with, its tree and message, as the report's Integration.

Since a change is judged by its own steward, a change to go.mod's steward-go lines, or to anything command/steward
imports, is a change to the judge, and is reviewed as one.

Before any gate, in seconds, the job refuses a candidate main already holds, commits whose subjects break our
convention
(below), and a merge that records a submodule as anything but a gitlink. Then it copies the merge's tree with its TypeScript pin, measures it (below), runs the whole
module's tests and, once they pass, the packages `race_gated.go` names again under `-race` (#bnabymg), and runs
`go vet`, the rule CPU budget, the unit isolation of the rules the merge touches, the documentation check, and last
cohere itself on the tree (#06g3f7x): it builds cohere at that tree and refuses the merge unless a bare
`cohere --no-fix` there reads 0 findings, 0 type errors and no gap, every language, printing what it found. A test the
run skipped is named on the job's account as run nowhere. The job commits and pushes nothing: its last lines say what
Loom's finisher needs to make the landing, the measurement's record, the tested tree's hash, the merge's own and the
landing's whole message (`landingLines`), each opening `integrate-job: `, the word Loom's finisher reads. Beside them
the job's log holds the steward library's report, framed on standard output whenever that isn't a terminal (`--report
Log`), where Loom reads each step's end, seconds and outcome and why a step was skipped, and the job's account, plain
lines opening `integrate: `, which Loom never reads as its own. Main's first-parent line gains one commit per landing,
and the branch's own history, its merges of main included, stays one hop off it (#4v9pmef). With `--fill` the job
judges main's tip itself, measures nothing and makes no landing, filling the Go cache the runner shares (#fnrchck).

Shackler is a shared box: every org there runs as loom, so the tests' run trusts nothing the box kept
(`shared_box_gate.go`, #adbkt5t). Its Go toolchain must digest to the one pinned there before any of it runs. Its
account's Go settings are left unread, but for the module set Loom installs for the job. `go mod verify` passes before any
test. The job keeps a Go cache no candidate shares, its own or its runner's, so its tests run without `-count=1` and a
package nothing changed replays (#s50bcnr); with neither, every test runs with `-count=1` on a Go cache made empty for
the job. A toolchain or module cache the run can't vouch for refuses the merge, in the box's words.

No test reads a checkout of another repository (#5wj23dd): the integrate job copies the merge being judged and its
TypeScript pin, and nothing beside them. A property such a checkout once proved lives on a fixture committed here,
or its test is gone.

Every landing measures itself (`performance.go`, #6wnsnq2), and a measurement never holds a landing back
(#mqnd074): one that fails is recorded skipped, and the landing lands with no record. Before any
test, the integrate job runs the measurement's script on its own Mac, Shackler or Sun1, which under `~/scratch/system_cohere_tools/performance` copies
the root at the merge and, once, the reference, the tag `steward/Measure.jsonc` names peeled to its commit, checks the pinned Go toolchain, and builds cohere as a release's Go
build, `CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags='-s -w'`, on a Go cache she keeps. Over an empty system store for
that binary it runs cohere-go with a clean environment under `/usr/bin/time -l`: the cold row at the root, 2 fills
and 3 rounds, the reference's, 2 and 2, a warm row at the reference, 2 and 3, and one `--timeline` run at the root. Then
it runs `cohere --json` over a TypeScript project a small program writes for it
(`command/steward/internal/typescript_timing_project`, #tsspeed), so no repository is copied there: cold, 2 fills and 3
rounds, after a comment is added to the file most others import, and after an optional member is added to an interface
there, 4 rounds each, every second one taking the edit back, 2 edits untimed before the first. Swift isn't measured.
What it measured is a JSON record: each time a `median` with its `minimum` and `maximum` in milliseconds, every key spelled
whole and the measurement under `checks` and the reference's tag and commit (schema 6), the `instructions` and `cycles` each row took, what each row `checked` by cohere-go's own records (its lint
record's files walked and its findings, which every round of the row must agree on, or the landing refuses), her cpu,
cores and load before and after, that she was held quiet, the build, the timeline's wall areas, the commit measured
and its `parent`, and a note against the baseline, main's last landed record, whose commit it names as `against`. A
row is judged by its instructions (`performance_comparison.go`, #rc690m8), or by its cycles when they changed by more
than 5%, 15% for the warm row, with every round apart, while its instructions read level or moved apart the other way.
It is never judged by its seconds, which a Mac's own state moves with nothing changed in cohere. A change in
instructions under 1%, 5% for the warm row, reads "level", and any other "slower" or "faster", its seconds said beside
it. `compared` holds each row's percent change by name, `comparedBy` what decided it and `level` that count's bound
for the row. The counts are cohere's own process's, never those of the go commands it starts, so a row that reads
level or faster while its user plus system time rose by more than 15% is `doubted`, by that percent: its work may have
moved to a child process, or the Mac ran slower. A row that took under half a billion cycles for each second of its
CPU time did nearly all its work in processes the counts leave out, so it's never compared, and the note always says
so. The landing's log says every row's rate. Time spent waiting is in no count and reads level. Another machine, the
reference's row at another commit, a row that wasn't counted, one that checked other files than main's, or a root's
that found otherwise, is never compared and says why: a run that checks less reads faster. The reference's tree never
changes, so its findings move only with cohere's own rules: a row there that finds more or fewer is compared, the note
saying both counts, unless it finds nothing where main's found something. The TypeScript rows, `typescript.cold`,
`typescript.edit` and `typescript.typeEdit`, are compared the same way, under 1% reading level and cycles deciding past
10%, and only over the same project, by its digest. A change to the project changes the digest,
which its test pins, and starts its times over. An edit row that judged more or fewer files afresh than main's is
compared with nothing and says both counts. A project that can't be written or run costs the record its `typescript`
alone, and the log says why. A measurement whose box wasn't quiet takes
no numbers, and its record says
`measured: false` and why it `skipped`; in the integrate job alone, since only it hands the script the baseline's
binary, so does one that builds that binary again, `steward measure` always measuring. A baseline that measured
nothing, was taken on a box that wasn't quiet, or on another box is never compared against, nor its binary trusted.
The record is awareness, never a gate on speed: a landing that makes cohere slower lands with its note saying so.
The record lives beside main, never in its tree, so the tree that lands is the gated tree (#6v8r4nn; until then it was
spliced in as `Performance.jsonc`): Loom hands the integrate job its baseline in
`STEWARD_PREVIOUS_BASELINE`, the record's JSON in base64, and the job prints its own record the same way on its last
lines once its checks pass, `integrate-job: performance <base64>`, which Loom reads from the job's log and keeps by
main's commit. There is no kept file, and a job that refuses, or a fill, prints no record. A tree with no
`command/cohere` has nothing to measure, and the job's report says so. Each step's seconds are in that report.
`steward measure [<commit>]` runs the measurement alone, from any worktree: it pushes the commit to Loom's feed, runs
the script in Shackler's gap, and prints its record, landing nothing. With no baseline in
`STEWARD_PREVIOUS_BASELINE` its note says none was handed and compares with nothing. While another holds Shackler,
it waits, saying whose claim and since when, and after `COHERE_DEV_PERFORMANCE_WAIT` (2h unless it says) refuses,
naming the holder; a measurement that fails is refused in her words.

A commit's subject reads `area: what changed (#task)`, up to 72 characters, and the story goes in the
body. The area is a folder in the tree, by its name or its path (`go_language`, `release/dispatch`), or a
top-level file's name lowercased (`contributing`). The integrate job refuses a merge whose commits break that,
naming each commit, before any gate: a merge needs no area, but is held to the length. Main moves only through
GitHub's merge queue, so the commit that lands a pull request is GitHub's own, `Merge pull request #<number> from
system-inc/<branch>`, and the pull request's title names its one task as `#<id>`, the task Loom posts the landing
on. Before this, 114 of main's last 300 first-parent commits were merges like "Merge main into the work being
landed", subjects averaged 105 characters, and one area went by five prefixes.

Bisect main with `git bisect start --first-parent`. Main's first-parent chain is where a regression is
traced to the unit that brought it. Commits off it are the inside of a unit's branch, and some never
built alone: in cohere-go, 608feeca is the first half of a two-commit merge, and ff0a005e finishes it.
History is never rewritten to fold them, since rewriting moves every later sha that tasks and commit
messages cite, so a commit that doesn't build is skipped with `git bisect skip` instead. Before cohere-go
landed, each of its 136 first-parent commits since main was vetted through the pool, packages and tests
(#ry0vkmq), with 608feeca as the control that showed the check fails. 134 pass. Two don't, and the commit
after each builds: bc0b576a (a merge that missed one argument to `load.Packages`, fixed by 2c807fdc) and
bdc5c078 (format's doc builders taking `Doc` before their callers did, fixed by a612b6a6). Skip both.

Work starts in a worktree from `go run ./command/steward worktree <name>`, which prints its path,
`../cohere-wt-<name>` beside the checkout of main, and makes it at `origin/main` the first time. Its
TypeScript fork is a link to one read-only checkout of the pin its own gitlink names, shared by every
worktree, under `~/Library/Caches/cohere/typescript_go/<pin>` (`COHERE_DEV_SHARED_SUBMODULES` moves the
folder), so a worktree costs cohere's own files, not the fork's 70,000 again (#51bjpvt). A shared checkout
whose head isn't its pin, or in which git sees a change, is made again beside it and swapped in, never linked;
one no worktree has linked for an hour is retired. The link's gitlink is marked skip-worktree, so `git status`
reads clean and `git commit -a` keeps the gitlink.
`--with-typescript` gives a worktree a writable copy of its own, for a change to the fork; a move without
it takes a clean copy back to the shared one. After that it moves the same worktree to `origin/main` with
`git switch`, refusing one with changes or commits `origin/main` does not hold, so the files that didn't change keep
their modification times and Go's test cache keeps its hits: a fresh worktree's first fast run found 45 of
95 packages cached and took 65s, a reused one 79 and 28s. It fetches origin's main first and refuses when
the fetch fails, since main moves only through GitHub's merge queue and the checkout of main's own branch
falls behind. The checkout of main's own TypeScript is never moved or linked. A name is per hand, not per
member, so a lead fanning out several hands at once gives each its own, such as `system_cohere_tools_1`.
`--branch <branch>` starts a branch in it, and `worktree remove <name>` retires one, under the same refusals.
A worktree steward removes is whole or gone: it is moved out of its place in one rename, into
`.cohere-wt-leaving` beside it, and deleted there (`command/steward/worktree_removal.go`). When that was
stopped, the next `steward worktree` puts it back or finishes it, and `worktree list` says so. `worktree remove` and
`worktree archive` delete the worktree they were asked for before they return. A make or a move leaves what it takes
out to one process in the background, the sweep, as all of them leave what an earlier one left, and says which log tells
how it went (`command/steward/worktree_sweep.go`).
Each of these also refuses a worktree with a file git was told to pass changes by in, `skip-worktree` or
`assume-unchanged`, as a sparse checkout has: an edit to one shows in no status, and git's own removal takes it.
A removal and a retirement refuse one holding a file git ignores that isn't a cache, such as a log, for the same reason,
and say which file and what deletes it. The sweep's log says it each time, as `worktree list` does.
Once it has made a new one, the sweep it starts retires up to three named worktrees whose work has landed, by patch id,
so a commit brought home by cherry-pick counts, and that have stood untouched for two hours, the oldest first. Its log,
`worktree-sweep.log` beside the pool's tokens, says which went and why each other it judged was left. Untouched
means by git and by `steward`, which marks a worktree active at every command run in it and each time it is asked for by
name. That is asked again as one is taken out of its place and once more when it is out, so one its owner takes back
meanwhile stands. An owner who asks for it while it is out waits until it is back, ten minutes at most. When 20
worktrees `steward` made stand on the machine (`COHERE_DEV_WORKTREE_CEILING`), a make retires up to three first, while
its caller waits, and refuses to make another when that brings it no lower, naming the oldest idle ones to remove;
worktrees made before it marked them don't count, and a move of one that stands is never refused, and retires none.

`steward worktree archive <name>` archives a worktree nobody has touched for a week, whoever's it is, and takes it out
once the archive is proven to restore it: its commits, its changes and its untracked files, compared file by file
(`command/steward/worktree_archive.go`). One in use, or holding what an archive can't, such as a file git ignores that
isn't a cache or an edit git was told to pass by, is left standing, saying why, and so is one whose archive and
restored copy would leave the disk under the pool's floor of free space (`COHERE_DEV_FREE_FLOOR_GB`). No make archives
one by itself. `worktree <name>` brings it back, once: after that the name makes a new worktree at `origin/main`
again, though the archive is kept, and removing the `settled.json` in its folder has the name bring it back once more.
A worktree a stopped restore left holding part of its draft is never moved, removed or archived, and asking for it
says how to get the whole draft. `worktree list` shows what stands, why each is kept or was left, and what is
archived, and `worktree list <name>` reads one whole and says whether it could be archived. `worktree keep <name>
<reason>` keeps one standing, and `worktree keep <name> --end` ends that. The archives are in
`~/.ahraos/branch-archives/cohere-worktrees`. One ends once it is past 90 days and all of them weigh over 5 GB, the
oldest first, and only when somebody runs `worktree archive`. `worktree list` says how many are due, which can't end
and why, and what keeps any from ending: an archive or a worktree's marker that can't be read stops them all.

The Go build cache is held under a cap, 64 GB unless `COHERE_DEV_CACHE_GB` says otherwise (#jc6ca7r).
When a token's run ends, at most once every ten minutes for the machine, `steward` looks at the
cache in the background, and when it is over the cap it trims the least recently used entries to three
quarters of the cap, sparing any used in the last two hours. It waits for no token, since a full pool is what fills the
cache, and runs on one core at the pool's niceness (#ay04sty). `steward status` shows the last look, or which trim
holds the lock and since when. Go alone keeps entries for five days, and our machines refilled 200 GB in two and
a half hours.

A go command that is killed or passes a deadline leaves its work folder, `go-build` and digits, in the temporary
folder, and 80 of them held 13.6 GB on 2026-12-22. So the same background process first sweeps the dead ones
(`command/steward/go_work_sweep.go`, #7gxem33). A folder goes when every running `go` started after it was made, or
when nothing in its top two levels was touched for six hours, and never while a process runs from it or stands in it.
Whatever can't be read leaves the folder standing. A quiet window holds the sweep off, and a Loom job never sweeps.
Each sweep adds a line to `go-work-sweep.log` beside the pool's tokens, and `steward status` prints the last one: how
many folders went, how many gigabytes, and how many were left and why. Don't set `GOTMPDIR` for a run instead: Go keys
a test's cached result on it, so a new path each run reruns nearly every test.

While the disk has less than 50 GB free, or what `COHERE_DEV_FREE_FLOOR_GB` names, the pool runs one job at a time and
says so (#7gxem33). Start steward as plain `go run ./command/steward`: a `GOFLAGS` set in front of it replaces the
machine's `-trimpath`, and the checkout then keeps a 0.9 GB copy of its own in the cache.

A gate run on the Mac never passes `-count=1`, and the wrapper refuses one for the whole module. Go's test cache
skips every package whose inputs did not change, and after a one-file change `-count=1` cost 81% more
CPU for the same verdict (1,180 against 2,136 core-seconds). A flaky test is fixed rather than re-run
around; name its package to re-run it alone. A shared box is the one exception, above: there the cache is
one any job can write, so the reason the rule holds doesn't.

A generated file is written by its generator, never by hand. cohere's steward declares no generator yet, since
steward-go's Generated step would run each on every verify without replaying it (#x9j5htd), so each generated file is
held current by its own test or check in verify, and written by its own program:

- the website's data in `documentation/generated`, held current by verify's documentation check:
  `go run ./command/steward exec -- go run ./internal/documentation_data/tools/generate -capture`
- `NOTICE` and `THIRD_PARTY_NOTICES.md`, held current by `TestTheCommittedNoticesAreCurrent`:
  `go run ./command/steward exec -- env GOPROXY=off GOSUMDB=off go run ./internal/release/tools/notices`
- the settings reference and configuration type in `schema/`, held current by `TestTheCommittedFilesAreCurrent`:
  `go run ./command/steward exec -- go run ./internal/settings/schema/tools/generate`
- cohere-swift's policy sources in `swift_language`, held current by `TestSwiftFilesAreCurrent`:
  `go run ./command/steward exec -- go run ./policy/tools/generate`
- std_version's symbol table, held current by `TestTheCommittedTableIsTheToolchainsTable`:
  `go run ./command/steward exec -- go run ./internal/go_language/rules/vet/std_version/tools/generate_symbols`
- the Unicode property tables in `modules/unicode_properties`, held current by `TestUnicodePropertiesFresh`:
  `go run ./command/steward exec -- sh -c 'cd modules/unicode_properties && go run ./internal/generate'`
- the TypeScript shims in `libraries/typescript_shim`, which no check holds current yet:
  `go run ./command/steward exec -- go run ./internal/typescript_language/tools/generate_shims`

## Taking a Go tree to zero

Cohere's own Go went from 37,889 findings to 0 in two days, and this is how, so another tree can do it the same
way. The names, the line lengths and the file layout went through typed codemods, written once and checked to
the end. What was left went through waves of light agents, each holding one package's judgment.

**The codemods are in `tools/go_codemods`.** Every rename goes through global_rename and the local rename, a library
in `internal/go_language/rename`: `local_rename` (one package) and `global_rename` (across packages). A rename is accepted only if every identifier still resolves to
the same object under the new names, checked to a fixpoint. The rewrite is reloaded in memory and compared
before anything is written, and checked again from disk. A name someone else owns (a field an encoder reads by
name, a method an interface of another package requires, an export outside the repository) is found by type and
refused, and the refusal is listed with its reason. The passes:

- `test_names`, `error_names`, `context_names`, `receiver_names`, `loop_names`: the handle of a test, an error
  named for what produced it, a context for where it came from, a receiver spelled from its type, a loop variable
  for what it holds.
- `word_names`, `initialisms`: the abbreviation vocabulary in `policy/Abbreviations.json` and initialisms
  written as words. `-global` reaches across packages. A word with several meanings (`pos`) is listed for a
  person, never given its first.
- `named_renames`, `hand_names`: a person's chosen names, one declaration a line, through the same renamings.
- `octal_prefix`: each literal the octal-prefix rule flags, `0644` written as `0o644`, through the same reload,
  every literal of a rewritten file proven to keep its constant value.
- `line_wrap` (120 columns, each file proven to keep its syntax tree and comment words; a bare `cohere` runs the
  same wrap, `internal/go_language/line_wrap`, on the long-line rule's findings once the types load sound, never touching a
  comment or taking a file past the long-file limit), `type_split` (one type
  with methods to a file, each file named for it), `folder_names` (a package folder moved with its clause, its
  import paths and every qualifier).

`tools/go_codemods/naming_passes.sh` runs the naming passes in the order they landed, each built from the tree it
runs over. A branch runs it before merging main, so the two sides spell every name the same way, and again after
the merge. It writes nothing on a tree that already has the names.

**Each mechanical pass is one commit**, proven three ways. A census before and after, keyed by path, rule and
message, shows what the pass removed, and a pass that creates any finding is refused. The tests of every package
it touched pass. The bare run at the root says the same as the census. Rename passes go first, then the wrap,
since a longer name makes a longer line, then the type split.

**What stays judgment goes in waves.** Single letters, whose name depends on what they hold, dropped errors,
whose cure depends on what failing means there, and the rest of the correctness rules have no autofix.

- Brief one light agent whole, on an ordinary package, not the hardest: the goal and why, the exact files, the
  done-when, what not to touch, and that stopping with a reason is a good answer.
- Read its diff, and fix the brief where it was wrong.
- Then send the rest at once, one package or one set of files each, so no two agents touch a file. Each works in
  its own worktree off the branch and commits there. A codemod hand hands back its codemod's head instead, and the
  lead re-runs it on the branch.
- The lead reads every diff, merges, runs `naming_passes.sh` and the tests, and censuses again. An agent's report
  is relay; the diff is the record.

A whole class of findings sometimes has one cure, and then it isn't 400 judgments. A command's dropped
`fmt.Printf` errors are cured by writing to `internal/command_line/streams`, whose buffered writes can't fail partway and whose
delivery `streams.Finish` checks once at exit, the way `command/steward` does.

## Porting a rule

Five things, each of which caught a defect the others could not. They are ordered by what they cost
and what they find, not by importance.

**Read the upstream corpus first.** oxc ships its pass and fail cases inline in every rule file, sixty
to eighty per rule, in oxc's `crates/oxc_linter/src/rules/`. Reading them costs two
minutes. They encode the cases a porter does not think of, **by definition**: a porter who had thought
of them would have written them. A rule shipped past a twenty-case fixture pair and a three-guard
mutation sweep, and oxc's own passing case found the false positive in ten minutes.

It is also the thing that tells you what the rule **operates on**, which is what a neighbouring rule
most easily misleads you about. `no-nonoctal-decimal-escape` looks like a regex rule and is not:
`/\8/` is a pass in its corpus. Ported by analogy from the rule finished an hour earlier, the code and
its fixtures would have shared one wrong belief about the rule's surface, and every fixture would have
passed.

**Port from oxc, not from another implementation.** oxc is what the gate runs, so the differential
compares against it. A rule ported from `@typescript-eslint` or from rslint can be correct and still
read as a difference, which makes the harness less meaningful for no gain. Cite the others as a second
opinion; where they disagree, oxc wins and the disagreement earns a line in the commit.

**Measure the precondition before writing.** Count what the rule is about on the real tree, and prefer
a two-sided key: "3 violations, each carrying a disable comment" proves far more than a bare zero,
because a zero is equally satisfied by a rule that cannot see. Re-measure your own count when it moves;
a number large enough to feel like evidence stops you asking whether you counted the right thing.

**Keep a private project's contents out of the repository.** cohere is public, and most of the trees we
measure on are not. A comment, a test, a rule's page or the changelog says what kind of project it was and
what the measurement taught, never a private project's paths, names, code or number of findings. The
counts go in the task and the report. `internal/typescript_language/rules/CLAUDE.md` says how.

**Ship a fixture pair and run a mutation sweep.** Both directions, same commit, and every mutant
confirmed to compile before it is trusted: a mutant that fails to build emits no failure line and reads
exactly like a passing sweep. A survivor is one of three things and only the first wants a fixture:

- the fixtures do not measure that branch, so write one
- the branch cannot change an answer, so delete it
- one behavior is held redundantly by two guards, so mutate them together
- the fixtures measure the right branch but assert the wrong layer

The fourth is the expensive one. A rule's flag was forced always-on and thirty fixtures stayed green,
because every fixture covering that input asserted **which rule fired** and never **what it offered**.
A finding with a wrong repair reads as a correct finding. For a rule carrying fixes or suggestions,
assert the repair rather than the id: the id is satisfied by a correct detection with a wrong fix.

**Run against the real tree before committing, not after.** Two false positives shipped past a full
fixture pair because the fixtures were written from the same wrong belief as the code. The tree is the
only check that does not share the author's assumptions.

### When the sweep itself is the thing that lied

Four faults have produced a clean sweep from a probe that never ran, and every one reads identically
to a mutant nothing catches. Three appeared twice, in different members' harnesses, within one night.

- **A mutant that does not compile.** `go test` reports `[build failed]` and zero failing tests. Assert
  the mutant builds before reading its result.
- **A mutation that did not apply.** A replacement string that does not match the source changes
  nothing and fails nothing. Assert the file changed before running tests.
- **A filter that cannot match.** `grep -c` counts matching lines per file and `grep -o` counts
  occurrences; a total built from the wrong one reports zero against output that has failures in it.
- **A restore that silently did not run.** An unset variable in the cleanup leaves the mutant in the
  tree, and a restore that did nothing looks exactly like one that worked. Cohere with `cmp`.

The shape is always the same and it is the same shape the rules themselves fail in: **the probe did not
run, and nothing said so.** A sweep is what everything else here is trusted on, so it is the one
instrument whose own failure modes have to be checked rather than assumed.

### What a fix costs

`ReportNodeWithFixes` rewrites source, and the text is only half of it: a correct replacement over the
wrong range writes the right characters into the wrong place. Pointing one deletion at an enclosing
node instead of a statement removed an entire function with every existing assertion still passing. So
`ruletest.ExpectFixedSource` is required for any rule that proposes fixes, and the fixture-pair guard
enforces it.

A port is not obliged to carry a defect it can see. Two rules here report without the fix their
original ships, because those fixers drop type annotations, lose `async`, or replace a whole
`VariableDeclaration` while reporting per declarator, which silently deletes a component. Reporting
without a fix is the subset you can show correct.

### Fidelity

A port is faithful to what a rule **decides**, not to how it **obtains what it needs**. The originals
walk the filesystem and read `process.cwd()` because ESLint hands them one file at a time and gives
them no program. `cohere` has the program. Reproducing a workaround for a constraint we do not have is
not fidelity.

Where a rule has no tree exposure and the upstream gives no reasoning, fidelity is the only available
authority, and your own sense of what the rule should do is the thing most likely to be wrong. Record
the intuitive reading beside the actual one so the next reader does not correct it back.

## The dispatcher

Rules are compiled in rather than loaded, which is what makes them free to run. The cost is that
adding a rule means rebuilding, so `command/cohere-dispatch` pays that cost automatically: it names
the binary for the checkout's HEAD commit, looks for `.cache/cohere/bin/cohere-<platform>-<hash>`,
and execs it when present or builds it first when absent. A new commit costs one rebuild; every run
after it is a stat and an exec.

**It builds from the committed tree, never the working tree.** The checkout is shared, and a gate
that built from disk ran whatever any member had half-written: on 2026-10-02 one member's
uncommitted rule work turned new findings on in a project before it was classified. So a build extracts
HEAD with `git archive`, extracts the compiler at the commit HEAD pins, and builds that. The
compiler is kept under `.cache/cohere/compiler/`, one per pin, because it is 66,000 files. Before a
binary is cached, its own `--version` must name the commit, or it is refused.

```sh
cohere                    # build HEAD's committed tree if it has no binary yet, then exec
cohere --dev              # build the working tree instead, uncommitted edits (anyone's) included
cohere --dispatch-verbose # say so when a rebuild fires
```

The launcher is installed, never cached. It is built to `.build/cohere-dispatch`, which git ignores, and
linked onto the `PATH`; `command/c` runs the same file:

```sh
go run ./command/steward build -o .build/cohere-dispatch ./command/cohere-dispatch
ln -sf "$PWD/.build/cohere-dispatch" ~/.local/bin/cohere
```

It lives outside `.cache/cohere/` because deleting that directory is always a correct answer to anything
strange, and on 2026-10-06 it uninstalled cohere, since the launcher was built inside it (#68ejz73). With the
cache gone, the next run rebuilds what it needs. Rebuild the launcher when `command/cohere-dispatch` or
`internal/release/dispatch` changes: it builds cohere afresh for every commit, but not itself.

A development cohere finds the checkout it builds from, and cohere-swift's sources in it, only beside its own binary:
the launcher in `.build/`, or a `go build -o` into the checkout. It never takes the directory it runs in, because that
directory may be anyone's, and a tree whose `go.mod` claims cohere's module would have its `Package.swift` and
cohere-swift run (#9hhrwed). A cohere built elsewhere, from `go run ./command/cohere` or `go install`, is pointed at
the checkout with `COHERE_SOURCE=/absolute/path/to/cohere`. A released cohere builds nothing from source at all.

A default run's output is cohere's alone. While the launcher builds, a terminal shows one dim line that
clears before cohere prints, and a pipe or a file gets nothing; what a prune or a trim removed goes to
`.cache/cohere/prune.log`. `--verbose`, which the launcher reads on its way to cohere, or
`--dispatch-verbose` print each step and each removal in full. A failure always prints.

Anything the dispatcher does not own is forwarded to the real binary untouched.

`--dev` is the explicit way to run uncommitted work, and it says so on every run. It builds to a
stable path because Go caches package compilation but not linking, so a hash-named binary is a new
filename and therefore a full link on every change. Measured on a comparable binary: a leaf rule edit
costs 2.03s, while a genuinely unchanged tree at a stable path costs 0.29s. It records its hash beside
the binary and compares it, so a stable name never means a stale binary. `go run ./command/cohere`
in your own checkout works too, and its `--version` reports the uncommitted changes.

The build flags are fixed at `-trimpath -ldflags="-s -w"`. They make the link marginally faster and
the binary 29% smaller, and `-trimpath` is a build-input change rather than a link flag: turning it
on invalidates the entire compile cache, measured at 33s on a warm 2.0 GB cache. Flipping it per run
would pay that repeatedly, so it does not vary. The launcher builds through the same Go cache every
`go build` and `go test` on the machine uses (#3kr3x59). We set `GOFLAGS=-trimpath`, so a
member's test run compiles the packages the launcher's next build needs, and a private cache only
stored them twice: it had reached 40 GB beside the default cache's 81 GB. The launcher still builds
with cgo off, which compiles only the few packages that use cgo differently, measured at 46 MB.

**Go does not bound the cache, so steward does.** Go trims by age alone, five days unused, and developing cohere
filled the default cache far faster: on 2026-10-03 it regrew 223 GB in nine hours and filled the disk (#3sgjy0h), most
of it `TestEveryReleaseTargetCompiles` building cohere for six platforms on every `go test ./...`, until `3dc6e70`
made it type-check them instead. `steward` holds the cache at a 64 GB cap (`command/steward/cache.go`): when a token's
run ends, at most every ten minutes for the machine, it measures the cache in the background, and when it is over the
cap it trims the least recently used entries down to a 48 GB target, taking no token of the pool. The layout and the
delete live in the `modules/go_cache` module, which Loom shares. What each look did is logged to `gocache-trim.log`
beside the pool's tokens.

**No trim removes an entry used in the last two hours**, so a burst can stand above the cap by what it used inside
that window. Go marks an entry used at most once an hour, so an entry a build looked up a moment ago can carry a time
almost an hour old; `go_cache` refuses any spare under that hour plus an hour of margin. The trim keeps no build out
while it runs, and removing an entry a build still reads fails that build with `could not import ... no such file`,
which reads as a compile error. A gate that trimmed young entries to hold a burst under the cap did exactly that.
About 28 GB of the cache is used each hour under our load, so the cap sits above the two hours' worth the trim can
never take.

**A missing binary is a loud error, never a fallback.** With no Go toolchain the dispatcher runs the
binary shipped for the platform, and if there is none it exits non-zero naming the platform and
everywhere it looked. There is deliberately no path where it execs something that might do nothing:
the gate this tool replaces printed green over zero files for days because a resolver found no
binary, fell through to a bare command name, and an empty file list is indistinguishable from a
clean tree.

cohere decides what changed from content hashes and reads ignore files itself, so its own code starts
no git process. Two exceptions sit outside the checking: the dispatcher extracts the committed tree
with `git archive`, and SwiftPM clones and describes a Swift package's dependencies.

## Releasing

`cohere` reaches a machine as an npm install. One thin dispatcher package resolves a per-platform
binary package, the same shape oxlint and tsgo use:

```
@system-inc/cohere                 the package you install; a Node launcher, no binary
@system-inc/cohere-darwin-arm64    ~43 MB Go binary, stripped
@system-inc/cohere-darwin-x64
@system-inc/cohere-linux-arm64     for CI and containers
@system-inc/cohere-linux-x64
@system-inc/cohere-win32-arm64
@system-inc/cohere-win32-x64
```

```sh
pnpm add -D @system-inc/cohere
```

The command is still `cohere`, with `c` beside it: npm's `bin` names the command, not the package.
The scope is there because the bare name `cohere` is taken on npm. The platform packages carry the
dispatcher's name as a stem rather than a scope of their own, the shape biome and rollup use,
because `@system-inc` holds other tools and `@system-inc/darwin-arm64` would not say whose binary it
is. Each one stages in a directory named for its package without the scope, so `dist/` reads the
same way `node_modules/@system-inc/` does.

Every size here names the build that produced it, because the same commit measures 43.1 MB stripped
and 61.9 MB from a plain `go build`. An 18 MB spread under one label is not a measurement, it is two
measurements sharing a name, and two people quoting sizes from different builds will both be right
and still disagree.

Most of that is architecture rather than catalog. Attributed by symbol on an unstripped build,
measured at 06:23: 23.2 MB of Go runtime and type metadata, 7.2 MB more of `go:` metadata, 9.1 MB of
typescript-go, 1.54 MB of goja, and 0.18 MB of our rules. Against the 56 rules the binary reported
running in that same measurement, that is about 3.3 KB per rule, so porting the remaining hundred
adds under half a megabyte. Embedding a whole type checker and a whole JavaScript interpreter is what
costs, and both were decided long before the rules were.

Two traps live in that paragraph, and both cost someone time tonight. `go tool nm` reports every
symbol as size zero on a stripped binary, so an attribution run against a release build sums to
nothing rather than failing — the numbers above come from an unstripped build for that reason. And a
standalone program measures a dependency's marginal cost including everything it drags in, which is a
different quantity from its share of a binary that already paid for most of that: goja measures
1.54 MB by attribution and 8.47 MB as the marginal cost of adding it to an empty program. Both
are correct; quoting one to answer the other's question is not.

The platform packages are `optionalDependencies` pinned to the exact version, and npm picks one by
matching the `os` and `cpu` fields against the machine. Those fields are generated from the same
target that cross-compiles the binary, because npm's spelling and Go's disagree in two places —
`win32` against `windows`, `x64` against `amd64` — and a package published under the Go spelling
installs correctly and is never found, which on the machine is indistinguishable from a platform we
never shipped.

```sh
go run ./command/steward release --version 0.1.0 --output dist
```

One command builds all six from one machine, in about two minutes, and it stages rather than
publishes. It refuses a release it cannot complete: a target that fails to build fails the whole
run, because a version missing one platform resolves to nothing there and gets reported as a bug
against a release that looked fine everywhere else.

The release is profile-guided (#r6sqd2c): every target compiles with `-pgo=command/cohere/default.pgo`, and
darwin/arm64 alone with `GOARM64=v8.4`, which every Apple silicon Mac meets. Together they took about 2% of cohere-go's CPU off the bar row at cohere's root (#b2t9xmf). The profile is committed, so a build from a commit
reproduces, and it is never made by hand. `internal/release/tools/train_profile.sh` makes it in four parts from one
commit of cohere, built with no profile. Adamic's Go, Loom's Go and Loom's TypeScript each train in a Loom job, at the
commits the script names, and Loom's TypeScript runs are the ones a person waits on, each after a line is added to one
file. A private project's TypeScript trains cold on the one Mac it lives on and never leaves, read in place. A merge
weighs Go and TypeScript the same, writes `command/cohere/default.pgo` as the calls Go's compiler reads and nothing
else, and prints the digest, and the profile lands in a commit of its own that quotes what the script printed. Make it
again when packages move, since it names functions by package path. It never trains on a tree its gain is read from,
since that would write a fitted gain into the record: not cohere's root, which the bar row and bench/ measure, not the
reference, the tag `steward/Measure.jsonc` names, which every landing's performance record times, and not the other two
projects TypeScript's gain is read from. bench/ also reads that private project, so what it reads there is partly
fitted. A checkout without the file builds with `-pgo=off` and its summary says so, and `cohere --version` names the
profile by its sha256 prefix, or says `none`.

The launcher is Node rather than Go, which is the one surprising choice. A Go dispatcher would have
to be cross-compiled per platform, making it a seventh platform package and defeating the point of
installing one thing. Node is present by construction in an npm install, and `require.resolve` asks
the package manager where a package actually is instead of modeling pnpm, npm, and yarn layouts by
hand.

`cohere --version` reports the version, the platform, the Go toolchain, and the vendored compiler as
`owner/name@commit`, so a bug report names what was running rather than "latest". The stamps go in
at link time; an unstamped local build says `dev` and says why.

The compiler's repository is stamped rather than written down, because it has already moved once:
the pin was against `microsoft/typescript-go` until that repository was archived, and is now against
`microsoft/TypeScript`. Both spellings are forty hex characters and resolve in different places, so a
hardcoded label would have survived the migration while quietly becoming false.

The Go standard library's analysis results live in the system store on the user's machine,
`<UserCacheDir>/cohere/go/store`, or `go/store` under the directory `$COHERE_SYSTEM_CACHE` names. A
project's first Go run on a machine computes them and writes them there, and every later run, of any
project, reads them instead of computing them again (#syscache). The binary carries none, so a release
builds nothing for the standard library and has nothing of it to verify.

### Versioning and the changelog

Below 1.0.0, a version is our own numbering, not semver's (#4dhh2hn): 0.2.N, where N is the highest
pull request number on main's first-parent history when the release is cut, if that is above the last release.
The queue merges out of number order, so when it isn't, the release takes the next number above the last
(#bk1rvy9): every merge that changes a binary publishes, and N only goes up. The minor moves only when a person decides it does, and the patch says nothing about a change's
size: 0.2.393 may turn on a rule 0.2.375 didn't have. `release.Build` refuses a version below 0.1.0 or not
semver (a prerelease like `0.2.0-rc.1` is allowed), and the changelog tool refuses only a version that doesn't
come after the last. A project on `^0.2.0` takes every 0.2.N.

From 1.0.0, what each part means:

- **Major** breaks a configuration or a command line that worked: a key, a flag or a set name removed or
  reinterpreted, so an existing `Cohere.ts` or script no longer means what it did.
- **Minor** can fail a project that passed: a rule turned on in a set, a severity raised, a rule's
  options changed, a setting like an ignore pattern changed. A project takes that by taking the minor.
- **Patch** can only relax or fix: a rule turned off, a severity lowered, a bug fixed.

A pull request that changes what cohere does says so in a file of its own, in `documentation/changelog`: a folder for the
month and a file named for the day and the task, `2026-12/24-9en2kz6.md`, holding a paragraph or two for the person who
runs cohere, with no heading. Two changes made at once are two files, so they never conflict, and no file grows with each
change (#9en2kz6). A release's notes list the entries that the release before it doesn't hold. The documentation check
refuses an entry by another name, and one written in `CHANGELOG.md`.

`CHANGELOG.md` has one section per series, `## 0.2`, which holds the `Built with go1.N.P.` line alone, the newest patch
go.dev/dl lists for the minor `go.mod` names (#v68jygt). The release installs exactly that Go, and its plan job refuses a section
that names none, names two, or names an older patch. A released cohere lists Go packages in process only for a
user whose `go` is that exact patch, so the newest is the one most users match.

The rule sets are where most of a release's visible change lives, and they can be read exactly, so each
release's GitHub notes list what changed in them too, generated at the cut against the release before:

```sh
go run ./internal/release/tools/changelog --version 0.2.393 --previous 0.2.375
```

That prints the entries added between the tag `v0.2.375` and `HEAD`, then diffs every set between them and prints one heading per changed set, listing each
rule turned on or off, each severity and option change, and each other setting that moved. Each release is tagged
`v<version>`, which is what the next one diffs against.

cohere-swift's contract is not a compatibility surface. The driver and `cohere-swift` ship in
one package, and the release refuses to stage a pair that speak different contract versions, so a
contract change needs no version of its own.

### Releasing

Every merge to main that changes a shipped binary is a release, with no hand on it (#4dhh2hn),
while the repository variable `RELEASE_ON_MERGE` is `true`. Unset, or anything else, a push to main
ends at the gate, green, saying releases on merge are off, and publishes nothing. Main is the only road to npm
(#cxm3z2q): a pushed tag starts nothing. The variable is on. It's the switch for stopping releases without a
change to the workflow: `gh variable set RELEASE_ON_MERGE --body false -R system-inc/cohere` stops them, and
`--body true` starts them again.
It needs each package's npm trust set to publish directly (below). `release.yml` runs on every push to main:

1. **The gate.** `go run ./command/steward binaries-changed` (#5dzpmgm) compares what each shipped part is made
   from with the last `v0.2.*` tag in the history: the Go packages feeding `cohere` and those `steward release`
   stages it with, with its steps, the embedded policy and data and `default.pgo`, and cohere-swift's sources; the Go the changelog names and the release
   job whole, runner and environment included; the configuration type, the licenses and notices, and the VS Code
   extension's shipped files and the script that packages it. With none moved, the run ends in seconds and publishes
   nothing.
2. **The plan.** The version is 0.2.N, picked by `.github/scripts/release-version.sh`, which says which rule picked
   it: the highest merged pull request's number, or the next above the last release, read from the tags and from
   npm, when that number is no higher. The suite isn't run again: main's ruleset admits a commit only through the merge queue and System Loom's
   `integrate` check, with no bypass, so every commit on main was judged before it got there.
3. **The build and the proofs.** `steward release` in stages (#dypwb4p): `--stage build` stages each platform's
   package on its own machine, each Mac's signed and notarized; `--stage assemble` writes `SHA256SUMS` and the
   dispatcher over all six; `--stage swift-contract` checks the darwin-x64 pair on the Intel Mac. Then the
   attestations and the provenance proof, Windows, the Intel Mac and the clean machines. The Linux jobs run the
   steward the gate kept for the commit, and the Intel Mac one cross-built beside the platform builds, so neither
   compiles it on the path.
4. **The publish.** npm, through trusted publishing, platform packages first and the dispatcher last; then the tag
   `v0.2.N` on the commit that was built, and the GitHub release carrying `SHA256SUMS` and the generated notes;
   then it starts `consumer.yml` as a run of its own, outside the release's queue: it waits for the registry to
   serve every tarball, installs the version with npm and pnpm on fresh runners, holds its cached runs to cold ones
   over the planted cases (`command/cohere-cache-proof`), and puts a warning on the GitHub release if any of them
   fails. The install on Apple silicon also proves that the package is the
   release's and checks Go and Swift (`check-installed-mac.sh`). It is a job of its own, since GitHub often has no such
   Mac free: when none came, the release carries a note that it isn't checked there yet, and `release-retry.yml` runs
   that job again until it passes or fails (#tzzyj3b). npm's signing key coming late is a note too, tried again the
   same way, and so is a planted case of ours that tested nothing, which no other run would mend (#457n68b). A run that
   fails any proof publishes nothing, and the publish refuses a version, a tag or an N another release has already
   taken.

Only the newest main is released (#11a9qdr). The workflow is one concurrency group: while a release runs, the next push
waits as the one pending run, and a newer push replaces it before it checks anything out, so merges B, C and D arriving
during A's release build D alone. D carries B's and C's changes, since the gate compares with the last release tag. A
run in progress is never cancelled for a newer one. A download that hangs is cut at five minutes and tried once more,
and a run that lost a machine, or never got one, is run again by `release-retry.yml` (#1pc6gwf). A dead machine can't
end its own job, so the `lost-machine` job watches from outside, and the run is ended once a download has stood open for
eight minutes (#qzzyqpd). There is no button and no rehearsal (#cxm3z2q): a change to `release.yml` is
proven by the first release after it lands.

When GitHub has no Apple silicon Mac to give, the arm64 package can be built, signed and notarized on an Intel one
(#wb3mv9z): `gh variable set ARM64_ON_INTEL --body true -R system-inc/cohere`, and `--body false` to go back. An Intel
Mac can't run what it built, so each such release stops before npm, up to an hour, until its package has been run on an
Apple silicon Mac of ours: `bash .github/scripts/arm64-proof.sh prove <run id> --post`, about a minute and a half.
Publish then refuses any file but the one that was proven. Only cohere's release seat (`system_cohere_release`) proves
one, or its Square while that seat sleeps, since the word lets a package out to everyone who installs cohere.
`warm-arm64-on-intel.yml` builds the caches first, since a cold build there takes most of an hour.

With `ARM64_ON_INTEL` on, `gh variable set SIGN_ON_LINUX --body true -R system-inc/cohere` takes everything but
cohere-swift off GitHub's Macs, the machines it runs short of (#hhxxbsy). Each Mac then runs `--stage swift`, which
builds cohere-swift alone and holds no secret, and the `sign-mac` job makes both packages on Linux: it cross-builds
cohere and signs and notarizes both binaries with rcodesign, which speaks to the same Apple service. It is held to a
sha256 in `.github/scripts/fetch-rcodesign.sh`. Before npm, a Mac reads each package's signature with Apple's own
codesign and runs it, as on the other road.

**Keys.** None is stored. The GitHub release and the attestations use the run's own token. npm uses trusted
publishing: GitHub proves to npm which repository and workflow are running, so no npm key exists to leak, and
provenance comes with it. Each of the seven packages trusts `release.yml` to publish directly, set by a
maintainer signed in with 2FA, with npm 11.15.0 or later:
`npm trust github @system-inc/<package> --file release.yml --repo system-inc/cohere`.
`npm trust list @system-inc/<package>` shows it, and a package added later needs the same line once it exists on
npm. The VS Code extension is the exception: opted in with the repository variable `PUBLISH_EXTENSION=true`, it
needs `VSCE_PAT` and `OVSX_PAT`, and the Marketplace's expires.

**0.1.0 was published by hand,** because npm can only trust a workflow for packages that already exist.
Its tag run (41766910807) built and proved everything, then a granular token with Bypass 2FA was
refused with `EOTP`: npm is retiring such tokens for direct publishing. The maintainer published that
run's own tarballs from a laptop, platform packages first and the dispatcher last, after checking them
against `SHA256SUMS` and the run's attestations. So 0.1.0 alone has no npm provenance; its binaries
still verify against the GitHub release and the build attestations. The token is revoked and
`NPM_TOKEN` is gone.

### The formatter carries no JavaScript

A released binary formats with cohere's native Go printers and embeds none of the Prettier fork's
bundles, so `--version` names no formatter: there are no bytes in it for a stamp to vouch for. The
bundles have left the repository too (#mjecaaw). What they answered for each test's fixtures stays as
read-only goldens (`internal/format/oracle_testing`), each stamped with the digest of the bundles that
recorded it, so a golden from any other bundles is refused rather than compared.

`COHERE_BINARY=/path/to/cohere` points every `cohere` on the machine at a local build. A broken
override is fatal rather than a fallback, even when a good install is sitting right there: someone
who sets it has stated which binary they want, and quietly running a different one would hand them
results they would read as their own build's.

### macOS signing

Measured, because the answer decides how much this matters. An unsigned binary with no quarantine
attribute runs normally, and that is what an `npm install` produces — package managers extract
tarballs without setting `com.apple.quarantine`, so consumers installing from the registry are not
blocked. The same binary _with_ quarantine set is killed by the kernel: exit 137, SIGKILL, and zero
bytes on both stdout and stderr.

That silent kill is the reason to sign. It is reached whenever the binary travels as a file rather
than as a package — a release asset from a browser, a binary copied out of CI — and it fails in the
worst available way, with no output to explain it. The launcher's signal handling turns it into a
loud 137 rather than a green nothing, and signing removes it entirely.

Signing is wired and credential-gated. It needs a **Developer ID Application** certificate
specifically; an Apple Development certificate signs successfully and is then rejected by the notary
service at the end of a release. Staging without credentials is supported and says so in its own
summary, because an unsigned release is fine and an unsigned release that looks signed is not.

Releases sign as "Developer ID Application: Kirk Ouimet (6YC8868VS9)", from the secrets
`MACOS_CERTIFICATE` (the certificate, its key and Apple's G2 intermediate, as a base64 `.p12`),
`MACOS_CERTIFICATE_PASSWORD`, `MACOS_SIGNING_IDENTITY` and `KEYCHAIN_PASSWORD`. They notarize with an
App Store Connect team key with the Developer role: `APPLE_API_KEY` (the `.p8`), `APPLE_API_KEY_ID`
and `APPLE_API_ISSUER`. A key reaches only that team. An Apple ID with an app-specific password would
also work, and would carry the whole account's iCloud mail, contacts and calendars with it, so it isn't
used. The certificate expires on 2027-12-03.

**If the signer, a runner or either key is ever suspected,** stop first and find out after. Whoever holds the
certificate can sign as us, and whoever holds the notary key can have Apple pass it.

1. Stop releases: `gh variable set RELEASE_ON_MERGE --body false -R system-inc/cohere`, and cancel one that is running.
2. Revoke the notary key, `APPLE_API_KEY_ID`, in App Store Connect: Users and Access, Integrations, Team Keys, Edit,
   Revoke Key. It takes the account's holder or an admin, and can't be undone. Nothing already notarized changes.
3. Look at what was notarized before deciding on the certificate: a submission in Apple's history that no release of ours
   made is proof. Another key of the same team reads it, with `xcrun notarytool history`.
4. If the certificate may have leaked, email product-security@apple.com to have it revoked, which is how Apple takes that
   request for a Developer ID. It is in Kirk's name, so the request is Kirk's to send. Apple says software signed with a
   revoked certificate can no longer be installed, so every cohere for Mac already published is affected, and a release
   under a new certificate should follow at once.
5. Make a new certificate and a new key, set the secrets above again, and delete the old ones. Only then turn
   `RELEASE_ON_MERGE` back on, with `SIGN_ON_LINUX` off if rcodesign is what was suspected.

Note that a notarization ticket cannot be stapled to a bare executable — only to a bundle, a disk
image, or an installer package — so a notarized Mach-O is validated by an online check on first
launch. A machine that is entirely offline the first time it runs a quarantined `cohere` is still
blocked. The npm path does not set quarantine, so this does not affect it.
