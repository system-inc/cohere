package policy

import (
	"slices"
	"strings"
	"testing"
)

// minimalVerbs is a file every refusal below starts from, changed in one place, so each refusal is the one under test
// rather than some other.
const minimalVerbs = "# a header line\nsend 9 sent +off\ngo 4 went gone\nrelace 0\n"

// The minimal file loads, skipping its header, and each one-place change that would misread it is refused.
func TestVerbsLoaderRefusesWhatWouldReadAsSomethingElse(test *testing.T) {
	test.Parallel()
	verbs, loadError := loadVerbs([]byte(minimalVerbs))
	if loadError != nil {
		test.Fatalf("the minimal file is refused (%v), so no refusal below would mean anything", loadError)
	}
	if !slices.Equal(verbs.Used(), []string{"send", "go"}) {
		test.Errorf("the verbs used are %v, want send and go, and not relace, which nothing uses", verbs.Used())
	}
	for _, read := range []struct {
		word string
		want bool
	}{{"send", true}, {"relace", true}, {"sent", false}, {"Send", false}, {"", false}} {
		if verbs.Has(read.word) != read.want {
			test.Errorf("Has(%q) is %t, want %t", read.word, !read.want, read.want)
		}
	}
	for form, want := range map[string]string{"sent": "send", "gone": "go", "went": "go", "send": ""} {
		if verb, isForm := verbs.OfIrregularForm(form); verb != want || isForm != (want != "") {
			test.Errorf("OfIrregularForm(%q) is %q, %t, want %q", form, verb, isForm, want)
		}
	}
	for _, pair := range [][2]string{{"go", "off"}, {"send", "sent"}, {"sen", "doff"}, {"send", ""}} {
		if verbs.HasJoined(pair[0], pair[1]) {
			test.Errorf("HasJoined%q is true, and only send and off are joined", pair)
		}
	}
	if _, isForm := verbs.OfIrregularForm("off"); isForm || !verbs.HasJoined("send", "off") {
		test.Error("off is read as a form of send, want a word joined to it")
	}
	for _, refused := range []struct {
		name        string
		original    string
		replacement string
	}{
		{"a joined word that is none", "+off", "+"},
		{"a word marked twice", "+off", "++off"},
		{"a capital", "go 4", "Go 4"},
		{"no count", "go 4", "go"},
		{"a count that is no number", "go 4", "go four"},
		{"a count below nothing", "relace 0", "relace -1"},
		{"a verb used more than the one before it", "go 4", "go 10"},
		{"a verb listed twice", "go 4", "send 4"},
		{"two spaces", "went gone", "went  gone"},
		{"a form that is no word", "went", "we'nt"},
		{"an empty line", "relace 0\n", "\nrelace 0\n"},
		{"a comment after the first verb", "relace 0", "# relace"},
		{"no final newline", "relace 0\n", "relace 0"},
		{"no verbs", "send 9 sent +off\ngo 4 went gone\nrelace 0\n", ""},
	} {
		changed := strings.Replace(minimalVerbs, refused.original, refused.replacement, 1)
		if changed == minimalVerbs {
			test.Fatalf("%s: the replacement changed nothing, so the case tests nothing", refused.name)
		}
		if _, refusedError := loadVerbs([]byte(changed)); refusedError == nil {
			test.Errorf("%s is read, and the loader refuses it", refused.name)
		}
	}
}

// Each word is read as what its heading says, and a file with its headings or its words out of place is refused.
func TestVerbsLoaderReadsWhatAWordIsWhenItIsNoVerb(test *testing.T) {
	test.Parallel()
	const minimal = "# a header line\n[things]\nshelf\nthing\n[things and qualities]\ndeep\n[qualities]\nforced\n"
	notVerbs, loadError := loadNotVerbs([]byte(minimal))
	if loadError != nil {
		test.Fatalf("the minimal file is refused (%v), so no refusal below would mean anything", loadError)
	}
	for word, want := range map[string][3]bool{
		"shelf": {true, true, false}, "deep": {true, true, true}, "forced": {true, false, true}, "send": {},
	} {
		if got := [3]bool{notVerbs.Has(word), notVerbs.HasThing(word), notVerbs.HasQuality(word)}; got != want {
			test.Errorf("%q is listed, a thing and a quality: %v, want %v", word, got, want)
		}
	}
	for name, change := range map[string][2]string{
		"no first heading":             {"[things]\n", ""},
		"no second heading":            {"[things and qualities]\n", ""},
		"no third heading":             {"[qualities]\n", ""},
		"a heading over nothing":       {"forced\n", ""},
		"words out of order":           {"shelf\nthing", "thing\nshelf"},
		"a word that is no word":       {"deep", "de-ep"},
		"no final newline":             {"forced\n", "forced"},
		"the headings in other order":  {"[things]\nshelf", "[qualities]\nshelf"},
		"a comment under a heading":    {"thing\n", "thing\n# more\n"},
		"an empty line among the rest": {"thing\n", "thing\n\n"},
	} {
		changed := strings.Replace(minimal, change[0], change[1], 1)
		if changed == minimal {
			test.Fatalf("%s: the replacement changed nothing, so the case tests nothing", name)
		}
		if _, refusedError := loadNotVerbs([]byte(changed)); refusedError == nil {
			test.Errorf("%s: it is read, and the loader refuses it", name)
		}
	}
}

// The embedded files load, hold what WordNet holds, and share no word, so a regeneration that lost a list or put a verb
// among the words that are none fails here.
func TestKnownVerbsReadsTheEmbeddedFiles(test *testing.T) {
	test.Parallel()
	verbs, notVerbs := KnownVerbs(), KnownNotVerbs()
	// WordNet 3.1 has 8,431 verbs of one word, and its texts use 3,606 of them.
	if len(verbs.known) < 8_400 || len(verbs.Used()) < 3_600 {
		test.Errorf("Verbs.txt holds %d verbs, %d used, fewer than WordNet", len(verbs.known), len(verbs.Used()))
	}
	if things, both, qualities := notVerbs.things.Count(), notVerbs.thingsAndQualities.Count(),
		notVerbs.qualities.Count(); things < 33_000 || both < 2_400 || qualities < 14_800 {
		test.Errorf("NotVerbs.txt holds %d things, %d of both and %d qualities, fewer than WordNet and Words.txt share",
			things, both, qualities)
	}
	if !verbs.HasJoined("check", "out") || verbs.HasJoined("cart", "on") {
		test.Error("Verbs.txt joins cart and on, or doesn't join check and out")
	}
	for _, verb := range []string{"publish", "order", "delete", "check"} {
		if !verbs.Has(verb) {
			test.Errorf("Verbs.txt lacks %q", verb)
		}
	}
	for _, word := range []string{"thing", "status", "checkout"} {
		if !notVerbs.Has(word) {
			test.Errorf("NotVerbs.txt lacks %q", word)
		}
	}
	// `snapshotting` is in Words.txt, which says people use snapshot as a verb, whatever WordNet says.
	if notVerbs.Has("snapshot") {
		test.Error("NotVerbs.txt holds snapshot, whose -ing form Words.txt knows")
	}
	for _, word := range slices.Concat(
		notVerbs.things.sorted, notVerbs.thingsAndQualities.sorted, notVerbs.qualities.sorted,
	) {
		if verbs.Has(word) {
			test.Errorf("%q is a verb and is listed as none", word)
		}
	}
}
