/*
 Generated from cohere's policy/Abbreviations.json by `go run ./policy/tools/generate`. Do not edit it here:
 edit the file and run that again. While the two differ, a test in Go and one in Swift fail.
 */
enum PolicyAbbreviations {
    /* policy/Abbreviations.json, byte for byte. */
    static let file = ##"""
        {
            "about": "The abbreviation vocabulary for nexus/consistency-no-abbreviated-identifier, read by the Go rule through go:embed and by the Swift engine directly. Each entry is one abbreviated word: `expansions` are the words it stands in for, the most common meaning first, and each form says where in a name the word is judged. A suffix or segment form matches the word capitalized, and suggests the expansion capitalized. A word with more than one common meaning lists every one, and its messages name them all and ask for whichever it means, never one guess; a word whose meanings are too many to list, or one of whose meanings has no full word to expand to, has no `expansions` and gives its `advice` instead. Only the Go engine fixes a name from this file, and only where a finding names one spelling, so a single expansion promises the rename is right wherever the word appears: a word with more than one expansion must never be fixed, since only its author knows which it means. Order is observable: within each form the rule reports the first entry that matches, so `ms` sits between `params` and `ref`, the early prefixes run `ctx` through `prev` in this order, and `vars` precedes `var`. Every word but `ms`, which has a form of its own, and `acc`, judged only as the whole name, is judged between two words by its segment form, since our names end in what a thing is and hide a shortened word before it, as `SignArgsInterface` does (#fkcn31w). An allowed segment is a proper noun whose letters hold a word here, and a name holding one is judged by no segment form: one opening with a capital holds anywhere in a name, and one opening lowercase, the noun spelled as a name's first word, only at the name's start or after anything but a letter. Framework exemptions (`params` in route files, `ref` in React property positions, `config` in middleware, TanStack's `queryFn`) are policy rather than vocabulary and stay in the Go rule.",
            "abbreviations": [
                {
                    "abbreviation": "prop",
                    "expansions": ["property"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "props",
                    "expansions": ["properties"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "param",
                    "expansions": ["parameter"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "params",
                    "expansions": ["parameters"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "ms",
                    "expansions": ["milliseconds"],
                    "reason": "A millisecond unit read as a camelCase word: a lowercase letter before it, and the end of the name or the next word after, so `maximumAgeMsHalf` counts while `SMS`, `LLMs` and `msgText` do not. The tree spells the unit `InMilliseconds`, more than two to one over `Ms` for the identical value.",
                    "suffix": { "matcher": "millisecondWord", "replacement": "InMilliseconds" }
                },
                {
                    "abbreviation": "ref",
                    "expansions": ["reference"],
                    "reason": "Referee is sport's own meaning, so it stays out, as `val`'s validation does: none of 2,180 names (#km58hdb).",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "config",
                    "expansions": ["configuration"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "idx",
                    "expansions": ["index"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "arg",
                    "expansions": ["argument"],
                    "advice": "Use \"argument\", \"commandArgument\", or a more descriptive name.",
                    "reason": "The whole word and the prefix give advice rather than one rename, because the right name depends on what the argument is.",
                    "whole": { "style": "advice" },
                    "prefix": { "phase": "late", "style": "advice" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "args",
                    "expansions": ["arguments"],
                    "advice": "Use \"arguments\", \"commandArguments\", \"commandLineArguments\", or a more descriptive name.",
                    "reason": "`arguments` is a reserved binding, so the whole word and the prefix give advice rather than the bare expansion.",
                    "whole": { "style": "advice" },
                    "prefix": { "phase": "late", "style": "advice" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "acc",
                    "advice": "Pick a name that describes what is being accumulated, \"total\", \"sum\", \"groupedItems\", or whatever fits the reduce.",
                    "reason": "A reduce accumulator has no single expansion: the right name is whatever it accumulates.",
                    "whole": { "style": "advice" }
                },
                {
                    "abbreviation": "char",
                    "expansions": ["character"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "fn",
                    "advice": "Use \"callback\", \"handler\", \"factory\", or a more descriptive name.",
                    "reason": "A function wants a role rather than an expansion: `function` names the kind, not the job.",
                    "whole": { "style": "advice" },
                    "prefix": { "phase": "late", "style": "advice" },
                    "suffix": {
                        "advice": "Use a more descriptive name, drop the \"Fn\" suffix or rename to a role like \"Handler\", \"Callback\", \"Factory\"."
                    },
                    "segment": { "style": "advice" }
                },
                {
                    "abbreviation": "str",
                    "expansions": ["string"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "val",
                    "expansions": ["value"],
                    "reason": "Validation is machine learning's own meaning, so it stays out: a search of the 1,012 names holding the word in 505 public Go modules found none that means it (#km58hdb).",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "arr",
                    "expansions": ["array"],
                    "reason": "Arrival is travel's own meaning, so it stays out, as `val`'s validation does: none of 93 names (#km58hdb).",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "obj",
                    "expansions": ["object"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "num",
                    "expansions": ["number"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "res",
                    "expansions": ["result", "response", "resource", "reserve", "resolution"],
                    "reason": "It has five common meanings, so every message names them all, an image's `highRes` among them. A census of the Go fix's renames found it meaning a result, MakeMap's reserve and result types, never a response.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "err",
                    "expansions": ["error"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "req",
                    "expansions": ["request"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "msg",
                    "expansions": ["message"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "ctx",
                    "expansions": ["context"],
                    "reason": "An early prefix: judged before any suffix, so a name starting with it reports the prefix even when it also ends with an abbreviation.",
                    "whole": { "style": "plain" },
                    "prefix": { "phase": "early" },
                    "segment": {}
                },
                {
                    "abbreviation": "cwd",
                    "expansions": ["workingDirectory"],
                    "segment": {}
                },
                {
                    "abbreviation": "dir",
                    "expansions": ["directory", "direction"],
                    "reason": "A segment ends at the end of the name or the start of the next word, which is what keeps `Direction` from reading as `Dir`. It has two common meanings: a census of the Go fix's renames found it naming a ChanDir's direction as well as a directory, so every message names both.",
                    "segment": {}
                },
                {
                    "abbreviation": "env",
                    "expansions": ["environment"],
                    "segment": {}
                },
                {
                    "abbreviation": "cli",
                    "expansions": ["commandLineInterface"],
                    "segment": {}
                },
                {
                    "abbreviation": "len",
                    "expansions": ["length"],
                    "segment": {}
                },
                {
                    "abbreviation": "seq",
                    "expansions": ["sequence"],
                    "segment": {}
                },
                {
                    "abbreviation": "db",
                    "expansions": ["database", "decibels"],
                    "reason": "A database, or a level in decibels, as Google's text-to-speech `VolumeGainDb` and a radio link's `pathLossDb` hold it (#km58hdb).",
                    "whole": { "style": "plain" },
                    "prefix": { "phase": "early" },
                    "segment": {}
                },
                {
                    "abbreviation": "tx",
                    "expansions": ["transaction", "transmit"],
                    "reason": "A transaction, or a link's transmit side, as a network interface's `TxPackets` and `TxErrors` hold it (#km58hdb).",
                    "whole": { "style": "plain" },
                    "prefix": { "phase": "early" },
                    "segment": {}
                },
                {
                    "abbreviation": "opts",
                    "expansions": ["options"],
                    "advice": "Use \"Options\" for options, or a name with \"opted\" where somebody opts in or out.",
                    "reason": "Between two words it can be the verb, `customerOptsIn` (#fkcn31w), so the segment form asks rather than renaming: `customerOptionsIn` would say something else.",
                    "whole": { "style": "plain" },
                    "prefix": { "phase": "early" },
                    "segment": { "style": "advice" }
                },
                {
                    "abbreviation": "cur",
                    "expansions": ["current", "cursor"],
                    "reason": "The current one, or a cursor, as `cur inspector.Cursor` is throughout Go's own tools (#km58hdb). Currency is payments' own: a search of the 250 names holding `cur` in 505 public Go modules found none that means it.",
                    "whole": { "style": "plain" },
                    "prefix": { "phase": "early" },
                    "segment": {}
                },
                {
                    "abbreviation": "pct",
                    "expansions": ["percent"],
                    "whole": { "style": "plain" },
                    "prefix": { "phase": "early" },
                    "segment": {}
                },
                {
                    "abbreviation": "prev",
                    "expansions": ["previous"],
                    "whole": { "style": "plain" },
                    "prefix": { "phase": "early" },
                    "segment": {}
                },
                {
                    "abbreviation": "vars",
                    "advice": "Use \"Variables\" for variables, or a name saying it means JavaScript's var keyword.",
                    "reason": "Before `var`, so the longer word wins. It asks rather than offering `Variables` for the reason `var` does: a census of the Go fix's renames found `Var` and `Vars` in names meaning JavaScript's var keyword, which is no variable. Judged as the whole name and as a prefix too (#1ykwdb9), each giving the same advice, and in folder names through policy/NameWords.json, which holds the same entry.",
                    "whole": { "style": "advice" },
                    "prefix": { "phase": "late", "style": "advice" },
                    "segment": { "style": "advice" }
                },
                {
                    "abbreviation": "var",
                    "advice": "Use \"Variable\" for a variable, or a name saying it means JavaScript's var keyword.",
                    "reason": "A census of the Go fix's renames found names like `NoVar` meaning JavaScript's var keyword, which is no variable, and the keyword has no full word to expand to, so it asks rather than offering `Variable`. KeywordTerms.json lists the names in which `Var` is the keyword, `isVarDeclaration` among them, and those read clean.",
                    "segment": { "style": "advice" }
                },
                {
                    "abbreviation": "buf",
                    "expansions": ["buffer"],
                    "reason": "The thirteen from `buf` to `sb` are Go's everyday abbreviations, added for every engine by @system_cohere's ruling on #ec8mvbg so we keep one vocabulary. Each is judged as the whole name, as a prefix followed by a capital, and as a segment, so only a whole camelCase word counts: `Buffer` and `Buffalo` never read as `Buf`.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "tmp",
                    "expansions": ["temporary"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "pkg",
                    "expansions": ["package"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "src",
                    "expansions": ["source"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "dst",
                    "expansions": ["destination", "daylightSavingTime"],
                    "reason": "Where something is copied or sent, or daylight saving time, as `isDst` and `dstOffset` hold it (#km58hdb).",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "conn",
                    "expansions": ["connection"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "cmd",
                    "expansions": ["command"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "cfg",
                    "expansions": ["configuration"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "pos",
                    "expansions": ["position", "positive"],
                    "reason": "Every form needs a word boundary after it, so `Posix` and `Post` never read as `Pos`. It has two common meanings: a census found `resultPos` beside `resultNeg`, where it means positive, so every message names both.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "wg",
                    "expansions": ["waitGroup"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "mu",
                    "expansions": ["mutex"],
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "ch",
                    "expansions": ["channel", "character"],
                    "reason": "Every form needs a word boundary after it, so `Check` and `Change` never read as `Ch`. It has two common meanings: a census of the Go fix's renames found it naming a rune as well as a channel, so every message names both.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "sb",
                    "advice": "Spell out what it holds.",
                    "reason": "Go's habit reads `sb` as a strings.Builder, but a census found it naming a scroll region's bottom, and the letters fit more words than a list could hold, so every form asks for the name rather than guessing one.",
                    "whole": { "style": "advice" },
                    "prefix": { "phase": "late", "style": "advice" },
                    "segment": { "style": "advice" }
                },
                {
                    "abbreviation": "instrs",
                    "expansions": ["instructions"],
                    "reason": "This word and the ones after it, to `deref`, are the abbreviations go/ast, go/types and go/ir taught Go code, added for every engine by #r0fa8pa and #2xt6v5r after a census of every consumer, each with the forms the thirteen Go words carry: the whole name, a prefix followed by a capital, and a segment. Every form needs a word boundary after the abbreviation, so `Instruction`, `Successor`, `Program`, `Condition`, `Change`, `Expression`, `Function`, `Open`, `Operation`, `Select`, `Self`, `Type` and `Typical` never read as one. `instrs` is go/ir's list of a block's instructions, kept though the census found none on the Mac, and precedes `instr` as `vars` precedes `var`.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "instr",
                    "expansions": ["instruction"],
                    "reason": "The census found it meaning an instruction in all of its findings, the IR's and a chat's alike.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "succs",
                    "expansions": ["successors"],
                    "reason": "go/ir's list of a block's successors, kept beside `succ` though the census found none on the Mac.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "succ",
                    "expansions": ["successor", "success"],
                    "reason": "A block's successor, in all of a first census's findings, or success, as in `succ, ok := failure.(succeededError)`, in 2 of the 14 public Go modules that use the word (#km58hdb). `Success` and `Succeed` never read as it.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "preds",
                    "expansions": ["predecessors", "predicates"],
                    "reason": "It has two meanings, so every message names both: the census found it naming go/ir's list of a block's predecessors, and in a static single assignment builder too, while outside an IR it most often names predicates, filters' `func(T) bool`.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "pred",
                    "expansions": ["predecessor", "predicate"],
                    "reason": "It has two meanings, so every message names both: the census found it naming a block's predecessor in go/ir in all of its findings, while outside an IR it most often names a predicate, a filter's `func(T) bool`. `Predicate` and `Predict` spelled out never read as it.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "prog",
                    "expansions": ["program"],
                    "reason": "The census found it naming the IR's Program in all of its findings. `Progress` never reads as it.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "alloc",
                    "expansions": ["allocation"],
                    "reason": "The census found it naming the IR's Allocation in all of its findings, never the verb. `Allocate` and `Allocator` never read as it.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "addr",
                    "expansions": ["address"],
                    "reason": "The census found it meaning an address in all of its findings: a shipping address, an IP range's address, and the IR's addresses.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "conds",
                    "expansions": ["conditions"],
                    "reason": "Before `cond`, so the longer word wins. The census found it naming the IR's branch conditions.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "cond",
                    "expansions": ["condition"],
                    "reason": "The census found it meaning a condition in all of its findings: the IR's branch conditions and ESLint's no-cond-assign, whose Go names spell the rule.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "chan",
                    "expansions": ["channel"],
                    "reason": "go/ir's spelling for a channel, kept as #r0fa8pa names it though the census found none on the Mac. `Change` and `Channel` never read as it.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "expr",
                    "expansions": ["expression"],
                    "reason": "The census found it meaning an expression in all of its findings: go/ast's in the IR, SQL's in a database adapter, TypeScript's in a GraphQL document pass.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "func",
                    "expansions": ["function"],
                    "advice": "Use a name for its role, as \"callback\", \"handler\" or \"factory\", or a more descriptive name ending in \"Function\".",
                    "reason": "The census found it meaning a function in all of its findings, Go's `XxxFunc` function types and ESLint's func-name-matching, no-func-assign, no-loop-func and no-new-func among them. The whole word gives advice rather than the bare expansion, since `function` is reserved in TypeScript, as `arguments` is for `args`, and a bare `func` is a keyword in Go and Swift.",
                    "whole": { "style": "advice" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "fset",
                    "expansions": ["fileSet"],
                    "reason": "The census found it naming a token.FileSet in all of its findings.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "recv",
                    "expansions": ["receiver", "receive"],
                    "reason": "It has two meanings, so every message names both: the census found it naming a method's receiver in most of its findings, and a receive in the rest, a select case's `<-ch` and the IR's Receive instruction.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "op",
                    "expansions": ["operation", "operator", "operand"],
                    "reason": "It has three meanings, so every message names them all: the census found an operation (a batch operation, a diff's operation, a no-op), an operator (a comparison's, the IR's token) and an operand (the IR's `for _, op := range ops`). `BinOp` and `UnOp` read as `Op` and get the same message. `ops` is no entry: it more often names a product's operations area than the IR's operands, so the name is the product's to decide rather than this vocabulary's.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "stmt",
                    "expansions": ["statement"],
                    "reason": "The census found it meaning a statement in all of its findings: go/ast's in the IR and SQL's in a migration runner.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "ptr",
                    "expansions": ["pointer"],
                    "reason": "The census found it meaning a pointer in all of its findings, a DNS PTR record's among them, which is a pointer record.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "typ",
                    "expansions": ["type"],
                    "reason": "Go's habit for a value of types.Type, since `type` is Go's keyword: the census found it meaning a type every time. In Go the whole word asks for a descriptive name ending in \"Type\", as `err` and `ctx` do, since the bare expansion is Go's already. A JSON Web Token's `typ` header is the RFC's own spelling.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "sel",
                    "expansions": ["selection", "selector", "select"],
                    "reason": "It has three meanings, so every message names them all: the census found it naming a types.Selection in the IR, and once a select statement, while go/ast's `Sel` is a selector.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "anon",
                    "expansions": ["anonymous"],
                    "reason": "The census found it naming the IR's anonymous functions and variables in all of its findings.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "deref",
                    "expansions": ["dereference"],
                    "reason": "The census found it once, the IR's function that dereferences a pointer type. \"Dereference\" is the verb and the noun both.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "auth",
                    "expansions": ["authentication", "authorization"],
                    "reason": "It has two meanings, so every message names both and the Go engine renames neither. A census found it nearly always meaning authentication, as in a login command, a TLS client's certificate and AES-GCM's authenticated data, and now and then authorization, as in an OAuth authorization code, so authentication comes first. Each form needs a word boundary after it, so `author`, `authority`, `Authorization` and `isAuthenticated` never read as it, and a segment needs a lowercase letter, a digit or no letter before it, so OAuth's `OAuth` never does. Last in the file, after `deref`, so no earlier entry's finding moves.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "authn",
                    "expansions": ["authentication"],
                    "reason": "Security writing's short form for authentication alone, so its one expansion is right wherever it appears and the Go engine offers it as a rename. The census found none; it is here so a name moving off `auth` cannot land on it. It follows `auth`, though no name can match both, since each needs a word boundary after it: `Authn` never reads as `Auth`, nor `Auth` as `Authn`.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "authz",
                    "expansions": ["authorization"],
                    "reason": "Security writing's short form for authorization alone, as `authn` is for authentication, with the same rename, the same boundaries and the same census.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "impl",
                    "advice": "Name it for what it is, without \"Impl\". Where its interface carries the \"Interface\" suffix, the class that implements it takes the plain name: \"OrmDatabase\" implements \"OrmDatabaseInterface\".",
                    "reason": "Short for implementation, though no rename to that word would help: `OrmDatabaseImplementation` is as wrong as `OrmDatabaseImpl`, since we name an interface with the `Interface` suffix so the class can own the plain name. So it has no `expansions`, every form gives advice and names no spelling, and the Go engine renames nothing. A class name ending in the whole word `Implementation` is nexus/consistency-require-type-suffix's to refuse, and a file name nexus/consistency-require-pascal-case-file-name's, since the word is no abbreviation. Each form needs a word boundary after it, so `Implementation`, `Implement`, `Implicit`, `Implies` and `simple` never read as it. A census of six repositories found it only in Base's ORM classes (#ftpcgxt). Last in the file, after `authz`, so no earlier entry's finding moves.",
                    "whole": { "style": "advice" },
                    "prefix": { "phase": "late", "style": "advice" },
                    "segment": { "style": "advice" }
                },
                {
                    "abbreviation": "sync",
                    "expansions": ["synchronize", "synchronous", "synchronization"],
                    "reason": "Names are spelled out (#h8xahnf), as `async` became asynchronous on #tqzf8gn, and `sync` stands in for a verb, an adjective or a noun, so every message names all three and asks for the one it means, and the Go engine renames nothing. Each form needs a word boundary after it, so `synchronize`, `Synchronous` and `isSynchronized` never read as it, and a segment needs a lowercase letter, a digit or no letter before it, so `async` and `Async` never do. Names the project does not declare keep their spelling through the allowances every word has: a library's `readFileSync` called or declared by a contract, an External type's keys, and Go's standard `sync` package, which is imported rather than named here. Last in the file, after `impl`, so no earlier entry's finding moves.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "min",
                    "expansions": ["minimum", "minutes"],
                    "reason": "Its segment form (#p8vappq) judges `Min` between two words, as `getMinAgeInMilliseconds` holds it, which the whole name, the prefix and the suffix never reached. It needs a word boundary after it, so `Minute`, `Minimum`, `Mint` and `Admin` never read as it. It sits after `sync`, with `max`, so a name holding an earlier segment word as well, `MinLen`, still reports that word. It means a minimum or minutes (#km58hdb): Go's own `hour, min, sec := t.Clock()` reads minutes, as `cookMin` and `etaMin` do.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "max",
                    "expansions": ["maximum"],
                    "reason": "Its segment form (#p8vappq) judges `Max` between two words, as `getMaxAgeInMilliseconds` holds it, which the whole name, the prefix and the suffix never reached. It needs a word boundary after it, so `Maximum` and `Maxwell` never read as it. A library's spelling, a cookie's `maxAge` or `Math.max`, keeps it through the allowances every word has. It sits after `min`, so a name holding an earlier segment word as well, `MaxLen`, still reports that word.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "info",
                    "expansions": ["information"],
                    "reason": "We spell the word out, as nexus's log does in `Log.information` (#p8vappq), so every form names the one expansion and the Go engine offers it as a rename: the whole name, a late prefix, a suffix as in `getPeriodInfo`, and a segment. Each needs a word boundary after it, so `information`, `Informal` and `Infos` never read as it. A library's spelling, `console.info` called or a type such as Go's os.FileInfo named, keeps it through the allowances every word has. Last in the file, after `max`, so no earlier entry's finding moves.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "admins",
                    "expansions": ["administrators"],
                    "reason": "The plural of `admin`, an entry of its own as `props` is of `prop`, since every form needs a word boundary after the word and so `Admins` never reads as `Admin`. It has the same forms and the same allowances, and precedes `admin` as `vars` precedes `var`, so a name holding both words reports the longer one.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "admin",
                    "expansions": ["administrator"],
                    "reason": "We spell the word out (#1jsseat), as `info` became information on #p8vappq, so every form names the one expansion and the Go engine offers it as a rename: the whole name, a late prefix as in `adminUser`, a suffix as in `isAdmin` and `requireAdmin`, and a segment as in `getAdminUser` and `userAdminPanel`. Each needs a word boundary after it, so `administrator`, `Administration` and `administered` never read as it, and `Admins` is the plural's entry. A third party's spelling keeps it through the allowances every word has, never a word allowance: an export of `firebase-admin` called, or an `admin` key in another service's External interface, and a package specifier is a string, never judged. With `admins`, last in the file, after `info`, so no earlier entry's finding moves.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "gte",
                    "expansions": ["greaterThanOrEqual"],
                    "reason": "A query builder's comparison, spelled out as `gt` and `lt` are (#szg7j0g), with the same forms and the same allowances. Every form needs a word boundary after the word, so `Gte` never reads as `Gt` and the order between them decides only a name holding both whole words: `gte` precedes `gt`, as `admins` precedes `admin`, so `whereGtOrGteValue` reports the longer one. Its sibling `lte` is no entry, for the reason `lt`'s gives.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "gt",
                    "expansions": ["greaterThan"],
                    "reason": "We spell the comparison words out (#szg7j0g), as `admin` became administrator on #1jsseat, so every form names the one expansion and the Go engine offers it as a rename: the whole name, a late prefix as in `gtValue`, a suffix as in `isGt`, and a segment as in `GtCondition` and `whereGtValue`. Each needs a word boundary after it, and a segment a lowercase letter, a digit or no letter before it, so `Gtin`, `gtag`, `length` and `GTE` never read as it. A dependency's spelling keeps it through the allowances every word has, never a word allowance: drizzle-orm's `gt`, `gte` and `lt` imported and called, since an import specifier names the dependency's export and a call declares nothing. With `gte` and `lt`, last in the file, after `admin`, so no earlier entry's finding moves.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "lt",
                    "expansions": ["lessThan"],
                    "reason": "Spelled out with `gt` (#szg7j0g), with the same forms, the same boundaries and the same allowances, so `alternate`, `filter`, `Result`, `ltrDirection` and `CompanyLtd` never read as it. Its sibling `lte` is no entry: `Lte` is also the cellular initialism, Long-Term Evolution, which a name may mean, so a stray `lte` comparison is left for review to catch. Every form needs a word boundary after `lt`, so `lte` never reads as it either. The census found it meaning less than in Nexus's conditions, and three things no comparison means, which keep their meaning rather than take the rename: Lithuanian's language code and HTML's `lt` and `gt` entity names, each a key of a lookup table and its owner's to keep, and go/ir's Lengauer-Tarjan search, which cohere's copy spells `lengauerTarjan` in full. Each is rare beside the comparison, so the one expansion stands.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "certs",
                    "expansions": ["certificates"],
                    "reason": "The plural of `cert`, an entry of its own as `admins` is of `admin`, since every form needs a word boundary after the word and so `Certs` never reads as `Cert`. It has the same forms and the same allowances, and precedes `cert` as `admins` precedes `admin`, so a name holding both words reports the longer one.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "cert",
                    "expansions": ["certificate"],
                    "reason": "We spell the word out (#k1ngcz8), as `admin` became administrator on #1jsseat, so every form names the one expansion and the Go engine offers it as a rename: the whole name, a late prefix as in `certPem`, a suffix as in `serverCert`, and a segment as in `readCertFile`. Each needs a word boundary after it, so `certificate`, `certain`, `Certify` and `certbot` never read as it, and a suffix or a segment needs the capital, so `concert` and `ascertain` never do. Another system's spelling keeps it through the allowances every word has, never a word allowance: the `cert` key of Node's TLS options, typed by the library's member, a command's `-cert-file` flag, which is text inside a string, and a member of an External type. A shorthand `{ cert }` handed to those options writes the key from a binding the project declared, and that binding is judged where it is declared; the key Node reads stays, so it becomes `{ cert: certificate }`. With `certs`, last in the file, after `lt`, so no earlier entry's finding moves.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "temps",
                    "expansions": ["temporaries", "temperatures"],
                    "reason": "The plural of `temp`, an entry of its own as `certs` is of `cert`, since every form needs a word boundary after the word and so `Temps` never reads as `Temp`. It names both plurals for the reason `temp` names both words, with the same forms and the same allowances, and precedes `temp` as `certs` precedes `cert`, so a name holding both words reports the longer one.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "temp",
                    "expansions": ["temporary", "temperature"],
                    "reason": "Refused as `tmp` is (#zv6sc9v), with two meanings, since we say temporary and temperature both, a temporary file beside a model's `responseTemperature`, so every message names both and the Go engine renames neither: the whole name, a late prefix as in `tempPath`, a suffix as in `cpuTemp`, and a segment as in `writeTempFile`. Each needs a word boundary after it, so `template`, `tempo`, `temperature`, `temporary` and `Temporal` never read as it, and a suffix or a segment needs the capital, so `attempt` and `contempt` never do. Another system's spelling keeps it through the allowances every word has, never a word allowance: a weather library's `temp` key, typed by the library's member, Go's `os.TempDir` and `os.CreateTemp`, which are called rather than declared, an environment variable's `TEMP`, which is text inside a string, and a member of an External type. With `temps`, last in the file, after `cert`, so no earlier entry's finding moves.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "ints",
                    "advice": "Use \"Integers\" for integers, or a name saying it means interrupts.",
                    "reason": "The plural of `int`, an entry of its own as `certs` is of `cert`, since every form needs a word boundary after the word and so `Ints` never reads as `Int`. It has the same forms, the same advice and the same allowances, and precedes `int` as `certs` precedes `cert`, so a name holding both words reports the longer one.",
                    "whole": { "style": "advice" },
                    "prefix": { "phase": "late", "style": "advice" },
                    "suffix": { "advice": "Use \"Integers\" for integers, or a name saying it means interrupts." },
                    "segment": { "style": "advice" }
                },
                {
                    "abbreviation": "int",
                    "advice": "Use \"Integer\" for an integer, or a name saying it means an interrupt.",
                    "reason": "A name that is our spelling and not the platform's does not abbreviate (#hgf0d5c). In our names `int` almost always means integer, and sometimes an interrupt, as adamic's signal tests say `SignalInt` for SIGINT, so every form gives advice naming integer and asks for a name saying it means an interrupt otherwise, and the Go engine renames nothing: the whole name, a late prefix as in `intValue`, a suffix as in `maxInt`, and a segment as in `readIntList`. Each needs a word boundary after it, so `interval`, `internal`, `integer`, `interface`, `intent` and `Intl` never read as it, and a suffix or a segment needs the capital, so `hint`, `print` and `point` never do. A digit closes the word as it does for every entry, so `readInt16` and `isInt64` are judged. The platform's spellings keep it two ways. A name the platform declares is never one a file declares: TypeScript's `parseInt` and `BigInt` called, Go's `int` through `uint64`, `strconv.ParseInt` and `math.MaxInt`, Swift's `Int`, and a member a library's or an External type declares. And a name of ours that quotes one of the platform's whole names, `bytesToBigInt` or Go's `toInt32` for ECMAScript's ToInt32, holds it as an allowed segment, read at a name's end too. A bare `Int` beside it is ours. With `ints`, last in the file, after `temp`, so no earlier entry's finding moves.",
                    "whole": { "style": "advice" },
                    "prefix": { "phase": "late", "style": "advice" },
                    "suffix": { "advice": "Use \"Integer\" for an integer, or a name saying it means an interrupt." },
                    "segment": { "style": "advice" }
                },
                {
                    "abbreviation": "sig",
                    "expansions": ["signature", "signal", "significant"],
                    "reason": "Kirk's, on #fkcn31w, after `S3SigV4SignArgsInterface`. It has three common meanings, a request's signature, a process's signal as in `SigTerm`, and a number's significant digits as in `toSigFigs`, so every message names all three and the Go engine renames none. Every form needs a word boundary after it, so `sign`, `signal`, `Signature` and `design` never read as it.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "ext",
                    "expansions": ["extension", "external", "extended"],
                    "reason": "A file's extension nearly every time a count found it (#fkcn31w), but an outside system's id is an `extId`, and a certificate's `ExtKeyUsage` is its extended key usage, so every message names all three and the Go engine renames none. Every form needs a word boundary after it, so `extra`, `external`, `Extension`, `text`, `context` and `next` never read as it.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "avg",
                    "expansions": ["average"],
                    "reason": "Every form names the one expansion, and the Go engine offers it as a rename (#fkcn31w).",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "btn",
                    "expansions": ["button"],
                    "reason": "Every form names the one expansion, and the Go engine offers it as a rename (#fkcn31w).",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                }
            ],
            "allowedNames": [{ "name": "URLSearchParams", "reason": "A Web API, and not ours to rename." }],
            "allowedSegments": [
                {
                    "segment": "InnoDb",
                    "reason": "MySQL's storage engine, a proper noun. The `Db` in it stands in for nothing, and `InnoDatabase` names a thing that does not exist. Matched as a segment because it appears inside longer names like `InnoDbMaximumIndexKeyBytes`."
                },
                {
                    "segment": "innoDb",
                    "reason": "`InnoDb` spelled as a name's first word, `innoDbLimit` (#km58hdb)."
                },
                {
                    "segment": "MongoDb",
                    "reason": "The product MongoDB, a proper noun as `InnoDb` is (#km58hdb). `LevelDb` and `DocumentDb` are no entries: the first is a level in decibels too, and the second any database of documents, so both are asked about."
                },
                {
                    "segment": "mongoDb",
                    "reason": "`MongoDb` spelled as a name's first word (#km58hdb)."
                },
                {
                    "segment": "DynamoDb",
                    "reason": "The product DynamoDB, a proper noun as `InnoDb` is (#km58hdb)."
                },
                {
                    "segment": "dynamoDb",
                    "reason": "`DynamoDb` spelled as a name's first word (#km58hdb)."
                },
                {
                    "segment": "RocksDb",
                    "reason": "The product RocksDB, a proper noun as `InnoDb` is (#km58hdb)."
                },
                {
                    "segment": "rocksDb",
                    "reason": "`RocksDb` spelled as a name's first word (#km58hdb)."
                },
                {
                    "segment": "MariaDb",
                    "reason": "The product MariaDB, a proper noun as `InnoDb` is (#km58hdb)."
                },
                {
                    "segment": "mariaDb",
                    "reason": "`MariaDb` spelled as a name's first word (#km58hdb)."
                },
                {
                    "segment": "CouchDb",
                    "reason": "The product CouchDB, a proper noun as `InnoDb` is (#km58hdb)."
                },
                {
                    "segment": "couchDb",
                    "reason": "`CouchDb` spelled as a name's first word (#km58hdb)."
                },
                {
                    "segment": "DuckDb",
                    "reason": "The product DuckDB, a proper noun as `InnoDb` is (#km58hdb)."
                },
                {
                    "segment": "duckDb",
                    "reason": "`DuckDb` spelled as a name's first word (#km58hdb)."
                },
                {
                    "segment": "IndexedDb",
                    "reason": "The browser's IndexedDB, a proper noun as `InnoDb` is (#km58hdb)."
                },
                {
                    "segment": "indexedDb",
                    "reason": "`IndexedDb` spelled as a name's first word (#km58hdb)."
                },
                {
                    "segment": "oAuth",
                    "reason": "OAuth, the protocol, spelled as a name's first word: `oAuthHeader`, and `OAuth1a.ts`, whose words a file name rule reads as `oAuthA`. Its `Auth` is the protocol's own name, short for neither authentication nor authorization. Inside a name it is spelled `OAuth` and needs no entry, since the segment form reads `Auth` only after a lowercase letter, a digit or no letter, never after the capital `O`. It holds only where a name's first word does, so `noAuth` is still judged."
                },
                {
                    "segment": "BigInt",
                    "reason": "JavaScript's arbitrary-precision integer type, a platform's whole name: a name of ours that quotes it, `bytesToBigInt` or `describedBigInt`, means that type, and `BigInteger` names none (#hgf0d5c). It holds wherever its letters stand, so `BigInt64Array` holds it too."
                },
                {
                    "segment": "bigInt",
                    "reason": "`BigInt` spelled as a name's first word, `bigIntToBytes` (#hgf0d5c)."
                },
                {
                    "segment": "Int8Array",
                    "reason": "JavaScript's typed array of signed bytes, the platform's whole name (#hgf0d5c)."
                },
                {
                    "segment": "Int16Array",
                    "reason": "JavaScript's typed array of signed 16-bit integers, the platform's whole name (#hgf0d5c)."
                },
                {
                    "segment": "Int32Array",
                    "reason": "JavaScript's typed array of signed 32-bit integers, the platform's whole name, which adamic's compiler names as it emits it (#hgf0d5c)."
                },
                {
                    "segment": "ParseInt",
                    "reason": "JavaScript's `parseInt` and Go's `strconv.ParseInt` inside a name, `isAParseIntCallee`, the platform's whole name (#hgf0d5c)."
                },
                {
                    "segment": "parseInt",
                    "reason": "`parseInt` spelled as a name's first word, as the global is, `parseIntPrefix` (#hgf0d5c)."
                },
                {
                    "segment": "ToInt32",
                    "reason": "ECMAScript's abstract operation ToInt32, the specification's whole name, inside a name (#hgf0d5c)."
                },
                {
                    "segment": "toInt32",
                    "reason": "`ToInt32` spelled as a name's first word, as adamic's runtime writes the operation (#hgf0d5c)."
                }
            ]
        }

        """##
}
