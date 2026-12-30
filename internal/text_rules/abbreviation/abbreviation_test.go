package abbreviation_test

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/text_rules/abbreviation"
	"github.com/system-inc/cohere/policy"
)

// Every finding carries exactly the values its message's text uses, since each language renders the id it names with
// those values and a missing one would print its placeholder. Run over one generated name per form of every entry,
// the same names nexus's tests judge, so no form of any word goes unchecked.
func TestFindGivesEachMessageItsValues(test *testing.T) {
	test.Parallel()
	valuesByMessage := map[string][]string{
		abbreviation.AbbreviatedIdentifier:  {"advice", "name"},
		abbreviation.AbbreviatedSuffix:      {"advice", "name", "suffix"},
		abbreviation.MillisecondSuffix:      {"name", "suggestion"},
		abbreviation.AbbreviatedWordSegment: {"advice", "name", "word"},
	}
	vocabulary := abbreviation.Policy
	for _, name := range oneNamePerForm(vocabulary) {
		finding, found := vocabulary.Find(name)
		if !found {
			test.Errorf("%q: not found", name)
			continue
		}
		want, known := valuesByMessage[finding.MessageId]
		if !known {
			test.Errorf("%q: message %q is none of the four", name, finding.MessageId)
			continue
		}
		if got := slices.Sorted(maps.Keys(finding.Values)); !slices.Equal(got, want) {
			test.Errorf("%q: values %v, want %v", name, got, want)
		}
	}
}

// A finding's spellings are the advice's own list: every one is quoted in the text the finding renders, so a language
// that renames by them renames to what the message says, never to a second reading of the entry.
func TestFindSpellsOnlyWhatItsAdviceSays(test *testing.T) {
	test.Parallel()
	vocabulary := abbreviation.Policy
	for _, name := range oneNamePerForm(vocabulary) {
		finding, found := vocabulary.Find(name)
		if !found {
			test.Errorf("%q: not found", name)
			continue
		}
		// The millisecond message quotes its one suggestion itself, so it is quoted here the way the text reads.
		text := finding.Values["advice"] + `"` + finding.Values["suggestion"] + `"`
		for _, spelling := range finding.Spellings {
			if !strings.Contains(text, `"`+spelling+`"`) {
				test.Errorf("%q: the spelling %q is not in the advice %q", name, spelling, text)
			}
		}
	}
}

// The spellings of each form, in the name's own case, one per meaning, and none where the advice names no name.
func TestFindNamesTheSpellingsItsAdviceOffers(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name string
		want []string
	}{
		{"cfg", []string{"configuration"}},
		// The vocabulary names Go's own word for it, and leaves to a language whether that word is free.
		{"err", []string{"error"}},
		{"cfgPath", []string{"configurationPath"}},
		{"parseCfgFile", []string{"parseConfigurationFile"}},
		{"MaxLen", []string{"MaxLength"}},
		{"ownerRef", []string{"ownerReference"}},
		{"timeoutMs", []string{"timeoutInMilliseconds"}},
		{"pos", []string{"position", "positive"}},
		{"resultPos", []string{"resultPosition", "resultPositive"}},
		{"fetchRes", []string{
			"fetchResult", "fetchResponse", "fetchResource", "fetchReserve", "fetchResolution",
		}},
		{"ch", []string{"channel", "character"}},
		{"outputDirPath", []string{"outputDirectoryPath", "outputDirectionPath"}},
		{"authHeader", []string{"authenticationHeader", "authorizationHeader"}},
		{"requireAuth", []string{"requireAuthentication", "requireAuthorization"}},
		// `authn` and `authz` each mean one word, so each names one spelling, the one the Go engine renames to.
		{"authnToken", []string{"authenticationToken"}},
		{"isAuthz", []string{"isAuthorization"}},
		// `sync` means one of three words, so it names three spellings and the Go engine renames to none (#h8xahnf).
		{"syncState", []string{"synchronizeState", "synchronousState", "synchronizationState"}},
		{"orderDataSyncEnabled", []string{
			"orderDataSynchronizeEnabled", "orderDataSynchronousEnabled", "orderDataSynchronizationEnabled",
		}},
		// `max` between two words names its one spelling (#p8vappq).
		{"getMaxAgeInMilliseconds", []string{"getMaximumAgeInMilliseconds"}},
		// A word with a second common meaning names both, so the Go engine renames none of these (#km58hdb).
		{"min", []string{"minimum", "minutes"}},
		{"etaMin", []string{"etaMinimum", "etaMinutes"}},
		{"minValueOf", []string{"minimumValueOf", "minutesValueOf"}},
		{"gainDb", []string{"gainDatabase", "gainDecibels"}},
		{"dbMeter", []string{"databaseMeter", "decibelsMeter"}},
		{"txPower", []string{"transactionPower", "transmitPower"}},
		{"uartTx", []string{"uartTransaction", "uartTransmit"}},
		{"cur", []string{"current", "cursor"}},
		{"curCode", []string{"currentCode", "cursorCode"}},
		{"isDst", []string{"isDestination", "isDaylightSavingTime"}},
		{"dstOffset", []string{"destinationOffset", "daylightSavingTimeOffset"}},
		{"succ", []string{"successor", "success"}},
		{"succRate", []string{"successorRate", "successRate"}},
		// Their plural and three words whose second meaning is one field's own keep one spelling (#km58hdb).
		{"succs", []string{"successors"}},
		{"valLoss", []string{"valueLoss"}},
		{"arrTime", []string{"arrayTime"}},
		{"headRef", []string{"headReference"}},
		// `levelDb` is a level in decibels as well as a product, so it asks where `mongoDb` reads clean.
		{"levelDb", []string{"levelDatabase", "levelDecibels"}},
		// `info` in every form names its one spelling (#p8vappq).
		{"getPeriodInfo", []string{"getPeriodInformation"}},
		{"userInfoPanel", []string{"userInformationPanel"}},
		// `admin` and `admins` in every form name their one spelling (#1jsseat).
		{"getAdminUser", []string{"getAdministratorUser"}},
		{"isAdmin", []string{"isAdministrator"}},
		{"listAdmins", []string{"listAdministrators"}},
		// `gt`, `gte` and `lt` in every form name their one spelling (#szg7j0g).
		{"whereGtValue", []string{"whereGreaterThanValue"}},
		{"isGte", []string{"isGreaterThanOrEqual"}},
		{"ltValue", []string{"lessThanValue"}},
		// `cert` and `certs` in every form name their one spelling (#k1ngcz8).
		{"readCertFile", []string{"readCertificateFile"}},
		{"serverCert", []string{"serverCertificate"}},
		{"loadCerts", []string{"loadCertificates"}},
		// `temp` means temporary or temperature, so it names both spellings and the Go engine renames to neither
		// (#zv6sc9v), and its plural `temps` names both plurals.
		{"writeTempFile", []string{"writeTemporaryFile", "writeTemperatureFile"}},
		{"cpuTemp", []string{"cpuTemporary", "cpuTemperature"}},
		{"readTemps", []string{"readTemporaries", "readTemperatures"}},
		// `int` and `ints` can mean integers or interrupts, so every form gives advice and names no spelling
		// (#hgf0d5c).
		{"intValue", nil},
		{"maxInt", nil},
		{"readIntList", nil},
		{"compareInts", nil},
		// `Var` can mean JavaScript's var keyword, which no word spells out, so its advice names no name.
		{"themeVarName", nil},
		{"themeVars", nil},
		{"vars", nil},
		{"varsFoo", nil},
		{"sb", nil},
		{"sbBottom", nil},
		{"scrollSbOffset", nil},
		{"fn", nil},
		{"argCount", nil},
		// `impl` would expand to `Implementation`, as wrong a name as the one it replaces, so it names none (#ftpcgxt).
		{"impl", nil},
		{"implFor", nil},
		{"OrmDatabaseImpl", nil},
		// A capitalized name's prefix is spelled in its case (#1t86wcj).
		{"CharCodeAt", []string{"CharacterCodeAt"}},
		{"ArgCount", []string{"ArgumentCount"}},
		// `opts` between two words can be the verb, so it asks (#fkcn31w).
		{"customerOptsIn", nil},
		{"weeklyOpts", nil},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			finding, found := abbreviation.Policy.Find(testCase.name)
			if !found {
				test.Fatalf("%q: not found", testCase.name)
			}
			if !slices.Equal(finding.Spellings, testCase.want) {
				test.Errorf("spellings %q, want %q", finding.Spellings, testCase.want)
			}
		})
	}
}

