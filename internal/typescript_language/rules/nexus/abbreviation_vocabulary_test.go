package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/text_rules/abbreviation"
	"github.com/system-inc/cohere/policy"
)

// TestAbbreviationVocabularyCarriesEveryWordInOrder pins what the file must hold, form by form.
//
// These lists are the Go literals the vocabulary was moved out of, read off the rule at cohere
// d53901e, so the move is checked as count in and count out with the order kept. They are a second
// copy on purpose: an expectation derived from the file could not notice an entry dropped from it.
// Adding a word means adding it here too, which is the moment to decide where in its phase it runs.
//
// Order matters only where entries can both match one name, and the test pins all of it anyway:
// `ms` between `params` and `ref` is observable (`timeoutMsRef` reports the millisecond form), and
// `vars` before `var` decides which replacement a name gets.
func TestAbbreviationVocabularyCarriesEveryWordInOrder(test *testing.T) {
	test.Parallel()

	abbreviationsOf := func(entries []*abbreviation.Entry) []string {
		words := make([]string, 0, len(entries))
		for _, entry := range entries {
			words = append(words, entry.Abbreviation)
		}
		return words
	}
	wholeWords := make([]string, 0, len(vocabulary.WholeByName))
	for word := range vocabulary.WholeByName {
		wholeWords = append(wholeWords, word)
	}
	slices.Sort(wholeWords)

	cases := []struct {
		form string
		got  []string
		want []string
	}{
		// The switch (13), the early group (7), exactAbbreviations (10), the thirteen Go words @system_cohere
		// added for every language on #ec8mvbg, the twenty-three go/ast, go/types and go/ir taught (#r0fa8pa),
		// `vars` (#1ykwdb9), `auth`, `authn` and `authz` (#3yv60pn), `impl` (#ftpcgxt), `sync` (#h8xahnf), `info`
		// (#p8vappq), `admins` and `admin` (#1jsseat), `gte`, `gt` and `lt` (#szg7j0g), `certs` and `cert`
		// (#k1ngcz8), `temps` and `temp` (#zv6sc9v), `ints` and `int` (#hgf0d5c), and `sig`, `ext`, `avg` and `btn`
		// (#fkcn31w). Whole-word matches cannot overlap, so this one is compared as a set.
		{"whole", wholeWords, sortedCopy([]string{
			"prop", "props", "param", "params", "ref", "config", "idx", "arg", "args", "acc", "char", "fn", "str",
			"ctx", "db", "tx", "opts", "cur", "pct", "prev",
			"val", "arr", "obj", "num", "res", "err", "req", "msg", "min", "max", "vars",
			"buf", "tmp", "pkg", "src", "dst", "conn", "cmd", "cfg", "pos", "wg", "mu", "ch", "sb",
			"instrs", "instr", "succs", "succ", "preds", "pred", "prog", "alloc", "addr", "conds", "cond", "chan",
			"expr", "func", "fset", "recv", "op", "stmt", "ptr", "typ", "sel", "anon", "deref",
			"auth", "authn", "authz", "impl", "sync", "info", "admins", "admin", "gte", "gt", "lt", "certs", "cert",
			"temps", "temp", "ints", "int", "sig", "ext", "avg", "btn",
		})},
		// The early group's loop, in its order.
		{"early prefix", abbreviationsOf(vocabulary.EarlyPrefixes), []string{
			"ctx", "db", "tx", "opts", "cur", "pct", "prev",
		}},
		// The late group (9), the role prefixes (3), prefixAbbreviations (10), `vars`, the thirteen Go words, the
		// syntax tree's twenty-three, the three auth words, `impl` and `sync`, then `min` and `max`, moved last with
		// their segment form, and `info` (#p8vappq), then `admins` and `admin` (#1jsseat), then `gte`, `gt` and `lt`
		// (#szg7j0g), then `certs` and `cert` (#k1ngcz8), then `temps` and `temp` (#zv6sc9v), then `ints` and `int`
		// (#hgf0d5c), then `sig`, `ext`, `avg` and `btn` (#fkcn31w). No two of these can match one name, so their
		// relative order was never observable; the file's order is pinned.
		{"late prefix", abbreviationsOf(vocabulary.LatePrefixes), []string{
			"prop", "props", "param", "params", "ref", "config", "idx", "arg", "args", "char", "fn", "str",
			"val", "arr", "obj", "num", "res", "err", "req", "msg", "vars",
			"buf", "tmp", "pkg", "src", "dst", "conn", "cmd", "cfg", "pos", "wg", "mu", "ch", "sb",
			"instrs", "instr", "succs", "succ", "preds", "pred", "prog", "alloc", "addr", "conds", "cond", "chan",
			"expr", "func", "fset", "recv", "op", "stmt", "ptr", "typ", "sel", "anon", "deref",
			"auth", "authn", "authz", "impl", "sync", "min", "max", "info", "admins", "admin", "gte", "gt", "lt",
			"certs", "cert", "temps", "temp", "ints", "int", "sig", "ext", "avg", "btn",
		}},
		// The hand-written suffix chain (12), the millisecond check where it ran, and suffixAbbreviations (10), in the
		// chain's order, then `info` (#p8vappq), `admins` and `admin` (#1jsseat), `gte`, `gt` and `lt` (#szg7j0g),
		// `certs` and `cert` (#k1ngcz8), `temps` and `temp` (#zv6sc9v), `ints` and `int` (#hgf0d5c), and `sig`, `ext`,
		// `avg` and `btn` (#fkcn31w). No name ends in
		// two of these, so `min` and `max` moving last with their segment form changes no suffix finding.
		{"suffix", abbreviationsOf(vocabulary.Suffixes), []string{
			"prop", "props", "param", "params", "ms", "ref", "config", "idx", "arg", "args", "char", "fn", "str",
			"val", "arr", "obj", "num", "res", "err", "req", "msg", "min", "max", "info", "admins", "admin",
			"gte", "gt", "lt", "certs", "cert", "temps", "temp", "ints", "int", "sig", "ext", "avg", "btn",
		}},
		// Every word but `ms`, whose suffix form reads a word anywhere, and `acc`, judged only alone, in the file's
		// order. The first list's words, `prop` through `msg`, and `ctx`, `opts`, `cur`, `pct` and `prev` gained the
		// form on #fkcn31w, so a name holding one of them and a word after it in the file reports the earlier:
		// `ConfigDir` reports `Config`, and `MaxLen` still reports `Len`.
		{"segment", abbreviationsOf(vocabulary.Segments), []string{
			"prop", "props", "param", "params", "ref", "config", "idx", "arg", "args", "char", "fn", "str",
			"val", "arr", "obj", "num", "res", "err", "req", "msg", "ctx",
			"cwd", "dir", "env", "cli", "len", "seq", "db", "tx", "opts", "cur", "pct", "prev", "vars", "var",
			"buf", "tmp", "pkg", "src", "dst", "conn", "cmd", "cfg", "pos", "wg", "mu", "ch", "sb",
			"instrs", "instr", "succs", "succ", "preds", "pred", "prog", "alloc", "addr", "conds", "cond", "chan",
			"expr", "func", "fset", "recv", "op", "stmt", "ptr", "typ", "sel", "anon", "deref",
			"auth", "authn", "authz", "impl", "sync", "min", "max", "info", "admins", "admin", "gte", "gt", "lt",
			"certs", "cert", "temps", "temp", "ints", "int", "sig", "ext", "avg", "btn",
		}},
		// The proper nouns, each database product in both spellings (#km58hdb), then the platform's whole names that
		// hold `int` (#hgf0d5c).
		{"allowed segment", vocabulary.AllowedSegments, []string{
			"InnoDb", "innoDb", "MongoDb", "mongoDb", "DynamoDb", "dynamoDb", "RocksDb", "rocksDb", "MariaDb",
			"mariaDb", "CouchDb", "couchDb", "DuckDb", "duckDb", "IndexedDb", "indexedDb", "oAuth", "BigInt", "bigInt",
			"Int8Array", "Int16Array", "Int32Array", "ParseInt", "parseInt", "ToInt32", "toInt32",
		}},
	}
	for _, testCase := range cases {
		test.Run(testCase.form, func(test *testing.T) {
			test.Parallel()
			if !slices.Equal(testCase.got, testCase.want) {
				test.Errorf(
					"%d entries %v, want %d %v",
					len(testCase.got),
					testCase.got,
					len(testCase.want),
					testCase.want,
				)
			}
		})
	}
	if len(vocabulary.AllowedNames) != 1 || !vocabulary.AllowedNames["URLSearchParams"] {
		test.Errorf("allowed names %v, want only URLSearchParams", vocabulary.AllowedNames)
	}
}

