package registry

// eslintMessageIds maps cohere's message id to ESLint's, per core rule, where a port named the same message
// differently. TestCohereAgreesWithEsLintsCoreCorpus reads a finding's id through it, so a row whose finding
// is in ESLint's place under a renamed id agrees, and one under another message's id does not.
//
// It was read off the rules, each finding id a rule reports against the ids ESLint's rule declares, not off
// the rows that failed. Several ports split one of ESLint's messages in two (no-empty-pattern's array and
// object, no-unsafe-finally's four statements), which maps cleanly. The reverse could not, so the two ports
// that folded two of ESLint's ids into one now report ESLint's own and need no entry: no-cond-assign's
// missing and unexpected, and no-import-assign's readonly and readonlyMember (#vnx13nb).
//
// Suggestion ids are not findings and are not compared, so the ports that renamed only a suggestion
// (no-case-declarations, no-iterator, no-nonoctal-decimal-escape, no-unsafe-negation) have no entry.
var eslintMessageIds = map[string]map[string]string{
	"no-async-promise-executor": {"noAsyncPromiseExecutor": "async"},
	"no-caller":                 {"noCaller": "unexpected"},
	"no-class-assign":           {"noClassAssign": "class"},
	"no-const-assign":           {"noConstAssign": "const"},
	"no-constructor-return":     {"noConstructorReturn": "unexpected"},
	"no-control-regex":          {"noControlRegex": "unexpected"},
	"no-debugger":               {"unexpectedDebugger": "unexpected"},
	"no-delete-var":             {"unexpectedDeleteVar": "unexpected"},
	"no-dupe-class-members":     {"noDupeClassMembers": "unexpected"},
	"no-empty":                  {"unexpectedBlock": "unexpected", "unexpectedSwitch": "unexpected"},
	"no-empty-character-class":  {"unexpectedEmptyCharacterClass": "unexpected"},
	"no-empty-pattern":          {"unexpectedArray": "unexpected", "unexpectedObject": "unexpected"},
	"no-empty-static-block":     {"unexpectedEmptyStaticBlock": "unexpected"},
	"no-eval":                   {"noEval": "unexpected"},
	"no-ex-assign":              {"unexpectedExceptionAssignment": "unexpected"},
	"no-extra-boolean-cast": {
		"redundantBooleanCall":    "unexpectedCall",
		"redundantDoubleNegation": "unexpectedNegation",
	},
	"no-func-assign":                  {"noFuncAssign": "isAFunction"},
	"no-global-assign":                {"noGlobalAssign": "globalShouldNotBeModified"},
	"no-invalid-regexp":               {"invalidRegexp": "regexMessage"},
	"no-new-native-nonconstructor":    {"noNewNativeNonconstructor": "noNewNonconstructor"},
	"no-new-wrappers":                 {"noNewWrappers": "noConstructor"},
	"no-prototype-builtins":           {"noPrototypeBuiltins": "prototypeBuildIn"},
	"no-setter-return":                {"noSetterReturn": "returnsValue"},
	"no-this-before-super":            {"thisBeforeSuper": "noBeforeSuper"},
	"no-unassigned-vars":              {"noUnassignedVars": "unassigned"},
	"no-unused-labels":                {"unusedLabel": "unused"},
	"no-unused-private-class-members": {"noUnusedPrivateClassMember": "unusedPrivateClassMember"},
	"no-unsafe-finally": {
		"unsafeBreak":    "unsafeUsage",
		"unsafeContinue": "unsafeUsage",
		"unsafeReturn":   "unsafeUsage",
		"unsafeThrow":    "unsafeUsage",
	},
	"no-useless-assignment": {"noUselessAssignment": "unnecessaryAssignment"},
	"no-useless-escape":     {"noUselessEscape": "unnecessaryEscape"},
	"no-with":               {"noWith": "unexpectedWith"},
	"prefer-const":          {"preferConst": "useConst"},
	"use-isnan":             {"caseWithNaN": "caseNaN", "switchOnNaN": "switchNaN"},
	"valid-typeof":          {"invalidTypeofValue": "invalidValue"},
}
