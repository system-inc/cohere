Mutant evidence for TestPostfixValueLowers (adamic/cohere/estree/gaps_test.go, in adamic at 7cd9a8fbe7), which replaces TestPostfixValueGap now that the gap is closed (#f3n0gyp).

Mutant: updateValue (internal/lower/lowering_postfix_value.go) returns its first NotYet unconditionally, the postfix value stopping again.
Command, in adamic at 7cd9a8fbe7: go test -count=1 -v -run '^TestPostfixValueLowers$' ./adamic/cohere/estree
Expected with the mutant: red, "the postfix value gap opened again". Restored, it passes. The run is named in the commit.