// oneNamePerForm is one generated name per form of every entry, the same names nexus's tests judge.
func oneNamePerForm(vocabulary *abbreviation.Vocabulary) []string {
	names := slices.Collect(maps.Keys(vocabulary.WholeByName))
	for _, entry := range slices.Concat(vocabulary.EarlyPrefixes, vocabulary.LatePrefixes) {
		names = append(names, entry.Abbreviation+"Widget")
	}
	for _, entry := range vocabulary.Suffixes {
		names = append(names, "widget"+abbreviation.Capitalize(entry.Abbreviation))
	}
	for _, entry := range vocabulary.Segments {
		names = append(names, "widget"+abbreviation.Capitalize(entry.Abbreviation)+"Name")
	}
	return names
}

// A name holding none of the words is no finding, and an allowed name is none even though it holds one.
func TestFindStaysQuietOnFullWords(test *testing.T) {
	test.Parallel()
	for _, name := range []string{
		"requestContext", "readError", "position", "URLSearchParams", "InnoDbIndex", "variables", "varsity",
		// A database product spelled with `Db` is a proper noun, inside a name and as its first word (#km58hdb).
		"innoDbLimit", "MongoDbStore", "mongoDb", "readDynamoDbTable", "dynamoDbClient", "RocksDb", "rocksDb",
		"openMariaDb", "mariaDb", "CouchDb", "couchDbUrl", "DuckDb", "duckDb", "IndexedDbStore", "indexedDb",
		// The words the second meanings spell out, and words that open with the same letters.
		"decibels", "transmitPower", "cursorPosition", "daylightSavingTime", "minutes", "success", "succeeded",
	} {
		if finding, found := abbreviation.Policy.Find(name); found {
			test.Errorf("%q reads as an abbreviation: %+v", name, finding)
		}
	}
}

// reasoning is the sentence every message but the millisecond one ends on, the `reasoning` phrase of the rule's
// message file, written out here so a rendered text is compared whole.
const reasoning = "A name is written once and read everywhere, so the letters saved at the declaration are paid back " +
	"at every call site by a reader who has to expand the abbreviation themselves and hope they expanded it the way " +
	"the author meant."

// rendered is a finding as the TypeScript rule prints it, from the rule's entry in the policy message catalog.
func rendered(test *testing.T, vocabulary *abbreviation.Vocabulary, name string) string {
	test.Helper()
	finding, found := vocabulary.Find(name)
	if !found {
		test.Fatalf("%q: not found", name)
	}
	return policy.MessageOf("nexus/consistency-no-abbreviated-identifier", finding.MessageId).Render(finding.Values)
}

// A word with one expansion renders every form byte for byte as it did when an entry held a single expansion, so
// the move to a list changed no finding anyone has read. The texts are the ones the rule printed before the move.
func TestFindRendersAWordWithOneExpansionAsBefore(test *testing.T) {
	test.Parallel()
	cases := []struct{ name, want string }{
		{"idx", `Identifier "idx" should not be abbreviated. Use "index" or a more descriptive name.`},
		{"pct", `Identifier "pct" should not be abbreviated. Use "percent".`},
		{"idxStart", `Identifier "idxStart" should not be abbreviated. Use "indexStart".`},
		{"rowProps", `Identifier "rowProps" should not end with "Props". Use "rowProperties".`},
		{"buildEnvName", `Identifier "buildEnvName" abbreviates "Env". Use "buildEnvironmentName".`},
		{"args", `Identifier "args" should not be abbreviated. Use "arguments", "commandArguments", ` +
			`"commandLineArguments", or a more descriptive name.`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := rendered(test, abbreviation.Policy, testCase.name); got != testCase.want+" "+reasoning {
				test.Errorf("got %q, want %q", got, testCase.want+" "+reasoning)
			}
		})
	}
}

