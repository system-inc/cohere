package consistency_no_uppercase_initialism_test

import (
	"testing"

	"github.com/system-inc/cohere/internal/go_language/check/analysistest"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_uppercase_initialism"
	"github.com/system-inc/cohere/policy"
)

// The registry's entry is well formed and its name fits the house scheme, so the rule reaches a finding line as a
// name a reader can look up.
func TestRuleIsAWellFormedHouseRule(test *testing.T) {
	test.Parallel()
	if validateError := consistency_no_uppercase_initialism.Rule.Validate(); validateError != nil {
		test.Fatal(validateError)
	}
	_, parseError := policy.Naming.ParseRuleName("cohere-go", "consistency-no-uppercase-initialism")
	if parseError != nil {
		test.Fatal(parseError)
	}
}

// The flagged fixtures carry a // want, with the suggested name, on every kind of declaration that spells an
// initialism in capitals, and analysistest fails on a finding no want expects as much as on a want nothing found, so
// the allowed and lookalike fixtures prove the rule stays quiet on names spelled as words, on uses and package names,
// on methods an interface of another package fixes, on directive names and examples, on one capital before a word,
// and on screaming snake case.
//
// Each .golden file beside a flagged file is that file with every offered rename applied to its declaring
// identifier, cohere-go's part, renaming each reference, left out. Every finding offers one, to the name its
// message suggests, so where a golden and a want disagree, the fix and the finding name two spellings.
func TestAnalyzer(test *testing.T) {
	test.Parallel()
	analysistest.RunWithSuggestedFixes(
		errorsOnly{test},
		analysistest.TestData(),
		consistency_no_uppercase_initialism.Analyzer,
		"flagged",
		"allowed",
		"lookalike",
	)
}

// renameExports is cohere-go's to read, so turning it on changes no finding and no rename the rule offers: the
// same fixtures, wants and goldens pass with it set.
func TestRenameExportsChangesNoFinding(test *testing.T) {
	test.Parallel()
	analyzer := consistency_no_uppercase_initialism.NewAnalyzer()
	if rule.RenamesExports(analyzer) {
		test.Fatal("renameExports is on by default, so the fix would rename exports nobody asked it to")
	}
	if setError := analyzer.Flags.Set(rule.RenameExportsOption, "true"); setError != nil {
		test.Fatal(setError)
	}
	if !rule.RenamesExports(analyzer) {
		test.Fatal("renameExports set to true reads as off")
	}
	analysistest.RunWithSuggestedFixes(errorsOnly{test}, analysistest.TestData(), analyzer, "flagged", "allowed",
		"lookalike")
}

// The verdict counts a build's new candidate for an unanswered Interface lookup only where the rule could take it as
// fixing the name, and leaves out a concrete type's method with an unexported name when our method is not an
// interface's (methodLookupHolds, #swv3jbw). That rests on foreignInterfaces indexing interfaces only, so no concrete
// method of another package fixes a name. unexportedmethods reaches an unexported concrete type's parseURL with the
// name and signature of a concrete type's parseURL and a generic type's of ours, and both stay findings, so a rule
// that let such a method fix either by its name and signature fails on its want.
func TestAnUnexportedConcreteForeignMethodNeverFixesAName(test *testing.T) {
	test.Parallel()
	analysistest.Run(errorsOnly{test}, analysistest.TestData(), consistency_no_uppercase_initialism.Analyzer,
		"unexportedmethods")
}

// The verdict leaves every concrete type's method out of a concrete method's count, exported or not (#njze5c0), which
// rests on foreignInterfaces indexing interfaces only. exportedmethods reaches an exported concrete type's ParseURL
// with the name and signature of a concrete type's ParseURL and a generic type's of ours, and both stay findings, so a
// rule that let such a method fix either by its name and signature fails on its want.
func TestAConcreteForeignMethodNeverFixesAConcreteName(test *testing.T) {
	test.Parallel()
	analysistest.Run(errorsOnly{test}, analysistest.TestData(), consistency_no_uppercase_initialism.Analyzer,
		"exportedmethods")
}

