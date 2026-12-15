package lookalike

import "net/url"

// One capital before a word looks like a run of two and is not an initialism: the second capital opens the word, as
// Phone does in IPhone, and a name whose capitals stand alone, MacOs and YouTube, holds no run at all.
var IPhone = "17"

var MacOs, YouTube = "15", "watch"

// A version already spelled as its own word, IP and V4.
var IpV4 = "127.0.0.1"

// A v that opens no version is the start of the word the second capital opens: X and Yvalue.
var XYvalue = 0

type TKey struct{}

var AValue = 1

// One capital before a listed initialism's capital and s is a one-letter word and that initialism, the I and OS of
// iOS, not a plural of IO.
var IOs = "17"

type IOsDevice struct{}

// A capital before a listed spelling written as listed is a one-letter word: X and OAuth.
type XOAuth1Credentials struct{}

// A screaming snake case name is consistency-no-screaming-snake-case's to report, so this rule leaves it.
const MAX_RETRIES = 3

const HTTP_STATUS_OK = 200

// An embedded field is named by its type, which is url's.
type Link struct {
	*url.URL
}

// A word in capitals inside a comment, a string or a struct tag names nothing: URL, JSON, ID.
type Payload struct {
	Value string `json:"userID" xml:"URL"`
}

var Message = "parse the URL and the JSON"