// `pos` means position or positive, and a census found `resultPos` beside `resultNeg`, where it is positive, read
// back as `resultPosition`. Every form names both meanings now, in the file's order, and asks for whichever it is.
// `res`, `ch` and `dir` are the same: an audit of the Go fix's renames found each guessed, `res` read as a response
// where it meant a result or MakeMap's reserve, `ch` as a channel where it was a rune, `dir` as a directory where it
// was a ChanDir.
func TestFindNamesEveryMeaningOfAWordWithMore(test *testing.T) {
	test.Parallel()
	listed, loadError := abbreviation.Load([]byte(`{"abbreviations": [
		{"abbreviation": "neg", "expansions": ["negative", "negation"], "whole": {"style": "plain"}, "suffix": {}},
		{"abbreviation": "rel", "expansions": ["relative", "relation", "release"], "segment": {}}
	]}`), nil)
	if loadError != nil {
		test.Fatal(loadError)
	}
	cases := []struct {
		name       string
		vocabulary *abbreviation.Vocabulary
		want       string
	}{
		{"db", abbreviation.Policy, `Identifier "db" should not be abbreviated. ` +
			`Use "database" or "decibels", whichever it means.`},
		{"isDst", abbreviation.Policy, `Identifier "isDst" abbreviates "Dst". ` +
			`Use "isDestination" or "isDaylightSavingTime", whichever it means.`},
		{"pos", abbreviation.Policy, `Identifier "pos" should not be abbreviated. ` +
			`Use "position" or "positive", whichever it means, or a more descriptive name.`},
		{"posLabel", abbreviation.Policy, `Identifier "posLabel" should not be abbreviated. ` +
			`Use "positionLabel" or "positiveLabel", whichever it means.`},
		{"resultPos", abbreviation.Policy, `Identifier "resultPos" abbreviates "Pos". ` +
			`Use "resultPosition" or "resultPositive", whichever it means.`},
		{"res", abbreviation.Policy, `Identifier "res" should not be abbreviated. ` +
			`Use "result", "response", "resource", "reserve" or "resolution", whichever it means, or a more descriptive name.`},
		{"resBody", abbreviation.Policy, `Identifier "resBody" should not be abbreviated. ` +
			`Use "resultBody", "responseBody", "resourceBody", "reserveBody" or "resolutionBody", whichever it means.`},
		{"fetchRes", abbreviation.Policy, `Identifier "fetchRes" should not end with "Res". ` +
			`Use "fetchResult", "fetchResponse", "fetchResource", "fetchReserve" or "fetchResolution", whichever it means.`},
		{"ch", abbreviation.Policy, `Identifier "ch" should not be abbreviated. ` +
			`Use "channel" or "character", whichever it means, or a more descriptive name.`},
		{"doneCh", abbreviation.Policy, `Identifier "doneCh" abbreviates "Ch". ` +
			`Use "doneChannel" or "doneCharacter", whichever it means.`},
		{"outputDirPath", abbreviation.Policy, `Identifier "outputDirPath" abbreviates "Dir". ` +
			`Use "outputDirectoryPath" or "outputDirectionPath", whichever it means.`},
		// The census for #r0fa8pa found `recv` naming a receiver and a receive, `op` an operation, an operator
		// and an operand, and `sel` a selection and a select statement beside go/ast's selector.
		{"recv", abbreviation.Policy, `Identifier "recv" should not be abbreviated. ` +
			`Use "receiver" or "receive", whichever it means, or a more descriptive name.`},
		{"matchOp", abbreviation.Policy, `Identifier "matchOp" abbreviates "Op". ` +
			`Use "matchOperation", "matchOperator" or "matchOperand", whichever it means.`},
		{"selIndex", abbreviation.Policy, `Identifier "selIndex" should not be abbreviated. ` +
			`Use "selectionIndex", "selectorIndex" or "selectIndex", whichever it means.`},
		// The plain whole form, which no word in policy's file has two meanings in yet.
		{"neg", listed, `Identifier "neg" should not be abbreviated. ` +
			`Use "negative" or "negation", whichever it means.`},
		{"resultNeg", listed, `Identifier "resultNeg" should not end with "Neg". ` +
			`Use "resultNegative" or "resultNegation", whichever it means.`},
		// Three meanings are a list: commas, then "or" before the last.
		{"readRelPath", listed, `Identifier "readRelPath" abbreviates "Rel". ` +
			`Use "readRelativePath", "readRelationPath" or "readReleasePath", whichever it means.`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := rendered(test, testCase.vocabulary, testCase.name); got != testCase.want+" "+reasoning {
				test.Errorf("got %q, want %q", got, testCase.want+" "+reasoning)
			}
		})
	}
}

// `auth` means authentication or authorization, and a reader of `authHeader` cannot tell which (#3yv60pn), so every
// form names both and asks, as a whole name, a prefix and a segment wherever it stands. `authn` and `authz` each mean
// one word and name it.
func TestFindAsksWhetherAWordMeansAuthenticationOrAuthorization(test *testing.T) {
	test.Parallel()
	cases := []struct{ name, want string }{
		{"auth", `Identifier "auth" should not be abbreviated. ` +
			`Use "authentication" or "authorization", whichever it means, or a more descriptive name.`},
		{"authHeader", `Identifier "authHeader" should not be abbreviated. ` +
			`Use "authenticationHeader" or "authorizationHeader", whichever it means.`},
		{"authToken", `Identifier "authToken" should not be abbreviated. ` +
			`Use "authenticationToken" or "authorizationToken", whichever it means.`},
		{"isAuth", `Identifier "isAuth" abbreviates "Auth". ` +
			`Use "isAuthentication" or "isAuthorization", whichever it means.`},
		{"requireAuth", `Identifier "requireAuth" abbreviates "Auth". ` +
			`Use "requireAuthentication" or "requireAuthorization", whichever it means.`},
		{"userAuthToken", `Identifier "userAuthToken" abbreviates "Auth". ` +
			`Use "userAuthenticationToken" or "userAuthorizationToken", whichever it means.`},
		{"AuthHeader", `Identifier "AuthHeader" abbreviates "Auth". ` +
			`Use "AuthenticationHeader" or "AuthorizationHeader", whichever it means.`},
		// `oAuth` is an allowed segment only where a name opens with it, so a name whose first word ends in `o` before
		// `Auth` is still judged.
		{"noAuth", `Identifier "noAuth" abbreviates "Auth". ` +
			`Use "noAuthentication" or "noAuthorization", whichever it means.`},
		// OAuth later in the name is spelled `OAuth`, which holds no `oAuth`, so `noAuth` is still judged.
		{"noAuthOrOAuthToken", `Identifier "noAuthOrOAuthToken" abbreviates "Auth". ` +
			`Use "noAuthenticationOrOAuthToken" or "noAuthorizationOrOAuthToken", whichever it means.`},
		{"authn", `Identifier "authn" should not be abbreviated. Use "authentication" or a more descriptive name.`},
		{"authnToken", `Identifier "authnToken" should not be abbreviated. Use "authenticationToken".`},
		{"isAuthn", `Identifier "isAuthn" abbreviates "Authn". Use "isAuthentication".`},
		{"authz", `Identifier "authz" should not be abbreviated. Use "authorization" or a more descriptive name.`},
		{"authzPolicy", `Identifier "authzPolicy" should not be abbreviated. Use "authorizationPolicy".`},
		{"requireAuthz", `Identifier "requireAuthz" abbreviates "Authz". Use "requireAuthorization".`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := rendered(test, abbreviation.Policy, testCase.name); got != testCase.want+" "+reasoning {
				test.Errorf("got %q, want %q", got, testCase.want+" "+reasoning)
			}
		})
	}
}

// Every form of `auth` needs a word boundary after it, so the words it opens read clean, the spelled-out words among
// them. OAuth is the protocol's own name, short for neither meaning: inside a name, `googleOAuthToken`, the capital
// before `Auth` is no place a segment starts, and as a name's first word, `oAuthHeader`, it is the allowed segment
// `oAuth`. `OAuth1a.ts` is read by a file name rule as `oAuthA`. An allowed segment is looked for past its first
// place in the name, so `noAuth_oAuthToken`, whose first `oAuth` runs on from `n` and whose second opens a word, holds
// it, as a name holding `InnoDb` anywhere does.
func TestFindReadsAuthorAuthorityAndOAuthAsClean(test *testing.T) {
	test.Parallel()
	for _, name := range []string{
		"author", "authorName", "AuthorName", "authority", "Authorization", "authenticate", "Authentication",
		"authored", "isAuthenticated", "authenticationToken", "authorizationHeader", "readAuthorization",
		"oauth", "OAuth", "isOAuth", "googleOAuthToken", "OAuthProvider", "oAuth", "oAuthHeader", "oAuth2Token",
		"oAuthA", "readOAuth2Token", "noAuth_oAuthToken",
	} {
		if finding, found := abbreviation.Policy.Find(name); found {
			test.Errorf("%q reads as an abbreviation: %s", name, finding.Values["advice"])
		}
	}
}

