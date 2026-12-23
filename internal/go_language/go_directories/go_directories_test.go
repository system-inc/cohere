package go_directories

import (
	"slices"
	"testing"
)

// Each role as go's walk decides it, from the name alone where the name decides, and from the entries the directory
// holds only after: go.mod first, then `.git`, so a caller is asked only what the walk would have looked at. The
// census's own tests hold the walk built on it to go's answers over a written tree.
func TestRoleOf(test *testing.T) {
	test.Parallel()
	directives := []string{"./generated", "scratch"}
	cases := []struct {
		moduleRelative string
		entries        []string
		want           Role
		// asked are the names holds is asked for, in order.
		asked []string
	}{
		{"source", nil, PartOfModule, []string{"go.mod", ".git"}},
		{"source/inner", []string{".git"}, RepositoryOfItsOwn, []string{"go.mod", ".git"}},
		{"tools", []string{"go.mod", ".git"}, NotPartOfModule, []string{"go.mod"}},
		{"source/testdata", nil, NotPartOfModule, nil},
		{".cache", nil, NotPartOfModule, nil},
		{"source/_scratch", nil, NotPartOfModule, nil},
		// A vendor directory's own files are a package, and nothing below it is.
		{"vendor", nil, PartOfModule, []string{"go.mod", ".git"}},
		{"vendor/example.com", nil, NotPartOfModule, nil},
		// An anchored directive names its path at the module's root, and any other names it at every depth.
		{"generated", nil, NotPartOfModule, nil},
		{"generated/inner", nil, NotPartOfModule, nil},
		{"source/generated", nil, PartOfModule, []string{"go.mod", ".git"}},
		{"source/scratch/inner", nil, NotPartOfModule, nil},
	}
	for _, testCase := range cases {
		var asked []string
		got := RoleOf(testCase.moduleRelative, directives, func(name string) bool {
			asked = append(asked, name)
			return slices.Contains(testCase.entries, name)
		})
		if got != testCase.want {
			test.Errorf("%s is %s, want %s", testCase.moduleRelative, got, testCase.want)
		}
		if !slices.Equal(asked, testCase.asked) {
			test.Errorf("%s asked holds for %v, want %v", testCase.moduleRelative, asked, testCase.asked)
		}
	}
}

// go hands each of these to another compiler, by the case of its extension as go/build reads it: `.S` is the C
// compiler's and `.s` Go's own assembler's. An object holds no lines, and a name go reads nothing of is none of them.
func TestReadsForeign(test *testing.T) {
	test.Parallel()
	for _, name := range []string{"a.c", "a.cc", "a.cpp", "a.cxx", "a.m", "a.h", "a.hh", "a.hpp", "a.hxx", "a.f", "a.F",
		"a.for", "a.f90", "a.S", "a.sx", "a.swig", "a.swigcxx", "a_test.h"} {
		if !ReadsForeign(name) {
			test.Errorf("ReadsForeign(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"a.go", "a.s", "a.syso", "a.C", "a.H", "a.txt", "h", "_a.h", ".a.c"} {
		if ReadsForeign(name) {
			test.Errorf("ReadsForeign(%q) = true, want false", name)
		}
	}
}

// go reads a `.go` file as source unless its name starts with `_` or `.`.
func TestReadsSource(test *testing.T) {
	test.Parallel()
	for name, want := range map[string]bool{
		"parser.go":      true,
		"parser_test.go": true,
		"_parser.go":     false,
		".parser.go":     false,
		"parser.ts":      false,
		"go.mod":         false,
	} {
		if got := ReadsSource(name); got != want {
			test.Errorf("ReadsSource(%q) = %t, want %t", name, got, want)
		}
	}
}
