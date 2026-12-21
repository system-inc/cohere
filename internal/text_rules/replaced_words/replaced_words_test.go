package replaced_words

import (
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

// Holds admits every name Find reports, so a rule may ask it first and pass over the rest.
func TestHoldsAdmitsEveryNameFindReports(test *testing.T) {
	test.Parallel()
	for _, name := range []string{"fetch", "isRefetching", "FETCH_HEAD", "chiefEtcher", "PREFETCHED"} {
		if !Policy.Holds(name) {
			test.Errorf("Holds(%q) is false, though the name holds the letters", name)
		}
	}
	for _, name := range []string{"request", "fetc", "etch", ""} {
		if Policy.Holds(name) {
			test.Errorf("Holds(%q) is true, though the name lacks the letters", name)
		}
	}
}

// policy/ReplacedWords.json loads with fetch alone, and its message never calls it an abbreviation.
// door, drizzle, orm and orms are no entries, so names holding them are no findings (#k5aqqjd).
func TestThePolicyFileHoldsItsWords(test *testing.T) {
	test.Parallel()
	want := []string{"fetch"}
	if len(Policy.Entries) != len(want) {
		test.Fatalf("the policy holds %d entries, want %d", len(Policy.Entries), len(want))
	}
	for index, entry := range Policy.Entries {
		if entry.Word != want[index] {
			test.Errorf("entry %d is %q, want %q", index, entry.Word, want[index])
		}
		if strings.Contains(strings.ToLower(entry.Message), "abbreviat") {
			test.Errorf("%s's message %q calls it an abbreviation", entry.Word, entry.Message)
		}
	}
	for _, name := range []string{"door", "doorName", "DoorKeeper", "doorway", "drizzle", "drizzleClient",
		"DrizzleSchema", "isDrizzled", "__drizzle_migrations", "orm", "Orm", "ormAdapter", "userOrm", "orm_rows",
		"orms", "userOrms", "OrmsTable"} {
		if finding, found := Policy.Find(name); found {
			test.Errorf("Find(%q) found %q for %q, want nothing", name, finding.Word, finding.Entry.Word)
		}
	}
}

// Each one-place change that would read the file as something other than meant is refused, with its reason.
func TestLoadRefusesWhatWouldReadAsSomethingElse(test *testing.T) {
	test.Parallel()
	const minimal = `{"about": "a", "replacedWords": [{"word": "fetch", "message": "Send.", "reason": "r"}]}`
	if _, loadError := Load([]byte(minimal), abbreviation.Policy); loadError != nil {
		test.Fatalf("the minimal file is refused (%v), so no refusal below would mean anything", loadError)
	}
	for _, refused := range []struct {
		name string
		file string
		want string
	}{
		{"unknown key", `{"replacedWords": [{"word": "fetch", "message": "Send.", "spelling": "x"}]}`, "unknown field"},
		// No entry is read only as a whole word, so the key is refused as any unknown one is.
		{
			"whole word",
			`{"replacedWords": [{"word": "fetch", "message": "Send.", "wholeWord": true}]}`,
			"unknown field",
		},
		{"capital", `{"replacedWords": [{"word": "Fetch", "message": "Send."}]}`, "lowercase letters"},
		{"hyphen", `{"replacedWords": [{"word": "re-fetch", "message": "Send."}]}`, "lowercase letters"},
		{"empty word", `{"replacedWords": [{"word": "", "message": "Send."}]}`, "lowercase letters"},
		{"empty message", `{"replacedWords": [{"word": "fetch", "message": " "}]}`, "no message"},
		{
			"twice",
			`{"replacedWords": [{"word": "fetch", "message": "Send."}, {"word": "fetch", "message": "Send."}]}`,
			"appears twice",
		},
		{"an abbreviation", `{"replacedWords": [{"word": "cfg", "message": "Send."}]}`, "also an abbreviation"},
	} {
		_, loadError := Load([]byte(refused.file), abbreviation.Policy)
		if loadError == nil || !strings.Contains(loadError.Error(), refused.want) {
			test.Errorf("%s: Load gave %v, want a refusal saying %q", refused.name, loadError, refused.want)
		}
	}
}
