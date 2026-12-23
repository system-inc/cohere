package global_rename

import "testing"

// A type keeps its name where a value of it is handed to a reader by a way the encoding guard does not follow, and
// takes its new one where the reader is there and no value goes to it. An exported method is refused in any workspace
// that uses a template or net/rpc, which call one by a name no Go file spells.
func TestATypeOrMethodAnUnseenReaderCouldNameIsRefused(test *testing.T) {
	test.Parallel()
	typeUrl := target{PackageSuffix: "internal/a", Name: "PageURL", Kind: KindType, NewName: "PageUrl"}
	readUrl := target{PackageSuffix: "internal/a", Name: "ReadURL", Kind: KindMethod, NewName: "ReadUrl"}
	source := "package a\n\ntype PageURL struct{}\n\nfunc (PageURL) ReadURL() string { return \"\" }\n"
	template := "import (\n\t\"io\"\n\t\"text/template\"\n\n\t\"fixture/internal/a\"\n)\n\n" +
		"var encode = func(given any) error { return (&template.Template{}).Execute(io.Discard, given) }\n"
	for _, row := range []struct {
		name          string
		reader        string
		refusesType   bool
		refusesMethod bool
	}{
		{
			name: "xml is handed one", refusesType: true,
			reader: "import (\n\t\"encoding/xml\"\n\n\t\"fixture/internal/a\"\n)\n\nvar encode = xml.Marshal\n\n" +
				"var written, _ = encode(a.PageURL{})\n",
		},
		{
			name: "gob is handed one", refusesType: true,
			reader: "import (\n\t\"encoding/gob\"\n\t\"os\"\n\n\t\"fixture/internal/a\"\n)\n\n" +
				"var encode = gob.NewEncoder(os.Stdout).Encode\n\nvar written = encode(a.PageURL{})\n",
		},
		{
			name: "a template is handed one", refusesType: true, refusesMethod: true,
			reader: template + "\nvar written = encode(a.PageURL{})\n",
		},
		{name: "a template is handed none", refusesMethod: true, reader: template + "\nvar Held a.PageURL\n"},
		{
			name: "net/rpc is handed one", refusesType: true, refusesMethod: true,
			reader: "import (\n\t\"net/rpc\"\n\n\t\"fixture/internal/a\"\n)\n\nvar register = rpc.Register\n\n" +
				"var failed = register(a.PageURL{})\n",
		},
		{
			name: "xml is handed none",
			reader: "import (\n\t\"encoding/xml\"\n\n\t\"fixture/internal/a\"\n)\n\nvar encode = xml.Marshal\n\n" +
				"var Held a.PageURL\n",
		},
	} {
		loaded := newFixture(test, map[string]string{
			"internal/a/a.go": source, "internal/b/b.go": "package b\n\n" + row.reader,
		}).load(test)
		result := Plan(loaded, propose(test, loaded, typeUrl, readUrl), Options{})
		accepted := map[string]bool{}
		for _, rename := range result.Accepted {
			accepted[rename.OldName] = true
		}
		if accepted["PageURL"] == row.refusesType || accepted["ReadURL"] == row.refusesMethod {
			test.Errorf("%s: accepted %v, refused %+v", row.name, accepted, result.Rejections)
		}
	}
}
