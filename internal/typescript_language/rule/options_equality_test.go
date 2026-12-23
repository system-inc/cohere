package rule

import (
	"regexp"
	"testing"
)

// equalityOptions hold one of each kind a decoder returns: a list, a map, a pointer and a function.
type equalityOptions struct {
	names   []string
	kinds   map[string]int
	pattern *regexp.Regexp
	accept  func(name string) bool
}

// Two bounds have one another's options only when nothing they closed over can differ, so a fingerprint computed for
// one may stand in for the other (#6ytze9x). Every pair that can't be told equal reads different, which computes again.
func TestBoundsHaveOneAnothersOptionsOnlyWhenTheyAreEqual(test *testing.T) {
	test.Parallel()
	subject := Rule[equalityOptions]{Name: "test-equality"}
	bind := func(options equalityOptions) Bound { return Bind(subject, Configured(options)) }
	accept := func(string) bool { return true }
	made := func() equalityOptions {
		return equalityOptions{
			names:   []string{"a", "b"},
			kinds:   map[string]int{"a": 1},
			pattern: regexp.MustCompile("^a"),
		}
	}
	changed := func(change func(options *equalityOptions)) Bound {
		options := made()
		change(&options)
		return bind(options)
	}
	unconfigured := Bind(subject, Given[equalityOptions]{})
	for name, row := range map[string]struct {
		first, second Bound
		want          bool
	}{
		"values made apart": {
			first:  bind(made()),
			second: bind(made()),
			want:   true,
		},
		"no options, twice": {
			first:  unconfigured,
			second: unconfigured,
			want:   true,
		},
		"another list": {
			first:  bind(made()),
			second: changed(func(options *equalityOptions) { options.names[1] = "c" }),
		},
		"another map": {
			first:  bind(made()),
			second: changed(func(options *equalityOptions) { options.kinds["a"] = 2 }),
		},
		"another pattern": {
			first:  bind(made()),
			second: changed(func(options *equalityOptions) { options.pattern = regexp.MustCompile("^b") }),
		},
		"zero options against none": {
			first:  bind(equalityOptions{}),
			second: unconfigured,
		},
		"one function": {
			first:  bind(equalityOptions{accept: accept}),
			second: bind(equalityOptions{accept: accept}),
		},
		"another rule": {
			first:  bind(made()),
			second: Bind(Rule[equalityOptions]{Name: "test-other"}, Configured(made())),
		},
		"a bound nobody bound": {
			first:  Bound{Traits: Traits{Name: "test-equality"}},
			second: Bound{Traits: Traits{Name: "test-equality"}},
		},
		"a bound against one nobody bound": {
			first:  unconfigured,
			second: Bound{Traits: Traits{Name: "test-equality"}},
		},
	} {
		if got := row.first.HasOptionsOf(row.second); got != row.want {
			test.Errorf("%s: read %t, want %t", name, got, row.want)
		}
	}
}
