package replaced_words

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/text_rules/abbreviation"
)

// A name holding the replaced word inside any of its words is found, with the name's own word that holds it; a word
// in capitals, a name without the letters, and a word only meeting the letters across a boundary are not.
func TestFindReadsTheWordInsideEveryWordButCapitals(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name string
		word string
	}{
		{"fetch", "fetch"},
		{"Fetch", "Fetch"},
		{"fetchUser", "fetch"},
		{"standInFetch", "Fetch"},
		{"isFetchOk", "Fetch"},
		// Built on the word, which an abbreviation's forms would never read.
		{"refetch", "refetch"},
		{"refetchTickets", "refetch"},
		{"isRefetching", "Refetching"},
		{"fetchedAt", "fetched"},
		{"fetcher", "fetcher"},
		{"isFetchable", "Fetchable"},
		{"prefetchedWatcher", "prefetched"},
		{"PrefetchSlots", "Prefetch"},
		{"fetch_rows", "fetch"},
		{"fetch2", "fetch"},
		// A capitals word beside a cased one: the cased one is still read.
		{"FETCH_HEAD_fetcher", "fetcher"},
		{"URLFetcher", "Fetcher"},
	}
	for _, testCase := range cases {
		finding, found := Policy.Find(testCase.name)
		if !found {
			test.Errorf("Find(%q) found nothing, want the word %q", testCase.name, testCase.word)
			continue
		}
		if finding.Word != testCase.word || finding.Entry.Word != "fetch" {
			test.Errorf("Find(%q) = %q for %q, want %q for fetch", testCase.name, finding.Word, finding.Entry.Word,
				testCase.word)
		}
	}

	for _, name := range []string{
		// Capitals spell another system's constant, git's here.
		"GIT_NO_LAZY_FETCH",
		"FETCH_HEAD",
		"FETCH",
		// The letters only meet across a word boundary.
		"chiefEtcher",
		"selfEtch",
		"request",
		"send",
		"",
	} {
		if finding, found := Policy.Find(name); found {
			test.Errorf("Find(%q) found %q, want nothing", name, finding.Word)
		}
	}
}

// orm and its plural orms, whole-word entries, are found only as a word of the name in any case, and never inside the
// our ordinary words that hold their letters; drizzle, read as fetch is, is found inside any word.
func TestFindReadsOrmWholeAndDrizzleInsideWords(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name  string
		entry string
		word  string
	}{
		{"orm", "orm", "orm"},
		{"Orm", "orm", "Orm"},
		{"ormAdapter", "orm", "orm"},
		{"OrmAdapter", "orm", "Orm"},
		{"userOrm", "orm", "Orm"},
		{"orm_rows", "orm", "orm"},
		{"orm-schema", "orm", "orm"},
		{"ORM_orm", "orm", "orm"},
		{"orms", "orms", "orms"},
		{"userOrms", "orms", "Orms"},
		{"OrmsTable", "orms", "Orms"},
		{"drizzle", "drizzle", "drizzle"},
		{"drizzleClient", "drizzle", "drizzle"},
		{"DrizzleSchema", "drizzle", "Drizzle"},
		{"isDrizzled", "drizzle", "Drizzled"},
		{"__drizzle_migrations", "drizzle", "drizzle"},
	}
	for _, testCase := range cases {
		finding, found := Policy.Find(testCase.name)
		if !found {
			test.Errorf("Find(%q) found nothing, want the word %q for %s", testCase.name, testCase.word,
				testCase.entry)
			continue
		}
		if finding.Word != testCase.word || finding.Entry.Word != testCase.entry {
			test.Errorf("Find(%q) = %q for %q, want %q for %s", testCase.name, finding.Word, finding.Entry.Word,
				testCase.word, testCase.entry)
		}
	}

	for _, name := range []string{
		// orm's letters inside ordinary words.
		"form",
		"format",
		"formatDate",
		"platform",
		"normal",
		"normalize",
		"transformer",
		"performance",
		"uniform",
		"storm",
		"inform",
		"forms",
		"platforms",
		"transforms",
		// Capitals spell another system's constant or an initialism.
		"ORM_VERSION",
		"ORM",
		"DRIZZLE_KIT",
	} {
		if finding, found := Policy.Find(name); found {
			test.Errorf("Find(%q) found %q for %q, want nothing", name, finding.Word, finding.Entry.Word)
		}
	}
}

