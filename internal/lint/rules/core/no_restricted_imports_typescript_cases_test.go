package core

// Upstream's `valid` and then `invalid` arrays for its TypeScript rule tester; the corpus is
// described above noRestrictedImportsCases.
func noRestrictedImportsTypeScriptCases() []noRestrictedImportsCase {
	return []noRestrictedImportsCase{
		{"import foo from 'foo';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import1"},
			NoRestrictedImportsPath{Name: "import2"},
		}}, []string{}},
		{"import foo = require('foo');", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import1"},
			NoRestrictedImportsPath{Name: "import2"},
		}}, []string{}},
		{"export { foo } from 'foo';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import1"},
			NoRestrictedImportsPath{Name: "import2"},
		}}, []string{}},
		{"import foo from 'foo';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import1"},
			NoRestrictedImportsPath{Name: "import2"},
		}}, []string{}},
		{"export { foo } from 'foo';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import1"},
			NoRestrictedImportsPath{Name: "import2"},
		}}, []string{}},
		{"import 'foo';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import1"},
			NoRestrictedImportsPath{Name: "import2"},
		}}, []string{}},
		{"import foo from 'foo';", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{Name: "import1"},
				NoRestrictedImportsPath{Name: "import2"},
			},
			Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"import1/private/*", "import2/*", "!import2/good"}},
			},
		}, []string{}},
		{"export { foo } from 'foo';", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{Name: "import1"},
				NoRestrictedImportsPath{Name: "import2"},
			},
			Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"import1/private/*", "import2/*", "!import2/good"}},
			},
		}, []string{}},
		{"import foo from 'foo';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import-foo", Message: "Please use import-bar instead."},
			NoRestrictedImportsPath{Name: "import-baz", Message: "Please use import-quux instead."},
		}}, []string{}},
		{"export { foo } from 'foo';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import-foo", Message: "Please use import-bar instead."},
			NoRestrictedImportsPath{Name: "import-baz", Message: "Please use import-quux instead."},
		}}, []string{}},
		{"import foo from 'foo';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
			Name:        "import-foo",
			Message:     "Please use Bar from /import-bar/baz/ instead.",
			ImportNames: []string{"Bar"},
		}}}, []string{}},
		{
			"export { foo } from 'foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "import-foo",
				Message:     "Please use Bar from /import-bar/baz/ instead.",
				ImportNames: []string{"Bar"},
			}}},
			[]string{},
		},
		{"import foo from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{
				Group:   []string{"import1/private/*"},
				Message: "usage of import1 private modules not allowed.",
			},
			NoRestrictedImportsPattern{
				Group:   []string{"import2/*", "!import2/good"},
				Message: "import2 is deprecated, except the modules in import2/good.",
			},
		}}, []string{}},
		{"export { foo } from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{
				Group:   []string{"import1/private/*"},
				Message: "usage of import1 private modules not allowed.",
			},
			NoRestrictedImportsPattern{
				Group:   []string{"import2/*", "!import2/good"},
				Message: "import2 is deprecated, except the modules in import2/good.",
			},
		}}, []string{}},
		{
			"import foo = require('foo');",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				Message:     "Please use Bar from /import-bar/baz/ instead.",
				ImportNames: []string{"foo"},
			}}},
			[]string{},
		},
		{"import type foo from 'import-foo';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{
				Name:             "import-foo",
				Message:          "Please use import-bar instead.",
				AllowTypeImports: true,
			},
		}}, []string{}},
		{"import type _ = require('import-foo');", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{
				Name:             "import-foo",
				Message:          "Please use import-bar instead.",
				AllowTypeImports: true,
			},
		}}, []string{}},
		{
			"import type { Bar } from 'import-foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:             "import-foo",
				Message:          "Please use Bar from /import-bar/baz/ instead.",
				ImportNames:      []string{"Bar"},
				AllowTypeImports: true,
			}}},
			[]string{},
		},
		{
			"export type { Bar } from 'import-foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:             "import-foo",
				Message:          "Please use Bar from /import-bar/baz/ instead.",
				ImportNames:      []string{"Bar"},
				AllowTypeImports: true,
			}}},
			[]string{},
		},
		{
			"import type foo from 'import1/private/bar';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:            []string{"import1/private/*"},
				Message:          "usage of import1 private modules not allowed.",
				AllowTypeImports: true,
			}}},
			[]string{},
		},
		{
			"export type { foo } from 'import1/private/bar';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:            []string{"import1/private/*"},
				Message:          "usage of import1 private modules not allowed.",
				AllowTypeImports: true,
			}}},
			[]string{},
		},
		{"import type { MyType } from './types';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{
				Group:            []string{"fail"},
				Message:          "Please do not load from 'fail'.",
				AllowTypeImports: true,
			},
		}}, []string{}},
		{
			"\n  import type { foo } from 'import1/private/bar';\n  import type { foo } from 'import2/private/bar';\n\t\t",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:            []string{"import1/private/*"},
					Message:          "usage of import1 private modules not allowed.",
					AllowTypeImports: true,
				},
				NoRestrictedImportsPattern{
					Group:            []string{"import2/private/*"},
					Message:          "usage of import2 private modules not allowed.",
					AllowTypeImports: true,
				},
			}},
			[]string{},
		},
		{
			"import { Bar, type Baz } from \"import/private/bar\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:            []string{"import/private/*"},
				Message:          "Please use 'Baz' from 'import/private/*' as a type only.",
				ImportNames:      []string{"Baz"},
				AllowTypeImports: true,
			}}},
			[]string{},
		},
		{
			"import type { Bar } from \"import/private/bar\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:            []string{"import/private/*"},
				Message:          "Please use 'Baz' from 'import/private/*' as a type only.",
				ImportNames:      []string{"Bar"},
				AllowTypeImports: true,
			}}},
			[]string{},
		},
		{
			"import { Baz, type Bar } from \"import/private/bar\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:            []string{"import/private/*"},
				Message:          "Please use 'Baz' from 'import/private/*' as a type only.",
				ImportNames:      []string{"Bar"},
				AllowTypeImports: true,
			}}},
			[]string{},
		},
		{
			"export { Baz, type Bar } from \"import/private/bar\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:            []string{"import/private/*"},
				Message:          "Please use 'Baz' from 'import/private/*' as a type only.",
				ImportNames:      []string{"Bar"},
				AllowTypeImports: true,
			}}},
			[]string{},
		},
		{
			"import type { Bar } from \"import/private/bar\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:            []string{"import/private/*"},
				Message:          "Please use 'Baz' from 'import/private/*' as a type only.",
				AllowImportNames: []string{"Foo"},
				AllowTypeImports: true,
			}}},
			[]string{},
		},
		{
			"import { Foo, type Bar } from \"import/private/bar\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:            []string{"import/private/*"},
				Message:          "Please use 'Baz' from 'import/private/*' as a type only.",
				AllowImportNames: []string{"Foo"},
				AllowTypeImports: true,
			}}},
			[]string{},
		},
		{
			"export { Baz, type Bar } from \"import/private/bar\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:            []string{"import/private/*"},
				Message:          "Please use 'Baz' from 'import/private/*' as a type only.",
				AllowImportNames: []string{"Baz"},
				AllowTypeImports: true,
			}}},
			[]string{},
		},
		{
			"import { Foo, type Bar } from \"import/private/bar\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:                  []string{"import/private/*"},
				Message:                "Please use 'Baz' from 'import/private/*' as a type only.",
				AllowImportNamePattern: "^Foo",
				AllowTypeImports:       true,
			}}},
			[]string{},
		},
		{
			"export { Baz, type Bar } from \"import/private/bar\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:                  []string{"import/private/*"},
				Message:                "Please use 'Baz' from 'import/private/*' as a type only.",
				AllowImportNamePattern: "^Baz",
				AllowTypeImports:       true,
			}}},
			[]string{},
		},
		{"export { bar, type baz } from \"import-foo\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import-foo", AllowImportNames: []string{"bar"}, AllowTypeImports: true},
		}}, []string{}},
		{
			"\n  import type { foo } from 'import1/private/bar';\n  import type { foo } from 'import2/private/bar';\n\t\t",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Regex:            "import1/.*",
					Message:          "usage of import1 private modules not allowed.",
					AllowTypeImports: true,
				},
				NoRestrictedImportsPattern{
					Regex:            "import2/.*",
					Message:          "usage of import2 private modules not allowed.",
					AllowTypeImports: true,
				},
			}},
			[]string{},
		},
		{
			"import { foo } from 'import1/private';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Regex:            "import1/[A-Z]+",
				Message:          "usage of import1 private modules not allowed.",
				CaseSensitive:    true,
				AllowTypeImports: true,
			}}},
			[]string{},
		},
		{
			"import { type Bar } from 'import-foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:             "import-foo",
				Message:          "Please use Bar from /import-bar/baz/ instead.",
				ImportNames:      []string{"Bar"},
				AllowTypeImports: true,
			}}},
			[]string{},
		},
		{
			"export { type Bar } from 'import-foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:             "import-foo",
				Message:          "Please use Bar from /import-bar/baz/ instead.",
				ImportNames:      []string{"Bar"},
				AllowTypeImports: true,
			}}},
			[]string{},
		},
		{"import Bar = Foo.Bar;", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import-foo", ImportNames: []string{"Bar"}, AllowTypeImports: true},
		}}, []string{}},
		{"export type * from \"foo\";", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "foo", AllowTypeImports: true}},
		}, []string{}},
		{"import type fs = require(\"fs\");", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"f*"}, AllowTypeImports: true},
		}}, []string{}},
		{"export { type bar, baz } from \"foo\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "foo", ImportNames: []string{"bar"}, AllowTypeImports: true},
		}}, []string{}},
		{"import foo from 'import1';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import1"},
			NoRestrictedImportsPath{Name: "import2"},
		}}, []string{"path"}},
		{"import foo = require('import1');", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import1"},
			NoRestrictedImportsPath{Name: "import2"},
		}}, []string{"path"}},
		{"export { foo } from 'import1';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import1"},
			NoRestrictedImportsPath{Name: "import2"},
		}}, []string{"path"}},
		{"import foo from 'import1';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import1"},
			NoRestrictedImportsPath{Name: "import2"},
		}}, []string{"path"}},
		{"export { foo } from 'import1';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import1"},
			NoRestrictedImportsPath{Name: "import2"},
		}}, []string{"path"}},
		{"import foo from 'import1/private/foo';", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{Name: "import1"},
				NoRestrictedImportsPath{Name: "import2"},
			},
			Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"import1/private/*", "import2/*", "!import2/good"}},
			},
		}, []string{"patterns"}},
		{"export { foo } from 'import1/private/foo';", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{Name: "import1"},
				NoRestrictedImportsPath{Name: "import2"},
			},
			Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"import1/private/*", "import2/*", "!import2/good"}},
			},
		}, []string{"patterns"}},
		{"import foo from 'import-foo';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import-foo", Message: "Please use import-bar instead."},
			NoRestrictedImportsPath{Name: "import-baz", Message: "Please use import-quux instead."},
		}}, []string{"pathWithCustomMessage"}},
		{"export { foo } from 'import-foo';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "import-foo", Message: "Please use import-bar instead."},
			NoRestrictedImportsPath{Name: "import-baz", Message: "Please use import-quux instead."},
		}}, []string{"pathWithCustomMessage"}},
		{
			"import { Bar } from 'import-foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "import-foo",
				Message:     "Please use Bar from /import-bar/baz/ instead.",
				ImportNames: []string{"Bar"},
			}}},
			[]string{"importNameWithCustomMessage"},
		},
		{
			"export { Bar } from 'import-foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "import-foo",
				Message:     "Please use Bar from /import-bar/baz/ instead.",
				ImportNames: []string{"Bar"},
			}}},
			[]string{"importNameWithCustomMessage"},
		},
		{"import foo from 'import1/private/foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{
				Group:   []string{"import1/private/*"},
				Message: "usage of import1 private modules not allowed.",
			},
			NoRestrictedImportsPattern{
				Group:   []string{"import2/*", "!import2/good"},
				Message: "import2 is deprecated, except the modules in import2/good.",
			},
		}}, []string{"patternWithCustomMessage"}},
		{
			"export { foo } from 'import1/private/foo';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:   []string{"import1/private/*"},
					Message: "usage of import1 private modules not allowed.",
				},
				NoRestrictedImportsPattern{
					Group:   []string{"import2/*", "!import2/good"},
					Message: "import2 is deprecated, except the modules in import2/good.",
				},
			}},
			[]string{"patternWithCustomMessage"},
		},
		{
			"import 'import-foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "import-foo"}}},
			[]string{"path"},
		},
		{"import 'import-foo';", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "import-foo", AllowTypeImports: true}},
		}, []string{"path"}},
		{"import foo from 'import-foo';", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{
				Name:             "import-foo",
				Message:          "Please use import-bar instead.",
				AllowTypeImports: true,
			},
		}}, []string{"pathWithCustomMessage"}},
		{"import foo = require('import-foo');", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{
				Name:             "import-foo",
				Message:          "Please use import-bar instead.",
				AllowTypeImports: true,
			},
		}}, []string{"pathWithCustomMessage"}},
		{
			"import { Bar } from 'import-foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:             "import-foo",
				Message:          "Please use Bar from /import-bar/baz/ instead.",
				ImportNames:      []string{"Bar"},
				AllowTypeImports: true,
			}}},
			[]string{"importNameWithCustomMessage"},
		},
		{
			"export { Bar } from 'import-foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:             "import-foo",
				Message:          "Please use Bar from /import-bar/baz/ instead.",
				ImportNames:      []string{"Bar"},
				AllowTypeImports: true,
			}}},
			[]string{"importNameWithCustomMessage"},
		},
		{
			"import foo from 'import1/private/bar';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:            []string{"import1/private/*"},
				Message:          "usage of import1 private modules not allowed.",
				AllowTypeImports: true,
			}}},
			[]string{"patternWithCustomMessage"},
		},
		{
			"export { foo } from 'import1/private/bar';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:            []string{"import1/private/*"},
				Message:          "usage of import1 private modules not allowed.",
				AllowTypeImports: true,
			}}},
			[]string{"patternWithCustomMessage"},
		},
		{
			"export { foo } from 'import1/private/bar';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Regex:            "import1/.*",
					Message:          "usage of import1 private modules not allowed.",
					AllowTypeImports: true,
				},
			}},
			[]string{"patternWithCustomMessage"},
		},
		{
			"import { foo } from 'import1/private-package';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Regex:            "import1/private-[a-z]*",
				Message:          "usage of import1 private modules not allowed.",
				CaseSensitive:    true,
				AllowTypeImports: true,
			}}},
			[]string{"patternWithCustomMessage"},
		},
		{
			"export * from 'import1';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "import1"}}},
			[]string{"path"},
		},
		{"import type { InvalidTestCase } from '@typescript-eslint/utils/dist/ts-eslint';", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"@typescript-eslint/utils/dist/*"}},
			},
		}, []string{"patterns"}},
		{"export type { InvalidTestCase } from '@typescript-eslint/utils/dist/ts-eslint';", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"@typescript-eslint/utils/dist/*"}},
			},
		}, []string{"patterns"}},
		{
			"import { Bar, type Baz } from 'import-foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:             "import-foo",
				Message:          "Please use Bar and Baz from /import-bar/baz/ instead.",
				ImportNames:      []string{"Bar", "Baz"},
				AllowTypeImports: true,
			}}},
			[]string{"importNameWithCustomMessage"},
		},
		{
			"export { Bar, type Baz } from 'import-foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:             "import-foo",
				Message:          "Please use Bar and Baz from /import-bar/baz/ instead.",
				ImportNames:      []string{"Bar", "Baz"},
				AllowTypeImports: true,
			}}},
			[]string{"importNameWithCustomMessage"},
		},
		{
			"\n\t\t\t  // Both regular and type imports should still be restricted\n\t\t\t  import { Foo } from 'restricted-path';\n\t\t\t  import type { Bar } from 'restricted-path';\n\t\t\t",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:             "restricted-path",
				Message:          "This import is restricted.",
				AllowTypeImports: false,
			}}},
			[]string{"pathWithCustomMessage", "pathWithCustomMessage"},
		},
		{
			"\n\t\t\t  // Both regular and type imports should still be restricted\n\t\t\t  export { Foo } from 'restricted-path';\n\t\t\t  export type { Bar } from 'restricted-path';\n\t\t\t",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:             "restricted-path",
				Message:          "This export is restricted.",
				AllowTypeImports: false,
			}}},
			[]string{"pathWithCustomMessage", "pathWithCustomMessage"},
		},
		{"import type { bar } from \"mod\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{
				Name:             "mod",
				Message:          "import 'foo' only as type",
				ImportNames:      []string{"foo"},
				AllowTypeImports: true,
			},
			NoRestrictedImportsPath{Name: "mod", Message: "don't import 'bar' at all", ImportNames: []string{"bar"}},
		}}, []string{"importNameWithCustomMessage"}},
		{"export type { bar } from \"mod\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{
				Name:             "mod",
				Message:          "import 'foo' only as type",
				ImportNames:      []string{"foo"},
				AllowTypeImports: true,
			},
			NoRestrictedImportsPath{Name: "mod", Message: "don't import 'bar' at all", ImportNames: []string{"bar"}},
		}}, []string{"importNameWithCustomMessage"}},
		{"import fs = require(\"fs\");", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{Group: []string{"f*"}}},
		}, []string{"patterns"}},
		{"\n\t\t\texport type * from \"foo\";\n\t\t\texport * from \"foo\";\n\t\t\t", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "foo", AllowTypeImports: true}},
		}, []string{"path"}},
		{"\n\t\t\texport { } from \"mod\";\n\t\t\texport type { } from \"mod\";\n\t\t\t", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "mod", AllowTypeImports: true}},
		}, []string{"path"}},
		{"import { baz } from \"foo\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "foo", AllowImportNames: []string{"bar"}, AllowTypeImports: true},
		}}, []string{"allowedImportName"}},
	}
}