// TestAbbreviationVocabularyJudgesEveryForm runs one generated name through every form of every
// entry and checks the message id and the suggestion each produces.
//
// The table above proves the entries are present; this proves each one is wired to the branch it
// names, which a form read into the wrong table would fail.
func TestAbbreviationVocabularyJudgesEveryForm(test *testing.T) {
	test.Parallel()

	judged := 0
	for word := range vocabulary.WholeByName {
		finding, found := findAbbreviation(word, true)
		if !found || finding.form != "whole" || finding.message.Id != abbreviatedIdentifierText.Id {
			test.Errorf("whole %q: got %+v, want %s", word, finding, abbreviatedIdentifierText.Id)
		}
		judged++
	}
	for _, entry := range append(
		append([]*abbreviation.Entry{}, vocabulary.EarlyPrefixes...),
		vocabulary.LatePrefixes...,
	) {
		name := entry.Abbreviation + "Widget"
		finding, found := findAbbreviation(name, true)
		if !found || finding.form != "prefix" || finding.message.Id != abbreviatedIdentifierText.Id {
			test.Errorf("prefix %q: got %+v, want %s", name, finding, abbreviatedIdentifierText.Id)
		}
		judged++
	}
	for _, entry := range vocabulary.Suffixes {
		name := "widget" + abbreviation.Capitalize(entry.Abbreviation)
		wantId := abbreviatedSuffixText.Id
		if entry.Suffix.Matcher == "millisecondWord" {
			wantId = millisecondSuffixText.Id
		}
		finding, found := findAbbreviation(name, true)
		if !found || finding.form != "suffix" || finding.message.Id != wantId {
			test.Errorf("suffix %q: got %+v, want %s", name, finding, wantId)
		}
		judged++
	}
	for _, entry := range vocabulary.Segments {
		name := "widget" + abbreviation.Capitalize(entry.Abbreviation) + "Name"
		finding, found := findAbbreviation(name, true)
		if !found || finding.form != "segment" || finding.entry != entry {
			test.Errorf("segment %q: got %+v, want %s", name, finding, entry.Abbreviation)
		}
		judged++
	}
	// 88 whole, 87 prefix, 39 suffix, 94 segment: the counts the table above pins.
	if judged != 308 {
		test.Errorf("judged %d forms, want 308", judged)
	}
}

