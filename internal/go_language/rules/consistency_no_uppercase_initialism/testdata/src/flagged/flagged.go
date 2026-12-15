package flagged

import (
	"encoding/json"

	"elsewhere"
)

const ID = 1 // want `"ID" spells an initialism in capitals. Use "Id"`

var userID = 2 // want `"userID" spells an initialism in capitals. Use "userId"`

var HTTPClient = "client" // want `"HTTPClient" .* Use "HttpClient"`

type JSONEncoder struct{} // want `"JSONEncoder" .* Use "JsonEncoder"`

type HTTPServer struct { // want `"HTTPServer" .* Use "HttpServer"`
	// The tag carries the external spelling, so the field's own name is ours.
	UserID   string   `json:"userID"` // want `"UserID" .* Use "UserId"`
	homeURLs []string // want `"homeURLs" .* Use "homeUrls"`
}

func ParseURL(requestID string) (responseURL string) { // want `"ParseURL" .* Use "ParseUrl"` `"requestID" .* Use "requestId"` `"responseURL" .* Use "responseUrl"`
	parseURLPath := requestID // want `"parseURLPath" .* Use "parseUrlPath"`
	responseURL = parseURLPath
	return responseURL
}

func Digest(names []string) int {
	SHA256Sum := 0              // want `"SHA256Sum" .* Use "Sha256Sum"`
	for nameID := range names { // want `"nameID" .* Use "nameId"`
		SHA256Sum += nameID
	}
	var URLsToFetch []string // want `"URLsToFetch" .* Use "UrlsToFetch"`
	_ = URLsToFetch
	return SHA256Sum
}

func Retry() {
retryHTTP: // want `"retryHTTP" .* Use "retryHttp"`
	for {
		break retryHTTP
	}
}

func Describe(subject any) string {
	switch valueID := subject.(type) { // want `"valueID" .* Use "valueId"`
	case string:
		return valueID
	}
	return ""
}

func Lookup[KeyID comparable](keys map[KeyID]string) int { // want `"KeyID" .* Use "KeyId"`
	return len(keys)
}

// A receiver's name and a method's name are both ours when no interface fixes them.
func (serverAPI *HTTPServer) ServeJSON() {} // want `"serverAPI" .* Use "serverApi"` `"ServeJSON" .* Use "ServeJson"`

// fetcher is our own interface, so its method and the method implementing it are ours and renamed together.
type fetcher interface {
	FetchURL() string // want `"FetchURL" .* Use "FetchUrl"`
}

type page struct{}

func (current page) FetchURL() string { return "" } // want `"FetchURL" .* Use "FetchUrl"`

var _ fetcher = page{}

// record spells MarshalJSON with a signature json.Marshaler does not have, so no interface fixes the name.
type record struct{}

func (current record) MarshalJSON() string { return "" } // want `"MarshalJSON" .* Use "MarshalJson"`

var _ = json.Valid

// partial has only one of elsewhere.Located's two methods, so it does not implement it and the name is ours.
type partial struct{}

func (current partial) HomeURL() string { return "" } // want `"HomeURL" .* Use "HomeUrl"`

// keyed shares a name with elsewhere.Keyed's method and takes a parameter it does not, so no instantiation fixes it.
type keyed struct{}

func (current keyed) KeyID(extra int) string { return "" } // want `"KeyID" .* Use "KeyId"`

var _ elsewhere.Identified = nil

// A plural initialism ends in a lone s.
var userIDs []int // want `"userIDs" .* Use "userIds"`

var MD5 = "digest" // want `"MD5" .* Use "Md5"`

// A sentence in a comment never names anything, so URL here is quiet; the declaration below is not.
var sessionTTL = 3 // want `"sessionTTL" .* Use "sessionTtl"`

// A capital outside ASCII is a capital too, so Δ and T are a run of two, and only a walk of the name's runes sees it.
var averageΔT = 4 // want `"averageΔT" .* Use "averageΔt"`

// A run's last capital opens the word after it, a short one too.
var URLTo = "" // want `"URLTo" .* Use "UrlTo"`

var IDOf = 0 // want `"IDOf" .* Use "IdOf"`

var JSONParser = 0 // want `"JSONParser" .* Use "JsonParser"`

// The capital and the s of a short word the shouting vocabulary names, after an initialism it lists, are that word,
// not a plural: Is after JSON.
var JSONIs = true // want `"JSONIs" .* Use "JsonIs"`

// Where both readings fit, the plural wins: API and UI are listed, and APIs and UIs are their plurals.
var serverAPIs, userUIs = 0, 0 // want `"serverAPIs" .* Use "serverApis"` `"userUIs" .* Use "userUis"`

// A run the shouting vocabulary's initialisms spell whole is split into them, each a word of its own.
var HTTPAPIKey = "" // want `"HTTPAPIKey" .* Use "HttpApiKey"`

// A run they don't spell whole stays one word, since a cut there would be a guess: OCSP is no listed initialism.
var OCSPKey = "" // want `"OCSPKey" .* Use "OcspKey"`

// A listed spelling is written as listed: SQLite is the word Sqlite, not SQ and Lite.
var SQLiteAdapter = "" // want `"SQLiteAdapter" .* Use "SqliteAdapter"`

// Where the split is a guess, ABCart's Cart or art, no spelling is suggested and no rename offered.
var ABCart = "" // want `"ABCart" spells an initialism in capitals. Spell each of its words with one capital`

// So is a run of five capitals or more the dictionary doesn't know, read whole, which may be QZX and API, Image and
// Url, Queue and Id; a run of three or more before a digit, CaG2 or Cag2; and a run after a name's one opening letter,
// which may be FAQ with its F lowered for camel case.
var QZXAPIKey = "" // want `"QZXAPIKey" spells an initialism in capitals. Spell each of its words with one capital`

var IMAGEURL = "" // want `"IMAGEURL" spells an initialism in capitals. Spell each of its words with one capital`

var QUEUEID = "" // want `"QUEUEID" spells an initialism in capitals. Spell each of its words with one capital`

var AppleRootCAG2 = "" // want `"AppleRootCAG2" spells an initialism in capitals. Spell each of its words with one`

var fAQs = "" // want `"fAQs" spells an initialism in capitals. Spell each of its words with one capital`

// A listed initialism's capital and s after listed initialisms are that initialism, API and OS of an API operating
// system, and a run before them that is neither one capital nor listed initialisms is a plural read whole.
var APIOs, APIOS = 0, 0 // want `"APIOs" .* Use "ApiOs"` `"APIOS" .* Use "ApiOs"`

var XYOs, ABOs = 0, 0 // want `"XYOs" .* Use "Xyos"` `"ABOs" .* Use "Abos"`

// A capital and s that are no listed initialism end a plural: DS and RS are none.
var IDs, PRs, APIDs = 0, 0, 0 // want `"IDs" .* Use "Ids"` `"PRs" .* Use "Prs"` `"APIDs" .* Use "Apids"`

// A version is a word of its own with one capital, IP and v4, and the run before it is words of their own too.
var IPv4, IPv6, HTTPv2, UUIDv4 = "", "", "", "" // want `"IPv4" .* Use "IpV4"` `"IPv6" .* Use "IpV6"` `"HTTPv2" .* Use "HttpV2"` `"UUIDv4" .* Use "UuidV4"`

var IPAddress = "" // want `"IPAddress" .* Use "IpAddress"`

// A lone capital before a version is left, as in a name whose capitals all stand alone: Av1.
var JSONToAv1 = "" // want `"JSONToAv1" .* Use "JsonToAv1"`