// openingVocabulary is a vocabulary of one opening entry with allowed segments, a shape no entry of
// policy/ReplacedWords.json takes, so the reading of each stays proved against a word whose letters ordinary words end
// on: door, which ends `indoor` and `backdoor`, with DoorDash's spellings as its allowed segments.
func openingVocabulary(test *testing.T) *Vocabulary {
	test.Helper()
	const file = `{"replacedWords": [{"word": "door", "message": "Say.", "reason": "r", "opensWord": true, ` +
		`"allowedSegments": [{"segment": "DoorDash", "reason": "r"}, {"segment": "doorDash", "reason": "r"}, ` +
		`{"segment": "doordash", "reason": "r"}], "languages": ["TypeScript"]}]}`
	vocabulary, loadError := Load([]byte(file), abbreviation.Policy)
	if loadError != nil {
		test.Fatalf("the opening vocabulary is refused: %v", loadError)
	}
	return vocabulary
}

// An opening entry is found where it opens a word of the name, whole or as the start of a longer word, in any case;
// never where ordinary words end on its letters, never in capitals, and never in a name holding one of its allowed
// segments.
func TestFindReadsAnOpeningEntryOnlyWhereItOpensAWord(test *testing.T) {
	test.Parallel()
	opening := openingVocabulary(test)
	cases := []struct {
		name string
		word string
	}{
		{"door", "door"},
		{"Door", "Door"},
		{"doors", "doors"},
		{"doorway", "doorway"},
		{"Doorways", "Doorways"},
		{"doorName", "door"},
		{"DoorKeeper", "Door"},
		{"stewardDoorAt", "Door"},
		{"isDoorCall", "Door"},
		{"missingDoor", "Door"},
		{"door_rows", "door"},
		{"front-door", "door"},
		{"HTTPDoor", "Door"},
		{"v2door", "door"},
		{"DOOR_doorway", "doorway"},
		// DoorDash's spellings hold here but close no word, so neither is DoorDash's name.
		{"DoorDashboard", "Door"},
		{"doordashboard", "doordashboard"},
		{"doorDa", "door"},
	}
	for _, testCase := range cases {
		finding, found := opening.Find(testCase.name)
		if !found {
			test.Errorf("Find(%q) found nothing, want the word %q for door", testCase.name, testCase.word)
			continue
		}
		if finding.Word != testCase.word || finding.Entry.Word != "door" {
			test.Errorf("Find(%q) = %q for %q, want %q for door", testCase.name, finding.Word, finding.Entry.Word,
				testCase.word)
		}
	}

	for _, name := range []string{
		// Ordinary words ending on door's letters, or holding them inside.
		"indoor",
		"indoors",
		"outdoor",
		"isOutdoors",
		"backdoor",
		"trapdoor",
		"Apeldoorn",
		"tandoori",
		// DoorDash's name, in each spelling its allowed segments list, read as one identifier.
		"DoorDash",
		"doordash",
		"DoorDashApi",
		"doorDashApi",
		"doordashLink",
		"FinanceDoorDashByRestaurant",
		"DoordashCookies",
		"door_dash_orders",
		// Capitals spell another system's constant.
		"DOOR",
		"DOOR_SCAN",
		// The letters only meet across a word boundary.
		"badOor",
		"",
	} {
		if finding, found := opening.Find(name); found {
			test.Errorf("Find(%q) found %q for %q, want nothing", name, finding.Word, finding.Entry.Word)
		}
	}
}

