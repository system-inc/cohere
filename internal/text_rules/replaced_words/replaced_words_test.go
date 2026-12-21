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

// `door`, an opening entry, is found where it opens a word of the name, whole or as the start of a longer word, in any
// case; never where ordinary words end on its letters, never in capitals, and never in a name holding one of
// DoorDash's spellings, its allowed segments.
func TestFindReadsAnOpeningEntryOnlyWhereItOpensAWord(test *testing.T) {
	test.Parallel()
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
		// Doordash's spelling holds here but closes no word, so the name is no DoorDash's.
		{"Doordashboard", "Doordashboard"},
		{"ahraDoordashboard", "Doordashboard"},
	}
	for _, testCase := range cases {
		finding, found := Policy.Find(testCase.name)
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
		// Ordinary words ending on `door`'s letters, or holding them inside.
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
		// DoorDash with its first letter alone capitalized, as joining an account handle's words spells it.
		"ahraDoordash",
		"ahra_doordash",
		"listDoordashOrders",
		// Capitals spell another system's constant.
		"DOOR",
		"DOOR_SCAN",
		// The letters only meet across a word boundary.
		"badOor",
		"",
	} {
		if finding, found := Policy.Find(name); found {
			test.Errorf("Find(%q) found %q for %q, want nothing", name, finding.Word, finding.Entry.Word)
		}
	}
}

// Holds admits every name Find reports, so a rule may ask it first and pass over the rest.
func TestHoldsAdmitsEveryNameFindReports(test *testing.T) {
	test.Parallel()
	for _, name := range []string{"fetch", "isRefetching", "FETCH_HEAD", "chiefEtcher", "PREFETCHED", "orm",
		"OrmAdapter", "userOrm", "orm_rows", "ORMAdapter", "ORM_VERSION", "userOrms", "isDrizzled", "door",
		"doorway", "doorName", "DoorKeeper", "HTTPDoor", "front-door", "DOOR"} {
		if !Policy.Holds(name) {
			test.Errorf("Holds(%q) is false, though the name holds the letters", name)
		}
	}
	// orm's letters inside a word are not orm, and `door`'s ending a word are not `door`, so the ordinary words holding
	// them cost a rule no more than a name without them.
	for _, name := range []string{"request", "fetc", "etch", "", "format", "platform", "normalize", "transformer",
		"performance", "forms", "platforms", "indoor", "outdoors", "backdoor", "Apeldoorn"} {
		if Policy.Holds(name) {
			test.Errorf("Holds(%q) is true, though the name lacks the letters", name)
		}
	}
}

// policy/ReplacedWords.json loads with fetch, orm, orms, drizzle and `door`, orm and orms alone read whole and `door`
// alone opening a word, and no message calls its word an abbreviation.
func TestThePolicyFileHoldsItsWords(test *testing.T) {
	test.Parallel()
	want := []struct {
		word      string
		wholeWord bool
		opensWord bool
	}{{"fetch", false, false}, {"orm", true, false}, {"orms", true, false}, {"drizzle", false, false},
		{"door", false, true}}
	if len(Policy.Entries) != len(want) {
		test.Fatalf("the policy holds %d entries, want %d", len(Policy.Entries), len(want))
	}
	for index, entry := range Policy.Entries {
		if entry.Word != want[index].word || entry.WholeWord != want[index].wholeWord ||
			entry.OpensWord != want[index].opensWord {
			test.Errorf("entry %d is %q, whole word %v, opening a word %v, want %q, whole word %v, opening a word %v",
				index, entry.Word, entry.WholeWord, entry.OpensWord, want[index].word, want[index].wholeWord,
				want[index].opensWord)
		}
		if strings.Contains(strings.ToLower(entry.Message), "abbreviat") {
			test.Errorf("%s's message %q calls it an abbreviation", entry.Word, entry.Message)
		}
	}
	// `door` alone lists allowed segments, DoorDash's spellings.
	for _, entry := range Policy.Entries {
		want := []string(nil)
		if entry.Word == "door" {
			want = []string{"DoorDash", "doorDash", "Doordash", "doordash"}
		}
		var got []string
		for _, allowed := range entry.AllowedSegments {
			got = append(got, allowed.Segment)
		}
		if !slices.Equal(got, want) {
			test.Errorf("%s's allowed segments are %q, want %q", entry.Word, got, want)
		}
	}
}

