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
// IOs and IOsDevice are left, and after listed initialisms they are that initialism after those, so `APIOs` and
// `APIOS`, an API operating system, are both ApiOs. A plural stays a plural where the capital and the s are no listed
// initialism (Ids, Prs, Apids), and where the run before them is neither one capital nor listed initialisms (Xyos,
// Abos), so the reading stops at one capital.
//
// A version, a v and digits after a run, is a word of its own with one capital, so IPv4 is IpV4 and UUIDv4 is UuidV4,
// while a run of two before any other word gives its last capital to that word, Kirk's IPhone, left with MacOs and
// YouTube, and IPAddress is IpAddress. A v that opens no version is that word's (XYvalue), and a lone capital before
// a version is left as a name whose capitals all stand alone leaves it (Av1).
//
// A word Initialisms.json spells is spelled as listed wherever a name writes it, Kirk's Sqlite and OkLch, and a name
// already spelling it so is left, the X and OAuth of XOAuth1Credentials among them; a listed word followed by more of
// its letters is another word and folds as any run does (SqLiteral). `IOS` is listed as IOs, so one capital before a
// listed initialism is no rule of its own (`TTS` is Tts, `DOS` Dos), and a form in capitals opens only where its run
// does, so `BIOS` and GPIOs fold whole (BiosVersion, Gpios) while a form turning to lower case opens anywhere
// (MySqlite).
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
		"APIOs":                     "ApiOs",
		"APIOS":                     "ApiOs",
		"IOS":                       "IOs",
		"IOSVersion":                "IOsVersion",
		"TTS":                       "Tts",
		"DOS":                       "Dos",
		"BIOSVersion":               "BiosVersion",
		"readBIOS":                  "readBios",
		"GPIOs":                     "Gpios",
		"MYSQLite":                  "MySqlite",
		"XYOs":                      "Xyos",
		"ABOs":                      "Abos",
		"APIDs":                     "Apids",
		"IPv4":                      "IpV4",
		"IPv6":                      "IpV6",
		"HTTPv2":                    "HttpV2",
		"UUIDv4":                    "UuidV4",
		"IPv4Address":               "IpV4Address",
		"IPAddress":                 "IpAddress",
		"JSONToAv1":                 "JsonToAv1",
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
		"IPhone":             "IPhone",
		"MacOs":              "MacOs",
		"YouTube":            "YouTube",
		"IpV4":               "IpV4",
		"XYvalue":            "XYvalue",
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
// with the capital and not without it (DoProvider, IocContainer), and a guess when it knows both, ABCart's Cart and
// art, or neither, IDXfrob's xfrob and frob. A run read whole, a plural, a listed spelling and a version (HttpV2) are
// certain, but for three shapes (the ruling on #asg9zrq): a run of five capitals or more read whole that the dictionary
// doesn't know may be several words (`IMAGEURL`, `QUEUEID`, and QZXAPIKey's `QZXAPI`), while `ALBUM` is the word
// album; a run of three or more before a digit may end with its own letter or give it to the digits (AppleRootCAG2),
// while a listed run (SHA256Sum) and a run of two (`MD5`) are certain; and a run after a name's one opening
// lower-case letter may have lost that letter to camel case (fAQs, from `FAQ`), while a listed run after it (aURL) is
// certain.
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
		{"QZXAPIKey", "QzxapiKey", false},
		{"userIDs", "userIds", true},
		// CaG2, a generation's G2 after the certificate authority, and Cag2 are equally likely, so neither is named.
		{"AppleRootCAG2", "AppleRootCag2", false},
		{"SHA256Sum", "Sha256Sum", true},
		{"MD5", "Md5", true},
		{"IMAGEURL", "Imageurl", false},
		{"QUEUEID", "Queueid", false},
		{"ALBUM", "Album", true},
		{"OCSP", "Ocsp", true},
		// The boundary: five capitals no list or dictionary knows, read whole before Key, which the dictionary knows,
		// are a guess, where four (`OCSP`) are one initialism.
		{"QZXWVKey", "QzxwvKey", false},
		{"fAQs", "fAqs", false},
		{"aURL", "aUrl", true},
		{"SQLite", "Sqlite", true},
		{"OKLCHColor", "OkLchColor", true},
		{"IOs", "IOs", true},
		{"ABCart", "AbCart", false},
		{"IDXfrob", "IdXfrob", false},
		{"HTTPv2", "HttpV2", true},
		{"UUIDv4", "UuidV4", true},
		{"APIOs", "ApiOs", true},
		// `IOS` is a listed spelling, the ruling's IOs, and so certain; `TTS`, one capital before the listed TS, is no
		// listed spelling, so it folds to one word and is never TTs.
		{"IOS", "IOs", true},
		{"IOSVersion", "IOsVersion", true},
		{"APIOS", "ApiOs", true},
		{"TTS", "Tts", true},
		// Only a v opens a version. Another lower-case letter and digits after a run of two or more are no word
		// anyone gives the run's last capital to, so the split is a guess and gets no spelling: never HttpX2, and
		// never HttPx2 though the dictionary knows px.
		{"HTTPx2", "HttPx2", false},
		{"AESx4", "AeSx4", false},
		{"ABx2", "ABx2", false},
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