// `sync` stands in for synchronize, synchronous or synchronization, and only its author knows which (#h8xahnf), so
// every form names all three and asks, as a whole name, a prefix and a segment wherever it stands. `UserSync` is how a
// file name rule reads `UserSync.ts`. Each form needs a word boundary after it, so the spelled-out words read clean,
// and a segment needs no capital before it, so `async` and `Async` do too.
func TestFindAsksWhichSynchronizationWordIsMeant(test *testing.T) {
	test.Parallel()
	cases := []struct{ name, want string }{
		{"sync", `Identifier "sync" should not be abbreviated. Use "synchronize", "synchronous" or ` +
			`"synchronization", whichever it means, or a more descriptive name.`},
		{"syncState", `Identifier "syncState" should not be abbreviated. Use "synchronizeState", ` +
			`"synchronousState" or "synchronizationState", whichever it means.`},
		{"orderDataSyncEnabled", `Identifier "orderDataSyncEnabled" abbreviates "Sync". Use ` +
			`"orderDataSynchronizeEnabled", "orderDataSynchronousEnabled" or "orderDataSynchronizationEnabled", ` +
			`whichever it means.`},
		{"UserSync", `Identifier "UserSync" abbreviates "Sync". Use "UserSynchronize", "UserSynchronous" or ` +
			`"UserSynchronization", whichever it means.`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := rendered(test, abbreviation.Policy, testCase.name); got != testCase.want+" "+reasoning {
				test.Errorf("got %q, want %q", got, testCase.want+" "+reasoning)
			}
		})
	}
	for _, name := range []string{
		"synchronize", "Synchronize", "synchronous", "isSynchronous", "synchronization", "SynchronizationState",
		"isSynchronized", "synchronizeCalendar", "async", "Async", "isAsync", "AsyncLocalStorage", "asynchronous",
	} {
		if finding, found := abbreviation.Policy.Find(name); found {
			test.Errorf("%q reads as an abbreviation: %s", name, finding.Values["advice"])
		}
	}
}

// `max` and `min` are judged between two words as well as whole, as a prefix and as a suffix (#p8vappq). The segment
// form sits after every earlier segment word, so `MaxLen` still reports `Len`. Each form needs a word boundary after
// the word, so the spelled-out words, and the words that only hold the letters, read clean.
func TestFindJudgesMaximumAndMinimumBetweenWords(test *testing.T) {
	test.Parallel()
	cases := []struct{ name, want string }{
		{"getMaxAgeInMilliseconds", `Identifier "getMaxAgeInMilliseconds" abbreviates "Max". ` +
			`Use "getMaximumAgeInMilliseconds".`},
		{"readMinValue", `Identifier "readMinValue" abbreviates "Min". ` +
			`Use "readMinimumValue" or "readMinutesValue", whichever it means.`},
		{"minValueOf", `Identifier "minValueOf" should not be abbreviated. ` +
			`Use "minimumValueOf" or "minutesValueOf", whichever it means.`},
		{"MaxLen", `Identifier "MaxLen" abbreviates "Len". Use "MaxLength".`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := rendered(test, abbreviation.Policy, testCase.name); got != testCase.want+" "+reasoning {
				test.Errorf("got %q, want %q", got, testCase.want+" "+reasoning)
			}
		})
	}
	for _, name := range []string{
		"getMaximumAge", "Maxwell", "readMinutes", "isMinimum", "AdministratorPanel", "MintColor",
	} {
		if finding, found := abbreviation.Policy.Find(name); found {
			test.Errorf("%q reads as an abbreviation: %s", name, finding.Values["advice"])
		}
	}
}

// `info` is judged in every form, spelled `information` as nexus's `Log.information` spells it (#p8vappq): the whole
// name, a prefix, a suffix and a segment, each naming its one spelling. Each form needs a word boundary after the word,
// so `information` itself and the words that only hold its letters read clean.
func TestFindJudgesInformationInEveryForm(test *testing.T) {
	test.Parallel()
	cases := []struct{ name, want string }{
		{"info", `Identifier "info" should not be abbreviated. Use "information" or a more descriptive name.`},
		{"infoPanel", `Identifier "infoPanel" should not be abbreviated. Use "informationPanel".`},
		{"getPeriodInfo", `Identifier "getPeriodInfo" should not end with "Info". Use "getPeriodInformation".`},
		{"userInfoPanel", `Identifier "userInfoPanel" abbreviates "Info". Use "userInformationPanel".`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := rendered(test, abbreviation.Policy, testCase.name); got != testCase.want+" "+reasoning {
				test.Errorf("got %q, want %q", got, testCase.want+" "+reasoning)
			}
		})
	}
	for _, name := range []string{"information", "getPeriodInformation", "isInformal", "readInfos", "Informant"} {
		if finding, found := abbreviation.Policy.Find(name); found {
			test.Errorf("%q reads as an abbreviation: %s", name, finding.Values["advice"])
		}
	}
}

// `admin` is judged in every form, spelled `administrator` (#1jsseat): the whole name, a prefix, a suffix and a
// segment, each naming its one spelling, and its plural `admins` is an entry of its own naming `administrators`, since
// each form needs a word boundary after the word. So `administrator` itself and the words that only hold its letters
// read clean, and a name holding both words reports the plural, which precedes it.
func TestFindJudgesAdministratorInEveryForm(test *testing.T) {
	test.Parallel()
	cases := []struct{ name, want string }{
		{"admin", `Identifier "admin" should not be abbreviated. Use "administrator" or a more descriptive name.`},
		{"adminUser", `Identifier "adminUser" should not be abbreviated. Use "administratorUser".`},
		{"isAdmin", `Identifier "isAdmin" should not end with "Admin". Use "isAdministrator".`},
		{"requireAdmin", `Identifier "requireAdmin" should not end with "Admin". Use "requireAdministrator".`},
		{"getAdminUser", `Identifier "getAdminUser" abbreviates "Admin". Use "getAdministratorUser".`},
		{"userAdminPanel", `Identifier "userAdminPanel" abbreviates "Admin". Use "userAdministratorPanel".`},
		{"admins", `Identifier "admins" should not be abbreviated. Use "administrators" or a more descriptive name.`},
		{"listAdmins", `Identifier "listAdmins" should not end with "Admins". Use "listAdministrators".`},
		{"readAdminsAdminPanel", `Identifier "readAdminsAdminPanel" abbreviates "Admins". ` +
			`Use "readAdministratorsAdminPanel".`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := rendered(test, abbreviation.Policy, testCase.name); got != testCase.want+" "+reasoning {
				test.Errorf("got %q, want %q", got, testCase.want+" "+reasoning)
			}
		})
	}
	for _, name := range []string{
		"administrator", "isAdministrator", "Administration", "administered", "AdministratorPanel", "sysadmin",
	} {
		if finding, found := abbreviation.Policy.Find(name); found {
			test.Errorf("%q reads as an abbreviation: %s", name, finding.Values["advice"])
		}
	}
}

