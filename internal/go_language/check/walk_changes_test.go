package check

import (
	"path/filepath"
	"slices"
	"testing"
)

// walkChangesFiles are a module whose packages windows changes one way each, and a reader above each change: absent is
// a package of the host's build alone, which bridge imports there and not on windows; edited has a file of windows's
// own; widened imports extra on windows, as its test does everywhere; and steady and its test are every build's alike.
var walkChangesFiles = map[string]string{
	"go.mod": "module example.com/changes\n\ngo 1.24\n",
	"absent/absent_other.go": "//go:build !windows\n\n// Package absent is every build's but windows's.\n" +
		"package absent\n\n// Thing is a thing.\ntype Thing struct{ Count int }\n",
	"bridge/bridge_other.go": "//go:build !windows\n\n// Package bridge makes a thing.\npackage bridge\n\n" +
		"import \"example.com/changes/absent\"\n\n// Make makes absent's.\n" +
		"func Make() absent.Thing { return absent.Thing{} }\n",
	"bridge/bridge_windows.go": "// Package bridge makes a thing.\npackage bridge\n\n// Thing is windows's own.\n" +
		"type Thing struct{ Count int }\n\n// Make makes bridge's own.\nfunc Make() Thing { return Thing{} }\n",
	"overbridge/overbridge.go": "// Package overbridge reads absent's Thing through bridge.\npackage overbridge\n\n" +
		"import \"example.com/changes/bridge\"\n\n// Count counts.\nfunc Count() int { return bridge.Make().Count }\n",
	"edited/edited.go":         "// Package edited has a windows file.\npackage edited\n\n// One is one.\nfunc One() int { return 1 }\n",
	"edited/edited_windows.go": "package edited\n\n// Two is two.\nfunc Two() int { return 2 }\n",
	"overedited/overedited.go": "// Package overedited reads edited.\npackage overedited\n\n" +
		"import \"example.com/changes/edited\"\n\n// Next is one more.\nfunc Next() int { return edited.One() + 1 }\n",
	"extra/extra.go":     "// Package extra is every build's.\npackage extra\n\n// Three is three.\nfunc Three() int { return 3 }\n",
	"widened/widened.go": "// Package widened imports extra on windows.\npackage widened\n\n// Four is four.\nfunc Four() int { return 4 }\n",
	"widened/widened_windows.go": "package widened\n\nimport \"example.com/changes/extra\"\n\n" +
		"// Five is five.\nfunc Five() int { return extra.Three() + 2 }\n",
	"widened/widened_test.go": "package widened\n\nimport (\n\t\"testing\"\n\n\t\"example.com/changes/extra\"\n)\n\n" +
		"func TestFour(test *testing.T) {\n\tif Four() != extra.Three()+1 {\n\t\ttest.Fail()\n\t}\n}\n",
	"overwidened/overwidened.go": "// Package overwidened reads widened.\npackage overwidened\n\n" +
		"import \"example.com/changes/widened\"\n\n// Next is one more.\nfunc Next() int { return widened.Four() + 1 }\n",
	"steady/steady.go": "// Package steady is every build's.\npackage steady\n\n// Six is six.\nfunc Six() int { return 6 }\n",
	"oversteady/oversteady.go": "// Package oversteady reads steady.\npackage oversteady\n\n" +
		"import \"example.com/changes/steady\"\n\n// Next is one more.\nfunc Next() int { return steady.Six() + 1 }\n",
	"steady/steady_test.go": "package steady\n\nimport \"testing\"\n\n" +
		"func TestSix(test *testing.T) {\n\tif Six() != 6 {\n\t\ttest.Fail()\n\t}\n}\n",
}

// The walk visits what is above every kind of change a build can make, by its import closure alone, and nothing else.
// overbridge read a type of absent, which windows does not list: bridge, which imports it on the host, has other
// imports there, so other files, and is what changed. overedited is above a package loaded again whose files windows
// has more of. overwidened is above a package that gains an import on windows which its test variant has in every
// build. Each is visited. oversteady is above steady, which nothing changed, so it is untouched, and stays so when
// steady's test variant is loaded again to answer a question, since it imports the package and not the variant. When
// steady itself is, oversteady is visited too, though steady's files are the host's.
func TestTheWalkReachesEveryKindOfChangeThroughTheImports(test *testing.T) {
	test.Parallel()

	const overBridge = "example.com/changes/overbridge"
	const overEdited = "example.com/changes/overedited"
	const overWidened = "example.com/changes/overwidened"
	const overSteady = "example.com/changes/oversteady"
	readers := []string{overBridge, overEdited, overWidened, overSteady}
	root := test.TempDir()
	writeFiles(test, root, walkChangesFiles)
	host := throughHost(test, root, filepath.Join(test.TempDir(), "host"))
	for _, reader := range readers {
		if host.entries[reader] == nil {
			test.Fatalf("the host kept no entry of %s, so windows could leave it untouched on no argument", reader)
		}
	}
	for _, step := range []struct {
		name    string
		reloads []string
		want    []string
	}{
		{"nothing loaded again", nil, []string{overSteady}},
		{"edited loaded again", []string{"example.com/changes/edited"}, []string{overSteady}},
		{"steady's test variant loaded again", []string{"example.com/changes/steady [example.com/changes/steady.test]"},
			[]string{overSteady}},
		{"steady loaded again", []string{"example.com/changes/steady"}, nil},
	} {
		test.Run(step.name, func(test *testing.T) {
			test.Parallel()

			rules := throughRules()
			session := NewCacheSession(windowsCachingAt(test.TempDir(), rules), rules)
			session.RestoreFromHost(host)
			session.Reload(step.reloads)
			built := buildIn(test, root, session, rules)
			var untouched []string
			for _, reader := range readers {
				if slices.Contains(built.FromHost.Untouched, reader) {
					untouched = append(untouched, reader)
				}
			}
			if !slices.Equal(untouched, step.want) {
				test.Errorf("windows left %q untouched of the readers, want %q", untouched, step.want)
			}
		})
	}
}
