package global_rename

import (
	"strings"
	"testing"
)

// Nothing says what a Go file no load holds does with what it sees, so each is a door for it: all its own package
// declares, unexported names and what their signatures give among them, and what the packages it imports export. The
// package is the file's own by name, not by folder. Each row's record is behind no other door.
func TestAFileNoLoadHoldsKeepsWhatItSees(test *testing.T) {
	test.Parallel()
	const record = "package a\n\ntype srcRecord struct{ srcField int }\n\n"
	const held = record + "func make2() srcRecord { return srcRecord{} }\n"
	for name, row := range map[string]struct {
		files map[string]string
		// why is what the refusal says of the file, or "" where both names are renamed.
		why string
	}{
		"none": {files: map[string]string{"internal/a/a.go": held}},
		"one behind a tag, which never spells the name": {
			files: map[string]string{
				"internal/a/a.go":     held,
				"internal/a/extra.go": "//go:build extra\n\npackage a\n\nimport \"fmt\"\n\nfunc init() { fmt.Println(make2()) }\n",
			},
			why: "is seen by internal/a/extra.go, which //go:build extra keeps out of this load, through ",
		},
		"one behind a tag, beside a command": {
			files: map[string]string{
				"internal/a/a.go": strings.Replace(held, "package a", "package main", 1) + "\nfunc main() {}\n",
				"internal/a/extra.go": "//go:build extra\n\npackage main\n\nimport \"fmt\"\n\n" +
					"func init() { fmt.Println(make2()) }\n",
			},
			why: "is seen by internal/a/extra.go, which //go:build extra keeps out of this load, through ",
		},
		"another platform's, by its name": {
			files: map[string]string{
				"internal/a/a.go":       held,
				"internal/a/a_plan9.go": "package a\n\nimport \"fmt\"\n\nfunc init() { fmt.Println(make2()) }\n",
			},
			why: "is seen by internal/a/a_plan9.go, which this platform does not build, through ",
		},
		"a script in the package's folder, a package of its own": {
			files: map[string]string{
				"internal/a/a.go":      held,
				"internal/a/script.go": "//go:build ignore\n\npackage main\n\nfunc main() {}\n",
			},
		},
		"a script that imports the package, which exports it": {
			files: map[string]string{
				"internal/a/a.go": record + "func Make() srcRecord { return srcRecord{} }\n",
				"script.go": "//go:build ignore\n\npackage main\n\n" +
					"import (\n\t\"fmt\"\n\n\t\"fixture/internal/a\"\n)\n\n" +
					"func main() { fmt.Println(a.Make()) }\n",
			},
			why: "reaches script.go, which no load holds, through Make at ",
		},
		"a script that imports the package, which does not": {
			files: map[string]string{
				"internal/a/a.go": held + "\nfunc Other() int { return make2().srcField }\n",
				"script.go": "//go:build ignore\n\npackage main\n\nimport \"fixture/internal/a\"\n\n" +
					"func main() { println(a.Other()) }\n",
			},
		},
		"an outside test, which sees what the package exports": {
			files: map[string]string{
				"internal/a/a.go": held,
				"internal/a/a_test.go": "//go:build extra\n\npackage a_test\n\nimport (\n\t\"testing\"\n\n" +
					"\t_ \"fixture/internal/a\"\n)\n\nfunc TestIt(*testing.T) {}\n",
			},
		},
		"one that does not parse": {
			files: map[string]string{
				"internal/a/a.go": held, "internal/a/extra.go": "//go:build extra\n\npackage a\n\nfunc init( {\n",
			},
			why: "is seen by internal/a/extra.go, which does not parse, through ",
		},
		"one that does not say its package": {
			files: map[string]string{"internal/a/a.go": held, "internal/a/extra.go": "//go:build extra\n\npackage 5\n"},
			why:   "is seen by internal/a/extra.go, which does not parse, through ",
		},
	} {
		loaded := newFixture(test, row.files).load(test)
		result := Plan(loaded, propose(test, loaded,
			target{PackageSuffix: "internal/a", Name: "srcRecord", Kind: KindType, NewName: "sourceRecord"},
			target{PackageSuffix: "internal/a", Name: "srcField", Kind: KindField, NewName: "sourceField"}), Options{})
		if row.why == "" {
			if len(result.Accepted) != 2 {
				test.Errorf("%s: refused %+v, want both renamed", name, result.Rejections)
			}
			continue
		}
		if len(result.Rejections) != 2 {
			test.Errorf("%s: renamed %+v, want both refused", name, result.Accepted)
		}
		for _, rejection := range result.Rejections {
			if !strings.Contains(rejection.Reason, row.why) {
				test.Errorf("%s: %s refused as %q, want %q", name, rejection.OldName, rejection.Reason, row.why)
			}
		}
	}
}