// `gt`, `gte` and `lt` are judged in every form, spelled `greaterThan`, `greaterThanOrEqual` and `lessThan`
// (#szg7j0g): the whole name, a prefix, a suffix and a segment, each naming its one spelling. Each form needs a word
// boundary after the word, so `Gte` never reads as `Gt`, and `lte`, which is no entry, never reads as `lt`; a segment
// also needs a lowercase letter, a digit or no letter before it. So the full words, the words that only hold the
// letters, and `lte` read clean, and a name holding both `Gt` and `Gte` as whole words reports `Gte`, which precedes
// it.
func TestFindJudgesTheComparisonWordsInEveryForm(test *testing.T) {
	test.Parallel()
	cases := []struct{ name, want string }{
		{"gt", `Identifier "gt" should not be abbreviated. Use "greaterThan" or a more descriptive name.`},
		{"gtValue", `Identifier "gtValue" should not be abbreviated. Use "greaterThanValue".`},
		{"isGt", `Identifier "isGt" should not end with "Gt". Use "isGreaterThan".`},
		{"whereGtValue", `Identifier "whereGtValue" abbreviates "Gt". Use "whereGreaterThanValue".`},
		{"GtCondition", `Identifier "GtCondition" abbreviates "Gt". Use "GreaterThanCondition".`},
		{"gte", `Identifier "gte" should not be abbreviated. Use "greaterThanOrEqual" or a more descriptive name.`},
		{"gteValue", `Identifier "gteValue" should not be abbreviated. Use "greaterThanOrEqualValue".`},
		{"isGte", `Identifier "isGte" should not end with "Gte". Use "isGreaterThanOrEqual".`},
		{"whereGteValue", `Identifier "whereGteValue" abbreviates "Gte". Use "whereGreaterThanOrEqualValue".`},
		{"GteCondition", `Identifier "GteCondition" abbreviates "Gte". Use "GreaterThanOrEqualCondition".`},
		{"lt", `Identifier "lt" should not be abbreviated. Use "lessThan" or a more descriptive name.`},
		{"ltValue", `Identifier "ltValue" should not be abbreviated. Use "lessThanValue".`},
		{"isLt", `Identifier "isLt" should not end with "Lt". Use "isLessThan".`},
		{"whereLtValue", `Identifier "whereLtValue" abbreviates "Lt". Use "whereLessThanValue".`},
		// Both words whole in one name: the first segment entry that matches reports, and `gte` precedes `gt`.
		{"whereGtOrGteValue", `Identifier "whereGtOrGteValue" abbreviates "Gte". ` +
			`Use "whereGtOrGreaterThanOrEqualValue".`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := rendered(test, abbreviation.Policy, testCase.name); got != testCase.want+" "+reasoning {
				test.Errorf("got %q, want %q", got, testCase.want+" "+reasoning)
			}
		})
	}
	for _, name := range []string{
		"greaterThan", "isGreaterThanOrEqual", "lessThan", "GreaterThanCondition",
		"alternate", "isAlternate", "light", "filter", "getResult", "isDefault", "length", "multiply",
		"productGtin", "gtagEvent", "GtkWindow", "ltrDirection", "CompanyLtd", "OPERATOR_GTE", "GTE",
		"lte", "isLte", "lteValue", "LteSignalStrength",
	} {
		if finding, found := abbreviation.Policy.Find(name); found {
			test.Errorf("%q reads as an abbreviation: %s", name, finding.Values["advice"])
		}
	}
}

// A shortened word is refused between two others as it is at a name's start and end (#fkcn31w): our names end in what a
// thing is, `Interface` or `Type`, and `S3SigV4SignArgsInterface` hid two before it. A name gets one finding, so that
// one is told its `Args`, and told its `Sig` once `Args` is spelled out. `sig` and `ext` have three meanings each and
// name them all, `avg` and `btn` have one, and the words that only hold those letters read clean.
func TestFindJudgesAShortenedWordInTheMiddleOfAName(test *testing.T) {
	test.Parallel()
	cases := []struct{ name, want string }{
		{"S3SigV4SignArgsInterface", `Identifier "S3SigV4SignArgsInterface" abbreviates "Args". ` +
			`Use "S3SigV4SignArgumentsInterface".`},
		{"S3SigV4SignArgumentsInterface", `Identifier "S3SigV4SignArgumentsInterface" abbreviates "Sig". ` +
			`Use "S3SignatureV4SignArgumentsInterface", "S3SignalV4SignArgumentsInterface" or ` +
			`"S3SignificantV4SignArgumentsInterface", whichever it means.`},
		{"AnyFnType", `Identifier "AnyFnType" abbreviates "Fn". ` +
			`Use "callback", "handler", "factory", or a more descriptive name.`},
		{"BindingParamsInterface", `Identifier "BindingParamsInterface" abbreviates "Params". ` +
			`Use "BindingParametersInterface".`},
		{"FontConfigInputType", `Identifier "FontConfigInputType" abbreviates "Config". ` +
			`Use "FontConfigurationInputType".`},
		{"ConfigInterface", `Identifier "ConfigInterface" abbreviates "Config". Use "ConfigurationInterface".`},
		{"sig", `Identifier "sig" should not be abbreviated. ` +
			`Use "signature", "signal" or "significant", whichever it means, or a more descriptive name.`},
		{"fileExt", `Identifier "fileExt" should not end with "Ext". ` +
			`Use "fileExtension", "fileExternal" or "fileExtended", whichever it means.`},
		{"avgRating", `Identifier "avgRating" should not be abbreviated. Use "averageRating".`},
		{"submitBtnLabel", `Identifier "submitBtnLabel" abbreviates "Btn". Use "submitButtonLabel".`},
		// `opts` is a verb too, so between two words it asks and offers no spelling to rename to.
		{"ChatOptsInterface", `Identifier "ChatOptsInterface" abbreviates "Opts". ` +
			`Use "Options" for options, or a name with "opted" where somebody opts in or out.`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := rendered(test, abbreviation.Policy, testCase.name); got != testCase.want+" "+reasoning {
				test.Errorf("got %q, want %q", got, testCase.want+" "+reasoning)
			}
		})
	}
	for _, name := range []string{
		"S3SignatureV4SignArgumentsInterface", "signRequest", "signalKind", "isSignalled", "designKind", "assignOrder",
		"text", "context", "ContextKind", "next", "NextPage", "external", "ExternalType", "extension", "isExtraLarge",
		"refundOrder", "isRefreshed", "previewImage", "currencyCode", "ChartKind", "readStreamName", "resetForm",
		"averageRating", "submitButton", "MAX_ARGS_COUNT",
	} {
		if finding, found := abbreviation.Policy.Find(name); found {
			test.Errorf("%q reads as an abbreviation: %s", name, finding.Values["advice"])
		}
	}
}