// Holds admits every name Find reports, so a rule may ask it first and pass over the rest.
func TestHoldsAdmitsEveryNameFindReports(test *testing.T) {
	test.Parallel()
	for _, name := range []string{"fetch", "isRefetching", "FETCH_HEAD", "chiefEtcher", "PREFETCHED", "orm",
		"OrmAdapter", "userOrm", "orm_rows", "ORMAdapter", "ORM_VERSION", "userOrms", "isDrizzled"} {
		if !Policy.Holds(name) {
			test.Errorf("Holds(%q) is false, though the name holds the letters", name)
		}
	}
	// orm's letters inside a word are not orm, so the ordinary words holding them cost a rule no more than a name
	// without them.
	for _, name := range []string{"request", "fetc", "etch", "", "format", "platform", "normalize", "transformer",
		"performance", "forms", "platforms"} {
		if Policy.Holds(name) {
			test.Errorf("Holds(%q) is true, though the name lacks the letters", name)
		}
	}
	// An opening entry's letters ending a word are not its word, so the ordinary words ending on them cost a rule no
	// more either.
	opening := openingVocabulary(test)
	for _, name := range []string{"door", "doorway", "doorName", "DoorKeeper", "HTTPDoor", "front-door", "DOOR"} {
		if !opening.Holds(name) {
			test.Errorf("Holds(%q) is false, though the name holds the letters opening a word", name)
		}
	}
	for _, name := range []string{"indoor", "outdoors", "backdoor", "Apeldoorn"} {
		if opening.Holds(name) {
			test.Errorf("Holds(%q) is true, though no word of the name opens on the letters", name)
		}
	}
}

// policy/ReplacedWords.json loads with fetch, orm, orms and drizzle, orm and orms alone read whole, none read only
// opening a word or listing an allowed segment, and no message calls its word an abbreviation. door is no entry, so
// `doorName` is no finding (#k5aqqjd).
func TestThePolicyFileHoldsItsWords(test *testing.T) {
	test.Parallel()
	want := []struct {
		word      string
		wholeWord bool
	}{{"fetch", false}, {"orm", true}, {"orms", true}, {"drizzle", false}}
	if len(Policy.Entries) != len(want) {
		test.Fatalf("the policy holds %d entries, want %d", len(Policy.Entries), len(want))
	}
	for index, entry := range Policy.Entries {
		if entry.Word != want[index].word || entry.WholeWord != want[index].wholeWord || entry.OpensWord ||
			len(entry.AllowedSegments) > 0 {
			test.Errorf("entry %d is %q, whole word %v, opening a word %v, %d allowed segments, want %q, whole word "+
				"%v, opening no word and no allowed segment", index, entry.Word, entry.WholeWord, entry.OpensWord,
				len(entry.AllowedSegments), want[index].word, want[index].wholeWord)
		}
		if strings.Contains(strings.ToLower(entry.Message), "abbreviat") {
			test.Errorf("%s's message %q calls it an abbreviation", entry.Word, entry.Message)
		}
	}
	for _, name := range []string{"door", "doorName", "DoorKeeper", "doorway"} {
		if finding, found := Policy.Find(name); found {
			test.Errorf("Find(%q) found %q for %q, want nothing", name, finding.Word, finding.Entry.Word)
		}
	}
}

// Each language's vocabulary is the entries naming it, in the file's order: TypeScript reads every word, and Go and
// Swift read none, since fetch, orm and drizzle name TypeScript code, so `fetchRemote` is no Go finding.
func TestEachLanguageReadsTheEntriesNamingIt(test *testing.T) {
	test.Parallel()
	for _, language := range []struct {
		name       string
		vocabulary *Vocabulary
		want       []string
	}{
		{"TypeScript", TypeScript, []string{"fetch", "orm", "orms", "drizzle"}},
		{"Go", Go, nil},
		{"Swift", Swift, nil},
	} {
		var got []string
		for _, entry := range language.vocabulary.Entries {
			got = append(got, entry.Word)
		}
		if !slices.Equal(got, language.want) {
			test.Errorf("%s reads %q, want %q", language.name, got, language.want)
		}
		_, found := language.vocabulary.Find("fetchRemote")
		if found != (language.name == "TypeScript") {
			test.Errorf("%s finding fetch in fetchRemote is %v, want it only in TypeScript", language.name, found)
		}
	}
}

