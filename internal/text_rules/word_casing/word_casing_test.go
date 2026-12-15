package word_casing_test

import (
	"testing"

	"github.com/system-inc/cohere/internal/text_rules/word_casing"
	"github.com/system-inc/cohere/policy"
)

// WordCased is the one split the rule suggests and cohere's initialisms codemod writes, so each case is a name the
// rule judges and the name both spell it. A run's last capital opens the word after it, a short word included (UrlTo,
// IdOf); a short word's capital and s after a listed initialism are that word, not a plural (JsonIs), and a plural
// wins where both readings fit (Apis, Uis, Piis) and where the run before the short word is no listed initialism
// either, since an unknown run is safer read whole (Qzxis); listed initialisms that spell a run whole split it
// (HttpApiKey), and a run they don't spell whole stays one word (QzxapiKey, Md5, XmlhttpxKey).
//
// A listed initialism's capital and s after one capital are that initialism after a one-letter word, Kirk's IOs, so
// IOs and IOsDevice are left; a plural of two capitals stays a plural where the capital and the s are no listed
// initialism (Ids, Prs), and where the run before them is more than one capital (Apios).
//
// A word Initialisms.json spells is spelled as listed wherever a name writes it, Kirk's Sqlite and OkLch, and a name
// already spelling it so is left, the X and OAuth of XOAuth1Credentials among them; a listed word followed by more of
// its letters is another word and folds as any run does (SqLiteral).
func TestWordCased(test *testing.T) {
	test.Parallel()
	cases := map[string]string{
		"ID":                        "Id",
		"userID":                    "userId",
		"HTTPClient":                "HttpClient",
		"JSONEncoder":               "JsonEncoder",
		"JSONParser":                "JsonParser",
		"homeURLs":                  "homeUrls",
		"parseURLPath":              "parseUrlPath",
		"SHA256Sum":                 "Sha256Sum",
		"URLsToFetch":               "UrlsToFetch",
		"retryHTTP":                 "retryHttp",
		"userIDs":                   "userIds",
		"MD5":                       "Md5",
		"EnforceForTSTypes":         "EnforceForTsTypes",
		"TestJSONIsMachineReadable": "TestJsonIsMachineReadable",
		"JSONIs":                    "JsonIs",
		"URLTo":                     "UrlTo",
		"IDOf":                      "IdOf",
		"serverAPIs":                "serverApis",
		"userUIs":                   "userUis",
		"userPIIs":                  "userPiis",
		"QZXIs":                     "Qzxis",
		"JSONs":                     "Jsons",
		"HTTPAPIKey":                "HttpApiKey",
		"parseHTTPAPI":              "parseHttpApi",
		"HTTPSAPI":                  "HttpsApi",
		"XMLHTTPRequest":            "XmlHttpRequest",
		"QZXAPIKey":                 "QzxapiKey",
		"XMLHTTPXKey":               "XmlhttpxKey",
		"IDs":                       "Ids",
		"PRs":                       "Prs",
		"APIOs":                     "Apios",
		"SQLite":                    "Sqlite",
		"betterSQLiteAdapter":       "betterSqliteAdapter",
		"SQLiteral":                 "SqLiteral",
		"OKLCH":                     "OkLch",
		"OKLCHColor":                "OkLchColor",
		"parseOKLCH":                "parseOkLch",
		// Left as they are.
		"IOs":                "IOs",
		"IOsDevice":          "IOsDevice",
		"XOAuth1Credentials": "XOAuth1Credentials",
		"OAuth2Client":       "OAuth2Client",
		"Sqlite":             "Sqlite",
		"OkLch":              "OkLch",
		"IPv4":               "IPv4",
		"TKey":               "TKey",
		"AValue":             "AValue",
		"Id":                 "Id",
		"id":                 "id",
		"X":                  "X",
	}
	for name, want := range cases {
		if got := word_casing.WordCased(name); got != want {
			test.Errorf("WordCased(%q) = %q, want %q", name, got, want)
		}
	}
}

// SuggestedName gives WordCased's name, certain where no split is a guess and uncertain where one is, so a finding
// names a spelling only where it can be right. The run before a lower-case word gives its last capital to that word,
// which is certain when the part before is one capital or listed initialisms, or when the dictionary knows the word
// with the capital and not without it (DoProvider, IocContainer, QzxapiKey), and a guess when it knows both, ABCart's
// Cart and art, or neither, HTTPv2's pv and v. A run read whole, a plural and a listed spelling are certain.
func TestSuggestedName(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name      string
		suggested string
		isCertain bool
	}{
		{"userID", "userId", true},
		{"JSONEncoder", "JsonEncoder", true},
		{"DOProvider", "DoProvider", true},
		{"IOCContainer", "IocContainer", true},
		{"QZXAPIKey", "QzxapiKey", true},
		{"userIDs", "userIds", true},
		{"AppleRootCAG2", "AppleRootCag2", true},
		{"SQLite", "Sqlite", true},
		{"OKLCHColor", "OkLchColor", true},
		{"IOs", "IOs", true},
		{"ABCart", "AbCart", false},
		{"HTTPv2", "HttPv2", false},
		{"UUIDv4", "UuiDv4", false},
	}
	for _, testCase := range cases {
		suggested, isCertain := word_casing.SuggestedName(testCase.name)
		if suggested != testCase.suggested || isCertain != testCase.isCertain {
			test.Errorf("SuggestedName(%q) = %q, %t, want %q, %t", testCase.name, suggested, isCertain,
				testCase.suggested, testCase.isCertain)
		}
		if suggested != word_casing.WordCased(testCase.name) {
			test.Errorf("SuggestedName(%q) gives %q and WordCased %q, so the verdict and the suggestion part",
				testCase.name, suggested, word_casing.WordCased(testCase.name))
		}
	}
}

// Every listed spelling is what word casing writes for its written form, certainly, and a name spelling it so is
// left, so the list can neither suggest a name the rule would report again nor report the house's own spelling.
func TestEveryListedSpellingIsWordCasingsOwn(test *testing.T) {
	test.Parallel()
	spellings := policy.Initialisms.SpellingsLongestFirst()
	if len(spellings) == 0 {
		test.Fatal("Initialisms.json lists no spelling, so this test checks nothing")
	}
	for _, spelling := range spellings {
		if suggested, isCertain := word_casing.SuggestedName(spelling.Written); suggested != spelling.Spelled ||
			!isCertain {
			test.Errorf("SuggestedName(%q) = %q, %t, want %q, true", spelling.Written, suggested, isCertain,
				spelling.Spelled)
		}
		if got := word_casing.WordCased(spelling.Spelled); got != spelling.Spelled {
			test.Errorf("WordCased(%q) = %q, so the house spelling is itself reported", spelling.Spelled, got)
		}
	}
}