// `cert` is judged in every form, spelled `certificate` (#k1ngcz8): the whole name, a prefix, a suffix and a segment,
// each naming its one spelling, and its plural `certs` is an entry of its own naming `certificates`, since each form
// needs a word boundary after the word. So `certificate` itself and the words that only hold its letters read clean,
// a constant's capitals among them, and a name holding both words reports the plural, which precedes it.
func TestFindJudgesCertificateInEveryForm(test *testing.T) {
	test.Parallel()
	cases := []struct{ name, want string }{
		{"cert", `Identifier "cert" should not be abbreviated. Use "certificate" or a more descriptive name.`},
		{"certPem", `Identifier "certPem" should not be abbreviated. Use "certificatePem".`},
		{"serverCert", `Identifier "serverCert" should not end with "Cert". Use "serverCertificate".`},
		{"readCertFile", `Identifier "readCertFile" abbreviates "Cert". Use "readCertificateFile".`},
		{"TlsCertOptions", `Identifier "TlsCertOptions" abbreviates "Cert". Use "TlsCertificateOptions".`},
		{"certs", `Identifier "certs" should not be abbreviated. Use "certificates" or a more descriptive name.`},
		{"loadCerts", `Identifier "loadCerts" should not end with "Certs". Use "loadCertificates".`},
		{"rootCertsCertPool", `Identifier "rootCertsCertPool" abbreviates "Certs". ` +
			`Use "rootCertificatesCertPool".`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := rendered(test, abbreviation.Policy, testCase.name); got != testCase.want+" "+reasoning {
				test.Errorf("got %q, want %q", got, testCase.want+" "+reasoning)
			}
		})
	}
	for _, name := range []string{
		"certificate", "certificates", "serverCertificate", "CertificateAuthority", "isCertain", "uncertainty",
		"Certified", "certify", "certbotRenewal", "concertHall", "ascertainValue", "TLS_CERT_PATH",
	} {
		if finding, found := abbreviation.Policy.Find(name); found {
			test.Errorf("%q reads as an abbreviation: %s", name, finding.Values["advice"])
		}
	}
}

// `temp` is refused as `tmp` is (#zv6sc9v), and we say temporary and temperature both, a model's
// `responseTemperature` beside a temporary file, so every form names both and asks which: the whole name, a prefix, a
// suffix and a segment. Its plural `temps` is an entry of its own naming both plurals, since each form needs a word
// boundary after the word. So the full words and the words that only hold its letters read clean, `template`,
// `tempo`, `Temporal`, `attempt` and `contempt` among them, and a name holding both words reports the plural, which
// precedes it.
func TestFindAsksWhetherAWordMeansTemporaryOrTemperature(test *testing.T) {
	test.Parallel()
	cases := []struct{ name, want string }{
		{"temp", `Identifier "temp" should not be abbreviated. ` +
			`Use "temporary" or "temperature", whichever it means, or a more descriptive name.`},
		{"tempPath", `Identifier "tempPath" should not be abbreviated. ` +
			`Use "temporaryPath" or "temperaturePath", whichever it means.`},
		{"cpuTemp", `Identifier "cpuTemp" should not end with "Temp". ` +
			`Use "cpuTemporary" or "cpuTemperature", whichever it means.`},
		{"writeTempFile", `Identifier "writeTempFile" abbreviates "Temp". ` +
			`Use "writeTemporaryFile" or "writeTemperatureFile", whichever it means.`},
		// A file name rule reads `TempFiles.ts` as this name.
		{"TempFiles", `Identifier "TempFiles" abbreviates "Temp". ` +
			`Use "TemporaryFiles" or "TemperatureFiles", whichever it means.`},
		{"temps", `Identifier "temps" should not be abbreviated. ` +
			`Use "temporaries" or "temperatures", whichever it means, or a more descriptive name.`},
		{"readTemps", `Identifier "readTemps" should not end with "Temps". ` +
			`Use "readTemporaries" or "readTemperatures", whichever it means.`},
		{"cpuTempsTempLog", `Identifier "cpuTempsTempLog" abbreviates "Temps". ` +
			`Use "cpuTemporariesTempLog" or "cpuTemperaturesTempLog", whichever it means.`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := rendered(test, abbreviation.Policy, testCase.name); got != testCase.want+" "+reasoning {
				test.Errorf("got %q, want %q", got, testCase.want+" "+reasoning)
			}
		})
	}
	for _, name := range []string{
		"temporary", "temporaryPath", "Temperature", "responseTemperature", "temperatures", "template",
		"TemplateName", "renderTemplate", "tempo", "tempoBpm", "Temporal", "isTemporal", "temptation", "tempest",
		"attempt", "attemptCount", "retryAttempt", "contempt", "contemporary", "TEMP_DIRECTORY", "OS_TEMP",
	} {
		if finding, found := abbreviation.Policy.Find(name); found {
			test.Errorf("%q reads as an abbreviation: %s", name, finding.Values["advice"])
		}
	}
}

