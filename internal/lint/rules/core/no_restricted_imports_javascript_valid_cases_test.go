package core

// Upstream's `valid` array for its default rule tester, the one row marked inside it reporting; the
// corpus is described above noRestrictedImportsCases.
func noRestrictedImportsJavaScriptValidCases() []noRestrictedImportsCase {
	return []noRestrictedImportsCase{
		{"import os from \"os\";", NoRestrictedImportsOptions{}, []string{}},
		{
			"import os from \"os\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "osx"}}},
			[]string{},
		},
		{
			"import fs from \"fs\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "crypto"}}},
			[]string{},
		},
		{"import path from \"path\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "crypto"},
			NoRestrictedImportsPath{Name: "stream"},
			NoRestrictedImportsPath{Name: "os"},
		}}, []string{}},
		{"import async from \"async\";", NoRestrictedImportsOptions{}, []string{}},
		{
			"import \"foo\"",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "crypto"}}},
			[]string{},
		},
		{
			"import \"foo/bar\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "foo"}}},
			[]string{},
		},
		{"import withPaths from \"foo/bar\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "foo"},
			NoRestrictedImportsPath{Name: "bar"},
		}}, []string{}},
		{"import withPatterns from \"foo/bar\";", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{Group: []string{"foo/c*"}}},
		}, []string{}},
		{
			"import foo from 'foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "../foo"}}},
			[]string{},
		},
		{
			"import foo from 'foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "../foo"}}},
			[]string{},
		},
		{"import foo from 'foo';", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{Group: []string{"../foo"}}},
		}, []string{}},
		{
			"import foo from 'foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "/foo"}}},
			[]string{},
		},
		{
			"import foo from 'foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "/foo"}}},
			[]string{},
		},
		{"import relative from '../foo';", NoRestrictedImportsOptions{}, []string{}},
		{
			"import relative from '../foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "../notFoo"}}},
			[]string{},
		},
		{
			"import relativeWithPaths from '../foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "../notFoo"}}},
			[]string{},
		},
		{"import relativeWithPatterns from '../foo';", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{Group: []string{"notFoo"}}},
		}, []string{}},
		{"import absolute from '/foo';", NoRestrictedImportsOptions{}, []string{}},
		{
			"import absolute from '/foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "/notFoo"}}},
			[]string{},
		},
		{
			"import absoluteWithPaths from '/foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "/notFoo"}}},
			[]string{},
		},
		{"import absoluteWithPatterns from '/foo';", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{Group: []string{"notFoo"}}},
		}, []string{}},
		{"import withPatternsAndPaths from \"foo/bar\";", NoRestrictedImportsOptions{
			Paths:    []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "foo"}},
			Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{Group: []string{"foo/c*"}}},
		}, []string{}},
		{"import withGitignores from \"foo/bar\";", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{Group: []string{"foo/*", "!foo/bar"}}},
		}, []string{}},
		{"import withPatterns from \"foo/bar\";", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{
				Group:   []string{"foo/*", "!foo/bar"},
				Message: "foo is forbidden, use bar instead",
			},
		}}, []string{}},
		{
			"import withPatternsCaseSensitive from 'foo';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:         []string{"FOO"},
					Message:       "foo is forbidden, use bar instead",
					CaseSensitive: true,
				},
			}},
			[]string{},
		},
		{"import AllowedObject from \"foo\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "foo", ImportNames: []string{"DisallowedObject"}},
		}}, []string{}},
		{"import DisallowedObject from \"foo\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "foo", ImportNames: []string{"DisallowedObject"}},
		}}, []string{}},
		{
			"import * as DisallowedObject from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "bar",
				Message:     "Please import 'DisallowedObject' from /bar/ instead.",
				ImportNames: []string{"DisallowedObject"},
			}}},
			[]string{},
		},
		{
			"import { AllowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				Message:     "Please import 'DisallowedObject' from /bar/ instead.",
				ImportNames: []string{"DisallowedObject"},
			}}},
			[]string{},
		},
		{
			"import { 'AllowedObject' as bar } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				Message:     "Please import 'DisallowedObject' from /bar/ instead.",
				ImportNames: []string{"DisallowedObject"},
			}}},
			[]string{},
		},
		{"import { ' ' as bar } from \"foo\";", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "foo", ImportNames: []string{""}}},
		}, []string{}},
		{"import { '' as bar } from \"foo\";", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "foo", ImportNames: []string{" "}}},
		}, []string{}},
		{
			"import { DisallowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "bar",
				Message:     "Please import 'DisallowedObject' from /bar/ instead.",
				ImportNames: []string{"DisallowedObject"},
			}}},
			[]string{},
		},
		{
			"import { AllowedObject as DisallowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				Message:     "Please import 'DisallowedObject' from /bar/ instead.",
				ImportNames: []string{"DisallowedObject"},
			}}},
			[]string{},
		},
		{
			"import { 'AllowedObject' as DisallowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{
					Name:        "foo",
					Message:     "Please import 'DisallowedObject' from /bar/ instead.",
					ImportNames: []string{"DisallowedObject"},
				},
			}},
			[]string{},
		},
		{
			"import { AllowedObject, AllowedObjectTwo } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				Message:     "Please import 'DisallowedObject' from /bar/ instead.",
				ImportNames: []string{"DisallowedObject"},
			}}},
			[]string{},
		},
		{
			"import { AllowedObject, AllowedObjectTwo  as DisallowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{
					Name:        "foo",
					Message:     "Please import 'DisallowedObject' from /bar/ instead.",
					ImportNames: []string{"DisallowedObject"},
				},
			}},
			[]string{},
		},
		{
			"import AllowedObjectThree, { AllowedObject as AllowedObjectTwo } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{
					Name:        "foo",
					Message:     "Please import 'DisallowedObject' from /bar/ instead.",
					ImportNames: []string{"DisallowedObject"},
				},
			}},
			[]string{},
		},
		{
			"import AllowedObject, { AllowedObjectTwo as DisallowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{
					Name:        "foo",
					Message:     "Please import 'DisallowedObject' from /bar/ instead.",
					ImportNames: []string{"DisallowedObject"},
				},
			}},
			[]string{},
		},
		{
			"import AllowedObject, { AllowedObjectTwo as DisallowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				Message:     "Please import 'DisallowedObject' and 'DisallowedObjectTwo' from /bar/ instead.",
				ImportNames: []string{"DisallowedObject", "DisallowedObjectTwo"},
			}}},
			[]string{},
		},
		{
			"import AllowedObject, * as DisallowedObject from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "bar",
				Message:     "Please import 'DisallowedObject' from /bar/ instead.",
				ImportNames: []string{"DisallowedObject"},
			}}},
			[]string{},
		},
		{"import \"foo\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
			Name:        "foo",
			Message:     "Please import 'DisallowedObject' and 'DisallowedObjectTwo' from /bar/ instead.",
			ImportNames: []string{"DisallowedObject", "DisallowedObjectTwo"},
		}}}, []string{}},
		// The one row in this corpus whose expectation is not what the oracle answered, and the
		// reason is the oracle rather than the rule. Its source carries an `// eslint-disable-line`
		// comment, so ESLint's directive layer removed the finding after the rule produced it.
		// Measured both ways through the installed build: with the comment the Linter answers `[]`,
		// and with the same source minus the comment it answers `["importName"]`. cohere applies
		// suppression outside the rule, so the rule's own verdict is the one asserted here.
		{
			"import {\nAllowedObject,\nDisallowedObject, // eslint-disable-line\n} from \"foo\";",
			NoRestrictedImportsOptions{
				Paths: []NoRestrictedImportsPath{
					NoRestrictedImportsPath{Name: "foo", ImportNames: []string{"DisallowedObject"}},
				},
			},
			[]string{"importName"},
		},
		{
			"export * from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "bar"}}},
			[]string{},
		},
		{"export * from \"foo\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "bar", ImportNames: []string{"DisallowedObject"}},
		}}, []string{}},
		{"export { 'AllowedObject' } from \"foo\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "foo", ImportNames: []string{"DisallowedObject"}},
		}}, []string{}},
		{"export { 'AllowedObject' as DisallowedObject } from \"foo\";", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{Name: "foo", ImportNames: []string{"DisallowedObject"}},
			},
		}, []string{}},
		{
			"import { Bar } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"**/my/relative-module"}, ImportNames: []string{"Foo"}},
			}},
			[]string{},
		},
		{
			"import Foo from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"**/my/relative-module"}, ImportNames: []string{"Foo"}},
			}},
			[]string{},
		},
		{"import Foo from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, ImportNamePattern: "^Foo"},
		}}, []string{}},
		{"import Foo from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, ImportNames: []string{"Foo"}, ImportNamePattern: "^Foo"},
		}}, []string{}},
		{
			"import Foo from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"**/my/relative-module"}, ImportNamePattern: "^Foo"},
			}},
			[]string{},
		},
		{
			"import { Bar } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"**/my/relative-module"}, ImportNamePattern: "^Foo"},
			}},
			[]string{},
		},
		{
			"import { Bar as Foo } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"**/my/relative-module"}, ImportNamePattern: "^Foo"},
			}},
			[]string{},
		},
		{
			"import { Bar as Foo } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:             []string{"**/my/relative-module"},
					ImportNames:       []string{"Foo"},
					ImportNamePattern: "^Foo",
				},
			}},
			[]string{},
		},
		{
			"import Foo, { Baz as Bar } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"**/my/relative-module"}, ImportNamePattern: "^(Foo|Bar)"},
			}},
			[]string{},
		},
		{
			"import Foo, { Baz as Bar } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:             []string{"**/my/relative-module"},
					ImportNames:       []string{"Foo"},
					ImportNamePattern: "^Bar",
				},
			}},
			[]string{},
		},
		{"export { Bar } from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, ImportNamePattern: "^Foo"},
		}}, []string{}},
		{"export { Bar as Foo } from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, ImportNamePattern: "^Foo"},
		}}, []string{}},
		{
			"import { AllowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:             "foo",
				Message:          "Please import anything except 'AllowedObject' from /bar/ instead.",
				AllowImportNames: []string{"AllowedObject"},
			}}},
			[]string{},
		},
		{"import { foo } from 'foo';", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "foo", AllowImportNames: []string{"foo"}}},
		}, []string{}},
		{"import { foo } from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, AllowImportNames: []string{"foo"}},
		}}, []string{}},
		{"export { bar } from 'foo';", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "foo", AllowImportNames: []string{"bar"}}},
		}, []string{}},
		{"export { bar } from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, AllowImportNames: []string{"bar"}},
		}}, []string{}},
		{"import { Foo } from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, AllowImportNamePattern: "^Foo"},
		}}, []string{}},
		{"import withPatterns from \"foo/bar\";", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Regex: "foo/(?!bar)", Message: "foo is forbidden, use bar instead"},
		}}, []string{}},
		{
			"import withPatternsCaseSensitive from 'foo';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Regex:         "FOO",
					Message:       "foo is forbidden, use bar instead",
					CaseSensitive: true,
				},
			}},
			[]string{},
		},
		{
			"import Foo from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Regex: "my/relative-module", ImportNamePattern: "^Foo"},
			}},
			[]string{},
		},
		{
			"import { Bar } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Regex: "my/relative-module", ImportNamePattern: "^Foo"},
			}},
			[]string{},
		},
	}
}
