# Manual memoization parity

## Measured outcome

On a large project the rule reports **no false positives and one defensible finding**. This is the
task's correctness target, not a claim that every possible program is covered or that the warning
count should be forced to zero. ESLint's rule reports nothing there, for the reason below.

These repairs reached it. All comparisons retain diagnostic multiplicity rather than deduplicating
declaration anchors, and each repair was measured separately:

| Commit    | Repair                            |
| --------- | --------------------------------- |
| `0740825` | Primitive property constraints    |
| `44d6bf9` | Imperative handle effects         |
| `04501c3` | Computed read kinds               |
| `6f04852` | Mixed-capture conditional closure |

The last repair covers an additional reference-clean reproduction found during reduction. The
implementations and corpus attribution are documented beside the HIR passes in
PRIMITIVE_PROPERTY_CONSTRAINTS.md, IMPERATIVE_HANDLE_EFFECTS.md, COMPUTED_READ_KINDS.md and
MIXED_CLOSURE_CALLS.md.

## Known-correct divergence: mount-only field seed

The defensible finding is a form field whose `useMemo` reads `field.value` with an empty dependency
array, to seed itself once on mount. Cohere anchors its one ValueUnmemoized finding at the `field`
declaration, above the responsible useMemo. The declaration anchor is an existing reporting-span
limitation, not evidence that the hook answering `field` is itself a memoization error.

The reference's original-source verdict is Suppression: two `react-hooks/exhaustive-deps` disable
comments cause React Compiler to skip the component before preservation validation. That bailout
alone did not adjudicate the cohere finding. The following controlled interventions do:

| Source                                                  | React Compiler 1.0.0        | Cohere     |
| ------------------------------------------------------- | --------------------------- | ---------- |
| Original                                                | Suppression bailout         | 1 finding  |
| Remove only the suppression comments                    | 1 preservation CompileError | 1 finding  |
| Also replace the memo's empty deps with `[field.value]` | CompileSuccess              | 0 findings |

The preservation error names the missing inferred dependency `field.value.value`. No executable
source changes in the first intervention. The reduced missing/correct pair is permanent in
TestPreserveManualMemoizationReportsMissingSeedDependency. It prevents a parity sweep from deleting
a diagnostic merely because ESLint's compiler bailed out.

The source's stated intent is initialization only. If code like it is revised, preserve its
initialization semantics explicitly rather than blindly following a count or widening the dependency
array without considering the intent.

## Evidence boundaries and regression protection

Compiler 1.0.0 ran with validatePreserveExistingMemoizationGuarantees enabled. Independent named and
namespace bad-dependency controls each produced one preservation error; the correctly dependent
control compiled successfully. Two components had earlier Todo bailouts. Copies without their
unsupported try wrappers reached CompileSuccess while cohere at first retained the same diagnostics.
Permanent, reference-checked reproductions isolate the repaired mechanisms without those bailouts.

Each repair has tests demonstrated red against its previous implementation and
nearby controls that retain genuine diagnostics. The full lint suite and build
pass. The preservation corpus retains 28/28 positive goldens and 69/69 clean
fixtures, with zero unsupported clean fixtures. No preservation-validator
exemptions, rule disabling, application suppressions or fixer runs were used to
achieve the result.