// Each one-place change that would read the file as something other than meant is refused, with its reason.
func TestLoadRefusesWhatWouldReadAsSomethingElse(test *testing.T) {
	test.Parallel()
	const minimal = `{"about": "a", "replacedWords": [{"word": "fetch", "message": "Send.", "reason": "r", ` +
		`"languages": ["TypeScript"]}]}`
	if _, loadError := Load([]byte(minimal), abbreviation.Policy); loadError != nil {
		test.Fatalf("the minimal file is refused (%v), so no refusal below would mean anything", loadError)
	}
	for _, refused := range []struct {
		name string
		file string
		want string
	}{
		{"unknown key", `{"replacedWords": [{"word": "fetch", "message": "Send.", "spelling": "x"}]}`, "unknown field"},
		{"capital", `{"replacedWords": [{"word": "Fetch", "message": "Send."}]}`, "lowercase letters"},
		{"hyphen", `{"replacedWords": [{"word": "re-fetch", "message": "Send."}]}`, "lowercase letters"},
		{"empty word", `{"replacedWords": [{"word": "", "message": "Send."}]}`, "lowercase letters"},
		{"empty message", `{"replacedWords": [{"word": "fetch", "message": " "}]}`, "no message"},
		{
			"whole and opening",
			`{"replacedWords": [{"word": "door", "message": "Say.", "wholeWord": true, "opensWord": true}]}`,
			"two readings",
		},
		{
			"an allowed segment not holding the word",
			`{"replacedWords": [{"word": "door", "message": "Say.", ` +
				`"allowedSegments": [{"segment": "UberEats", "reason": "r"}]}]}`,
			"letters holding the word",
		},
		{
			"an allowed segment holding more than letters",
			`{"replacedWords": [{"word": "door", "message": "Say.", ` +
				`"allowedSegments": [{"segment": "Door-Dash", "reason": "r"}]}]}`,
			"letters holding the word",
		},
		{
			"an allowed segment with no reason",
			`{"replacedWords": [{"word": "door", "message": "Say.", ` +
				`"allowedSegments": [{"segment": "DoorDash", "reason": " "}]}]}`,
			"gives no reason",
		},
		{"no languages", `{"replacedWords": [{"word": "fetch", "message": "Send."}]}`, "no languages"},
		{
			"empty languages",
			`{"replacedWords": [{"word": "fetch", "message": "Send.", "languages": []}]}`,
			"no languages",
		},
		{
			"an unknown language",
			`{"replacedWords": [{"word": "fetch", "message": "Send.", "languages": ["go"]}]}`,
			"is none of",
		},
		{
			"a language twice",
			`{"replacedWords": [{"word": "fetch", "message": "Send.", "languages": ["Go", "Swift", "Go"]}]}`,
			"language \"Go\" appears twice",
		},
		{
			"twice",
			`{"replacedWords": [{"word": "fetch", "message": "Send.", "languages": ["Go"]}, ` +
				`{"word": "fetch", "message": "Send.", "languages": ["Go"]}]}`,
			"entry \"fetch\" appears twice",
		},
		{
			"an abbreviation",
			`{"replacedWords": [{"word": "cfg", "message": "Send.", "languages": ["Go"]}]}`,
			"also an abbreviation",
		},
	} {
		_, loadError := Load([]byte(refused.file), abbreviation.Policy)
		if loadError == nil || !strings.Contains(loadError.Error(), refused.want) {
			test.Errorf("%s: Load gave %v, want a refusal saying %q", refused.name, loadError, refused.want)
		}
	}
}