// `int` is judged in every form (#hgf0d5c): the whole name, a prefix, a suffix and a segment. It almost always means
// integer and sometimes an interrupt, as adamic's `SignalInt` does, so every form gives advice naming integer and
// asking for a name saying it means an interrupt otherwise, names no spelling, and so is renamed by no engine. Its
// plural `ints` is an entry of its own, since each form needs a word boundary after the word. A digit closes the word
// as it does for every entry, so `readInt16` is judged. The words that only hold its letters read clean, `interval`,
// `internal`, `integer`, `interface`, `intent`, `Intl`, `hint`, `print` and `point` among them, and a name holding
// both words reports the plural, which precedes it.
//
// A name of ours that quotes a platform's whole name holds it as an allowed segment, at the name's end too, so
// `bytesToBigInt`, `isAParseIntCallee` and `toInt32` read clean. A bare `Int` is ours, so `maxInt` and `MaxInt` are
// judged, and so is a prefix of ours before a platform's name, `intOfBigInt`.
func TestFindJudgesIntegerInEveryForm(test *testing.T) {
	test.Parallel()
	const integerAdvice = `Use "Integer" for an integer, or a name saying it means an interrupt.`
	const integersAdvice = `Use "Integers" for integers, or a name saying it means interrupts.`
	cases := []struct{ name, want string }{
		{"int", `Identifier "int" should not be abbreviated. ` + integerAdvice},
		// An advice-style prefix names the word rather than the name, as the role words do.
		{"intValue", `Identifier "int" should not be abbreviated. ` + integerAdvice},
		{"maxInt", `Identifier "maxInt" should not end with "Int". ` + integerAdvice},
		{"MaxInt", `Identifier "MaxInt" should not end with "Int". ` + integerAdvice},
		{"readIntList", `Identifier "readIntList" abbreviates "Int". ` + integerAdvice},
		{"readInt16", `Identifier "readInt16" abbreviates "Int". ` + integerAdvice},
		// A file name rule reads `IntParser.ts` as this name.
		{"IntParser", `Identifier "IntParser" abbreviates "Int". ` + integerAdvice},
		{"intOfBigInt", `Identifier "int" should not be abbreviated. ` + integerAdvice},
		{"ints", `Identifier "ints" should not be abbreviated. ` + integersAdvice},
		{"compareInts", `Identifier "compareInts" should not end with "Ints". ` + integersAdvice},
		{"readIntsIntList", `Identifier "readIntsIntList" abbreviates "Ints". ` + integersAdvice},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := rendered(test, abbreviation.Policy, testCase.name); got != testCase.want+" "+reasoning {
				test.Errorf("got %q, want %q", got, testCase.want+" "+reasoning)
			}
			if finding, _ := abbreviation.Policy.Find(testCase.name); len(finding.Spellings) != 0 {
				test.Errorf("spellings %q, want none, since a word with two meanings is renamed by no engine",
					finding.Spellings)
			}
		})
	}
	for _, name := range []string{
		"integer", "integers", "isInteger", "parseInteger", "interval", "setInterval", "IntervalTimer", "internal",
		"isInternal", "interface", "InterfaceName", "intent", "userIntent", "Intl", "IntlFormatter", "into",
		"hint", "showHint", "print", "printLine", "Println", "point", "endpoint", "uint", "readUint16", "Uint8Array",
		"int64", "MAX_INT", "INT_SIZE",
		// The platform's whole names, and names of ours that quote them.
		"BigInt", "bytesToBigInt", "bigIntOfDigits", "describedBigInt", "BigInt64Array", "Int8Array", "Int16Array",
		"Int32Array", "readInt32Array", "parseInt", "parseIntPrefix", "ParseInt", "isAParseIntCallee", "ToInt32",
		"toInt32", "valueToInt32",
	} {
		if finding, found := abbreviation.Policy.Find(name); found {
			test.Errorf("%q reads as an abbreviation: %s", name, finding.Values["advice"])
		}
	}
}

// `Var` and `Vars` can mean JavaScript's var keyword, as a rule against it is named `NoVar`, and the keyword has no
// full word to expand to. So they offer no spelling: they say what to write for a variable, and ask for a name saying
// it means the keyword otherwise. `vars` still precedes `var`, so a name holding both reports the longer word, and it
// is judged as the whole name and as a prefix as well as a segment (#1ykwdb9), each form asking the same.
func TestFindAsksWhetherAWordMeansTheKeyword(test *testing.T) {
	test.Parallel()
	cases := []struct{ name, want string }{
		{"vars", `Identifier "vars" should not be abbreviated. ` +
			`Use "Variables" for variables, or a name saying it means JavaScript's var keyword.`},
		// An advice-style prefix names the abbreviation rather than the name, as the role words always have.
		{"varsFoo", `Identifier "vars" should not be abbreviated. ` +
			`Use "Variables" for variables, or a name saying it means JavaScript's var keyword.`},
		{"envVars", `Identifier "envVars" abbreviates "Vars". ` +
			`Use "Variables" for variables, or a name saying it means JavaScript's var keyword.`},
		{"NoVar", `Identifier "NoVar" abbreviates "Var". ` +
			`Use "Variable" for a variable, or a name saying it means JavaScript's var keyword.`},
		{"themeVarName", `Identifier "themeVarName" abbreviates "Var". ` +
			`Use "Variable" for a variable, or a name saying it means JavaScript's var keyword.`},
		{"themeVars", `Identifier "themeVars" abbreviates "Vars". ` +
			`Use "Variables" for variables, or a name saying it means JavaScript's var keyword.`},
		{"themeVarsVar", `Identifier "themeVarsVar" abbreviates "Vars". ` +
			`Use "Variables" for variables, or a name saying it means JavaScript's var keyword.`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := rendered(test, abbreviation.Policy, testCase.name); got != testCase.want+" "+reasoning {
				test.Errorf("got %q, want %q", got, testCase.want+" "+reasoning)
			}
		})
	}
}

// `sb` is Go's habit for a strings.Builder, but a census found it naming a scroll region's bottom, and its letters
// fit more words than a list could hold. So no form suggests a word: each asks what it holds.
func TestFindAsksWhatAnUnlistableWordHolds(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name string
		form abbreviation.Form
		want string
	}{
		{"sb", abbreviation.FormWhole, `Identifier "sb" should not be abbreviated. Spell out what it holds.`},
		// An advice-style prefix names the abbreviation rather than the name, as the role words always have.
		{"sbBottom", abbreviation.FormPrefix, `Identifier "sb" should not be abbreviated. Spell out what it holds.`},
		{"scrollSbOffset", abbreviation.FormSegment, `Identifier "scrollSbOffset" abbreviates "Sb". ` +
			`Spell out what it holds.`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if finding, _ := abbreviation.Policy.Find(testCase.name); finding.Form != testCase.form {
				test.Errorf("form %q, want %q", finding.Form, testCase.form)
			}
			got := rendered(test, abbreviation.Policy, testCase.name)
			if got != testCase.want+" "+reasoning {
				test.Errorf("got %q, want %q", got, testCase.want+" "+reasoning)
			}
			if strings.Contains(got, "stringBuilder") {
				test.Errorf("%q still guesses a builder", got)
			}
		})
	}
}

// plainNameAdvice is what every form of `impl` asks for, from policy/Abbreviations.json, written out so a rendered
// text is compared whole.
const plainNameAdvice = `Name it for what it is, without "Impl". Where its interface carries the "Interface" ` +
	`suffix, the class that implements it takes the plain name: "OrmDatabase" implements "OrmDatabaseInterface".`

// `impl` is short for implementation, and a rename to that word would be as wrong as the abbreviation: we name
// an
// interface with the `Interface` suffix so the class implementing it can own the plain name (#ftpcgxt). So every
// form asks for the plain name and names no spelling, as the whole name, a prefix and a segment wherever it stands,
// and the words that only hold its letters read clean.
func TestFindAsksAClassForItsPlainName(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name string
		form abbreviation.Form
		want string
	}{
		{"impl", abbreviation.FormWhole, `Identifier "impl" should not be abbreviated. ` + plainNameAdvice},
		// An advice-style prefix names the abbreviation rather than the name, as the role words always have.
		{"implFor", abbreviation.FormPrefix, `Identifier "impl" should not be abbreviated. ` + plainNameAdvice},
		{"OrmDatabaseImpl", abbreviation.FormSegment,
			`Identifier "OrmDatabaseImpl" abbreviates "Impl". ` + plainNameAdvice},
		{"OrmDatabaseImplLookup", abbreviation.FormSegment,
			`Identifier "OrmDatabaseImplLookup" abbreviates "Impl". ` + plainNameAdvice},
		// A file name rule reads `impl-for.ts` as this name.
		{"ImplFor", abbreviation.FormSegment, `Identifier "ImplFor" abbreviates "Impl". ` + plainNameAdvice},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			finding, _ := abbreviation.Policy.Find(testCase.name)
			if finding.Form != testCase.form || finding.Entry == nil || finding.Entry.Abbreviation != "impl" {
				test.Errorf("form %q of %+v, want %q of impl", finding.Form, finding.Entry, testCase.form)
			}
			if got := rendered(test, abbreviation.Policy, testCase.name); got != testCase.want+" "+reasoning {
				test.Errorf("got %q, want %q", got, testCase.want+" "+reasoning)
			}
		})
	}
	for _, name := range []string{
		"implicit", "Implicit", "implies", "implode", "simple", "Simple", "OrmSimpleArrayTransformer", "implementation",
		"Implementation", "implementationDetails", "nextImplementation", "ImplementationNotes", "Implements",
		"NotImplemented", "isImplemented",
	} {
		if finding, found := abbreviation.Policy.Find(name); found {
			test.Errorf("%q reads as an abbreviation: %s", name, finding.Values["advice"])
		}
	}
}