// TestAbbreviationSegmentsJudgeOnlyTheWholeWord: the short Go words are judged only as a whole camelCase word, so a
// name that holds their letters inside a longer word is not an abbreviation. `ch` must never read `Check`, nor `pos`
// read `Posix`, nor `buf` read `Buffer`. The words go/ast, go/types and go/ir taught are held the same way, since
// each opens real words: `Cond` must never read `Condition`, `Chan` `Change`, `Op` `Open` or `Optional`, `Func`
// `Function`, `Prog` `Progress`, `Sel` `Select` or `Self`, nor `Typ` `Type` or `Typical`. `Auth` must never read
// `Author`, `Authority`, `Authorization` or `Authenticated`, nor OAuth's `OAuth` (#3yv60pn). `Impl` must never read
// `Implementation`, `Implicit`, `Implies` or `Implements`, nor the `impl` inside `simple` (#ftpcgxt). `Sync` must
// never read `Synchronize`, `Synchronous` or `Synchronized`, nor the `sync` inside `async` and `Async` (#h8xahnf).
// `Max` must never read `Maximum` or `Maxwell`, `Min` `Minutes`, `Minimum` or `Mint`, nor `Info` `Information` or
// `Informal` (#p8vappq). `Admin` must never read `Administrator`, `Administration` or `Administered`, and
// `AdministratorPanel` still holds `min`'s letters inside a word (#1jsseat). `Gt` must never read `Gtin` or `GTE`,
// nor `Gte` read as `Gt`, and `Lt` must never read `Ltd`, nor the `lt` inside `alternate`, `filter` or `Result`, nor
// `lte`, which is no entry (#szg7j0g). `Cert` must never read `Certificate`, `Certain`, `Certified` or `Certbot`, nor
// the `cert` inside `concert` and `ascertain`, nor `Certs` read as `Cert` (#k1ngcz8). `Temp` must never read
// `Template`, `Tempo`, `Temporary`, `Temperature` or `Temporal`, nor the `temp` inside `attempt` and `contempt`, nor
// `Temps` read as `Temp` (#zv6sc9v). `Int` must never read `Integer`, `Interval`, `Internal`, `Interface`, `Intent` or
// `Intl`, nor the `int` inside `hint`, `print` and `point`, nor `Ints` read as `Int`, nor the `Int` of a platform's
// whole name a name of ours quotes, `bytesToBigInt` (#hgf0d5c). The words that gained the form on #fkcn31w are held the
// same way: `Args` must never read `Arguments`, `Prop` `Property` or `Propose`, `Ref` `Refund` or `Refresh`, `Config`
// `Configuration`, `Char` `Character` or `Chart`, `Str` `Stream`, `Val` `Value`, `Num` `Number`, `Res` `Result` or
// `Reset`, `Err` `Error`, `Req` `Request`, `Prev` `Preview`, `Cur` `Currency`, `Sig` `Sign`, `Signal` or the `sig`
// inside `design`, `Ext` `Extra`, `External` or the `ext` inside `context` and `next`, nor `Avg` or `Btn` anything.
func TestAbbreviationSegmentsJudgeOnlyTheWholeWord(test *testing.T) {
	test.Parallel()
	for _, name := range []string{
		"checkName", "widgetCheckName", "changeSet", "posixPath", "postOffice", "bufferSize", "widgetBuffer",
		"muteButton", "multiplier", "temporaryFile", "sourceMap", "commandLine", "packageName", "position",
		"Condition", "readCondition", "ChangeSet", "widgetChannel", "OpenFile", "isOptional", "readOperation",
		"FunctionName", "progressBar", "ProgressBar", "SelectAll", "SelfReference", "TypeName", "isTypical",
		"AddressLine", "widgetInstruction", "isSuccessful", "PredicateList", "allocateBuffer", "AnonymousUser",
		"isDereferenced", "ExpressionText", "StatementList", "PointerEvent", "ReceiverName",
		"authorName", "AuthorName", "authority", "Authorization", "isAuthenticated", "googleOAuthToken",
		"OAuthProvider", "isOAuth", "oAuthHeader",
		"implicit", "isImplicit", "simple", "Simple", "OrmSimpleArrayTransformer", "implementationDetails",
		"nextImplementation", "ImplementationNotes", "implies", "implode", "Implements", "NotImplemented",
		"synchronize", "synchronousMode", "isSynchronized", "SynchronizationState", "async", "isAsync",
		"AsyncLocalStorage", "asynchronousValue",
		"getMaximumAge", "Maxwell", "readMinutes", "isMinimum", "AdministratorPanel", "MintColor",
		"getPeriodInformation", "isInformal",
		"administrator", "isAdministrator", "Administration", "administered", "userAdministratorPanel",
		"greaterThan", "isGreaterThanOrEqual", "lessThan", "alternate", "isAlternate", "light", "filter", "getResult",
		"length", "productGtin", "gtagEvent", "GtkWindow", "ltrDirection", "CompanyLtd", "OPERATOR_GTE", "lte",
		"isLte", "lteValue", "LteSignalStrength",
		"certificate", "serverCertificate", "readCertificateFile", "isCertain", "uncertainty", "isCertified",
		"certbotRenewal", "CertbotRenewal", "concertHall", "ascertainValue",
		"template", "renderTemplate", "TemplateName", "tempoBpm", "isTemporal", "responseTemperature",
		"readTemperatures", "temporaryPath", "attempt", "retryAttemptCount", "contempt", "isContemporary",
		"integer", "isInteger", "IntegerList", "setInterval", "IntervalTimer", "isInternal", "InterfaceName",
		"userIntent", "IntlFormatter", "showHint", "printLine", "endpoint", "readUint16", "bytesToBigInt",
		"bigIntPowerOfTen", "readInt32Array", "isAParseIntCallee", "parseIntPrefix", "valueToInt32",
		"SignArgumentsInterface", "AnyFunctionType", "RowPropertiesType", "proposeChange", "isProposed",
		"refundOrder", "isRefreshed", "FontConfigurationSchema", "configurable", "ChartKind", "isCharacterClass",
		"readStreamName", "StrongTypeKind", "valueKind", "isNumberKind", "resetForm", "ResultType", "isErrorKind",
		"requestKind", "previewImage", "PreviewKind", "currencyCode", "CurrencyType", "messageKind", "optionsKind",
		"signRequest", "SignInput", "signalKind", "isSignalled", "designKind", "DesignType", "assignOrder",
		"text", "context", "ContextKind", "next", "NextPage", "external", "ExternalType", "extension", "isExtraLarge",
		"averageRating", "submitButton",
	} {
		if finding, found := findAbbreviation(name, true); found {
			test.Errorf("%q reads as an abbreviation: %+v", name, finding)
		}
	}
	for _, name := range []string{
		"chList", "readCh", "posValue", "bufSize", "widgetMu", "sb",
		"cond", "nextCond", "CondList", "isFunc", "funcName", "exprText", "BinOp", "opCount", "readChan", "TypName",
		"selIndex", "recvType", "matchOp",
		"authHeader", "isAuth", "userAuthToken", "AuthHeader", "isAuthn", "authzPolicy",
		"impl", "implFor", "OrmDatabaseImpl", "OrmDatabaseImplLookup", "ImplFor", "storeImpl2",
		"sync", "syncState", "orderDataSyncEnabled", "UserSync", "readFileSync",
		"getMaxAgeInMilliseconds", "minValueOf", "readMinValue", "sessionMaxAge",
		"getPeriodInfo", "userInfoPanel", "infoPanel", "info",
		"admin", "adminUser", "getAdminUser", "isAdmin", "requireAdmin", "userAdminPanel", "admins", "getAdmins",
		"AdminPanel",
		"gt", "gtValue", "isGt", "whereGtValue", "GtCondition", "gte", "gteValue", "isGte", "GteCondition", "lt",
		"ltValue", "isLt", "whereLtValue", "LtCondition",
		"cert", "certPem", "serverCert", "readCertFile", "CertUtilities", "certs", "loadCerts", "rootCertsPool",
		"temp", "tempPath", "cpuTemp", "writeTempFile", "TempFiles", "temps", "readTemps", "cpuTempsLog",
		"int", "intValue", "maxInt", "readIntList", "IntParser", "readInt16", "ints", "compareInts", "toIntsList",
		"intOfBigInt",
		"S3SigV4SignArgsInterface", "S3SigV4SignArgumentsInterface", "S3SignArgsInterface", "AnyFnType",
		"BindingParamsInterface", "StripEmailInternalPropsType", "FontConfigInputSchema", "ConfigInterface",
		"productRefKind", "readCharCode", "replyToMsgId", "itemNumOptions", "fetchResBody", "readErrKind",
		"buildReqBody", "chatCtxKind", "weeklyOpts", "chatOptsKind", "readCurNode", "stepPct", "nextPrevNode",
		"lastArgIndex", "readIdxValue", "widgetStrKind", "rowValKind", "rowArrKind", "rowObjKind", "childPropKind",
		"typeParamKind", "sig", "sigBase", "rawSig", "readSigValue", "ext", "extName", "fileExt", "readExtName",
		"avg", "avgRating", "overallAvg", "TeamAvgRatingInput", "btn", "btnLabel", "submitBtn", "submitBtnLabel",
	} {
		if _, found := findAbbreviation(name, true); !found {
			test.Errorf("%q holds a whole abbreviated word and was not judged", name)
		}
	}
}

