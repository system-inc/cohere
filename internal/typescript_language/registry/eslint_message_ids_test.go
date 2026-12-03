package registry

// eslintMessageIds maps cohere's message id to the authority's, per rule, where a port named the same message
// differently. TestCohereAgreesWithEsLintsCorpora reads a finding's id through it, so a row whose finding
// is in ESLint's place under a renamed id agrees, and one under another message's id does not.
//
// It was read off the rules, each finding id a rule reports against the ids ESLint's rule declares, not off
// the rows that failed. Several ports split one of ESLint's messages in two (no-empty-pattern's array and
// object, no-unsafe-finally's four statements), which maps cleanly. The reverse could not, so the two ports
// that folded two of ESLint's ids into one now report ESLint's own and need no entry: no-cond-assign's
// missing and unexpected, and no-import-assign's readonly and readonlyMember (#vnx13nb).
//
// A suggestion's id compares through the same map, since a rule's messages are one vocabulary in either
// linter, so the two ports that renamed only a suggestion, no-case-declarations and no-unsafe-negation, have
// an entry for it. no-iterator's and no-nonoctal-decimal-escape's renamed suggestions have none: ESLint's
// no-iterator offers no suggestion, and every row of no-nonoctal-decimal-escape that parses under the
// TypeScript parser is clean, so no mapping could be held to anything.
//
// The plugins add three more of one id standing for two of the authority's, which stay out the same way:
// @typescript-eslint/prefer-as-const's preferAsConst for preferConstAssertion and variableConstAssertion,
// react/no-children-prop's noChildrenProp for nestChildren and passChildrenAsArgs, and
// react/jsx-no-constructed-context-values, whose two ids split ESLint's four along another line. The
// React Compiler's rules and most of eslint-plugin-react-hooks report a message with no id, and a finding
// the authority names no id for compares by place alone. react/forward-ref-uses-ref has no entry because
// eslint-plugin-react 7.37.5's rule cannot load under ESLint 10, so no row of it was recorded, and
// react/jsx-no-undef's jsxIdentifierNotDefined, ESLint's undefined, has none because no row recorded under
// the TypeScript parser reports it, so a mapping could not be held to anything.
var eslintMessageIds = map[string]map[string]string{
	"@typescript-eslint/no-array-constructor":           {"noArrayConstructor": "useLiteral"},
	"@typescript-eslint/no-dupe-class-members":          {"noDupeClassMembers": "unexpected"},
	"@typescript-eslint/no-duplicate-enum-values":       {"noDuplicateEnumValues": "duplicateValue"},
	"@typescript-eslint/no-unnecessary-type-constraint": {"noUnnecessaryTypeConstraint": "unnecessaryConstraint"},
	"@typescript-eslint/no-unused-vars":                 {"noUnusedVars": "unusedVar"},
	"@typescript-eslint/no-useless-empty-export":        {"uselessEmptyExport": "uselessExport"},
	"@typescript-eslint/no-wrapper-object-types":        {"bannedWrapperObjectType": "bannedClassType"},
	"@typescript-eslint/prefer-namespace-keyword":       {"preferNamespaceKeyword": "useNamespace"},
	"@typescript-eslint/no-misused-new": {
		"classNew":             "errorMessageClass",
		"interfaceConstruct":   "errorMessageInterface",
		"interfaceConstructor": "errorMessageInterface",
	},
	"no-async-promise-executor": {"noAsyncPromiseExecutor": "async"},
	"no-caller":                 {"noCaller": "unexpected"},
	"no-case-declarations":      {"addBraces": "addBrackets"},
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
	"no-unsafe-negation": {
		"negateTheComparison":     "suggestNegatedExpression",
		"parenthesiseTheNegation": "suggestParenthesisedNegation",
	},
	"no-useless-assignment": {"noUselessAssignment": "unnecessaryAssignment"},
	"no-useless-escape":     {"noUselessEscape": "unnecessaryEscape"},
	"no-with":               {"noWith": "unexpectedWith"},
	"prefer-const":          {"preferConst": "useConst"},
	"use-isnan":             {"caseWithNaN": "caseNaN", "switchOnNaN": "switchNaN"},
	"valid-typeof":          {"invalidTypeofValue": "invalidValue"},
	"react/jsx-curly-brace-presence": {
		"MissingCurly":     "missingCurly",
		"UnnecessaryCurly": "unnecessaryCurly",
	},
	"react/jsx-no-duplicate-props": {"jsxNoDuplicateProps": "noDuplicateProps"},
	"react/jsx-props-no-spread-multi": {
		"jsxPropsNoSpreadMultiIdentifier":       "noMultiSpreading",
		"jsxPropsNoSpreadMultiMemberExpression": "noMultiSpreading",
	},
	"react/no-danger-with-children":       {"noDangerWithChildren": "dangerWithChildren"},
	"react/no-did-mount-set-state":        {"noDidMountSetState": "noSetState"},
	"react/no-did-update-set-state":       {"noSetStateInComponentDidUpdate": "noSetState"},
	"react/no-direct-mutation-state":      {"noDirectMutationState": "noDirectMutation"},
	"react/no-render-return-value":        {"noRenderReturnValue": "noReturnValue"},
	"react/no-this-in-sfc":                {"noThisInSfc": "noThisInSFC"},
	"react/no-will-update-set-state":      {"noSetStateInComponentWillUpdate": "noSetState"},
	"react/void-dom-elements-no-children": {"voidDomElementsNoChildren": "noChildrenInVoidEl"},
	"react/no-unsafe": {
		"unsafeComponentWillMount":        "unsafeMethod",
		"unsafeComponentWillReceiveProps": "unsafeMethod",
		"unsafeComponentWillUpdate":       "unsafeMethod",
	},
}
