Mutant evidence for Gap7PostfixProperty.ts's recorded stop in gaps_test.go's representationProbes (#f3n0gyp).

What moved: the postfix value of a numeric local lowers since #f3n0gyp (internal/lower/lowering_postfix_value.go's updateValue). A property target like `counter.value++` keeps its stop, now in updateValue's words, "a postfix update value whose target is not a plain name", where it said "a PostfixUnaryExpression". The gap stays open; only its words moved.

Mutant: updateValue's plain-name check is dropped, so the property target reaches the local path.
Command, in adamic at 7cd9a8fbe7: go test -count=1 -v -run '^TestParserRepresentationProbes$' ./adamic/cohere/markdown-blocks
Expected with the mutant: red on Gap7PostfixProperty.ts, "NotYet gap changed". Restored, it passes. The run is named in the commit.
