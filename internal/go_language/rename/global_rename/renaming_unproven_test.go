package global_rename

import "testing"

// A type is refused where the workspace uses what can read a type's name, and an exported method where it uses a
// template, each reached by a way the guard does not follow; without those imports both are renamed.
func TestATypeOrMethodAnUnseenReaderCouldNameIsRefused(test *testing.T) {
	test.Parallel()
	typeUrl := target{PackageSuffix: "internal/a", Name: "PageURL", Kind: KindType, NewName: "PageUrl"}
	readUrl := target{PackageSuffix: "internal/a", Name: "ReadURL", Kind: KindMethod, NewName: "ReadUrl"}
	source := "package a\n\ntype PageURL struct{}\n\nfunc (PageURL) ReadURL() string { return \"\" }\n"
	for _, row := range []struct {
		name          string
		reader        string
		refusesType   bool
		refusesMethod bool
	}{
		{name: "xml", reader: "import \"encoding/xml\"\n\nvar encode = xml.Marshal\n", refusesType: true},
		{
			name: "gob", reader: "import \"encoding/gob\"\n\nvar encode = gob.NewEncoder(nil).Encode\n",
			refusesType: true,
		},
		{
			name: "template", reader: "import \"text/template\"\n\nvar show = (&template.Template{}).Execute\n",
			refusesType: true, refusesMethod: true,
		},
		{name: "json", reader: "import \"encoding/json\"\n\nvar encode = json.Marshal\n"},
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