// The loader refuses an expansion list the languages would read as something other than meant, and the key it
// replaced, so a file written for the single expansion fails at startup rather than judging with none.
func TestLoadRefusesABrokenExpansionList(test *testing.T) {
	test.Parallel()
	cases := []struct{ name, file string }{
		{"an empty list where a form renames", `{"abbreviations": [
			{"abbreviation": "val", "expansions": [], "whole": {"style": "plain"}}]}`},
		{"an empty word in the list", `{"abbreviations": [
			{"abbreviation": "val", "expansions": ["value", ""], "segment": {}}]}`},
		{"the retired single expansion", `{"abbreviations": [
			{"abbreviation": "val", "expansion": "value", "whole": {"style": "plain"}}]}`},
		{"a lone word rather than a list", `{"abbreviations": [
			{"abbreviation": "val", "expansions": "value", "whole": {"style": "plain"}}]}`},
		{"an unknown segment style", `{"abbreviations": [
			{"abbreviation": "val", "expansions": ["value"], "segment": {"style": "loud"}}]}`},
		{"a segment asking for advice the entry lacks", `{"abbreviations": [
			{"abbreviation": "val", "expansions": ["value"], "segment": {"style": "advice"}}]}`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if _, loadError := abbreviation.Load([]byte(testCase.file), nil); loadError == nil {
				test.Errorf("the loader accepted it")
			}
		})
	}
	// The clean case beside them: advice alone carries a word with no expansions through every form that takes it.
	if _, loadError := abbreviation.Load([]byte(`{"abbreviations": [{"abbreviation": "sb", "advice": "Say.",
		"whole": {"style": "advice"}, "prefix": {"phase": "late", "style": "advice"},
		"segment": {"style": "advice"}}]}`,
	), nil); loadError != nil {
		test.Errorf("an advice-only entry is refused: %v", loadError)
	}
}

// Find tests the prefix, suffix and segment forms as literal text, which says what the patterns say only while an
// abbreviation is letters a to z. So the loader refuses anything else, rather than let a digit, a pattern's syntax
// or a letter that capitalizes in more than one byte quietly change what a form matches.
func TestLoadRefusesAnAbbreviationThatIsNotLetters(test *testing.T) {
	test.Parallel()
	for _, abbreviationText := range []string{"db2", "d.b", "d+", "Db", "dé", "d_b", ""} {
		test.Run(abbreviationText, func(test *testing.T) {
			test.Parallel()
			file := `{"abbreviations": [{"abbreviation": "` + abbreviationText + `", "expansions": ["database"], ` +
				`"prefix": {"phase": "late"}}]}`
			if _, loadError := abbreviation.Load([]byte(file), nil); loadError == nil {
				test.Errorf("the loader accepted %q", abbreviationText)
			}
		})
	}
}

// policy/NameWords.json holds a word policy/Abbreviations.json holds only to judge folders on it too, since a word
// there is judged in every other name already, and then with the same forms, expansions and advice, so the second
// entry is no second reading to drift (#1ykwdb9). It holds `docs`, judged in names on a path and never in an
// identifier (#zyq63kk), and `vars`, which folders are judged on as every name is.
func TestNameWordsReadEveryWordTheSharedVocabularyHoldsAsItDoes(test *testing.T) {
	test.Parallel()
	shared := map[string]*abbreviation.Entry{}
	for _, entry := range append(
		slices.Collect(maps.Values(abbreviation.Policy.WholeByName)),
		slices.Concat(
			abbreviation.Policy.EarlyPrefixes,
			abbreviation.Policy.LatePrefixes,
			abbreviation.Policy.Suffixes,
			abbreviation.Policy.Segments,
		)...,
	) {
		shared[entry.Abbreviation] = entry
	}
	nameWords := map[string]bool{}
	for _, entry := range slices.Concat(
		slices.Collect(maps.Values(abbreviation.NameWords.WholeByName)),
		abbreviation.NameWords.LatePrefixes,
		abbreviation.NameWords.Segments,
	) {
		nameWords[entry.Abbreviation] = true
		sharedEntry, inBoth := shared[entry.Abbreviation]
		if !inBoth {
			continue
		}
		// The reason is each file's own, saying why the word is in it; everything the languages read is the same.
		sameEntry := *entry
		sameEntry.Reason = sharedEntry.Reason
		if !reflect.DeepEqual(&sameEntry, sharedEntry) {
			test.Errorf("%q is in both policy/Abbreviations.json and policy/NameWords.json and reads differently: "+
				"%+v and %+v", entry.Abbreviation, sharedEntry, entry)
		}
	}
	if !nameWords["vars"] {
		test.Errorf("policy/NameWords.json holds no vars, so no folder is judged on it (#1ykwdb9)")
	}
	if !nameWords["cert"] || !nameWords["certs"] {
		test.Errorf("policy/NameWords.json holds no cert or certs, so no folder is judged on them (#k1ngcz8)")
	}
	if !nameWords["temp"] || !nameWords["temps"] {
		test.Errorf("policy/NameWords.json holds no temp or temps, so no folder is judged on them (#zv6sc9v)")
	}
	if !nameWords["int"] || !nameWords["ints"] {
		test.Errorf("policy/NameWords.json holds no int or ints, so no folder is judged on them (#hgf0d5c)")
	}
	if !nameWords["docs"] {
		test.Errorf("policy/NameWords.json holds no docs, so no folder is judged on it (#zyq63kk)")
	}
	if _, found := abbreviation.Policy.Find("docs"); found {
		test.Errorf("the shared vocabulary judges docs, so every identifier rule would read it")
	}
	finding, found := abbreviation.NameWords.Find("docsData")
	if !found || finding.Entry.Abbreviation != "docs" ||
		!slices.Equal(finding.Entry.Expansions, []string{"documentation"}) {
		test.Errorf("docsData: %+v (found %t), want docs as documentation", finding.Entry, found)
	}
	if _, loadError := abbreviation.Load(policy.NameWordsFile(), nil); loadError != nil {
		test.Errorf("policy/NameWords.json is refused: %v", loadError)
	}
}