// TestAbbreviationVocabularyRefusesAMalformedFile checks the loader fails loudly rather than
// reading a file into a vocabulary that quietly judges less.
func TestAbbreviationVocabularyRefusesAMalformedFile(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name string
		file string
	}{
		{"a misspelled form", `{"abbreviations": [{"abbreviation": "val", "expansions": ["value"], "suffx": {}}]}`},
		{"an entry with no form", `{"abbreviations": [{"abbreviation": "val", "expansions": ["value"]}]}`},
		{
			"an unknown whole style",
			`{"abbreviations": [{"abbreviation": "val", "expansions": ["value"], "whole": {"style": "loud"}}]}`,
		},
		{"a rename with no expansion", `{"abbreviations": [{"abbreviation": "val", "whole": {"style": "plain"}}]}`},
		{
			"an unknown prefix phase",
			`{"abbreviations": [{"abbreviation": "val", "expansions": ["value"], "prefix": {"phase": "middle"}}]}`,
		},
		{
			"an uppercase abbreviation",
			`{"abbreviations": [{"abbreviation": "Val", "expansions": ["value"], "segment": {}}]}`,
		},
		{
			"a duplicate entry",
			`{"abbreviations": [{"abbreviation": "val", "expansions": ["value"], "segment": {}}, ` +
				`{"abbreviation": "val", "expansions": ["value"], "segment": {}}]}`,
		},
		{
			"an unknown matcher",
			`{"abbreviations": [{"abbreviation": "ms", "expansions": ["m"], "suffix": {"matcher": "seconds"}}]}`,
		},
		{"a broken prefix", `{"abbreviations":[{"abbreviation":"v(","expansions":["v"],"prefix":{"phase":"late"}}]}`},
		{"a broken segment", `{"abbreviations":[{"abbreviation":"v(","expansions":["v"],"segment":{}}]}`},
		{
			"a retired per-word messageId",
			`{"abbreviations": [{"abbreviation": "val", "expansions": ["value"], ` +
				`"whole": {"messageId": "noVal", "style": "plain"}}]}`,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if _, loadError := abbreviation.Load([]byte(testCase.file), nil); loadError == nil {
				test.Errorf("the loader accepted it")
			}
		})
	}
	_, loadError := abbreviation.Load(policy.AbbreviationsFile(), policy.KeywordTerms.KeywordTerms)
	if loadError != nil {
		test.Fatalf("policy's file itself is refused: %v", loadError)
	}
}