// Each language's vocabulary is the entries naming it, in the file's order: TypeScript reads every word, and Go and
// Swift read `door` alone, since fetch, orm and drizzle name TypeScript code, so `fetchRemote` is no Go finding and
// `doorName` is one in all three.
func TestEachLanguageReadsTheEntriesNamingIt(test *testing.T) {
	test.Parallel()
	for _, language := range []struct {
		name       string
		vocabulary *Vocabulary
		want       []string
	}{
		{"TypeScript", TypeScript, []string{"fetch", "orm", "orms", "drizzle", "door"}},
		{"Go", Go, []string{"door"}},
		{"Swift", Swift, []string{"door"}},
	} {
		var got []string
		for _, entry := range language.vocabulary.Entries {
			got = append(got, entry.Word)
		}
		if !slices.Equal(got, language.want) {
			test.Errorf("%s reads %q, want %q", language.name, got, language.want)
		}
		if _, found := language.vocabulary.Find("doorName"); !found {
			test.Errorf("%s finds no door in doorName", language.name)
		}
		_, found := language.vocabulary.Find("fetchRemote")
		if found != (language.name == "TypeScript") {
			test.Errorf("%s finding fetch in fetchRemote is %v, want it only in TypeScript", language.name, found)
		}
	}
}

// `door` alone is read in comments, in every language that reads it, since fetch in a sentence is ordinary English and
// orm and drizzle are libraries prose about migrations names.
func TestOnlyTheOpeningEntryIsReadInComments(test *testing.T) {
	test.Parallel()
	for _, entry := range Policy.Entries {
		if entry.InComments != (entry.Word == "door") {
			test.Errorf("%s is read in comments: %v", entry.Word, entry.InComments)
		}
	}
	for name, vocabulary := range map[string]*Vocabulary{"TypeScript": TypeScriptComments, "Go": GoComments} {
		if len(vocabulary.Entries) != 1 || vocabulary.Entries[0].Word != "door" {
			test.Errorf("%s's comment vocabulary holds %d entries, want door alone", name, len(vocabulary.Entries))
		}
	}
}

// A comment's prose is cut into tokens of letters, digits and underscores, each read as a name is, and each token
// holding `door` is one finding, at its start and spelled as the text spells it. Words only holding `door`'s letters,
// DoorDash's spellings, capitals and a word a hyphen joins to `door`'s letters stay quiet; a hyphen cuts tokens, so
// `front-door` says `door` at `door`.
func TestFindInProseReadsEachTokenAsAName(test *testing.T) {
	test.Parallel()
	const text = "Open the door, then doors and a Doorway; front-door, doorName and door_count too. " +
		"Not indoor, outdoors, backdoor, DoorDash, DoorDash's, doorDashOrders, @ahra_doordash, DOOR_SCAN, DOOR " +
		"or tandoori."
	want := []struct {
		token string
		word  string
	}{{"door", "door"}, {"doors", "doors"}, {"Doorway", "Doorway"}, {"door", "door"}, {"doorName", "door"},
		{"door_count", "door"}}
	found := GoComments.FindInProse(text)
	if len(found) != len(want) {
		test.Fatalf("FindInProse found %d tokens, want %d: %+v", len(found), len(want), found)
	}
	for index, each := range found {
		if each.Token != want[index].token || each.Word != want[index].word || each.Entry.Word != "door" {
			test.Errorf("finding %d is %q holding %q for %q, want %q holding %q", index, each.Token, each.Word,
				each.Entry.Word, want[index].token, want[index].word)
		}
		if !strings.HasPrefix(text[each.Offset:], each.Token) {
			test.Errorf("finding %d sits at %d, where the text reads %q", index, each.Offset,
				text[each.Offset:min(len(text), each.Offset+len(each.Token))])
		}
	}
	// fetch is read in names alone, so TypeScript's comment vocabulary says nothing of it.
	const sentence = "fetch the file, refetch it, and the orm and drizzle docs"
	if found := TypeScriptComments.FindInProse(sentence); len(found) != 0 {
		test.Errorf("TypeScript's comment vocabulary found %+v in a sentence of fetch, orm and drizzle", found)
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
