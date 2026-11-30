package core

import "github.com/system-inc/cohere/internal/lint/rule"

// accessorPairsSilentCases is the clean half of the imported corpus described on
// accessorPairsFiresCases.
func accessorPairsSilentCases() []accessorPairsCase {
	return []accessorPairsCase{
		{
			"var { get: foo } = bar; ({ set: foo } = bar);",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var { set } = foo; ({ get } = foo);",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{"var o = { get a() {} }", rule.Given[AccessorPairsOptions]{}, []string{}},
		{"var o = { get a() {} }", rule.Configured(AccessorPairsOptions{}), []string{}},
		{
			"var o = {};",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { a: 1 };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { a };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { a: get };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { a: set };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get: function(){} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { set: function(foo){} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { set };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { [get]: function() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { [set]: function(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { set(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get a() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsFalse, GetWithoutSet: accessorPairsFalse}),
			[]string{},
		},
		{
			"var o = { get a() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsFalse}),
			[]string{},
		},
		{
			"var o = { set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsFalse, GetWithoutSet: accessorPairsFalse}),
			[]string{},
		},
		{
			"var o = { set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsFalse, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsFalse}),
			[]string{},
		},
		{
			"var o = { get a() {}, set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsFalse, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get a() {}, set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsFalse}),
			[]string{},
		},
		{
			"var o = { get a() {}, set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { set a(foo) {}, get a() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get 'a'() {}, set 'a'(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get a() {}, set 'a'(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get ['abc']() {}, set ['abc'](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get [1e2]() {}, set 100(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get abc() {}, set [`abc`](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get ['123']() {}, set 123(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get [a]() {}, set [a](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get [a]() {}, set [(a)](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get [(a)]() {}, set [a](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get [a]() {}, set [ a ](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get [/*comment*/a/*comment*/]() {}, set [a](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get [f()]() {}, set [f()](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get [f(a)]() {}, set [f(a)](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get [a + b]() {}, set [a + b](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get [`${a}`]() {}, set [`${a}`](foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get a() {}, set a(foo) {}, get b() {}, set b(bar) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get a() {}, set c(foo) {}, set a(bar) {}, get b() {}, get c() {}, set b(baz) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get a() {}, set a(foo) {}, b: bar };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get a() {}, b, set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get a() {}, ...b, set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get a() {}, set a(foo) {}, ...a };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get a() {}, get a() {}, set a(foo) {}, };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get a() {}, set a(foo) {}, get a() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get a() {}, set a(foo) {}, set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { set a(bar) {}, get a() {}, set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get a() {}, get a() {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsFalse}),
			[]string{},
		},
		{
			"var o = { set a(foo) {}, set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsFalse, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get a() {}, set a(foo) {}, a };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { a, get a() {}, set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = { get a() {}, a:1, set a(foo) {} };",
			rule.Configured(AccessorPairsOptions{SetWithoutGet: accessorPairsTrue, GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"var o = {a: 1};\n Object.defineProperty(o, 'b', \n{set: function(value) {\n val = value; \n},\n get: function() {\n return val; \n} \n});",
			rule.Given[AccessorPairsOptions]{},
			[]string{},
		},
		{"var o = {set: function() {}}", rule.Given[AccessorPairsOptions]{}, []string{}},
		{
			"Object.defineProperties(obj, {set: {value: function() {}}});",
			rule.Given[AccessorPairsOptions]{},
			[]string{},
		},
		{"Object.create(null, {set: {value: function() {}}});", rule.Given[AccessorPairsOptions]{}, []string{}},
		{
			"var o = {get: function() {}}",
			rule.Configured(AccessorPairsOptions{GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{"var o = {[set]: function() {}}", rule.Given[AccessorPairsOptions]{}, []string{}},
		{
			"var set = 'value'; Object.defineProperty(obj, 'foo', {[set]: function(value) {}});",
			rule.Given[AccessorPairsOptions]{},
			[]string{},
		},
		{
			"Object.defineProperty({ set: function(value) {} }, 'foo', { value: 1 });",
			rule.Given[AccessorPairsOptions]{},
			[]string{},
		},
		{
			"Reflect.defineProperty({ get() {} }, 'foo', { value: 1 });",
			rule.Configured(AccessorPairsOptions{GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"Object.defineProperties({ foo: { get() {} } }, { bar: { value: 1 } });",
			rule.Configured(AccessorPairsOptions{GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"Object.create({ foo: { set(value) {} } }, { bar: { value: 1 } });",
			rule.Given[AccessorPairsOptions]{},
			[]string{},
		},
		{
			"let Object; Object.defineProperty(foo, 'bar', { get() {} })",
			rule.Configured(AccessorPairsOptions{GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"function f() { Reflect.defineProperty(foo, 'bar', { set(value) {} }); var Reflect;}",
			rule.Given[AccessorPairsOptions]{},
			[]string{},
		},
		{
			"function f(Object) { Object.defineProperties(foo, { bar: { set(value) {} } }) }",
			rule.Given[AccessorPairsOptions]{},
			[]string{},
		},
		{
			"if (x) { const Object = getObject(); Object.create(foo, { bar: { get() {} } }) }",
			rule.Configured(AccessorPairsOptions{GetWithoutSet: accessorPairsTrue}),
			[]string{},
		},
		{
			"class A { get a() {} }",
			rule.Configured(AccessorPairsOptions{EnforceForClassMembers: accessorPairsTrue}),
			[]string{},
		},
		{
			"class A { get #a() {} }",
			rule.Configured(AccessorPairsOptions{EnforceForClassMembers: accessorPairsTrue}),
			[]string{},
		},
		{
			"class A { set a(foo) {} }",
			rule.Configured(AccessorPairsOptions{EnforceForClassMembers: accessorPairsFalse}),
			[]string{},
		},
		{
			"class A { get a() {} set b(foo) {} static get c() {} static set d(bar) {} }",
			rule.Configured(AccessorPairsOptions{
				SetWithoutGet:          accessorPairsTrue,
				GetWithoutSet:          accessorPairsTrue,
				EnforceForClassMembers: accessorPairsFalse,
			}),
			[]string{},
		},
		{
			"(class A { get a() {} set b(foo) {} static get c() {} static set d(bar) {} });",
			rule.Configured(AccessorPairsOptions{
				SetWithoutGet:          accessorPairsTrue,
				GetWithoutSet:          accessorPairsTrue,
				EnforceForClassMembers: accessorPairsFalse,
			}),
			[]string{},
		},
		{"class A { get a() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsFalse,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { set a(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsFalse,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { static get a() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsFalse,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { static set a(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsFalse,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"A = class { set a(foo) {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsFalse,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{
			"class A { get a() {} set b(foo) {} static get c() {} static set d(bar) {} }",
			rule.Configured(AccessorPairsOptions{
				SetWithoutGet:          accessorPairsFalse,
				GetWithoutSet:          accessorPairsFalse,
				EnforceForClassMembers: accessorPairsTrue,
			}),
			[]string{},
		},
		{"class A {}", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"(class {})", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { constructor () {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { a() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { static a() {} 'b'() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { [a]() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"A = class { a() {} static a() {} b() {} static c() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { get a() {} set a(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { set a(foo) {} get a() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { static get a() {} static set a(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { static set a(foo) {} static get a() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"(class { set a(foo) {} get a() {} });", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { get 'a'() {} set ['a'](foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { set [`a`](foo) {} get a() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { get 'a'() {} set a(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"A = class { static get 1e2() {} static set [100](foo) {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { get [a]() {} set [a](foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"A = class { set [(f())](foo) {} get [(f())]() {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { static set [f(a)](foo) {} static get [f(a)]() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { get a() {} set b(foo) {} set a(bar) {} get b() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { get a() {} set a(bar) {} b() {} set c(foo) {} get c() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{
			"(class { get a() {} static set a(foo) {} set a(bar) {} static get a() {} });",
			rule.Configured(AccessorPairsOptions{
				SetWithoutGet:          accessorPairsTrue,
				GetWithoutSet:          accessorPairsTrue,
				EnforceForClassMembers: accessorPairsTrue,
			}),
			[]string{},
		},
		{"class A { get a() {} b() {} set a(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { set a(foo) {} get a() {} b() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { a() {} get b() {} c() {} set b(foo) {} d() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { get a() {} set a(foo) {} static a() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"A = class { static get a() {} static b() {} static set a(foo) {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"A = class { static set a(foo) {} static get a() {} a() {} };", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { get a() {} get a() {} set a(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { get [a]() {} set [a](foo) {} set [a](foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { get a() {} set 'a'(foo) {} get [`a`]() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"A = class { get a() {} set a(foo) {} a() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"A = class { a() {} get a() {} set a(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{
			"class A { static set a(foo) {} static set a(foo) {} static get a() {} }",
			rule.Configured(AccessorPairsOptions{
				SetWithoutGet:          accessorPairsTrue,
				GetWithoutSet:          accessorPairsTrue,
				EnforceForClassMembers: accessorPairsTrue,
			}),
			[]string{},
		},
		{"class A { static get a() {} static set a(foo) {} static get a() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { static set a(foo) {} static get a() {} static a() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { get a() {} a() {} set a(foo) {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"class A { static set a(foo) {} static a() {} static get a() {} }", rule.Configured(AccessorPairsOptions{
			SetWithoutGet:          accessorPairsTrue,
			GetWithoutSet:          accessorPairsTrue,
			EnforceForClassMembers: accessorPairsTrue,
		}), []string{}},
		{"interface I { get prop(): any }", rule.Given[AccessorPairsOptions]{}, []string{}},
		{"type T = { set prop(value: any): void }", rule.Given[AccessorPairsOptions]{}, []string{}},
		{
			"interface I { get prop(): any, set prop(value: any): void }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{},
		},
		{
			"type T = { get prop(): any, set prop(value: any): void }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{},
		},
		{
			"interface I { get prop(): any, between: true, set prop(value: any): void }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{},
		},
		{
			"interface I { set prop(value: any): void, get prop(): any }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{},
		},
		{
			"interface I { set prop(value: any): void, get 'prop'(): any }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{},
		},
		{"interface I {}", rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}), []string{}},
		{
			"interface I { (...args): void }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{},
		},
		{
			"interface I { new(...args): unknown }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{},
		},
		{
			"interface I { prop: () => any }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{},
		},
		{
			"interface I { method(): any }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{},
		},
		{
			"type T = { get prop(): any }",
			rule.Configured(AccessorPairsOptions{EnforceForTsTypes: accessorPairsTrue}),
			[]string{},
		},
	}
}
