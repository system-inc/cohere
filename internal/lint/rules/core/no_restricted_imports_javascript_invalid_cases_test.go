package core

// Upstream's `invalid` array for its default rule tester; the corpus is described above
// noRestrictedImportsCases.
func noRestrictedImportsJavaScriptInvalidCases() []noRestrictedImportsCase {
	return []noRestrictedImportsCase{
		{
			"import \"fs\"",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "fs"}}},
			[]string{"path"},
		},
		{"import os from \"os \";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "fs"},
			NoRestrictedImportsPath{Name: "crypto "},
			NoRestrictedImportsPath{Name: "stream"},
			NoRestrictedImportsPath{Name: "os"},
		}}, []string{"path"}},
		{
			"import \"foo/bar\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "foo/bar"}}},
			[]string{"path"},
		},
		{
			"import withPaths from \"foo/bar\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "foo/bar"}}},
			[]string{"path"},
		},
		{"import withPatterns from \"foo/bar\";", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{Group: []string{"foo"}}},
		}, []string{"patterns"}},
		{"import withPatterns from \"foo/bar\";", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{Group: []string{"bar"}}},
		}, []string{"patterns"}},
		{"import withPatterns from \"foo/baz\";", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{
				Group:   []string{"foo/*", "!foo/bar"},
				Message: "foo is forbidden, use foo/bar instead",
			},
		}}, []string{"patternWithCustomMessage"}},
		{"import withPatterns from \"foo/baz\";", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{
				Group:   []string{"foo/bar", "foo/baz"},
				Message: "some foo subimports are restricted",
			},
		}}, []string{"patternWithCustomMessage"}},
		{"import withPatterns from \"foo/bar\";", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{Group: []string{"foo/bar"}}},
		}, []string{"patterns"}},
		{"import withPatternsCaseInsensitive from 'foo';", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{Group: []string{"FOO"}}},
		}, []string{"patterns"}},
		{"import withGitignores from \"foo/bar\";", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{Group: []string{"foo/*", "!foo/baz"}}},
		}, []string{"patterns"}},
		{
			"export * from \"fs\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "fs"}}},
			[]string{"path"},
		},
		{
			"export * as ns from \"fs\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "fs"}}},
			[]string{"path"},
		},
		{
			"export {a} from \"fs\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "fs"}}},
			[]string{"path"},
		},
		{"export {foo as b} from \"fs\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "fs", Message: "Don't import 'foo'.", ImportNames: []string{"foo"}},
		}}, []string{"importNameWithCustomMessage"}},
		{"export {'foo' as b} from \"fs\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "fs", Message: "Don't import 'foo'.", ImportNames: []string{"foo"}},
		}}, []string{"importNameWithCustomMessage"}},
		{"export {'foo'} from \"fs\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "fs", Message: "Don't import 'foo'.", ImportNames: []string{"foo"}},
		}}, []string{"importNameWithCustomMessage"}},
		{"export {'👍'} from \"fs\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "fs", Message: "Don't import '👍'.", ImportNames: []string{"👍"}},
		}}, []string{"importNameWithCustomMessage"}},
		{"export {''} from \"fs\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "fs", Message: "Don't import ''.", ImportNames: []string{""}},
		}}, []string{"importNameWithCustomMessage"}},
		{"export * as ns from \"fs\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "fs", Message: "Don't import 'foo'.", ImportNames: []string{"foo"}},
		}}, []string{"everythingWithCustomMessage"}},
		{"import withGitignores from \"foo\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "foo", Message: "Please import from 'bar' instead."},
		}}, []string{"pathWithCustomMessage"}},
		{"import withGitignores from \"bar\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "foo"},
			NoRestrictedImportsPath{Name: "bar", Message: "Please import from 'baz' instead."},
			NoRestrictedImportsPath{Name: "baz"},
		}}, []string{"pathWithCustomMessage"}},
		{"import withGitignores from \"foo\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "foo", Message: "Please import from 'bar' instead."},
		}}, []string{"pathWithCustomMessage"}},
		{
			"import DisallowedObject from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				Message:     "Please import the default import of 'foo' from /bar/ instead.",
				ImportNames: []string{"default"},
			}}},
			[]string{"importNameWithCustomMessage"},
		},
		{
			"import * as All from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				Message:     "Please import 'DisallowedObject' from /bar/ instead.",
				ImportNames: []string{"DisallowedObject"},
			}}},
			[]string{"everythingWithCustomMessage"},
		},
		{"export * from \"foo\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
			Name:        "foo",
			Message:     "Please import 'DisallowedObject' from /bar/ instead.",
			ImportNames: []string{"DisallowedObject"},
		}}}, []string{"everythingWithCustomMessage"}},
		{"export * from \"foo\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "foo", ImportNames: []string{"DisallowedObject1", "DisallowedObject2"}},
		}}, []string{"everything"}},
		{
			"import { DisallowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				Message:     "Please import 'DisallowedObject' from /bar/ instead.",
				ImportNames: []string{"DisallowedObject"},
			}}},
			[]string{"importNameWithCustomMessage"},
		},
		{
			"import { DisallowedObject as AllowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				Message:     "Please import 'DisallowedObject' from /bar/ instead.",
				ImportNames: []string{"DisallowedObject"},
			}}},
			[]string{"importNameWithCustomMessage"},
		},
		{
			"import { 'DisallowedObject' as AllowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{
					Name:        "foo",
					Message:     "Please import 'DisallowedObject' from /bar/ instead.",
					ImportNames: []string{"DisallowedObject"},
				},
			}},
			[]string{"importNameWithCustomMessage"},
		},
		{"import { '👍' as bar } from \"foo\";", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "foo", ImportNames: []string{"👍"}}},
		}, []string{"importName"}},
		{"import { '' as bar } from \"foo\";", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "foo", ImportNames: []string{""}}},
		}, []string{"importName"}},
		{
			"import { AllowedObject, DisallowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				Message:     "Please import 'DisallowedObject' from /bar/ instead.",
				ImportNames: []string{"DisallowedObject"},
			}}},
			[]string{"importNameWithCustomMessage"},
		},
		{
			"import { AllowedObject, DisallowedObject as AllowedObjectTwo } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{
					Name:        "foo",
					Message:     "Please import 'DisallowedObject' from /bar/ instead.",
					ImportNames: []string{"DisallowedObject"},
				},
			}},
			[]string{"importNameWithCustomMessage"},
		},
		{
			"import { AllowedObject, DisallowedObject as AllowedObjectTwo } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				Message:     "Please import 'DisallowedObject' and 'DisallowedObjectTwo' from /bar/ instead.",
				ImportNames: []string{"DisallowedObjectTwo", "DisallowedObject"},
			}}},
			[]string{"importNameWithCustomMessage"},
		},
		{
			"import { AllowedObject, DisallowedObject as AllowedObjectTwo } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				Message:     "Please import 'DisallowedObject' and 'DisallowedObjectTwo' from /bar/ instead.",
				ImportNames: []string{"DisallowedObject", "DisallowedObjectTwo"},
			}}},
			[]string{"importNameWithCustomMessage"},
		},
		{
			"import DisallowedObject, { AllowedObject as AllowedObjectTwo } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{
					Name:        "foo",
					Message:     "Please import the default import of 'foo' from /bar/ instead.",
					ImportNames: []string{"default"},
				},
			}},
			[]string{"importNameWithCustomMessage"},
		},
		{
			"import AllowedObject, { DisallowedObject as AllowedObjectTwo } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{
					Name:        "foo",
					Message:     "Please import 'DisallowedObject' from /bar/ instead.",
					ImportNames: []string{"DisallowedObject"},
				},
			}},
			[]string{"importNameWithCustomMessage"},
		},
		{
			"import AllowedObject, * as AllowedObjectTwo from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				Message:     "Please import 'DisallowedObject' from /bar/ instead.",
				ImportNames: []string{"DisallowedObject"},
			}}},
			[]string{"everythingWithCustomMessage"},
		},
		{
			"import AllowedObject, * as AllowedObjectTwo from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				Message:     "Please import 'DisallowedObject' and 'DisallowedObjectTwo' from /bar/ instead.",
				ImportNames: []string{"DisallowedObject", "DisallowedObjectTwo"},
			}}},
			[]string{"everythingWithCustomMessage"},
		},
		{"import { DisallowedObjectOne, DisallowedObjectTwo, AllowedObject } from \"foo\";", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:        "foo",
				ImportNames: []string{"DisallowedObjectOne", "DisallowedObjectTwo"},
			}},
		}, []string{"importName", "importName"}},
		{
			"import { DisallowedObjectOne, DisallowedObjectTwo, AllowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{
					Name:        "foo",
					Message:     "Please import this module from /bar/ instead.",
					ImportNames: []string{"DisallowedObjectOne", "DisallowedObjectTwo"},
				},
			}},
			[]string{"importNameWithCustomMessage", "importNameWithCustomMessage"},
		},
		{"import { AllowedObject, DisallowedObject as Bar } from \"foo\";", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{Name: "foo", ImportNames: []string{"DisallowedObject"}},
			},
		}, []string{"importName"}},
		{"import foo, { bar } from 'mod';", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "mod", ImportNames: []string{"bar"}}},
		}, []string{"importName"}},
		{
			"import { Image, Text, ScrollView } from 'react-native'",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{
					Name:        "react-native",
					Message:     "import Text from ui/_components instead",
					ImportNames: []string{"Text"},
				},
				NoRestrictedImportsPath{
					Name:        "react-native",
					Message:     "import TextInput from ui/_components instead",
					ImportNames: []string{"TextInput"},
				},
				NoRestrictedImportsPath{
					Name:        "react-native",
					Message:     "import View from ui/_components instead ",
					ImportNames: []string{"View"},
				},
				NoRestrictedImportsPath{
					Name:        "react-native",
					Message:     "import ScrollView from ui/_components instead",
					ImportNames: []string{"ScrollView"},
				},
				NoRestrictedImportsPath{
					Name:        "react-native",
					Message:     "import KeyboardAvoidingView from ui/_components instead",
					ImportNames: []string{"KeyboardAvoidingView"},
				},
				NoRestrictedImportsPath{
					Name:        "react-native",
					Message:     "import ImageBackground from ui/_components instead",
					ImportNames: []string{"ImageBackground"},
				},
				NoRestrictedImportsPath{
					Name:        "react-native",
					Message:     "import Image from ui/_components instead",
					ImportNames: []string{"Image"},
				},
			}},
			[]string{"importNameWithCustomMessage", "importNameWithCustomMessage", "importNameWithCustomMessage"},
		},
		{"import { foo, bar, baz } from 'mod'", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "mod", Message: "Import foo from qux instead.", ImportNames: []string{"foo"}},
			NoRestrictedImportsPath{Name: "mod", Message: "Import baz from qux instead.", ImportNames: []string{"baz"}},
		}}, []string{"importNameWithCustomMessage", "importNameWithCustomMessage"}},
		{"import { foo, bar, baz, qux } from 'mod'", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{
				Name:        "mod",
				Message:     "Use `barbaz` instead of `bar`.",
				ImportNames: []string{"bar"},
			},
			NoRestrictedImportsPath{
				Name:        "mod",
				Message:     "Don't use 'foo' and `qux` from 'mod'.",
				ImportNames: []string{"foo", "qux"},
			},
		}}, []string{"importNameWithCustomMessage", "importNameWithCustomMessage", "importNameWithCustomMessage"}},
		{"import { foo, bar, baz, qux } from 'mod'", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{
				Name:        "mod",
				Message:     "Don't use 'foo' or 'baz' from 'mod'.",
				ImportNames: []string{"foo", "baz"},
			},
			NoRestrictedImportsPath{
				Name:        "mod",
				Message:     "Don't use 'a' or 'c' from 'mod'.",
				ImportNames: []string{"a", "c"},
			},
			NoRestrictedImportsPath{
				Name:        "mod",
				Message:     "Use 'b' or `bar` from 'quux/mod' instead.",
				ImportNames: []string{"b", "bar"},
			},
		}}, []string{"importNameWithCustomMessage", "importNameWithCustomMessage", "importNameWithCustomMessage"}},
		{"import * as mod from 'mod'", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "mod", Message: "Import foo from qux instead.", ImportNames: []string{"foo"}},
			NoRestrictedImportsPath{Name: "mod", Message: "Import bar from qux instead.", ImportNames: []string{"bar"}},
		}}, []string{"everythingWithCustomMessage", "everythingWithCustomMessage"}},
		{"import { foo } from 'mod'", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "mod"},
			NoRestrictedImportsPath{Name: "mod", Message: "Import bar from qux instead.", ImportNames: []string{"bar"}},
		}}, []string{"path"}},
		{"import { bar } from 'mod'", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "mod"},
			NoRestrictedImportsPath{Name: "mod", Message: "Import bar from qux instead.", ImportNames: []string{"bar"}},
		}}, []string{"path", "importNameWithCustomMessage"}},
		{"import foo, { bar } from 'mod';", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "mod", ImportNames: []string{"default"}}},
		}, []string{"importName"}},
		{"import foo, * as bar from 'mod';", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "mod", ImportNames: []string{"default"}}},
		}, []string{"importName", "everything"}},
		{
			"import * as bar from 'foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "foo"}}},
			[]string{"path"},
		},
		{"import { a, a as b } from 'mod';", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "mod", ImportNames: []string{"a"}}},
		}, []string{"importName", "importName"}},
		{"export { x as y, x as z } from 'mod';", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "mod", ImportNames: []string{"x"}}},
		}, []string{"importName", "importName"}},
		{"import foo, { default as bar } from 'mod';", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "mod", ImportNames: []string{"default"}}},
		}, []string{"importName", "importName"}},
		{
			"import relative from '../foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "../foo"}}},
			[]string{"path"},
		},
		{
			"import relativeWithPaths from '../foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "../foo"}}},
			[]string{"path"},
		},
		{"import relativeWithPatterns from '../foo';", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{Group: []string{"../foo"}}},
		}, []string{"patterns"}},
		{
			"import absolute from '/foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "/foo"}}},
			[]string{"path"},
		},
		{
			"import absoluteWithPaths from '/foo';",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{Name: "/foo"}}},
			[]string{"path"},
		},
		{"import absoluteWithPatterns from '/foo';", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{Group: []string{"foo"}}},
		}, []string{"patterns"}},
		{"import absoluteWithPatterns from '#foo/bar';", NoRestrictedImportsOptions{
			Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{Group: []string{"\\#foo"}}},
		}, []string{"patterns"}},
		{
			"import { Foo } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"**/my/relative-module"}, ImportNames: []string{"Foo"}},
			}},
			[]string{"patternAndImportName"},
		},
		{
			"import { Foo, Bar } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:       []string{"**/my/relative-module"},
				Message:     "Import from @/utils instead.",
				ImportNames: []string{"Foo", "Bar"},
			}}},
			[]string{"patternAndImportNameWithCustomMessage", "patternAndImportNameWithCustomMessage"},
		},
		{
			"import * as All from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"**/my/relative-module"}, ImportNames: []string{"Foo"}},
			}},
			[]string{"patternAndEverything"},
		},
		{
			"import * as AllWithCustomMessage from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:       []string{"**/my/relative-module"},
					Message:     "Import from @/utils instead.",
					ImportNames: []string{"Foo"},
				},
			}},
			[]string{"patternAndEverythingWithCustomMessage"},
		},
		{"import * as All from 'foo-bar-baz';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"**"}, ImportNames: []string{"Foo", "Bar"}},
		}}, []string{"patternAndEverything"}},
		{
			"import * as AllWithCustomMessage from 'foo-bar-baz';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:       []string{"**/*-*-baz"},
					Message:     "Use only 'Baz'.",
					ImportNames: []string{"Foo", "Bar"},
				},
			}},
			[]string{"patternAndEverythingWithCustomMessage"},
		},
		{"import def, * as ns from 'mod';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"mod"}, ImportNames: []string{"default"}},
		}}, []string{"patternAndImportName", "patternAndEverything"}},
		{"import Foo from 'mod';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"mod"}, ImportNames: []string{"default"}},
		}}, []string{"patternAndImportName"}},
		{"import { Foo } from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, ImportNamePattern: "^Foo"},
		}}, []string{"patternAndImportName"}},
		{"import { Foo as Bar } from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, ImportNamePattern: "^Foo"},
		}}, []string{"patternAndImportName"}},
		{"import Foo, { Bar } from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, ImportNamePattern: "^(Foo|Bar)"},
		}}, []string{"patternAndImportName"}},
		{
			"import { Foo } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"**/my/relative-module"}, ImportNamePattern: "^Foo"},
			}},
			[]string{"patternAndImportName"},
		},
		{
			"import { FooBar } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"**/my/relative-module"}, ImportNamePattern: "^Foo"},
			}},
			[]string{"patternAndImportName"},
		},
		{
			"import Foo, { Bar } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"**/my/relative-module"}, ImportNamePattern: "^Foo|^Bar"},
			}},
			[]string{"patternAndImportName"},
		},
		{
			"import { Foo, Bar } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"**/my/relative-module"}, ImportNamePattern: "^(Foo|Bar)"},
			}},
			[]string{"patternAndImportName", "patternAndImportName"},
		},
		{"import * as Foo from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, ImportNamePattern: "^Foo"},
		}}, []string{"patternAndEverythingWithRegexImportName"}},
		{
			"import * as All from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"**/my/relative-module"}, ImportNamePattern: "^Foo"},
			}},
			[]string{"patternAndEverythingWithRegexImportName"},
		},
		{
			"import * as AllWithCustomMessage from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:             []string{"**/my/relative-module"},
					Message:           "Import from @/utils instead.",
					ImportNamePattern: "^Foo",
				},
			}},
			[]string{"patternAndEverythingWithRegexImportNameAndCustomMessage"},
		},
		{
			"import * as AllWithCustomMessage from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:             []string{"**/my/relative-module"},
				Message:           "Import from @/utils instead.",
				ImportNames:       []string{"Foo"},
				ImportNamePattern: "^Foo",
			}}},
			[]string{"patternAndEverythingWithCustomMessage"},
		},
		{
			"import { Foo } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:             []string{"**/my/relative-module"},
					ImportNames:       []string{"Foo"},
					ImportNamePattern: "^Foo",
				},
			}},
			[]string{"patternAndImportName"},
		},
		{
			"import { Foo } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:             []string{"**/my/relative-module"},
					ImportNames:       []string{"Foo", "Bar"},
					ImportNamePattern: "^Foo",
				},
			}},
			[]string{"patternAndImportName"},
		},
		{
			"import { Foo } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:             []string{"**/my/relative-module"},
					ImportNames:       []string{"Bar"},
					ImportNamePattern: "^Foo",
				},
			}},
			[]string{"patternAndImportName"},
		},
		{
			"import { Foo } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:             []string{"**/my/relative-module"},
					ImportNames:       []string{"Foo"},
					ImportNamePattern: "^Bar",
				},
			}},
			[]string{"patternAndImportName"},
		},
		{
			"import { Foo, Bar } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:             []string{"**/my/relative-module"},
					ImportNames:       []string{"Foo"},
					ImportNamePattern: "^Bar",
				},
			}},
			[]string{"patternAndImportName", "patternAndImportName"},
		},
		{"export { Foo } from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, ImportNamePattern: "^Foo"},
		}}, []string{"patternAndImportName"}},
		{"export { Foo as Bar } from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, ImportNamePattern: "^Foo"},
		}}, []string{"patternAndImportName"}},
		{"export { Foo } from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, ImportNames: []string{"Bar"}, ImportNamePattern: "^Foo"},
		}}, []string{"patternAndImportName"}},
		{"export * from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, ImportNamePattern: "^Foo"},
		}}, []string{"patternAndEverythingWithRegexImportName"}},
		{"export { Bar } from 'foo';", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo"}, AllowImportNamePattern: "^Foo"},
		}}, []string{"allowedImportNamePattern"}},
		{
			"export { Bar } from 'foo';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:                  []string{"foo"},
				Message:                "Only imports that match the pattern '/^Foo/u' are allowed to be imported from 'foo'.",
				AllowImportNamePattern: "^Foo",
			}}},
			[]string{"allowedImportNamePatternWithCustomMessage"},
		},
		{"import { AllowedObject, DisallowedObject } from \"foo\";", NoRestrictedImportsOptions{
			Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{Name: "foo", AllowImportNames: []string{"AllowedObject"}},
			},
		}, []string{"allowedImportName"}},
		{
			"import { AllowedObject, DisallowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:             "foo",
				Message:          "Only 'AllowedObject' is allowed to be imported from 'foo'.",
				AllowImportNames: []string{"AllowedObject"},
			}}},
			[]string{"allowedImportNameWithCustomMessage"},
		},
		{"import { GoodThing, BadThing } from \"foo\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "foo", AllowImportNames: []string{"GoodThing", "AlsoGood"}},
		}}, []string{"allowedImportName"}},
		{
			"import { GoodThing, SomethingBad } from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
				NoRestrictedImportsPath{
					Name:             "foo",
					Message:          "Only good stuff allowed.",
					AllowImportNames: []string{"GoodThing", "AlsoGood"},
				},
			}},
			[]string{"allowedImportNameWithCustomMessage"},
		},
		{
			"import { AllowedObject, DisallowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"foo"}, AllowImportNames: []string{"AllowedObject"}},
			}},
			[]string{"allowedImportName"},
		},
		{
			"import { AllowedObject, DisallowedObject } from \"foo\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:            []string{"foo"},
				Message:          "Only 'AllowedObject' is allowed to be imported from 'foo'.",
				AllowImportNames: []string{"AllowedObject"},
			}}},
			[]string{"allowedImportNameWithCustomMessage"},
		},
		{
			"import { foo, bar, baz, qux } from \"foo-bar-baz\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:            []string{"foo-bar-baz"},
					AllowImportNames: []string{"foo", "bar", "baz"},
				},
			}},
			[]string{"allowedImportName"},
		},
		{
			"import { Allowed1, Disallowed, Allowed2 } from \"foo\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:            []string{"foo"},
					Message:          "Fix this please.",
					AllowImportNames: []string{"Allowed1", "Allowed2"},
				},
			}},
			[]string{"allowedImportNameWithCustomMessage"},
		},
		{"import * as AllowedObject from \"foo\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "foo", AllowImportNames: []string{"AllowedObject"}},
		}}, []string{"everythingWithAllowImportNames"}},
		{
			"import * as AllowedObject from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:             "foo",
				Message:          "Only 'AllowedObject' is allowed to be imported from 'foo'.",
				AllowImportNames: []string{"AllowedObject"},
			}}},
			[]string{"everythingWithAllowImportNamesAndCustomMessage"},
		},
		{"import * as AllowedObject from \"foo\";", NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{
			NoRestrictedImportsPath{Name: "foo", AllowImportNames: []string{"AllowedObject", "AnotherObject"}},
		}}, []string{"everythingWithAllowImportNames"}},
		{
			"import * as AllowedObject from \"foo\";",
			NoRestrictedImportsOptions{Paths: []NoRestrictedImportsPath{NoRestrictedImportsPath{
				Name:             "foo",
				Message:          "Nothing else.",
				AllowImportNames: []string{"AllowedObject", "AnotherObject"},
			}}},
			[]string{"everythingWithAllowImportNamesAndCustomMessage"},
		},
		{
			"import * as AllowedObject from \"foo/bar\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"foo/*"}, AllowImportNames: []string{"AllowedObject"}},
			}},
			[]string{"everythingWithAllowImportNames"},
		},
		{
			"import * as AllowedObject from \"foo/bar\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:            []string{"foo/*"},
				Message:          "Only 'AllowedObject' is allowed to be imported from 'foo'.",
				AllowImportNames: []string{"AllowedObject"},
			}}},
			[]string{"everythingWithAllowImportNamesAndCustomMessage"},
		},
		{"import * as AllFooBar from \"foo/bar\";", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Group: []string{"foo/*"}, AllowImportNames: []string{"Foo", "Bar"}},
			NoRestrictedImportsPattern{
				Group:            []string{"*/bar"},
				Message:          "Good luck!",
				AllowImportNames: []string{"Foo", "Bar"},
			},
		}}, []string{"everythingWithAllowImportNames", "everythingWithAllowImportNamesAndCustomMessage"}},
		{
			"import * as AllowedObject from \"foo/bar\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Group: []string{"foo/*"}, AllowImportNamePattern: "^Allow"},
			}},
			[]string{"everythingWithAllowedImportNamePattern"},
		},
		{
			"import * as AllowedObject from \"foo/bar\";",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{NoRestrictedImportsPattern{
				Group:                  []string{"foo/*"},
				Message:                "Only import names starting with 'Allow' are allowed to be imported from 'foo'.",
				AllowImportNamePattern: "^Allow",
			}}},
			[]string{"everythingWithAllowedImportNamePatternWithCustomMessage"},
		},
		{"import withPatterns from \"foo/baz\";", NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
			NoRestrictedImportsPattern{Regex: "foo/(?!bar)", Message: "foo is forbidden, use bar instead"},
		}}, []string{"patternWithCustomMessage"}},
		{
			"import withPatternsCaseSensitive from 'FOO';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Regex:         "FOO",
					Message:       "foo is forbidden, use bar instead",
					CaseSensitive: true,
				},
			}},
			[]string{"patternWithCustomMessage"},
		},
		{
			"import { Foo } from '../../my/relative-module';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Regex: "my/relative-module", ImportNamePattern: "^Foo"},
			}},
			[]string{"patternAndImportName"},
		},
		{
			"import withPatternsCaseSensitive from 'foo';",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{
					Group:         []string{"FOO"},
					Message:       "foo is forbidden, use bar instead",
					CaseSensitive: false,
				},
			}},
			[]string{"patternWithCustomMessage"},
		},
		{
			"\n        // error\n        import { Foo_Enum } from '@app/api';\n        import { Bar_Enum } from '@app/api/bar';\n        import { Baz_Enum } from '@app/api/baz';\n        import { B_Enum } from '@app/api/enums/foo';\n\n        // no error\n        import { C_Enum } from '@app/api/enums';\n        ",
			NoRestrictedImportsOptions{Patterns: []NoRestrictedImportsPattern{
				NoRestrictedImportsPattern{Regex: "@app/(?!(api/enums$)).*", ImportNamePattern: "_Enum$"},
			}},
			[]string{"patternAndImportName", "patternAndImportName", "patternAndImportName", "patternAndImportName"},
		},
	}
}