// The verdict's method index leaves out an alias of a type that is not an interface (#swv3jbw), and this rule reads
// interfaces alone, so an alias of a concrete type fixes no name here. An alias of a named type always reaches a
// package already in the closure, which declares the same methods. aliasedconcrete reaches foreign.Runner, an alias
// of a concrete type with HomeURL, and a HomeURL of ours stays a finding, so a rule that read a concrete alias's
// methods would fail on its want.
func TestAnAliasOfAConcreteTypeNeverFixesAName(test *testing.T) {
	test.Parallel()
	analysistest.Run(errorsOnly{test}, analysistest.TestData(), consistency_no_uppercase_initialism.Analyzer,
		"aliasedconcrete")
}

// An alias of an interface stays in the verdict's method index (#swv3jbw) because this rule reads one: build passes
// every type name to add, and add reads through an alias to its interface, which may have no other name.
// aliasedinterface reaches foreign.Located, an alias of an interface written in place, and place, which implements it,
// keeps its HomeURL silent, while shop, which implements nothing, stays a finding. A rule that skipped aliases fails on
// place, and the verdict would then index more than the rule reads, which is sound but no longer the rule's own.
func TestAnAliasOfAnInterfaceFixesAName(test *testing.T) {
	test.Parallel()
	analysistest.Run(errorsOnly{test}, analysistest.TestData(), consistency_no_uppercase_initialism.Analyzer,
		"aliasedinterface")
}

// The verdict's method index reads an interface's whole method set and a concrete type's declared methods only
// (#swv3jbw). This rule reads interfaces alone, so its part of that is two things: an interface's methods are its
// whole method set, embedded ones included, and a concrete type fixes no name, by a method it declares or one
// promoted to it. promotedmethods' place implements foreign.Located, which has HomeURL only by embedding an interface
// written in place, and its HomeURL stays silent; its shop has the HomeURL foreign.Runner has by promotion, and stays
// a finding. A rule that read an interface's explicit methods alone fails on place, and one that read a concrete
// type's method set fails on shop.
func TestOnlyDeclaredMethodsFixAName(test *testing.T) {
	test.Parallel()
	analysistest.Run(errorsOnly{test}, analysistest.TestData(), consistency_no_uppercase_initialism.Analyzer,
		"promotedmethods")
}

// A package-level alias, constant or variable that re-exports another package's object under that object's own name
// spells a name chosen where the object is declared (re_export), so it is left here and judged there. reexports
// hands on reexported's JSONValue, MaxID and HomeURL and three of the standard library's, and stays quiet on each;
// reexported, which is ours, carries the want for each of its names at its own declaration, so the finding moves there
// and is reported once. A re-export under another spelling, through a conversion or a call, or inside a function
// names something of its own and stays a finding, and so does a name whose value is another name of a spec. A variable
// handing on a function under its own name and a generic alias passing its own parameters straight through are
// re-exports too, and a generic alias that swaps, fixes or drops an argument stays a finding.
func TestAReExportIsJudgedWhereItsObjectIsDeclared(test *testing.T) {
	test.Parallel()
	analysistest.Run(errorsOnly{test}, analysistest.TestData(), consistency_no_uppercase_initialism.Analyzer,
		"reexports", "reexported")
}

// WordCased is the one split the rule suggests and cohere's initialisms codemod writes, so each case is a name the
// rule judges and the name both spell it. A run's last capital opens the word after it, a short word included (UrlTo,
// IdOf); a short word's capital and s after a listed initialism are that word, not a plural (JsonIs), and a plural
// wins where both readings fit (Apis, Uis, Piis) and where the run before the short word is no listed initialism
// either, since an unknown run is safer read whole (Qzxis); listed initialisms that spell a run whole split it
// (HttpApiKey), and a run they don't spell whole stays one word (QzxapiKey, Md5, XmlhttpxKey).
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
		// Left as they are.
		"IPv4":   "IPv4",
		"TKey":   "TKey",
		"AValue": "AValue",
		"Id":     "Id",
		"id":     "id",
		"X":      "X",
	}
	for name, want := range cases {
		if got := consistency_no_uppercase_initialism.WordCased(name); got != want {
			test.Errorf("WordCased(%q) = %q, want %q", name, got, want)
		}
	}
}

// errorsOnly hands analysistest.Run a reporter that isn't a testing.TB. Given a testing.TB, Run first proves the go
// command works by building a throwaway program, and a runner of prebuilt test binaries refuses a test that builds.
// Loading the fixtures needs only go list.
type errorsOnly struct{ test *testing.T }

func (reporter errorsOnly) Errorf(format string, arguments ...any) {
	reporter.test.Helper()
	reporter.test.Errorf(format, arguments...)
}
