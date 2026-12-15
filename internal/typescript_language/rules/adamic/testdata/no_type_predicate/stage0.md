# Stage 0's verdicts on adamic/no-type-predicate's fixtures

Each program in this directory, copied byte for byte to `<name>.a`, as adamic's stage 0 judged it: its
go/tests/probe/run.sh, run on a build machine at a probe commit of adamic main. A `stops:` cell is a compile-time
refusal, cut at 120 characters; `agrees` is stage 0 compiling the program and its output matching Node's.
TestNoTypePredicateAgreesWithStageZero holds every row against the rule's verdict, both ways. The rows come from three
runs, each with its own header and table, the second adding the cell verifier's own programs and the third the
programs about who makes a claim. All were made at the TypeScript commit their headers name, so when cohere's pin
moves, every probe runs again at the new checker.

- adamic: 90001153d640aed72a71fbfd4d265a0e7648f4b6
- probe commit: fa0641a4834abaf5691906653c2a37db00b9deeb
- job: J-5bjc191
- TypeScript: 4c947079567871c49398ee901979f411e59f1ab6
- run: on v24.19.0 and clang version 20.1.8 (https://github.com/llvm/llvm-project 87f0227cb60147a26a1eeb4fb06e3b505e9c7261)

| probe | Node | build | JavaScript | native |
|---|---|---|---|---|
| assert-condition-helper.a | checked (exit 0) | head | stops: adamic: probe/assert-condition-helper.a:7:5: Adamic 0.1 refuses a type predicate whose return is not proven (branch is n | stops: adamic: probe/assert-condition-helper.a:7:5: Adamic 0.1 refuses a type predicate whose return is not proven (branch is n |
| assert-condition-proven.a | checked (exit 0) | head | agrees | agrees |
| assert-condition-runtime-switch.a | false (exit 0) | head | stops: adamic: probe/assert-condition-runtime-switch.a:3:5: Adamic 0.1 refuses a type predicate whose return is not proven (bra | stops: adamic: probe/assert-condition-runtime-switch.a:3:5: Adamic 0.1 refuses a type predicate whose return is not proven (bra |
| assertion-narrower-narrowing.a | 1 (exit 0) | head | stops: adamic: probe/assertion-narrower-narrowing.a:2:64: Adamic 0.1 refuses a type predicate whose return is not proven (norma | stops: adamic: probe/assertion-narrower-narrowing.a:2:64: Adamic 0.1 refuses a type predicate whose return is not proven (norma |
| body-alias-mutation.a | true (exit 0) | head | stops: adamic: probe/body-alias-mutation.a:3:117: Adamic 0.1 refuses a type predicate whose return is not proven (return expres | stops: adamic: probe/body-alias-mutation.a:3:117: Adamic 0.1 refuses a type predicate whose return is not proven (return expres |
| body-condition-assertion.a | present (exit 0) | head | agrees | agrees |
| body-condition-mutation.a | asserted (exit 0) | head | stops: adamic: probe/body-condition-mutation.a:2:39: Adamic 0.1 refuses a type predicate whose return is not proven (asserts co | stops: adamic: probe/body-condition-mutation.a:2:39: Adamic 0.1 refuses a type predicate whose return is not proven (asserts co |
| body-default-changes-input.a | true (exit 0) | head | stops: adamic: probe/body-default-changes-input.a:1:34: Adamic 0.1 refuses a type predicate whose return is not proven (the pre | stops: adamic: probe/body-default-changes-input.a:1:34: Adamic 0.1 refuses a type predicate whose return is not proven (the pre |
| body-diagnostic-work-on-failure.a | present (exit 0) | head | agrees | agrees |
| body-empty-assertion.a | asserted (exit 0) | head | stops: adamic: probe/body-empty-assertion.a:1:49: Adamic 0.1 refuses a type predicate whose return is not proven (normal return | stops: adamic: probe/body-empty-assertion.a:1:49: Adamic 0.1 refuses a type predicate whose return is not proven (normal return |
| body-empty-condition-assertion.a | asserted (exit 0) | head | stops: adamic: probe/body-empty-condition-assertion.a:1:39: Adamic 0.1 refuses a type predicate whose return is not proven (ass | stops: adamic: probe/body-empty-condition-assertion.a:1:39: Adamic 0.1 refuses a type predicate whose return is not proven (ass |
| body-false-branch-lies.a | false (exit 0) | head | stops: adamic: probe/body-false-branch-lies.a:1:43: Adamic 0.1 refuses a type predicate whose return is not proven (return expr | stops: adamic: probe/body-false-branch-lies.a:1:43: Adamic 0.1 refuses a type predicate whose return is not proven (return expr |
| body-helper.a | true false (exit 0) | head | agrees | agrees |
| body-mutation.a | true (exit 0) | head | stops: adamic: probe/body-mutation.a:3:96: Adamic 0.1 refuses a type predicate whose return is not proven (return expression is | stops: adamic: probe/body-mutation.a:3:96: Adamic 0.1 refuses a type predicate whose return is not proven (return expression is |
| body-recursive.a | defined (exit 0) | head | stops: adamic: probe/body-recursive.a:1:43: Adamic 0.1 refuses a type predicate whose return is not proven (return expression i | stops: adamic: probe/body-recursive.a:1:43: Adamic 0.1 refuses a type predicate whose return is not proven (return expression i |
| body-returning-fail.a | asserted (exit 0) | head | stops: adamic: probe/body-returning-fail.a:2:57: Adamic 0.1 refuses a type predicate whose return is not proven (asserts cond n | stops: adamic: probe/body-returning-fail.a:2:57: Adamic 0.1 refuses a type predicate whose return is not proven (asserts cond n |
| body-true-branch-lies.a | true (exit 0) | head | stops: adamic: probe/body-true-branch-lies.a:1:43: Adamic 0.1 refuses a type predicate whose return is not proven (true return  | stops: adamic: probe/body-true-branch-lies.a:1:43: Adamic 0.1 refuses a type predicate whose return is not proven (true return  |
| body-typeof.a | true false (exit 0) | head | agrees | agrees |
| discriminant-arrow.a | true false (exit 0) | head | agrees | agrees |
| discriminant-assertion.a | Tom (exit 0) | head | agrees | agrees |
| enum-tag.a | true (exit 0) | head | agrees | agrees |
| instanceof-class.a | true false (exit 0) | head | agrees | agrees |
| never-call-same-file.a | TEXT (exit 0) | head | agrees | agrees |
| predicate-parameter-reassigned.a |  (exit 70) | head | stops: adamic: probe/predicate-parameter-reassigned.a:3:5: Adamic 0.1 refuses a type predicate whose return is not proven (the  | stops: adamic: probe/predicate-parameter-reassigned.a:3:5: Adamic 0.1 refuses a type predicate whose return is not proven (the  |
| proven-arrow.a | true false (exit 0) | head | agrees | agrees |
| proven-assert-condition.a | asserted (exit 0) | head | agrees | agrees |
| proven-assertion-return-first.a | 2 (exit 0) | head | agrees | agrees |
| proven-assertion-throw.a | 2 (exit 0) | head | agrees | agrees |
| proven-either-literal.a | true false (exit 0) | head | agrees | agrees |
| proven-literal-left.a | true false (exit 0) | head | agrees | agrees |
| proven-literal-then-return.a | true false (exit 0) | head | agrees | agrees |
| proven-not-undefined.a | true false (exit 0) | head | agrees | agrees |
| proven-typeof-early-false.a | true false (exit 0) | head | agrees | agrees |
| proven-typeof.a | true false (exit 0) | head | agrees | agrees |
| refused-aliased-discriminant-call.a | true (exit 0) | head | stops: adamic: probe/refused-aliased-discriminant-call.a:4:67: Adamic 0.1 refuses a type predicate whose return is not proven ( | stops: adamic: probe/refused-aliased-discriminant-call.a:4:67: Adamic 0.1 refuses a type predicate whose return is not proven ( |
| refused-aliased-discriminant-getter.a | true (exit 0) | head | stops: adamic: probe/refused-aliased-discriminant-getter.a:4:86: Adamic 0.1 refuses a type predicate whose return is not proven | stops: adamic: probe/refused-aliased-discriminant-getter.a:4:86: Adamic 0.1 refuses a type predicate whose return is not proven |
| refused-aliased-discriminant-write.a | true (exit 0) | head | stops: adamic: probe/refused-aliased-discriminant-write.a:5:45: Adamic 0.1 refuses a type predicate whose return is not proven  | stops: adamic: probe/refused-aliased-discriminant-write.a:5:45: Adamic 0.1 refuses a type predicate whose return is not proven  |
| refused-assert-cond-empty.a | asserted (exit 0) | head | stops: adamic: probe/refused-assert-cond-empty.a:1:55: Adamic 0.1 refuses a type predicate whose return is not proven (normal r | stops: adamic: probe/refused-assert-cond-empty.a:1:55: Adamic 0.1 refuses a type predicate whose return is not proven (normal r |
| refused-assert-cond-false.a | asserted (exit 0) | head | stops: adamic: probe/refused-assert-cond-false.a:1:55: Adamic 0.1 refuses a type predicate whose return is not proven (normal r | stops: adamic: probe/refused-assert-cond-false.a:1:55: Adamic 0.1 refuses a type predicate whose return is not proven (normal r |
| refused-assert-cond-nonboolean.a | asserted (exit 0) | head | stops: adamic: probe/refused-assert-cond-nonboolean.a:1:41: Adamic 0.1 refuses a type predicate whose return is not proven (ass | stops: adamic: probe/refused-assert-cond-nonboolean.a:1:41: Adamic 0.1 refuses a type predicate whose return is not proven (ass |
| refused-assertion-call-invalidation.a | asserted (exit 0) | head | stops: adamic: probe/refused-assertion-call-invalidation.a:4:44: Adamic 0.1 refuses a type predicate whose return is not proven | stops: adamic: probe/refused-assertion-call-invalidation.a:4:44: Adamic 0.1 refuses a type predicate whose return is not proven |
| refused-assertion-early-return.a | asserted (exit 0) | head | stops: adamic: probe/refused-assertion-early-return.a:1:66: Adamic 0.1 refuses a type predicate whose return is not proven (nor | stops: adamic: probe/refused-assertion-early-return.a:1:66: Adamic 0.1 refuses a type predicate whose return is not proven (nor |
| refused-assertion-empty.a | asserted (exit 0) | head | stops: adamic: probe/refused-assertion-empty.a:1:64: Adamic 0.1 refuses a type predicate whose return is not proven (normal ret | stops: adamic: probe/refused-assertion-empty.a:1:64: Adamic 0.1 refuses a type predicate whose return is not proven (normal ret |
| refused-assertion-wrong-branch.a | asserted (exit 0) | head | stops: adamic: probe/refused-assertion-wrong-branch.a:1:64: Adamic 0.1 refuses a type predicate whose return is not proven (nor | stops: adamic: probe/refused-assertion-wrong-branch.a:1:64: Adamic 0.1 refuses a type predicate whose return is not proven (nor |
| refused-bodyless-signature.a | declared (exit 0) | head | stops: adamic: probe/refused-bodyless-signature.a:1:38: Adamic 0.1 refuses a type predicate whose return is not proven (there i | stops: adamic: probe/refused-bodyless-signature.a:1:38: Adamic 0.1 refuses a type predicate whose return is not proven (there i |
| refused-captured-write.a | true (exit 0) | head | stops: adamic: probe/refused-captured-write.a:2:34: Adamic 0.1 refuses a type predicate whose return is not proven (the predica | stops: adamic: probe/refused-captured-write.a:2:34: Adamic 0.1 refuses a type predicate whose return is not proven (the predica |
| refused-default-argument.a | false (exit 0) | head | stops: adamic: probe/refused-default-argument.a:1:44: Adamic 0.1 refuses a type predicate whose return is not proven (the predi | stops: adamic: probe/refused-default-argument.a:1:44: Adamic 0.1 refuses a type predicate whose return is not proven (the predi |
| refused-different-variable.a | true (exit 0) | head | stops: adamic: probe/refused-different-variable.a:1:78: Adamic 0.1 refuses a type predicate whose return is not proven (return  | stops: adamic: probe/refused-different-variable.a:1:78: Adamic 0.1 refuses a type predicate whose return is not proven (return  |
| refused-false-branch-lie.a | false (exit 0) | head | stops: adamic: probe/refused-false-branch-lie.a:1:83: Adamic 0.1 refuses a type predicate whose return is not proven (false ret | stops: adamic: probe/refused-false-branch-lie.a:1:83: Adamic 0.1 refuses a type predicate whose return is not proven (false ret |
| refused-modified-parameter.a | true (exit 0) | head | stops: adamic: probe/refused-modified-parameter.a:1:54: Adamic 0.1 refuses a type predicate whose return is not proven (the pre | stops: adamic: probe/refused-modified-parameter.a:1:54: Adamic 0.1 refuses a type predicate whose return is not proven (the pre |
| refused-narrower-narrowing.a | false (exit 0) | head | stops: adamic: probe/refused-narrower-narrowing.a:1:54: Adamic 0.1 refuses a type predicate whose return is not proven (false r | stops: adamic: probe/refused-narrower-narrowing.a:1:54: Adamic 0.1 refuses a type predicate whose return is not proven (false r |
| refused-nominal-assertion-mismatch.a | asserted (exit 0) | head | stops: adamic: probe/refused-nominal-assertion-mismatch.a:3:44: Adamic 0.1 refuses a type predicate whose return is not proven  | stops: adamic: probe/refused-nominal-assertion-mismatch.a:3:44: Adamic 0.1 refuses a type predicate whose return is not proven  |
| refused-nominal-guard-mismatch.a | true (exit 0) | head | stops: adamic: probe/refused-nominal-guard-mismatch.a:3:56: Adamic 0.1 refuses a type predicate whose return is not proven (tru | stops: adamic: probe/refused-nominal-guard-mismatch.a:3:56: Adamic 0.1 refuses a type predicate whose return is not proven (tru |
| refused-opaque-call.a | true (exit 0) | head | stops: adamic: probe/refused-opaque-call.a:2:54: Adamic 0.1 refuses a type predicate whose return is not proven (return express | stops: adamic: probe/refused-opaque-call.a:2:54: Adamic 0.1 refuses a type predicate whose return is not proven (return express |
| refused-partial-true-set.a | true (exit 0) | head | stops: adamic: probe/refused-partial-true-set.a:1:69: Adamic 0.1 refuses a type predicate whose return is not proven (the body' | stops: adamic: probe/refused-partial-true-set.a:1:69: Adamic 0.1 refuses a type predicate whose return is not proven (the body' |
| refused-positive-number.a | false (exit 0) | head | stops: adamic: probe/refused-positive-number.a:1:54: Adamic 0.1 refuses a type predicate whose return is not proven (return exp | stops: adamic: probe/refused-positive-number.a:1:54: Adamic 0.1 refuses a type predicate whose return is not proven (return exp |
| refused-unconditional-true.a | true (exit 0) | head | stops: adamic: probe/refused-unconditional-true.a:1:54: Adamic 0.1 refuses a type predicate whose return is not proven (true re | stops: adamic: probe/refused-unconditional-true.a:1:54: Adamic 0.1 refuses a type predicate whose return is not proven (true re |
| refused-unknown-control-flow.a | true (exit 0) | head | stops: adamic: probe/refused-unknown-control-flow.a:1:54: Adamic 0.1 refuses a type predicate whose return is not proven (retur | stops: adamic: probe/refused-unknown-control-flow.a:1:54: Adamic 0.1 refuses a type predicate whose return is not proven (retur |
| refused-wider-narrowing.a | true (exit 0) | head | stops: adamic: probe/refused-wider-narrowing.a:1:46: Adamic 0.1 refuses a type predicate whose return is not proven (true retur | stops: adamic: probe/refused-wider-narrowing.a:1:46: Adamic 0.1 refuses a type predicate whose return is not proven (true retur |
| w1-default-writes-parameter.a |  (exit 70) | head | agrees | agrees |
| w2-tagged-template.a | true (exit 0) | head | stops: adamic: probe/w2-tagged-template.a:5:15: stage 0 can't lower a value of type TemplateStringsArray, an array type with it | stops: adamic: probe/w2-tagged-template.a:5:15: stage 0 can't lower a value of type TemplateStringsArray, an array type with it |
| w3-has-instance.a |  (exit 70) | head | stops: adamic: probe/w3-has-instance.a:3:5: stage 0 can't lower a static member without an identifier name yet | stops: adamic: probe/w3-has-instance.a:3:5: stage 0 can't lower a static member without an identifier name yet |
| w4-arguments.a | true false (exit 0) | head | agrees | agrees |
| w4-eval.a |  (exit 70) | head | stops: adamic: probe/w4-eval.a:3:5: Adamic 0.1 refuses reading the global eval: a native binary has no compiler at runtime; par | stops: adamic: probe/w4-eval.a:3:5: Adamic 0.1 refuses reading the global eval: a native binary has no compiler at runtime; par |

## The cell verifier's programs

- adamic: 9be94d427d5fadb5db639774002b172a7984e67b
- probe commit: 362f3e01d9085421f5ccd9e4800907e32eab8188
- job: J-yzhwcs1
- TypeScript: 4c947079567871c49398ee901979f411e59f1ab6
- run: on v24.19.0 and clang version 20.1.8 (https://github.com/llvm/llvm-project 87f0227cb60147a26a1eeb4fb06e3b505e9c7261)

| probe | Node | build | JavaScript | native |
|---|---|---|---|---|
| condition-assertion-local.a | text (exit 0) | head | agrees | agrees |
| helper-assertion.a | TEXT (exit 0) | head | agrees | agrees |
| helper-chain.a | true false (exit 0) | head | agrees | agrees |

## Claims in a type position and inferred claims, under Adamic.md#narrowing.claim-without-body

Adamic ruled that a claim with no body, in a function type, an interface's or a type literal's member or an abstract
method, is admitted when every producer of a value of that type is a judged body that proves it. Stage 0 doesn't hold
the closed-world set of producers yet (#4jaf807), so it refuses such a claim where it is written, while the rule is
silent there and judges each producer at its own declaration, inferred claims included. The sixth column says how the
rule's verdict reads beside stage 0's: `stage 0 refuses at the claim, the gate refuses at the producer` where stage 0
stops at the very place a claim in a type position starts and the rule reports only producers that don't prove,
`the gate is narrower` where the fixture's row says why, and `agrees` otherwise. refused-bodyless-signature, in the
first table, reads at the claim too.

- adamic: c34bd30b4642d0e64c9934465ddd18935b1d79cc
- probe commit: 5f59aef7d202fa238c872eb30432703b826cedaa
- job: J-4t7j134
- TypeScript: 4c947079567871c49398ee901979f411e59f1ab6
- run: on v24.19.0 and clang version 20.1.8 (https://github.com/llvm/llvm-project 87f0227cb60147a26a1eeb4fb06e3b505e9c7261)

| probe | Node | build | JavaScript | native | reading |
|---|---|---|---|---|---|
| claim-abstract-override.a | true false (exit 0) | head | stops: adamic: probe/claim-abstract-override.a:4:41: Adamic 0.1 refuses a type predicate whose return is not proven (there is n | stops: adamic: probe/claim-abstract-override.a:4:41: Adamic 0.1 refuses a type predicate whose return is not proven (there is n | stage 0 refuses at the claim, the gate refuses at the producer |
| claim-ambient-guard.a |  (exit 70) | head | stops: adamic: probe/claim-ambient-guard.a:2:45: Adamic 0.1 refuses a type predicate whose return is not proven (there is no bo | stops: adamic: probe/claim-ambient-guard.a:2:45: Adamic 0.1 refuses a type predicate whose return is not proven (there is no bo | stage 0 refuses at the claim, the gate refuses at the producer |
| claim-cast-guard.a | true (exit 0) | head | stops: adamic: probe/claim-cast-guard.a:2:45: Adamic 0.1 refuses a type predicate whose return is not proven (there is no body  | stops: adamic: probe/claim-cast-guard.a:2:45: Adamic 0.1 refuses a type predicate whose return is not proven (there is no body  | stage 0 refuses at the claim, the gate refuses at the producer |
| claim-declared-function.a | declared (exit 0) | head | stops: adamic: probe/claim-declared-function.a:2:1: Adamic 0.1 refuses an ambient function declaration; define the values in a  | stops: adamic: probe/claim-declared-function.a:2:1: Adamic 0.1 refuses an ambient function declaration; define the values in a  | the gate is narrower |
| claim-guard-type-proven.a | A other (exit 0) | head | stops: adamic: probe/claim-guard-type-proven.a:2:45: Adamic 0.1 refuses a type predicate whose return is not proven (there is n | stops: adamic: probe/claim-guard-type-proven.a:2:45: Adamic 0.1 refuses a type predicate whose return is not proven (there is n | stage 0 refuses at the claim, the gate refuses at the producer |
| claim-inferred-arrow-unproven-helper.a | true false (exit 0) | head | stops: adamic: probe/claim-inferred-arrow-unproven-helper.a:3:45: Adamic 0.1 refuses a type predicate whose return is not prove | stops: adamic: probe/claim-inferred-arrow-unproven-helper.a:3:45: Adamic 0.1 refuses a type predicate whose return is not prove | stage 0 refuses at the claim, the gate refuses at the producer |
| claim-interface-proven-implementation.a | true false (exit 0) | head | stops: adamic: probe/claim-interface-proven-implementation.a:3:28: Adamic 0.1 refuses a type predicate whose return is not prov | stops: adamic: probe/claim-interface-proven-implementation.a:3:28: Adamic 0.1 refuses a type predicate whose return is not prov | stage 0 refuses at the claim, the gate refuses at the producer |
| claim-interface-unproven-implementation.a | true false (exit 0) | head | stops: adamic: probe/claim-interface-unproven-implementation.a:4:28: Adamic 0.1 refuses a type predicate whose return is not pr | stops: adamic: probe/claim-interface-unproven-implementation.a:4:28: Adamic 0.1 refuses a type predicate whose return is not pr | stage 0 refuses at the claim, the gate refuses at the producer |
| claim-object-literal-method.a | true false (exit 0) | head | stops: adamic: probe/claim-object-literal-method.a:3:41: Adamic 0.1 refuses a type predicate whose return is not proven (there  | stops: adamic: probe/claim-object-literal-method.a:3:41: Adamic 0.1 refuses a type predicate whose return is not proven (there  | stage 0 refuses at the claim, the gate refuses at the producer |
| claim-overload-signature.a | true false (exit 0) | head | agrees | agrees | the gate is narrower |
| claim-returned-arrow.a | true false (exit 0) | head | stops: adamic: probe/claim-returned-arrow.a:5:49: Adamic 0.1 refuses a type predicate whose return is not proven (there is no b | stops: adamic: probe/claim-returned-arrow.a:5:49: Adamic 0.1 refuses a type predicate whose return is not proven (there is no b | stage 0 refuses at the claim, the gate refuses at the producer |
| claim-this-interface.a | declared (exit 0) | head | stops: adamic: probe/claim-this-interface.a:5:15: Adamic 0.1 refuses a type predicate whose return is not proven (there is no b | stops: adamic: probe/claim-this-interface.a:5:15: Adamic 0.1 refuses a type predicate whose return is not proven (there is no b | agrees |
| inferred-block-body.a | true false (exit 0) | head | agrees | agrees | agrees |
| inferred-filter-proven.a | 1 2 (exit 0) | head | agrees | agrees | agrees |

## Inferred claims, under Adamic.md#narrowing.inferred-predicate-forms and #narrowing.proven-predicates

Adamic ruled that an inferred claim is held to stage 0's proof, widened by five forms that reduce to shapes the proof
already takes (inferred-predicate-forms, owed to stage 0 as #xwkxcwh) and by a call to a predicate that is itself
proven. Stage 0 judges an inferred claim only where it is passed for a predicate parameter, so each program passes its
arrow to `filter`, and stage 0 refuses each form and each forwarder there today. Three more readings name where the gate
goes ahead of it: `stage 0 refuses the inferred claim, the gate proves it under narrowing.inferred-predicate-forms`,
`stage 0 refuses the inferred claim, the gate proves it through a proven callee` and `stage 0 refuses the inferred
claim, the gate proves it under narrowing.builtin-instanceof`, the last for a claim testing `instanceof` a built-in,
where the program's own redefinition of `Symbol.hasInstance` is adamic/no-instanceof-redefinition's to report. A
fourth, `stage 0 gives no verdict on the inferred claim, the gate proves it under narrowing.builtin-predicates`, is
forward-library's, whose arrow calls `Array.isArray` on its parameter and where stage 0 stops on a lowering gap before
it judges the claim. A `(exit 70)` in the Node column is the failing program a real finding shows. forward-library's
row comes from a second run, after its first program met an unrelated lowering gap.

- adamic: 411274998a0ef51f692cb2be67bc40f6859f4438
- probe commits: 07f7dc6fda43814654abd1de2f41c5113d015dd8 (J-ct08zjv), 0c41c3b26c071fbd92c147f0a5fe4f71b69b2332 (J-xe44s8b)
- jobs: J-ct08zjv, J-xe44s8b
- TypeScript: 4c947079567871c49398ee901979f411e59f1ab6
- run: on v24.19.0 and clang version 20.1.8 (https://github.com/llvm/llvm-project 87f0227cb60147a26a1eeb4fb06e3b505e9c7261)

| probe | Node | build | JavaScript | native | reading |
|---|---|---|---|---|---|
| claim-returned-arrow-union-in.a |  (exit 70) | head | stops: adamic: probe/claim-returned-arrow-union-in.a:4:37: Adamic 0.1 refuses a type predicate whose return is not proven (ther | stops: adamic: probe/claim-returned-arrow-union-in.a:4:37: Adamic 0.1 refuses a type predicate whose return is not proven (ther | stage 0 refuses at the claim, the gate refuses at the producer |
| form-a-as-const-member.a | pools/table.json (exit 0) | head | stops: adamic: probe/form-a-as-const-member.a:4:27: Adamic 0.1 refuses an unproven predicate argument for parameter predicate ( | stops: adamic: probe/form-a-as-const-member.a:4:27: Adamic 0.1 refuses an unproven predicate argument for parameter predicate ( | stage 0 refuses the inferred claim, the gate proves it under narrowing.inferred-predicate-forms |
| form-a-const.a | pools/table.json (exit 0) | head | stops: adamic: probe/form-a-const.a:4:27: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argument " | stops: adamic: probe/form-a-const.a:4:27: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argument " | stage 0 refuses the inferred claim, the gate proves it under narrowing.inferred-predicate-forms |
| form-a-let.a | pools/table.json (exit 0) | head | stops: adamic: probe/form-a-let.a:4:27: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argument "(k | stops: adamic: probe/form-a-let.a:4:27: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argument "(k | agrees |
| form-a-mutable-member.a | pools/table.json (exit 0) | head | stops: adamic: probe/form-a-mutable-member.a:4:27: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (a | stops: adamic: probe/form-a-mutable-member.a:4:27: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (a | agrees |
| form-b-const-member.a | Tom (exit 0) | head | stops: adamic: probe/form-b-const-member.a:6:26: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (arg | stops: adamic: probe/form-b-const-member.a:6:26: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (arg | stage 0 refuses the inferred claim, the gate proves it under narrowing.inferred-predicate-forms |
| form-b-let.a | Tom (exit 0) | head | stops: adamic: probe/form-b-let.a:6:26: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argument "(p | stops: adamic: probe/form-b-let.a:6:26: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argument "(p | agrees |
| form-c-optional-chain.a | a (exit 0) | head | stops: adamic: probe/form-c-optional-chain.a:9:31: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (a | stops: adamic: probe/form-c-optional-chain.a:9:31: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (a | stage 0 refuses the inferred claim, the gate proves it under narrowing.inferred-predicate-forms |
| form-c-undefined.a | b a (exit 0) | head | stops: adamic: probe/form-c-undefined.a:9:32: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argume | stops: adamic: probe/form-c-undefined.a:9:32: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argume | agrees |
| form-d-not-boolean.a | a (exit 0) | head | stops: adamic: probe/form-d-not-boolean.a:5:26: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argu | stops: adamic: probe/form-d-not-boolean.a:5:26: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argu | agrees |
| form-d-truthiness.a | a (exit 0) | head | stops: adamic: probe/form-d-truthiness.a:5:28: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argum | stops: adamic: probe/form-d-truthiness.a:5:28: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argum | stage 0 refuses the inferred claim, the gate proves it under narrowing.inferred-predicate-forms |
| form-e-object-in.a | 1 (exit 0) | head | stops: adamic: probe/form-e-object-in.a:3:32: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argume | stops: adamic: probe/form-e-object-in.a:3:32: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argume | stage 0 refuses the inferred claim, the gate proves it under narrowing.inferred-predicate-forms |
| forward-library.a | 1 (exit 0) | head | stops: adamic: probe/forward-library.a:3:15: stage 0 can't lower filter predicate element representation conversion from boxed  | stops: adamic: probe/forward-library.a:3:15: stage 0 can't lower filter predicate element representation conversion from boxed  | stage 0 gives no verdict on the inferred claim, the gate proves it under narrowing.builtin-predicates |
| forward-negated.a | a b (exit 0) | head | stops: adamic: probe/forward-negated.a:6:31: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argumen | stops: adamic: probe/forward-negated.a:6:31: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argumen | stage 0 refuses the inferred claim, the gate proves it through a proven callee |
| forward-proven-inferred.a | a b (exit 0) | head | stops: adamic: probe/forward-proven-inferred.a:6:29: Adamic 0.1 refuses an unproven predicate argument for parameter predicate  | stops: adamic: probe/forward-proven-inferred.a:6:29: Adamic 0.1 refuses an unproven predicate argument for parameter predicate  | stage 0 refuses the inferred claim, the gate proves it through a proven callee |
| forward-proven.a | a b (exit 0) | head | stops: adamic: probe/forward-proven.a:6:29: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argument | stops: adamic: probe/forward-proven.a:6:29: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argument | stage 0 refuses the inferred claim, the gate proves it through a proven callee |
| inferred-every.a |  (exit 70) | head | stops: adamic: probe/inferred-every.a:7:28: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argument | stops: adamic: probe/inferred-every.a:7:28: Adamic 0.1 refuses an unproven predicate argument for parameter predicate (argument | agrees |
| inferred-instanceof-builtin.a |  (exit 70) | head | stops: adamic: probe/inferred-instanceof-builtin.a:4:29: Adamic 0.1 refuses an unproven predicate argument for parameter predic | stops: adamic: probe/inferred-instanceof-builtin.a:4:29: Adamic 0.1 refuses an unproven predicate argument for parameter predic | stage 0 refuses the inferred claim, the gate proves it under narrowing.builtin-instanceof |
| inferred-union-in.a |  (exit 70) | head | stops: adamic: probe/inferred-union-in.a:5:12: Adamic 0.1 refuses in that narrows a union of object types (any object with the  | stops: adamic: probe/inferred-union-in.a:5:12: Adamic 0.1 refuses in that narrows a union of object types (any object with the  | the gate is narrower |