// Another platform's function may take an interface where this one's names the type, so the value becomes one in a file
// both platforms build, where the load sees none. The type is still among what the package with that platform's file
// declares, by this platform's signature, unexported functions' and methods' too.
func TestATypeAnotherPlatformsSignatureHidesKeepsItsNames(test *testing.T) {
	test.Parallel()
	loaded := newFixture(test, map[string]string{
		"internal/a/a.go": "package a\n\ntype Record struct{ srcField int }\n\ntype Other struct{ srcOther int }\n\n" +
			"type Last struct{ srcLast int }\n",
		"internal/write/here.go":  "//go:build !plan9\n\npackage write\n\nimport \"fixture/internal/a\"\n\nfunc Write(a.Record) {}\n\nfunc write(a.Other) {}\n",
		"internal/write/plan9.go": "//go:build plan9\n\npackage write\n\nfunc Write(any) {}\n\nfunc write(any) {}\n",
		"internal/write/write.go": "package write\n\nimport \"fixture/internal/a\"\n\n" +
			"func Both() { write(a.Other{}) }\n\n" +
			"type maker struct{}\n\nfunc (maker) last() a.Last { return a.Last{} }\n",
		"internal/caller/caller.go": "package caller\n\nimport (\n\t\"fixture/internal/a\"\n\t\"fixture/internal/write\"\n)\n\nfunc Call() { write.Write(a.Record{}) }\n",
	}).load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "srcField", Kind: KindField, NewName: "sourceField"},
		target{PackageSuffix: "internal/a", Name: "srcOther", Kind: KindField, NewName: "sourceOther"},
		target{PackageSuffix: "internal/a", Name: "srcLast", Kind: KindField, NewName: "sourceLast"}), Options{})
	requireAccepted(test, result, 0)
	for _, rejection := range result.Rejections {
		if !strings.Contains(rejection.Reason, "is seen by internal/write/plan9.go, which //go:build plan9 keeps out") {
			test.Errorf("%s refused as %q", rejection.OldName, rejection.Reason)
		}
	}
}

// A file no load holds may look a method up, or name one in an interface, as a dependency may.
func TestAFileNoLoadHoldsMayLookAMethodUp(test *testing.T) {
	test.Parallel()
	const extra = "//go:build extra\n\npackage b\n\n"
	for name, row := range map[string]struct {
		file, reason string
		// elsewhere is another file of the tree, in a folder no package is in.
		elsewhere string
	}{
		"nothing": {file: "func use(given any) { _ = given }\n"},
		"reflect's lookup": {
			file:   "import \"reflect\"\n\nfunc use(given any, name string) { reflect.ValueOf(given).MethodByName(name) }\n",
			reason: "spells MethodByName and may look a method up by its name",
		},
		"an import the load does not hold": {
			file:   "import \"text/template\"\n\nvar use = template.New\n",
			reason: "imports text/template, which this load does not hold",
		},
		"one that does not parse": {
			file: "func use( {\n", reason: "which does not parse, may look a method up by its name",
		},
		"one that does not parse, in a folder of no package": {
			file: "func use(given any) { _ = given }\n", elsewhere: "package broken\n\nfunc use( {\n",
		},
		"one that does not parse and imports one of ours, in a folder of no package": {
			file:      "func use(given any) { _ = given }\n",
			elsewhere: "package broken\n\nimport \"fixture/internal/b\"\n\nfunc use( {\n",
			reason:    "internal/b/testdata/broken/broken.go, which does not parse, may look a method up by its name",
		},
		"an interface that names it": {
			file:   "func use(given any) { _, _ = given.(interface{ RunHTTP() }) }\n",
			reason: "an interface in internal/b/extra.go, which //go:build extra keeps out of this load, names RunHTTP",
		},
	} {
		files, wanted := lookupFixture("func Keep() {}\n", map[string]string{"internal/b/extra.go": extra + row.file})
		if row.elsewhere != "" {
			files["internal/b/testdata/broken/broken.go"] = row.elsewhere
		}
		files["internal/c/c.go"] = "package c\n\nimport _ \"reflect\"\n"
		loaded := newFixture(test, files).load(test)
		result := Plan(loaded, propose(test, loaded, wanted), Options{})
		if row.reason == "" {
			requireAccepted(test, result, 1)
			continue
		}
		if len(result.Rejections) != 1 || !strings.Contains(result.Rejections[0].Reason, row.reason) {
			test.Errorf("%s: %+v, want it refused as %q", name, result, row.reason)
		}
	}
}
