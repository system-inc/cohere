package next_js

import "testing"

// Each App Router convention is told by its punctuation, and a folder that only resembles one, or a private folder
// whose underscore opts it out of routing, is the project's own name.
func TestIsRoutingFolder(test *testing.T) {
	test.Parallel()
	cases := []struct {
		folder string
		want   bool
	}{
		{"[id]", true},
		{"[entityKey]", true},
		{"[...notFound]", true},
		{"[[...slug]]", true},
		{"(os-layout)", true},
		{"(mainlayout)", true},
		{"(.)photo", true},
		{"(..)photo", true},
		{"(..)(..)photo", true},
		{"(...)photo", true},
		{"@modal", true},
		{"_components", false},
		{"components", false},
		{"[unclosed", false},
		{"closed]", false},
		{"profile-images", false},
		{"", false},
	}
	for _, testCase := range cases {
		if got := IsRoutingFolder(testCase.folder); got != testCase.want {
			test.Errorf("IsRoutingFolder(%q) = %t, want %t", testCase.folder, got, testCase.want)
		}
	}
}

// A dynamic segment is read in each of its three spellings, and anything else, a group, a slot, a private folder or
// brackets holding nothing, is none.
func TestDynamicSegment(test *testing.T) {
	test.Parallel()
	cases := []struct {
		folder    string
		opening   string
		parameter string
		closing   string
		dynamic   bool
	}{
		{"[id]", "[", "id", "]", true},
		{"[entityKey]", "[", "entityKey", "]", true},
		{"[...notFound]", "[...", "notFound", "]", true},
		{"[[...slug]]", "[[...", "slug", "]]", true},
		{"[entity_key]", "[", "entity_key", "]", true},
		{"[]", "", "", "", false},
		{"[[...]]", "", "", "", false},
		{"(os-layout)", "", "", "", false},
		{"@modal", "", "", "", false},
		{"_components", "", "", "", false},
		{"[unclosed", "", "", "", false},
	}
	for _, testCase := range cases {
		opening, parameter, closing, dynamic := DynamicSegment(testCase.folder)
		if opening != testCase.opening || parameter != testCase.parameter || closing != testCase.closing ||
			dynamic != testCase.dynamic {
			test.Errorf("DynamicSegment(%q) = %q, %q, %q, %t, want %q, %q, %q, %t", testCase.folder, opening,
				parameter, closing, dynamic, testCase.opening, testCase.parameter, testCase.closing, testCase.dynamic)
		}
	}
}

// A route group is read as the name inside its parentheses, and an intercepting route, which opens with one too, is
// no group.
func TestRouteGroup(test *testing.T) {
	test.Parallel()
	cases := []struct {
		folder string
		name   string
		group  bool
	}{
		{"(os-layout)", "os-layout", true},
		{"(mainLayout)", "mainLayout", true},
		{"(.)photo", "", false},
		{"(..)photo", "", false},
		{"(..)(..)photo", "", false},
		{"(...)photo", "", false},
		{"()", "", false},
		{"[id]", "", false},
		{"components", "", false},
	}
	for _, testCase := range cases {
		name, group := RouteGroup(testCase.folder)
		if name != testCase.name || group != testCase.group {
			test.Errorf("RouteGroup(%q) = %q, %t, want %q, %t", testCase.folder, name, group, testCase.name,
				testCase.group)
		}
	}
}