// A name in capitals with no lower-case letter is a shouted word where a run of three capitals or more in it is no
// listed initialisms or listed spelling, and spells an initialism otherwise: a run of two, a listed run and a listed
// spelling's written form, each beside digits too. A lower-case letter, an underscore, or a digit to open with makes
// it no screaming word.
func TestIsScreamingWord(test *testing.T) {
	test.Parallel()
	for name, want := range map[string]bool{
		"PORT":       true,
		"RED":        true,
		"IMAGEURL":   true,
		"QUEUEID":    true,
		"IOS":        false,
		"APIOS":      false,
		"TTS":        true,
		"DOS":        true,
		"QOS":        true,
		"AES256":     true,
		"JSONQZX":    true,
		"JSON":       false,
		"DB":         false,
		"ID":         false,
		"APIURL":     false,
		"HTTPS":      false,
		"OKLCH":      false,
		"SHA256":     false,
		"MD5":        false,
		"X":          false,
		"T1":         false,
		"Port":       false,
		"userID":     false,
		"MAX_RETRY":  false,
		"3DES":       false,
		"IMAGEURLs":  false,
		"":           false,
		"PORTNUMBER": true,
	} {
		if got := word_casing.IsScreamingWord(name); got != want {
			test.Errorf("IsScreamingWord(%q) = %t, want %t", name, got, want)
		}
	}
}

// A name opens with a listed word where its first capitals, or its first word, are listed initialisms or a listed
// spelling, whole. A capital that opens the next word is none of theirs, and a name opening lower-case has no such
// word.
func TestOpensWithListedWord(test *testing.T) {
	test.Parallel()
	for name, want := range map[string]bool{
		"HTTPClient":    true,
		"HttpClient":    true,
		"HTTPAPIKey":    true,
		"HTTPv2Client":  true,
		"URLs":          true,
		"UiState":       true,
		"Ui":            true,
		"DBConnection":  true,
		"IDBStore":      true,
		"IOSVersion":    true,
		"IOsVersion":    true,
		"OAuthConfig":   true,
		"SQLiteStore":   true,
		"UIDescriptor":  true,
		"UIDValidity":   false,
		"OStream":       false,
		"SQLiteral":     false,
		"Uint":          false,
		"DsType":        false,
		"Order":         false,
		"X":             false,
		"osVersion":     false,
		"":              false,
		"HttpsomeThing": false,
	} {
		if got := word_casing.OpensWithListedWord(name); got != want {
			test.Errorf("OpensWithListedWord(%q) = %t, want %t", name, got, want)
		}
	}
}

// Every listed spelling is what word casing writes for its written form, certainly, and a name spelling it so is
// left, so the list can neither suggest a name the rule would report again nor report our own spelling.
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
			test.Errorf("WordCased(%q) = %q, so our spelling is itself reported", spelling.Spelled, got)
		}
	}
}
