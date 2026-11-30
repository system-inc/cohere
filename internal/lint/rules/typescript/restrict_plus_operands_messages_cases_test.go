package typescript

import "github.com/system-inc/cohere/internal/lint/rule"

// restrictPlusOperandsMessagesCases are the rows TestRestrictPlusOperandsMessages runs, described there.
var restrictPlusOperandsMessagesCases = []struct {
	name         string
	sourceText   string
	options      rule.Given[RestrictPlusOperandsOptions]
	wantMessages []string
}{
	{
		"upstream invalid 0",
		"let foo = '1' + 1;",
		rule.Configured(RestrictPlusOperandsOptions{AllowNumberAndString: restrictPlusOperandsBool(false)}),
		[]string{
			"Operands of '+' operations must be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `string` + `number`.",
		},
	},
	{"upstream invalid 1", "let foo = '1' + 1;", rule.Configured(RestrictPlusOperandsOptions{
		AllowAny:             restrictPlusOperandsBool(false),
		AllowBoolean:         restrictPlusOperandsBool(false),
		AllowNullish:         restrictPlusOperandsBool(false),
		AllowNumberAndString: restrictPlusOperandsBool(false),
		AllowRegExp:          restrictPlusOperandsBool(false),
	}), []string{"Operands of '+' operations must be a number or string. Got `string` + `number`."}},
	{"upstream invalid 2", "let foo = [] + {};", rule.Given[RestrictPlusOperandsOptions]{}, []string{
		"Invalid operand for a '+' operation. Operands must each be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `never[]`.",
		"Invalid operand for a '+' operation. Operands must each be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `{}`.",
	}},
	{"upstream invalid 3", "let foo = 5 + '10';", rule.Configured(RestrictPlusOperandsOptions{
		AllowAny:             restrictPlusOperandsBool(false),
		AllowBoolean:         restrictPlusOperandsBool(false),
		AllowNullish:         restrictPlusOperandsBool(false),
		AllowNumberAndString: restrictPlusOperandsBool(false),
		AllowRegExp:          restrictPlusOperandsBool(false),
	}), []string{"Operands of '+' operations must be a number or string. Got `number` + `string`."}},
	{"upstream invalid 4", "let foo = [] + 5;", rule.Given[RestrictPlusOperandsOptions]{}, []string{
		"Invalid operand for a '+' operation. Operands must each be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `never[]`.",
	}},
	{"upstream invalid 5", "let foo = [] + [];", rule.Given[RestrictPlusOperandsOptions]{}, []string{
		"Invalid operand for a '+' operation. Operands must each be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `never[]`.",
		"Invalid operand for a '+' operation. Operands must each be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `never[]`.",
	}},
	{"upstream invalid 6", "let foo = 5 + [3];", rule.Given[RestrictPlusOperandsOptions]{}, []string{
		"Invalid operand for a '+' operation. Operands must each be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `number[]`.",
	}},
	{"upstream invalid 7", "let foo = '5' + {};", rule.Given[RestrictPlusOperandsOptions]{}, []string{
		"Invalid operand for a '+' operation. Operands must each be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `{}`.",
	}},
	{
		"upstream invalid 8",
		"let foo = 5.5 + '5';",
		rule.Configured(RestrictPlusOperandsOptions{AllowNumberAndString: restrictPlusOperandsBool(false)}),
		[]string{
			"Operands of '+' operations must be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `number` + `string`.",
		},
	},
	{
		"upstream invalid 9",
		"let foo = '5.5' + 5;",
		rule.Configured(RestrictPlusOperandsOptions{AllowNumberAndString: restrictPlusOperandsBool(false)}),
		[]string{
			"Operands of '+' operations must be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `string` + `number`.",
		},
	},
	{
		"upstream invalid 10",
		"\nlet x = 5;\nlet y = '10';\nlet foo = x + y;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{AllowNumberAndString: restrictPlusOperandsBool(false)}),
		[]string{
			"Operands of '+' operations must be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `number` + `string`.",
		},
	},
	{
		"upstream invalid 11",
		"\nlet x = 5;\nlet y = '10';\nlet foo = y + x;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{AllowNumberAndString: restrictPlusOperandsBool(false)}),
		[]string{
			"Operands of '+' operations must be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `string` + `number`.",
		},
	},
	{
		"upstream invalid 12",
		"\nlet x = 5;\nlet foo = x + {};\n      ",
		rule.Given[RestrictPlusOperandsOptions]{},
		[]string{
			"Invalid operand for a '+' operation. Operands must each be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `{}`.",
		},
	},
	{
		"upstream invalid 13",
		"\nlet y = '10';\nlet foo = [] + y;\n      ",
		rule.Given[RestrictPlusOperandsOptions]{},
		[]string{
			"Invalid operand for a '+' operation. Operands must each be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `never[]`.",
		},
	},
	{
		"upstream invalid 14",
		"\nlet pair = { first: 5, second: '10' };\nlet foo = pair + pair;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{
			"Invalid operand for a '+' operation. Operands must each be a number or string. Got `{ first: number; second: string; }`.",
			"Invalid operand for a '+' operation. Operands must each be a number or string. Got `{ first: number; second: string; }`.",
		},
	},
	{
		"upstream invalid 15",
		"\ntype Valued = { value: number };\nlet value: Valued = { value: 0 };\nlet combined = value + 0;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Invalid operand for a '+' operation. Operands must each be a number or string. Got `Valued`."},
	},
	{
		"upstream invalid 16",
		"let foo = 1n + 1;",
		rule.Given[RestrictPlusOperandsOptions]{},
		[]string{"Numeric '+' operations must either be both bigints or both numbers. Got `bigint` + `number`."},
	},
	{
		"upstream invalid 17",
		"let foo = 1 + 1n;",
		rule.Given[RestrictPlusOperandsOptions]{},
		[]string{"Numeric '+' operations must either be both bigints or both numbers. Got `number` + `bigint`."},
	},
	{
		"upstream invalid 18",
		"\nlet foo = 1n;\nfoo + 1;\n      ",
		rule.Given[RestrictPlusOperandsOptions]{},
		[]string{"Numeric '+' operations must either be both bigints or both numbers. Got `bigint` + `number`."},
	},
	{
		"upstream invalid 19",
		"\nlet foo = 1;\nfoo + 1n;\n      ",
		rule.Given[RestrictPlusOperandsOptions]{},
		[]string{"Numeric '+' operations must either be both bigints or both numbers. Got `number` + `bigint`."},
	},
	{
		"upstream invalid 20",
		"\nfunction foo<T extends string>(a: T) {\n  return a + 1;\n}\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Operands of '+' operations must be a number or string. Got `string` + `number`."},
	},
	{
		"upstream invalid 21",
		"\nfunction foo<T extends 'a' | 'b'>(a: T) {\n  return a + 1;\n}\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Operands of '+' operations must be a number or string. Got `string` + `number`."},
	},
	{
		"upstream invalid 22",
		"\nfunction foo<T extends number>(a: T) {\n  return a + '';\n}\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Operands of '+' operations must be a number or string. Got `number` + `string`."},
	},
	{
		"upstream invalid 23",
		"\nfunction foo<T extends 1>(a: T) {\n  return a + '';\n}\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Operands of '+' operations must be a number or string. Got `number` + `string`."},
	},
	{
		"upstream invalid 24",
		"\ndeclare const a: `template${number}`;\ndeclare const b: number;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Operands of '+' operations must be a number or string. Got `string` + `number`."},
	},
	{
		"upstream invalid 25",
		"\ndeclare const a: never;\ndeclare const b: string;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Invalid operand for a '+' operation. Operands must each be a number or string. Got `never`."},
	},
	{
		"upstream invalid 26",
		"\ndeclare const a: never & string;\ndeclare const b: string;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Invalid operand for a '+' operation. Operands must each be a number or string. Got `never`."},
	},
	{
		"upstream invalid 27",
		"\ndeclare const a: boolean & string;\ndeclare const b: string;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Invalid operand for a '+' operation. Operands must each be a number or string. Got `never`."},
	},
	{
		"upstream invalid 28",
		"\ndeclare const a: any & string;\ndeclare const b: string;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Invalid operand for a '+' operation. Operands must each be a number or string. Got `any`."},
	},
	{
		"upstream invalid 29",
		"\ndeclare const a: { a: 1 } & { b: 2 };\ndeclare const b: string;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{
			"Invalid operand for a '+' operation. Operands must each be a number or string. Got `{ a: 1; } & { b: 2; }`.",
		},
	},
	{
		"upstream invalid 30",
		"\ninterface A {\n  a: 1;\n}\ndeclare const a: A;\ndeclare const b: string;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Invalid operand for a '+' operation. Operands must each be a number or string. Got `A`."},
	},
	{
		"upstream invalid 31",
		"\ninterface A {\n  a: 1;\n}\ninterface A2 extends A {\n  b: 2;\n}\ndeclare const a: A2;\ndeclare const b: string;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Invalid operand for a '+' operation. Operands must each be a number or string. Got `A2`."},
	},
	{
		"upstream invalid 32",
		"\ntype A = { a: 1 } & { b: 2 };\ndeclare const a: A;\ndeclare const b: string;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Invalid operand for a '+' operation. Operands must each be a number or string. Got `A`."},
	},
	{
		"upstream invalid 33",
		"\ndeclare const a: { a: 1 } & { b: 2 };\ndeclare const b: number;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{
			"Invalid operand for a '+' operation. Operands must each be a number or string. Got `{ a: 1; } & { b: 2; }`.",
		},
	},
	{
		"upstream invalid 34",
		"\ndeclare const a: never;\ndeclare const b: bigint;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Invalid operand for a '+' operation. Operands must each be a number or string. Got `never`."},
	},
	{
		"upstream invalid 35",
		"\ndeclare const a: any;\ndeclare const b: bigint;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Invalid operand for a '+' operation. Operands must each be a number or string. Got `any`."},
	},
	{
		"upstream invalid 36",
		"\ndeclare const a: { a: 1 } & { b: 2 };\ndeclare const b: bigint;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{
			"Invalid operand for a '+' operation. Operands must each be a number or string. Got `{ a: 1; } & { b: 2; }`.",
		},
	},
	{
		"upstream invalid 37",
		"\ndeclare const a: RegExp;\ndeclare const b: string;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Invalid operand for a '+' operation. Operands must each be a number or string. Got `RegExp`."},
	},
	{
		"upstream invalid 38",
		"\nconst a = /regexp/;\ndeclare const b: string;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Invalid operand for a '+' operation. Operands must each be a number or string. Got `RegExp`."},
	},
	{
		"upstream invalid 39",
		"\ndeclare const a: Symbol;\ndeclare const b: string;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Invalid operand for a '+' operation. Operands must each be a number or string. Got `Symbol`."},
	},
	{
		"upstream invalid 40",
		"\ndeclare const a: symbol;\ndeclare const b: string;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Invalid operand for a '+' operation. Operands must each be a number or string. Got `symbol`."},
	},
	{
		"upstream invalid 41",
		"\ndeclare const a: unique symbol;\ndeclare const b: string;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{
			"Invalid operand for a '+' operation. Operands must each be a number or string. Got `unique symbol`.",
		},
	},
	{
		"upstream invalid 42",
		"\nconst a = Symbol('');\ndeclare const b: string;\nconst x = a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{
			"Invalid operand for a '+' operation. Operands must each be a number or string. Got `unique symbol`.",
		},
	},
	{
		"upstream invalid 43",
		"\nlet foo: string | undefined;\nfoo += 'some data';\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:                restrictPlusOperandsBool(false),
			AllowBoolean:            restrictPlusOperandsBool(false),
			AllowNullish:            restrictPlusOperandsBool(false),
			AllowNumberAndString:    restrictPlusOperandsBool(false),
			AllowRegExp:             restrictPlusOperandsBool(false),
			SkipCompoundAssignments: false,
		}),
		[]string{
			"Invalid operand for a '+' operation. Operands must each be a number or string. Got `string | undefined`.",
		},
	},
	{
		"upstream invalid 44",
		"\nlet foo: string | null;\nfoo += 'some data';\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{
			"Invalid operand for a '+' operation. Operands must each be a number or string. Got `string | null`.",
		},
	},
	{
		"upstream invalid 45",
		"\nlet foo: string = '';\nfoo += 1;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:             restrictPlusOperandsBool(false),
			AllowBoolean:         restrictPlusOperandsBool(false),
			AllowNullish:         restrictPlusOperandsBool(false),
			AllowNumberAndString: restrictPlusOperandsBool(false),
			AllowRegExp:          restrictPlusOperandsBool(false),
		}),
		[]string{"Operands of '+' operations must be a number or string. Got `string` + `number`."},
	},
	{"upstream invalid 46", "\nlet foo = 0;\nfoo += '';\n      ", rule.Configured(RestrictPlusOperandsOptions{
		AllowAny:             restrictPlusOperandsBool(false),
		AllowBoolean:         restrictPlusOperandsBool(false),
		AllowNullish:         restrictPlusOperandsBool(false),
		AllowNumberAndString: restrictPlusOperandsBool(false),
		AllowRegExp:          restrictPlusOperandsBool(false),
	}), []string{"Operands of '+' operations must be a number or string. Got `number` + `string`."}},
	{
		"upstream invalid 48",
		"\nconst f = (a: any, b: []) => a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{AllowAny: restrictPlusOperandsBool(true)}),
		[]string{
			"Invalid operand for a '+' operation. Operands must each be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `[]`.",
		},
	},
	{
		"upstream invalid 49",
		"\nconst f = (a: any, b: boolean) => a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:     restrictPlusOperandsBool(false),
			AllowBoolean: restrictPlusOperandsBool(true),
		}),
		[]string{
			"Invalid operand for a '+' operation. Operands must each be a number or string, allowing a string + any of: `boolean`, `null`, `RegExp`, `undefined`. Got `any`.",
		},
	},
	{
		"upstream invalid 56",
		"\nlet foo: string | boolean;\nfoo = foo + 'some data';\n      ",
		rule.Configured(RestrictPlusOperandsOptions{AllowBoolean: restrictPlusOperandsBool(false)}),
		[]string{
			"Invalid operand for a '+' operation. Operands must each be a number or string, allowing a string + any of: `any`, `null`, `RegExp`, `undefined`. Got `string | boolean`.",
		},
	},
	{
		"upstream invalid 57",
		"\nlet foo: boolean;\nfoo = foo + 'some data';\n      ",
		rule.Configured(RestrictPlusOperandsOptions{AllowBoolean: restrictPlusOperandsBool(false)}),
		[]string{
			"Invalid operand for a '+' operation. Operands must each be a number or string, allowing a string + any of: `any`, `null`, `RegExp`, `undefined`. Got `boolean`.",
		},
	},
	{
		"upstream invalid 58",
		"\nconst f = (a: any, b: unknown) => a + b;\n      ",
		rule.Configured(RestrictPlusOperandsOptions{
			AllowAny:     restrictPlusOperandsBool(true),
			AllowBoolean: restrictPlusOperandsBool(true),
			AllowNullish: restrictPlusOperandsBool(true),
			AllowRegExp:  restrictPlusOperandsBool(true),
		}),
		[]string{
			"Invalid operand for a '+' operation. Operands must each be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `unknown`.",
		},
	},
	{
		"upstream invalid 59",
		"let foo = '1' + 1n;",
		rule.Configured(RestrictPlusOperandsOptions{AllowNumberAndString: restrictPlusOperandsBool(false)}),
		[]string{
			"Operands of '+' operations must be a number or string, allowing a string + any of: `any`, `boolean`, `null`, `RegExp`, `undefined`. Got `string` + `bigint`.",
		},
	}}