func sortedCopy(words []string) []string {
	copied := slices.Clone(words)
	slices.Sort(copied)
	return copied
}

// TestAbbreviationVocabularyOrderIsObservableWhereItMatters pins the two orderings a name can see.
//
// The order table above would also fail on a harmless reorder, so these say which reorders change a
// finding. `var` cannot match inside `Vars`, since the lowercase `s` is no word boundary, so `vars`
// before `var` is visible only in a name holding both words. No name in the measured corpus does, which
// is why a run over a large project's names could not see a swap and this case exists.
func TestAbbreviationVocabularyOrderIsObservableWhereItMatters(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name        string
		wantId      string
		wantMessage string
	}{
		{"themeVarsVar", "abbreviatedWordSegment", `abbreviates "Vars".`},
		{"timeoutMsRef", "millisecondSuffix", `Use "timeoutInMillisecondsRef"`},
		{"dbVal", "abbreviatedIdentifier", `Use "databaseVal" or "decibelsVal", whichever it means.`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			finding, found := findAbbreviation(testCase.name, true)
			if !found || finding.message.Id != testCase.wantId {
				test.Fatalf("got %+v, want %s", finding, testCase.wantId)
			}
			if !strings.Contains(finding.message.Description, testCase.wantMessage) {
				test.Errorf("message %q does not contain %q", finding.message.Description, testCase.wantMessage)
			}
		})
	}
}
