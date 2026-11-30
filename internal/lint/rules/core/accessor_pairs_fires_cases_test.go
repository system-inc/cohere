package core

import "github.com/system-inc/cohere/internal/lint/rule"

// The corpus is ESLint's own, extracted mechanically rather than retyped.
//
// `tests/lib/rules/accessor-pairs.js` was loaded with its RuleTester stubbed, so every case came out
// as data with its options attached, and each one was then replayed against the installed rule in
// `node_modules` to record what it actually reports. All 313 reproduced exactly, so the expectations
// below are measurements rather than transcriptions of the `errors` arrays.
//
// Two of upstream's clean cases could not be imported and are recorded in
// TestAccessorPairsGlobalShadowing instead: they turn on `languageOptions.globals` marking `Object`
// or `Reflect` as undefined, which our harness has no way to express. The mechanism they guard is
// covered there by a local binding, which is the same question asked a way this tree can ask it.
func accessorPairsFiresCases() []accessorPairsCase {
	return []accessorPairsCase{
		{"var o = { set a(value) {} };", rule.Given[AccessorPairsOptions]{}, []string{"missingGetterInObjectLiteral"}},
		{
			"var o = { set a(value) {} };",
			rule.Configured(AccessorPairsOptions{}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { set a(value) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsFalse}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { set a(value) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { get a() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsFalse, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { get a() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { get a() {} };",
			rule.Configured(AccessorPairsOptions{GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { get abc() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { get 'abc'() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { get 123() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { get 1e2() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { get ['abc']() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { get [`abc`]() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { get [123]() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { get [abc]() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { get [f(abc)]() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { get [a + b]() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { set abc(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { set 'abc'(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { set 123(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { set 1e2(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { set ['abc'](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { set [`abc`](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { set [123](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { set [abc](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { set [f(abc)](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { set [a + b](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { get a() {}, set b(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { set a(foo) {}, get b() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral", "missingSetterInObjectLiteral"},
		},
		{
			"var o = { get 1() {}, set b(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { get a() {}, set 1(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { get a() {}, set 'a '(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { get ' a'() {}, set 'a'(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { get ''() {}, set ' '(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { get ''() {}, set null(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { get [`a`]() {}, set b(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { get [a]() {}, set [b](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { get [a]() {}, set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { get a() {}, set [a](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { get [a + b]() {}, set [a - b](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { get [`${0} `]() {}, set [`${0}`](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { get a() {}, get b() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingSetterInObjectLiteral"},
		},
		{
			"var o = { set a(foo) {}, set b(bar) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { get a() {}, set b(foo) {}, set c(foo) {}, get d() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{
				"missingSetterInObjectLiteral",
				"missingGetterInObjectLiteral",
				"missingGetterInObjectLiteral",
				"missingSetterInObjectLiteral",
			},
		},
		{
			"var o1 = { get a() {} }, o2 = { set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o1 = { set a(foo) {} }, o2 = { get a() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral", "missingSetterInObjectLiteral"},
		},
		{
			"var o = { get a() {}, get b() {}, set b(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { get b() {}, get a() {}, set b(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { get b() {}, set b(foo) {}, get a() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { set a(foo) {}, get b() {}, set b(bar) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { get b() {}, set a(foo) {}, set b(bar) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { get b() {}, set b(bar) {}, set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { get v1() {}, set i1(foo) {}, get v2() {}, set v2(bar) {}, get i2() {}, set v1(baz) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral", "missingSetterInObjectLiteral"},
		},
		{
			"var o = { get a() {}, get a() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingSetterInObjectLiteral"},
		},
		{
			"var o = { set a(foo) {}, set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { a, get b() {}, c };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { a, get b() {}, c, set d(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral", "missingGetterInObjectLiteral"},
		},
		{
			"var o = { get a() {}, a:1 };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { a, get a() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { set a(foo) {}, a:1 };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { a, set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { get a() {}, ...b };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { get a() {}, ...a };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = { set a(foo) {}, ...a };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = { get b() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInObjectLiteral"},
		},
		{
			"var o = {\n  set [\n a](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInObjectLiteral"},
		},
		{
			"var o = {d: 1};\n Object.defineProperty(o, 'c', \n{set: function(value) {\n val = value; \n} \n});",
			rule.Given[AccessorPairsOptions]{},
			[]string{"missingGetterInPropertyDescriptor"},
		},
		{
			"Reflect.defineProperty(obj, 'foo', {set: function(value) {}});",
			rule.Given[AccessorPairsOptions]{},
			[]string{"missingGetterInPropertyDescriptor"},
		},
		{
			"Object.defineProperties(obj, {foo: {set: function(value) {}}});",
			rule.Given[AccessorPairsOptions]{},
			[]string{"missingGetterInPropertyDescriptor"},
		},
		{
			"Object.create(null, {foo: {set: function(value) {}}});",
			rule.Given[AccessorPairsOptions]{},
			[]string{"missingGetterInPropertyDescriptor"},
		},
		{
			"var o = {d: 1};\n Object?.defineProperty(o, 'c', \n{set: function(value) {\n val = value; \n} \n});",
			rule.Given[AccessorPairsOptions]{},
			[]string{"missingGetterInPropertyDescriptor"},
		},
		{
			"Reflect?.defineProperty(obj, 'foo', {set: function(value) {}});",
			rule.Given[AccessorPairsOptions]{},
			[]string{"missingGetterInPropertyDescriptor"},
		},
		{
			"Object?.defineProperties(obj, {foo: {set: function(value) {}}});",
			rule.Given[AccessorPairsOptions]{},
			[]string{"missingGetterInPropertyDescriptor"},
		},
		{
			"Object?.create(null, {foo: {set: function(value) {}}});",
			rule.Given[AccessorPairsOptions]{},
			[]string{"missingGetterInPropertyDescriptor"},
		},
		{
			"var o = {d: 1};\n (Object?.defineProperty)(o, 'c', \n{set: function(value) {\n val = value; \n} \n});",
			rule.Given[AccessorPairsOptions]{},
			[]string{"missingGetterInPropertyDescriptor"},
		},
		{
			"(Reflect?.defineProperty)(obj, 'foo', {set: function(value) {}});",
			rule.Given[AccessorPairsOptions]{},
			[]string{"missingGetterInPropertyDescriptor"},
		},
		{
			"(Object?.defineProperties)(obj, {foo: {set: function(value) {}}});",
			rule.Given[AccessorPairsOptions]{},
			[]string{"missingGetterInPropertyDescriptor"},
		},
		{
			"(Object?.create)(null, {foo: {set: function(value) {}}});",
			rule.Given[AccessorPairsOptions]{},
			[]string{"missingGetterInPropertyDescriptor"},
		},
		{"class A { set a(foo) {} }", rule.Given[AccessorPairsOptions]{}, []string{"missingGetterInClass"}},
		{
			"class A { get a() {} set b(foo) {} }",
			rule.Configured(AccessorPairsOptions{}),
			[]string{"missingGetterInClass"},
		},
		{
			"class A { get a() {} }",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInClass"},
		},
		{
			"class A { set a(foo) {} }",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInClass"},
		},
		{
			"class A { static get a() {} }",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInClass"},
		},
		{
			"class A { static set a(foo) {} }",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingGetterInClass"},
		},
		{
			"A = class { get a() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInClass"},
		},
		{
			"A = class { get a() {} set b(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{"missingSetterInClass", "missingGetterInClass"},
		},
		{
			"class A { set a(value) {} }",
			rule.Configured(AccessorPairsOptions{EnforceForClassMembers: accessorPairsTrue}),
			[]string{"missingGetterInClass"},
		},
		{
			"class A { static set a(value) {} }",
			rule.Configured(AccessorPairsOptions{EnforceForClassMembers: accessorPairsTrue}),
			[]string{"missingGetterInClass"},
		},
		{
			"A = class { set a(value) {} };",
			rule.Configured(AccessorPairsOptions{EnforceForClassMembers: accessorPairsTrue}),
			[]string{"missingGetterInClass"},
		},
		{
			"(class A { static set a(value) {} });",
			rule.Configured(AccessorPairsOptions{EnforceForClassMembers: accessorPairsTrue}),
			[]string{"missingGetterInClass"},
		},
		{"class A { set '#a'(foo) {} }", rule.Given[AccessorPairsOptions]{}, []string{"missingGetterInClass"}},
		{"class A { set #a(foo) {} }", rule.Given[AccessorPairsOptions]{}, []string{"missingGetterInClass"}},
		{"class A { static set '#a'(foo) {} }", rule.Given[AccessorPairsOptions]{}, []string{"missingGetterInClass"}},
		{"class A { static set #a(foo) {} }", rule.Given[AccessorPairsOptions]{}, []string{"missingGetterInClass"}},
		{"class A { set a(value) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsFalse,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass"}},
		{"A = class { static set a(value) {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass"}},
		{"let foo = class A { get a() {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsFalse,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"class A { static get a() {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{
			"(class { get a() {} });",
			rule.Configured(AccessorPairsOptions{
				GetWithoutSet:          accessorPairsTrue,
				EnforceForClassMembers: accessorPairsTrue,
			}),
			[]string{"missingSetterInClass"},
		},
		{"class A { get '#a'() {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsFalse,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"class A { get #a() {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsFalse,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"class A { static get '#a'() {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsFalse,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"class A { static get #a() {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsFalse,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"class A { get abc() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"A = class { static set 'abc'(foo) {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass"}},
		{"(class { get 123() {} });", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"class A { static get 1e2() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"A = class { get ['abc']() {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"class A { set [`abc`](foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass"}},
		{"class A { static get [123]() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"class A { get [abc]() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"class A { static get [f(abc)]() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"A = class { set [a + b](foo) {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass"}},
		{"class A { get ['constructor']() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"class A { get a() {} set b(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"A = class { set a(foo) {} get b() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass", "missingSetterInClass"}},
		{"A = class { static get a() {} static set b(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"class A { get a() {} set b(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsFalse,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"class A { get a() {} set b(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsFalse,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass"}},
		{"class A { get 'a '() {} set 'a'(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"class A { get 'a'() {} set 1(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"class A { get 1() {} set 2(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"class A { get ''() {} set null(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"class A { get a() {} set [a](foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"class A { get [a]() {} set [b](foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"class A { get [a]() {} set [a++](foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"class A { get [a + b]() {} set [a - b](foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"class A { get #a() {} set '#a'(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"class A { get '#a'() {} set #a(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"class A { get a() {} static set a(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"A = class { static get a() {} set a(foo) {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"class A { set [a](foo) {} static get [a]() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass", "missingSetterInClass"}},
		{"class A { static set [a](foo) {} get [a]() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass", "missingSetterInClass"}},
		{"class A { get a() {} get b() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingSetterInClass"}},
		{"A = class { get a() {} get [b]() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingSetterInClass"}},
		{"class A { get [a]() {} get [b]() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingSetterInClass"}},
		{"A = class { set a(foo) {} set b(bar) {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass", "missingGetterInClass"}},
		{"class A { static get a() {} static get b() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingSetterInClass"}},
		{"A = class { static set a(foo) {} static set b(bar) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass", "missingGetterInClass"}},
		{
			"class A { static get a() {} set b(foo) {} static set c(bar) {} get d() {} }",
			rule.Configured(AccessorPairsOptions{
				SetWithoutGet:          accessorPairsTrue,
				GetWithoutSet:          accessorPairsTrue,
				EnforceForClassMembers: accessorPairsTrue,
			}),
			[]string{"missingSetterInClass", "missingGetterInClass", "missingGetterInClass", "missingSetterInClass"},
		},
		{"class A { get a() {} } class B { set a(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"A = class { set a(foo) {} }, class { get a() {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass", "missingSetterInClass"}},
		{"A = class { get a() {} }, { set a(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInObjectLiteral"}},
		{"A = { get a() {} }, class { set a(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInObjectLiteral", "missingGetterInClass"}},
		{"class A { get a() {} get b() {} set b(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"A = class { get b() {} get a() {} set b(foo) {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"class A { set b(foo) {} get b() {} set a(bar) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass"}},
		{"A = class { static get b() {} set a(foo) {} static set b(bar) {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass"}},
		{"class A { static set a(foo) {} get b() {} set b(bar) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass"}},
		{"class A { get b() {} static get a() {} set b(bar) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"class A { static set b(foo) {} static get a() {} static get b() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{
			"class A { get [v1](){} static set i1(foo){} static set v2(bar){} get [i2](){} static get i3(){} set [v1](baz){} static get v2(){} set i4(quux){} }",
			rule.Configured(AccessorPairsOptions{
				SetWithoutGet:          accessorPairsTrue,
				GetWithoutSet:          accessorPairsTrue,
				EnforceForClassMembers: accessorPairsTrue,
			}),
			[]string{"missingGetterInClass", "missingSetterInClass", "missingSetterInClass", "missingGetterInClass"},
		},
		{"class A { get a() {} get a() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingSetterInClass"}},
		{"A = class { set a(foo) {} set a(foo) {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass", "missingGetterInClass"}},
		{"A = class { static get a() {} static get a() {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingSetterInClass"}},
		{"class A { set a(foo) {} set a(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass", "missingGetterInClass"}},
		{"class A { a() {} get b() {} c() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"A = class { a() {} get b() {} c() {} set d(foo) {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass", "missingGetterInClass"}},
		{"class A { static a() {} get b() {} static c() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"class A { a() {} get a() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"A = class { static a() {} set a(foo) {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass"}},
		{"class A { a() {} static get b() {} c() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"A = class { static a() {} static set b(foo) {} static c() {} d() {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass"}},
		{"class A { a() {} static get a() {} a() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"class A { static set a(foo) {} static a() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass"}},
		{"class A { get a() {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"A = class {\n  set [\n a](foo) {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingGetterInClass"}},
		{"class A { static get b() {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{"missingSetterInClass"}},
		{"({ set prop(value) {} });", rule.Given[AccessorPairsOptions]{}, []string{"missingGetterInObjectLiteral"}},
		{
			"interface I { set prop(value: any): any }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{"missingGetterInType"},
		},
		{
			"interface I { set prop(value: any): any, get other(): any }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{"missingGetterInType"},
		},
		{
			"interface I { set prop(value: any): any, prop(): any }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{"missingGetterInType"},
		},
		{
			"interface I { set [prop](value: any): any }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{"missingGetterInType"},
		},
		{
			"interface I { get prop(): any } interface J { set prop(value: any): void }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{"missingGetterInType"},
		},
		{
			"type T = { set prop(value: any): any }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{"missingGetterInType"},
		},
		{
			"function fn(): { set prop(value: any): any }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{"missingGetterInType"},
		},
		{
			"type T = { get prop(): any }",
			rule.Configured(AccessorPairsOptions{
				EnforceForTsTypes: accessorPairsTrue,
				GetWithoutSet:     accessorPairsTrue,
			}),
			[]string{"missingSetterInType"},
		},
	}
}
