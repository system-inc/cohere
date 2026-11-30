package core

import "github.com/system-inc/cohere/internal/lint/rule"

// The reporting rows under `enforceForInnerExpressions`; the corpus is described above
// TestNoExtraBooleanCastFires.
var noExtraBooleanCastFiresInnerExpressionsCases = []noExtraBooleanCastFiresCase{
	// --- enforceForInnerExpressions (118 cases) ---
	{
		"if (!!foo || bar) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"if (!!foo && bar) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"if ((!!foo || bar) && bat) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"if (foo && !!bar) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"do {} while (!!foo || bar)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"while (!!foo || bar) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"!!foo && bat ? bar : baz",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"for (; !!foo || bar;) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"!!!foo || bar",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"Boolean(!!foo || bar)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"new Boolean(!!foo || bar)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"if (Boolean(foo) || bar) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"do {} while (Boolean(foo) || bar)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"while (Boolean(foo) || bar) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"Boolean(foo) || bat ? bar : baz",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"for (; Boolean(foo) || bar;) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean(foo) || bar",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean(foo && bar) || bat",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean(foo + bar) || bat",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean(+foo)  || bar",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean(foo()) || bar",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean(foo() || bar)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean(foo = bar) || bat",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean(...foo) || bar;",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean(foo, bar()) || bar;",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean((foo, bar()) || bat);",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean() || bar;",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!(Boolean()) || bar;",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if (!Boolean() || bar) { foo() }",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"while (!Boolean() || bar) { foo() }",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"var foo = Boolean() || bar ? bar() : baz()",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if (Boolean() || bar) { foo() }",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"while (Boolean() || bar) { foo() }",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"function *foo() { yield(!!a || d) ? b : c }",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"function *foo() { yield(!! a || d) ? b : c }",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"function *foo() { yield(! !a || d) ? b : c }",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"function *foo() { yield (!!a || d) ? b : c }",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"function *foo() { yield/**/(!!a || d) ? b : c }",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"x=!!a || d ? b : c ",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"void(!Boolean() || bar)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"void(! Boolean() || bar)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"typeof(!Boolean() || bar)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"(!Boolean() || bar)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"void/**/(!Boolean() || bar)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!/**/(!!foo || bar)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"!!/**/!foo || bar",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"!!!/**/foo || bar",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"!(!!foo || bar)/**/",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"if(!/**/!foo || bar);",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"(!!/**/foo || bar ? 1 : 2)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"!/**/(Boolean(foo) || bar)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean/**/(foo) || bar",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean(/**/foo) || bar",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean(foo/**/) || bar",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!(Boolean(foo)|| bar)/**/",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if(Boolean/**/(foo) || bar);",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"(Boolean(foo/**/)|| bar ? 1 : 2)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"/**/!Boolean()|| bar",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!/**/Boolean()|| bar",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean/**/()|| bar",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"!Boolean(/**/)|| bar",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"(!Boolean()|| bar)/**/",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if(!/**/Boolean()|| bar);",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"(!Boolean(/**/) || bar ? 1 : 2)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if(/**/Boolean()|| bar);",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if(Boolean/**/()|| bar);",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if(Boolean(/**/)|| bar);",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if(Boolean()|| bar/**/);",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"(Boolean/**/()|| bar ? 1 : 2)",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if (a && !!(b ? c : d)){}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"function *foo() { yield!!a || d ? b : c }",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"if ((1, 2, Boolean(3))) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if (a ?? Boolean(b)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if (a ?? Boolean(b || c)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if ((a, b, c ?? (d, e, f ?? Boolean(g)))) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if (!!(a, b) || !!(c, d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (Boolean((a, b)) || Boolean((c, d))) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall", "redundantBooleanCall"},
	},
	{
		"if ((!!((a, b))) || (!!((c, d)))) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (!!(a, b) && !!(c, d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (Boolean((a, b)) && Boolean((c, d))) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall", "redundantBooleanCall"},
	},
	{
		"if ((!!((a, b))) && (!!((c, d)))) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (!!(a = b) || !!(c = d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (Boolean(a /= b) || Boolean(c /= d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall", "redundantBooleanCall"},
	},
	{
		"if (!!(a >>= b) && !!(c >>= d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (Boolean(a **= b) && Boolean(c **= d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall", "redundantBooleanCall"},
	},
	{
		"if (!!(a ? b : c) || !!(d ? e : f)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (Boolean(a ? b : c) || Boolean(d ? e : f)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall", "redundantBooleanCall"},
	},
	{
		"if (!!(a ? b : c) && !!(d ? e : f)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (Boolean(a ? b : c) && Boolean(d ? e : f)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall", "redundantBooleanCall"},
	},
	{
		"if (!!(a || b) || !!(c || d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (Boolean(a || b) || Boolean(c || d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall", "redundantBooleanCall"},
	},
	{
		"if (!!(a || b) && !!(c || d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (Boolean(a || b) && Boolean(c || d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall", "redundantBooleanCall"},
	},
	{
		"if (!!(a && b) || !!(c && d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (Boolean(a && b) || Boolean(c && d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall", "redundantBooleanCall"},
	},
	{
		"if (!!(a && b) && !!(c && d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (Boolean(a && b) && Boolean(c && d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall", "redundantBooleanCall"},
	},
	{
		"if (!!(a !== b) || !!(c !== d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (Boolean(a != b) || Boolean(c != d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall", "redundantBooleanCall"},
	},
	{
		"if (!!(a === b) && !!(c === d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (!!(a > b) || !!(c < d)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (Boolean(!a) || Boolean(+b)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall", "redundantBooleanCall"},
	},
	{
		"if (!!f(a) && !!b.c) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantDoubleNegation"},
	},
	{
		"if (Boolean(a) || !!b) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall", "redundantDoubleNegation"},
	},
	{
		"if (!!a && Boolean(b)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantBooleanCall"},
	},
	{
		"if ((!!a) || (Boolean(b))) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation", "redundantBooleanCall"},
	},
	{
		"if (Boolean(a ?? b) || c) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if (Boolean?.(a ?? b) || c) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if (a ? Boolean(b) : c) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if (a ? b : Boolean(c)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if (a ? b : Boolean(c ? d : e)) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"const ternary = Boolean(bar ? !!baz : bat);",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"const commaOperator = Boolean((bar, baz, !!bat));",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantDoubleNegation"},
	},
	{
		"for (let i = 0; (console.log(i), Boolean(i < 10)); i++) {}",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"const nullishCoalescingOperator = Boolean(bar ?? Boolean(baz));",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
	{
		"if (a ? Boolean(b = c) : Boolean(d = e));",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall", "redundantBooleanCall"},
	},
	{
		"if (a ? Boolean((b, c)) : Boolean((d, e)));",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall", "redundantBooleanCall"},
	},
	{
		"\n\tfunction * generator() {\n\t    if (a ? Boolean(yield y) : x) {\n\t        return a;\n\t    };\n\t}\n\t",
		rule.Configured(NoExtraBooleanCastOptions{EnforceForInnerExpressions: true}),
		[]string{"redundantBooleanCall"},
	},
}
