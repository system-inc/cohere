package word_casing_test

import (
	"testing"

	"github.com/system-inc/cohere/internal/text_rules/word_casing"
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
		// Left as they are.
		"IOs":       "IOs",
		"IOsDevice": "IOsDevice",
		"IPv4":      "IPv4",
		"TKey":      "TKey",
		"AValue":    "AValue",
		"Id":        "Id",
		"id":        "id",
		"X":         "X",
	}
	for name, want := range cases {
		if got := word_casing.WordCased(name); got != want {
			test.Errorf("WordCased(%q) = %q, want %q", name, got, want)
		}
	}
}
