import Foundation
import SwiftParser
import Testing

@testable import CohereSwift

/*
 The naming rules. The vocabulary tests are the Go rule's own vectors (`abbreviation_vocabulary_test.go`),
 so the two languages are held to the same answers on the same file.
 */
struct NamingRuleTests {
    static func vocabulary() throws -> AbbreviationVocabulary {
        try AbbreviationVocabulary.compiledIn()
    }

    static func brands() throws -> BrandVocabulary {
        try BrandVocabulary.compiledIn()
    }

    static func file(_ source: String, name: String = "Subject.swift") -> ParsedFile {
        ParsedFile(
            url: URL(fileURLWithPath: "/fixture/\(name)"),
            targetName: "Fixture",
            targetKind: "library",
            source: source,
            tree: Parser.parse(source: source),
            nodeCount: 0,
        )
    }

    /* `name:line` for each finding, so an expectation reads as what was flagged and where. */
    static func flagged(_ rule: some FileRule, _ source: String, name: String = "Subject.swift") -> [String] {
        rule.findings(in: file(source, name: name)).map { finding in
            /* swift-format quotes the name last in single quotes ("remove the leading '_' from the name '_cache'"); the vocabulary quotes it first in double quotes. */
            let singleQuoted = finding.message.split(separator: "'", omittingEmptySubsequences: false)
            let quoted =
                singleQuoted.count >= 3
                ? String(singleQuoted[singleQuoted.count - 2])
                : finding.message.split(separator: "\"").dropFirst().first.map(String.init) ?? ""
            return "\(quoted):\(finding.line)"
        }
    }

    @Test func theSharedFileCarriesEveryFormInOrder() throws {
        let vocabulary = try Self.vocabulary()
        #expect(vocabulary.earlyPrefixes.map(\.abbreviation) == ["ctx", "db", "tx", "opts", "cur", "pct", "prev"])
        #expect(
            vocabulary.segments.map(\.abbreviation) == [
                "prop", "props", "param", "params", "ref", "config", "idx", "arg", "args", "char", "fn", "str",
                "val", "arr", "obj", "num", "res", "err", "req", "msg", "ctx",
                "cwd", "dir", "env", "cli", "len", "seq", "db", "tx", "opts", "cur", "pct", "prev", "vars", "var",
                "buf", "tmp", "pkg", "src", "dst", "conn", "cmd", "cfg", "pos", "wg", "mu", "ch", "sb",
                "instrs", "instr", "succs", "succ", "preds", "pred", "prog", "alloc", "addr", "conds", "cond", "chan",
                "expr", "func", "fset", "recv", "op", "stmt", "ptr", "typ", "sel", "anon", "deref",
                "auth", "authn", "authz", "impl", "sync", "min", "max", "info", "admins", "admin", "gte", "gt", "lt",
                "certs", "cert", "temps", "temp", "ints", "int", "sig", "ext", "avg", "btn",
            ]
        )
        #expect(vocabulary.suffixes.map(\.abbreviation).prefix(5) == ["prop", "props", "param", "params", "ms"])
        #expect(vocabulary.allowedNames == ["URLSearchParams"])
        #expect(
            vocabulary.allowedSegments == [
                "InnoDb", "innoDb", "MongoDb", "mongoDb", "DynamoDb", "dynamoDb", "RocksDb", "rocksDb", "MariaDb",
                "mariaDb", "CouchDb", "couchDb", "DuckDb", "duckDb", "IndexedDb", "indexedDb", "oAuth", "BigInt",
                "bigInt",
                "Int8Array", "Int16Array", "Int32Array", "ParseInt", "parseInt", "ToInt32", "toInt32",
            ]
        )
    }

    /* The Go test's count: every form of every entry judged once, 308 in all. */
    @Test func everyFormIsJudged() throws {
        let vocabulary = try Self.vocabulary()
        var judged = 0
        for word in vocabulary.wholeByName.keys {
            #expect(
                vocabulary.find(word)?.form == "whole" && vocabulary.find(word)?.messageId == "abbreviatedIdentifier",
                "whole \(word)",
            )
            judged += 1
        }
        for entry in vocabulary.earlyPrefixes + vocabulary.latePrefixes {
            let name = entry.abbreviation + "Widget"
            #expect(
                vocabulary.find(name)?.form == "prefix" && vocabulary.find(name)?.messageId == "abbreviatedIdentifier",
                "prefix \(name)",
            )
            judged += 1
        }
        for entry in vocabulary.suffixes {
            let name = "widget" + AbbreviationVocabulary.capitalized(entry.abbreviation)
            #expect(vocabulary.find(name)?.form == "suffix", "suffix \(name)")
            judged += 1
        }
        for entry in vocabulary.segments {
            let name = "widget" + AbbreviationVocabulary.capitalized(entry.abbreviation) + "Name"
            #expect(
                vocabulary.find(name)?.form == "segment" && vocabulary.find(name)?.abbreviation == entry.abbreviation,
                "segment \(name)",
            )
            judged += 1
        }
        #expect(judged == 308)
    }

    @Test(arguments: [
        ("themeVarsVar", "abbreviatedWordSegment", #"abbreviates "Vars"."#),
        ("timeoutMsRef", "millisecondSuffix", #"Use "timeoutInMillisecondsRef""#),
        ("dbVal", "abbreviatedIdentifier", #"Use "databaseVal" or "decibelsVal", whichever it means."#),
    ])
    func orderIsObservableWhereItMatters(name: String, messageId: String, advice: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.messageId == messageId)
        #expect(finding.message.contains(advice), "\(finding.message)")
    }

    /* The sentence every message but the millisecond one ends on, so a rendered text is compared whole. */
    static let reasoning =
        "A name is written once and read everywhere, so the letters saved at the declaration are paid back at every call site by a reader who has to expand the abbreviation themselves and hope they expanded it the way the author meant."

    /* A word with one expansion renders every form byte for byte as it did when an entry held a single expansion: Go's `TestFindRendersAWordWithOneExpansionAsBefore`. */
    @Test(arguments: [
        ("idx", #"Identifier "idx" should not be abbreviated. Use "index" or a more descriptive name."#),
        ("pct", #"Identifier "pct" should not be abbreviated. Use "percent"."#),
        ("idxStart", #"Identifier "idxStart" should not be abbreviated. Use "indexStart"."#),
        ("rowProps", #"Identifier "rowProps" should not end with "Props". Use "rowProperties"."#),
        ("buildEnvName", #"Identifier "buildEnvName" abbreviates "Env". Use "buildEnvironmentName"."#),
    ])
    func aWordWithOneExpansionRendersAsBefore(name: String, want: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.message == want + " " + Self.reasoning)
    }

    /*
     A word with more than one meaning names them all and asks for whichever it is, never one guess: Go's
     `TestFindNamesEveryMeaningOfAWordWithMore`, `resultPos` beside `resultNeg` among them, where it means positive,
     and `res`, `ch` and `dir`, which an audit of the Go fix's renames found guessed.
     */
    @Test(arguments: [
        (
            "policy", "pos",
            #"Identifier "pos" should not be abbreviated. Use "position" or "positive", whichever it means, or a more descriptive name."#,
        ),
        (
            "policy", "posLabel",
            #"Identifier "posLabel" should not be abbreviated. Use "positionLabel" or "positiveLabel", whichever it means."#,
        ),
        (
            "policy", "resultPos",
            #"Identifier "resultPos" abbreviates "Pos". Use "resultPosition" or "resultPositive", whichever it means."#,
        ),
        (
            "policy", "res",
            #"Identifier "res" should not be abbreviated. Use "result", "response", "resource", "reserve" or "resolution", whichever it means, or a more descriptive name."#,
        ),
        (
            "policy", "resBody",
            #"Identifier "resBody" should not be abbreviated. Use "resultBody", "responseBody", "resourceBody", "reserveBody" or "resolutionBody", whichever it means."#,
        ),
        (
            "policy", "fetchRes",
            #"Identifier "fetchRes" should not end with "Res". Use "fetchResult", "fetchResponse", "fetchResource", "fetchReserve" or "fetchResolution", whichever it means."#,
        ),
        (
            "policy", "ch",
            #"Identifier "ch" should not be abbreviated. Use "channel" or "character", whichever it means, or a more descriptive name."#,
        ),
        (
            "policy", "doneCh",
            #"Identifier "doneCh" abbreviates "Ch". Use "doneChannel" or "doneCharacter", whichever it means."#,
        ),
        (
            "policy", "outputDirPath",
            #"Identifier "outputDirPath" abbreviates "Dir". Use "outputDirectoryPath" or "outputDirectionPath", whichever it means."#,
        ),
        (
            "listed", "neg",
            #"Identifier "neg" should not be abbreviated. Use "negative" or "negation", whichever it means."#,
        ),
        (
            "listed", "resultNeg",
            #"Identifier "resultNeg" should not end with "Neg". Use "resultNegative" or "resultNegation", whichever it means."#,
        ),
        (
            "listed", "readRelPath",
            #"Identifier "readRelPath" abbreviates "Rel". Use "readRelativePath", "readRelationPath" or "readReleasePath", whichever it means."#,
        ),
    ])
    func aWordWithMoreThanOneMeaningNamesThemAll(vocabularyName: String, name: String, want: String) throws {
        /* The plain whole form, which no word in policy's file has two meanings in yet, and a segment with three. */
        let listed = try AbbreviationVocabulary.load(
            data: Data(
                #"""
                {"abbreviations": [
                    {"abbreviation": "neg", "expansions": ["negative", "negation"], "whole": {"style": "plain"}, "suffix": {}},
                    {"abbreviation": "rel", "expansions": ["relative", "relation", "release"], "segment": {}}
                ]}
                """#.utf8
            )
        )
        let vocabulary = vocabularyName == "policy" ? try Self.vocabulary() : listed
        let finding = try #require(vocabulary.find(name))
        #expect(finding.message == want + " " + Self.reasoning)
    }

    /* `auth` names both its meanings in every form, and `authn` and `authz` their one: Go's `TestFindAsksWhetherAWordMeansAuthenticationOrAuthorization`. */
    @Test(arguments: [
        (
            "auth",
            #"Identifier "auth" should not be abbreviated. Use "authentication" or "authorization", whichever it means, or a more descriptive name."#,
        ),
        (
            "authHeader",
            #"Identifier "authHeader" should not be abbreviated. Use "authenticationHeader" or "authorizationHeader", whichever it means."#,
        ),
        (
            "requireAuth",
            #"Identifier "requireAuth" abbreviates "Auth". Use "requireAuthentication" or "requireAuthorization", whichever it means."#,
        ),
        (
            "noAuth",
            #"Identifier "noAuth" abbreviates "Auth". Use "noAuthentication" or "noAuthorization", whichever it means."#,
        ),
        (
            "noAuthOrOAuthToken",
            #"Identifier "noAuthOrOAuthToken" abbreviates "Auth". Use "noAuthenticationOrOAuthToken" or "noAuthorizationOrOAuthToken", whichever it means."#,
        ),
        ("authnToken", #"Identifier "authnToken" should not be abbreviated. Use "authenticationToken"."#),
        ("requireAuthz", #"Identifier "requireAuthz" abbreviates "Authz". Use "requireAuthorization"."#),
    ])
    func aWordForAuthenticationOrAuthorizationNamesWhichItMeans(name: String, want: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.message == want + " " + Self.reasoning)
    }

    /*
     Words that open with `auth`'s letters, and OAuth, the protocol's own name, inside a name and as its first word,
     where it is the allowed segment `oAuth`, looked for past its first place, so `noAuth_oAuthToken` holds it: Go's
     `TestFindReadsAuthorAuthorityAndOAuthAsClean`.
     */
    @Test(arguments: [
        "author", "authorName", "authority", "Authorization", "isAuthenticated", "oauth", "OAuth", "isOAuth",
        "googleOAuthToken", "OAuthProvider", "oAuthHeader", "oAuth2Token", "noAuth_oAuthToken",
    ])
    func authorAuthorityAndOAuthAreClean(name: String) throws {
        #expect(try Self.vocabulary().find(name) == nil, "\(name)")
    }

    /* `sync` names its three meanings in every form and asks which: Go's `TestFindAsksWhichSynchronizationWordIsMeant`. */
    @Test(arguments: [
        (
            "orderDataSyncEnabled",
            #"Identifier "orderDataSyncEnabled" abbreviates "Sync". Use "orderDataSynchronizeEnabled", "orderDataSynchronousEnabled" or "orderDataSynchronizationEnabled", whichever it means."#,
        ),
        (
            "syncState",
            #"Identifier "syncState" should not be abbreviated. Use "synchronizeState", "synchronousState" or "synchronizationState", whichever it means."#,
        ),
        (
            "UserSync",
            #"Identifier "UserSync" abbreviates "Sync". Use "UserSynchronize", "UserSynchronous" or "UserSynchronization", whichever it means."#,
        ),
    ])
    func aSynchronizationWordNamesItsThreeMeanings(name: String, want: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.message == want + " " + Self.reasoning)
    }

    /* Words that open with or hold `sync`'s letters, asynchronous among them, are no abbreviation. */
    @Test(arguments: [
        "synchronize", "isSynchronous", "SynchronizationState", "isSynchronized", "async", "isAsync",
        "AsyncLocalStorage", "asynchronous",
    ])
    func synchronousAndAsyncAreClean(name: String) throws {
        #expect(try Self.vocabulary().find(name) == nil, "\(name)")
    }

    /*
     A library's `...Sync` API is read, not declared, so only the names this file declares are judged (#h8xahnf): the
     Swift twin of the TypeScript row for `fs.readFileSync`.
     */
    @Test func aLibrarysFileReadIsNotJudged() throws {
        let source = """
            struct Store {
                let orderDataSyncEnabled: Bool
                func load(from disk: Disk) -> String {
                    disk.readFileSync("notes.txt")
                }
            }
            """
        #expect(
            Self.flagged(ConsistencyNoAbbreviatedIdentifier(vocabulary: try Self.vocabulary()), source) == [
                "orderDataSyncEnabled:2"
            ]
        )
    }

    /* `max` between two words names its one spelling and `min` its two, and `MaxLen` still reports `Len`: Go's `TestFindJudgesMaximumAndMinimumBetweenWords`. */
    @Test(arguments: [
        (
            "getMaxAgeInMilliseconds",
            #"Identifier "getMaxAgeInMilliseconds" abbreviates "Max". Use "getMaximumAgeInMilliseconds"."#,
        ),
        (
            "minValueOf",
            #"Identifier "minValueOf" should not be abbreviated. Use "minimumValueOf" or "minutesValueOf", whichever it means."#,
        ),
        ("MaxLen", #"Identifier "MaxLen" abbreviates "Len". Use "MaxLength"."#),
    ])
    func maximumAndMinimumBetweenWordsNameTheirSpelling(name: String, want: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.message == want + " " + Self.reasoning)
    }

    /*
     A word with a second common meaning names both and asks, and `levelDb`, a level in decibels as well as a product,
     asks where `mongoDb` reads clean (#km58hdb): Go's `TestFindNamesTheSpellingsItsAdviceOffers`.
     */
    @Test(arguments: [
        ("etaMin", #"Use "etaMinimum" or "etaMinutes", whichever it means."#),
        ("gainDb", #"Use "gainDatabase" or "gainDecibels", whichever it means."#),
        ("txPower", #"Use "transactionPower" or "transmitPower", whichever it means."#),
        ("curCode", #"Use "currentCode" or "cursorCode", whichever it means."#),
        ("isDst", #"Use "isDestination" or "isDaylightSavingTime", whichever it means."#),
        ("succRate", #"Use "successorRate" or "successRate", whichever it means."#),
        ("levelDb", #"Use "levelDatabase" or "levelDecibels", whichever it means."#),
        ("valLoss", #"Use "valueLoss"."#),
        ("arrTime", #"Use "arrayTime"."#),
        ("headRef", #"Use "headReference"."#),
    ])
    func aWordWithASecondCommonMeaningNamesBoth(name: String, advice: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.message.contains(advice), "\(finding.message)")
    }

    /* A database product spelled with `Db` is a proper noun, inside a name and as its first word (#km58hdb). */
    @Test(arguments: [
        "innoDbLimit", "MongoDbStore", "mongoDb", "readDynamoDbTable", "dynamoDbClient", "RocksDb", "rocksDb",
        "openMariaDb", "mariaDb", "CouchDb", "couchDbUrl", "DuckDb", "duckDb", "IndexedDbStore", "indexedDb",
    ])
    func aDatabaseProductIsAProperNoun(name: String) throws {
        #expect(try Self.vocabulary().find(name) == nil, "\(name)")
    }

    /* Words that open with `max`'s or `min`'s letters are no abbreviation. */
    @Test(arguments: ["getMaximumAge", "Maxwell", "readMinutes", "AdministratorPanel", "MintColor"])
    func maximumAndMinutesAreClean(name: String) throws {
        #expect(try Self.vocabulary().find(name) == nil, "\(name)")
    }

    /* A library's `maxAge` read and `Swift.max` called declare nothing, so only this file's names are judged (#p8vappq). */
    @Test func aLibrarysCookieAgeAndMaximumCallAreNotJudged() throws {
        let source = """
            struct Session {
                let getMaxAgeInMilliseconds: Int
                func refresh(cookie: HTTPCookie) -> Int {
                    max(cookie.maxAge, 1)
                }
            }
            """
        #expect(
            Self.flagged(ConsistencyNoAbbreviatedIdentifier(vocabulary: try Self.vocabulary()), source) == [
                "getMaxAgeInMilliseconds:2"
            ]
        )
    }

    /* `info` names its one spelling in every form: Go's `TestFindJudgesInformationInEveryForm`. */
    @Test(arguments: [
        ("info", #"Identifier "info" should not be abbreviated. Use "information" or a more descriptive name."#),
        ("getPeriodInfo", #"Identifier "getPeriodInfo" should not end with "Info". Use "getPeriodInformation"."#),
        ("userInfoPanel", #"Identifier "userInfoPanel" abbreviates "Info". Use "userInformationPanel"."#),
    ])
    func informationIsNamedInEveryForm(name: String, want: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.message == want + " " + Self.reasoning)
    }

    /* Words that open with `info`'s letters are no abbreviation. */
    @Test(arguments: ["information", "getPeriodInformation", "isInformal", "Informant"])
    func informationAndInformalAreClean(name: String) throws {
        #expect(try Self.vocabulary().find(name) == nil, "\(name)")
    }

    /* A logger's `info` called declares nothing, so only this file's names are judged (#p8vappq). */
    @Test func aLoggersInformationCallIsNotJudged() throws {
        let source = """
            struct Period {
                let getPeriodInfo: Int
                func report(logger: Logger) {
                    logger.info("reported")
                }
            }
            """
        #expect(
            Self.flagged(ConsistencyNoAbbreviatedIdentifier(vocabulary: try Self.vocabulary()), source) == [
                "getPeriodInfo:2"
            ]
        )
    }

    /* `admin` and its plural `admins` name their one spelling in every form: Go's `TestFindJudgesAdministratorInEveryForm`. */
    @Test(arguments: [
        ("admin", #"Identifier "admin" should not be abbreviated. Use "administrator" or a more descriptive name."#),
        ("getAdminUser", #"Identifier "getAdminUser" abbreviates "Admin". Use "getAdministratorUser"."#),
        ("isAdmin", #"Identifier "isAdmin" should not end with "Admin". Use "isAdministrator"."#),
        ("userAdminPanel", #"Identifier "userAdminPanel" abbreviates "Admin". Use "userAdministratorPanel"."#),
        (
            "admins",
            #"Identifier "admins" should not be abbreviated. Use "administrators" or a more descriptive name."#,
        ),
    ])
    func administratorIsNamedInEveryForm(name: String, want: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.message == want + " " + Self.reasoning)
    }

    /* Words that open with `admin`'s letters are no abbreviation. */
    @Test(arguments: ["administrator", "isAdministrator", "Administration", "administered"])
    func administratorAndAdministrationAreClean(name: String) throws {
        #expect(try Self.vocabulary().find(name) == nil, "\(name)")
    }

    /* A dependency's `admin` called and its `admin` label passed declare nothing, so only this file's names are judged (#1jsseat). */
    @Test func aDependencysAdministratorCallIsNotJudged() throws {
        let source = """
            struct Roster {
                let isAdmin: Bool
                func grant(directory: Directory) -> Bool {
                    directory.admin("reader") && directory.grant(Directory.Options(admin: true))
                }
            }
            """
        #expect(
            Self.flagged(ConsistencyNoAbbreviatedIdentifier(vocabulary: try Self.vocabulary()), source) == [
                "isAdmin:2"
            ]
        )
    }

    /* `gt`, `gte` and `lt` name their one spelling in every form: Go's `TestFindJudgesTheComparisonWordsInEveryForm`. */
    @Test(arguments: [
        ("gt", #"Identifier "gt" should not be abbreviated. Use "greaterThan" or a more descriptive name."#),
        ("gteValue", #"Identifier "gteValue" should not be abbreviated. Use "greaterThanOrEqualValue"."#),
        ("isLt", #"Identifier "isLt" should not end with "Lt". Use "isLessThan"."#),
        ("GtCondition", #"Identifier "GtCondition" abbreviates "Gt". Use "GreaterThanCondition"."#),
        ("whereLtValue", #"Identifier "whereLtValue" abbreviates "Lt". Use "whereLessThanValue"."#),
        ("isGte", #"Identifier "isGte" should not end with "Gte". Use "isGreaterThanOrEqual"."#),
        /* Both words whole in one name: `gte` precedes `gt`, so the longer one reports. */
        (
            "whereGtOrGteValue",
            #"Identifier "whereGtOrGteValue" abbreviates "Gte". Use "whereGtOrGreaterThanOrEqualValue"."#,
        ),
    ])
    func theComparisonWordsAreNamedInEveryForm(name: String, want: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.message == want + " " + Self.reasoning)
    }

    /* Words that hold the comparison words' letters, and `lte`, which is no entry, are no abbreviation. */
    @Test(arguments: [
        "greaterThan", "isGreaterThanOrEqual", "lessThan", "alternate", "lightFilter", "getResult", "productGtin",
        "gtagEvent", "ltrDirection", "CompanyLtd", "lte", "isLte", "LteSignalStrength",
    ])
    func theComparisonWordsSpelledOutAreClean(name: String) throws {
        #expect(try Self.vocabulary().find(name) == nil, "\(name)")
    }

    /* A query builder's `gt`, `gte` and `lt` called declare nothing, so only this file's `gt` is judged (#szg7j0g). */
    @Test func aDependencysComparisonCallIsNotJudged() throws {
        let source = """
            struct Window {
                func gt(_ left: Int, _ right: Int) -> Bool { left > right }
                func matches(query: Query, column: String) -> Bool {
                    query.gt(column, 1) && query.gte(column, 1) && query.lt(column, 9)
                }
            }
            """
        #expect(
            Self.flagged(ConsistencyNoAbbreviatedIdentifier(vocabulary: try Self.vocabulary()), source) == [
                "gt:2"
            ]
        )
    }

    /* `cert` and `certs` name their one spelling in every form: Go's `TestFindJudgesCertificateInEveryForm`. */
    @Test(arguments: [
        ("cert", #"Identifier "cert" should not be abbreviated. Use "certificate" or a more descriptive name."#),
        ("certPem", #"Identifier "certPem" should not be abbreviated. Use "certificatePem"."#),
        ("serverCert", #"Identifier "serverCert" should not end with "Cert". Use "serverCertificate"."#),
        ("readCertFile", #"Identifier "readCertFile" abbreviates "Cert". Use "readCertificateFile"."#),
        ("certs", #"Identifier "certs" should not be abbreviated. Use "certificates" or a more descriptive name."#),
        ("loadCerts", #"Identifier "loadCerts" should not end with "Certs". Use "loadCertificates"."#),
    ])
    func certificateIsNamedInEveryForm(name: String, want: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.message == want + " " + Self.reasoning)
    }

    /* Words that hold `cert`'s letters are no abbreviation. */
    @Test(arguments: [
        "certificate", "serverCertificates", "isCertain", "uncertainty", "Certified", "certbotRenewal", "concertHall",
        "ascertainValue", "SecCertificate",
    ])
    func certificateSpelledOutIsClean(name: String) throws {
        #expect(try Self.vocabulary().find(name) == nil, "\(name)")
    }

    /* A dependency's `loadCert` call and `cert` label declare nothing, so only this file's are judged (#k1ngcz8). */
    @Test func aDependencysCertificateCallIsNotJudged() throws {
        let source = """
            struct Gateway {
                let serverCert: String
                func serve(listener: Listener, path: String) -> Bool {
                    listener.listen(Listener.Options(cert: listener.loadCert(path), key: path))
                }
            }
            """
        #expect(
            Self.flagged(ConsistencyNoAbbreviatedIdentifier(vocabulary: try Self.vocabulary()), source) == [
                "serverCert:2"
            ]
        )
    }

    /*
     `temp` means temporary or temperature, so every form names both and asks which, and its plural `temps` names both
     plurals (#zv6sc9v): Go's `TestFindAsksWhetherAWordMeansTemporaryOrTemperature`.
     */
    @Test(arguments: [
        (
            "temp",
            #"Identifier "temp" should not be abbreviated. Use "temporary" or "temperature", whichever it means, or a more descriptive name."#,
        ),
        (
            "tempPath",
            #"Identifier "tempPath" should not be abbreviated. Use "temporaryPath" or "temperaturePath", whichever it means."#,
        ),
        (
            "cpuTemp",
            #"Identifier "cpuTemp" should not end with "Temp". Use "cpuTemporary" or "cpuTemperature", whichever it means."#,
        ),
        (
            "writeTempFile",
            #"Identifier "writeTempFile" abbreviates "Temp". Use "writeTemporaryFile" or "writeTemperatureFile", whichever it means."#,
        ),
        (
            "readTemps",
            #"Identifier "readTemps" should not end with "Temps". Use "readTemporaries" or "readTemperatures", whichever it means."#,
        ),
    ])
    func temporaryOrTemperatureIsAskedInEveryForm(name: String, want: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.message == want + " " + Self.reasoning)
    }

    /* Words that hold `temp`'s letters are no abbreviation, Foundation's `temporaryDirectory` among them. */
    @Test(arguments: [
        "temporaryDirectory", "responseTemperature", "template", "renderTemplate", "tempo", "isTemporal",
        "retryAttempt", "contempt", "NSTemporaryDirectory",
    ])
    func temporaryAndTemperatureSpelledOutAreClean(name: String) throws {
        #expect(try Self.vocabulary().find(name) == nil, "\(name)")
    }

    /* A dependency's `currentTemp` call and `temp` label declare nothing, so only this file's are judged (#zv6sc9v). */
    @Test func aDependencysTemperatureCallIsNotJudged() throws {
        let source = """
            struct Thermostat {
                let cpuTemp: Double
                func report(client: WeatherClient, city: String) -> String {
                    client.describe(WeatherClient.Reading(temp: client.currentTemp(city), humidity: 40))
                }
            }
            """
        #expect(
            Self.flagged(ConsistencyNoAbbreviatedIdentifier(vocabulary: try Self.vocabulary()), source) == [
                "cpuTemp:2"
            ]
        )
    }

    /*
     `int` gives advice naming integer in every form, since a name may mean an interrupt, and its plural `ints` the same
     for integers (#hgf0d5c): Go's `TestFindJudgesIntegerInEveryForm`. A bare `Int` beside a platform's whole name
     is ours.
     */
    @Test(arguments: [
        ("int", #"Identifier "int" should not be abbreviated."#, false),
        ("intValue", #"Identifier "int" should not be abbreviated."#, false),
        ("maxInt", #"Identifier "maxInt" should not end with "Int"."#, false),
        ("readIntList", #"Identifier "readIntList" abbreviates "Int"."#, false),
        ("readInt16", #"Identifier "readInt16" abbreviates "Int"."#, false),
        ("intOfBigInt", #"Identifier "int" should not be abbreviated."#, false),
        ("compareInts", #"Identifier "compareInts" should not end with "Ints"."#, true),
    ])
    func integerIsAdvisedInEveryForm(name: String, opening: String, plural: Bool) throws {
        let advice =
            plural
            ? #"Use "Integers" for integers, or a name saying it means interrupts."#
            : #"Use "Integer" for an integer, or a name saying it means an interrupt."#
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.message == opening + " " + advice + " " + Self.reasoning)
    }

    /*
     Words that hold `int`'s letters are no abbreviation, and a name quoting a platform's whole name holds it as an
     allowed segment, at the name's end too (#hgf0d5c).
     */
    @Test(arguments: [
        "integer", "isInteger", "interval", "isInternal", "InterfaceName", "userIntent", "IntlFormatter", "showHint",
        "printLine", "endpoint", "readUint16", "int64", "bytesToBigInt", "bigIntOfDigits", "readInt32Array",
        "isAParseIntCallee", "parseIntPrefix", "valueToInt32",
    ])
    func integerSpelledOutIsClean(name: String) throws {
        #expect(try Self.vocabulary().find(name) == nil, "\(name)")
    }

    /*
     The standard library's `Int`, `Int64` and `UInt8` are types this file names and never declares, and `Int(_:)` is
     a call, so only this file's own names are judged (#hgf0d5c).
     */
    @Test func thePlatformsIntegerTypesAreNotJudged() throws {
        let source = """
            struct Counter {
                let maxInt: Int
                let wide: Int64
                let byte: UInt8
                func total(text: String) -> Int {
                    Int(text) ?? maxInt
                }
            }
            """
        #expect(
            Self.flagged(ConsistencyNoAbbreviatedIdentifier(vocabulary: try Self.vocabulary()), source) == [
                "maxInt:2"
            ]
        )
    }

    /*
     CodingKey requires `intValue` and `init?(intValue:)`, so a type or extension that names it in its inheritance
     clause witnesses the standard library's spelling, while a member of its own, a local in one of its methods, and a
     name after a label are still judged (#hgf0d5c). The same names in a type that conforms to nothing report. Each
     finding is an advice-style prefix, which names the word `int` rather than the name.
     */
    @Test func aCodingKeyConformersRequirementsAreTheStandardLibrarys() throws {
        let source = """
            struct Key: CodingKey {
                var stringValue: String
                var intValue: Int? { nil }
                var intCount: Int { 0 }
                init(stringValue: String) { self.stringValue = stringValue }
                init?(intValue: Int) { nil }
                func describe() -> Int {
                    let intValue = 1
                    return intValue
                }
            }
            struct Index {}
            extension Index: Swift.CodingKey {
                var stringValue: String { "" }
                var intValue: Int? { 0 }
                init?(stringValue: String) { nil }
                init?(intValue int: Int) { nil }
            }
            struct Plain {
                var intValue: Int? { nil }
                init?(intValue: Int) { nil }
            }
            """
        #expect(
            Self.flagged(ConsistencyNoAbbreviatedIdentifier(vocabulary: try Self.vocabulary()), source) == [
                "int:4", "int:8", "int:17", "int:20", "int:21",
            ]
        )
    }

    /* A shortened word is refused between two others, and `sig`, `ext`, `avg` and `btn` are known (#fkcn31w): Go's `TestFindJudgesAShortenedWordInTheMiddleOfAName`. */
    @Test(arguments: [
        (
            "S3SigV4SignArgsInterface",
            #"Identifier "S3SigV4SignArgsInterface" abbreviates "Args". Use "S3SigV4SignArgumentsInterface"."#,
        ),
        (
            "S3SigV4SignArgumentsInterface",
            #"Identifier "S3SigV4SignArgumentsInterface" abbreviates "Sig". Use "S3SignatureV4SignArgumentsInterface", "S3SignalV4SignArgumentsInterface" or "S3SignificantV4SignArgumentsInterface", whichever it means."#,
        ),
        (
            "AnyFnType",
            #"Identifier "AnyFnType" abbreviates "Fn". Use "callback", "handler", "factory", or a more descriptive name."#,
        ),
        (
            "fileExt",
            #"Identifier "fileExt" should not end with "Ext". Use "fileExtension", "fileExternal" or "fileExtended", whichever it means."#,
        ),
        (
            "ChatOptsInterface",
            #"Identifier "ChatOptsInterface" abbreviates "Opts". Use "Options" for options, or a name with "opted" where somebody opts in or out."#,
        ),
        ("avgRating", #"Identifier "avgRating" should not be abbreviated. Use "averageRating"."#),
        ("submitBtnLabel", #"Identifier "submitBtnLabel" abbreviates "Btn". Use "submitButtonLabel"."#),
    ])
    func aShortenedWordIsRefusedInTheMiddleOfAName(name: String, want: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.message == want + " " + Self.reasoning)
    }

    /* Words that hold those letters are no abbreviation. */
    @Test(arguments: [
        "S3SignatureV4SignArgumentsInterface", "signRequest", "isSignalled", "designKind", "context", "NextPage",
        "ExternalType", "isExtraLarge", "refundOrder", "previewImage", "currencyCode", "ChartKind",
    ])
    func wordsHoldingTheSameLettersAreClean(name: String) throws {
        #expect(try Self.vocabulary().find(name) == nil, "\(name)")
    }

    /*
     `Var` and `Vars` can mean JavaScript's var keyword, as a rule against it is named `NoVar`, which no word spells
     out, so they offer no name: Go's `TestFindAsksWhetherAWordMeansTheKeyword`.
     */
    @Test(arguments: [
        (
            "NoVar",
            #"Identifier "NoVar" abbreviates "Var". Use "Variable" for a variable, or a name saying it means JavaScript's var keyword."#,
        ),
        (
            "themeVarName",
            #"Identifier "themeVarName" abbreviates "Var". Use "Variable" for a variable, or a name saying it means JavaScript's var keyword."#,
        ),
        (
            "themeVars",
            #"Identifier "themeVars" abbreviates "Vars". Use "Variables" for variables, or a name saying it means JavaScript's var keyword."#,
        ),
        (
            "themeVarsVar",
            #"Identifier "themeVarsVar" abbreviates "Vars". Use "Variables" for variables, or a name saying it means JavaScript's var keyword."#,
        ),
    ])
    func aWordThatMayMeanTheKeywordAsksWhichItIs(name: String, want: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.form == "segment")
        #expect(finding.message == want + " " + Self.reasoning)
    }

    /*
     `vars` is judged as the whole name and as a prefix as well as a segment, each asking the same (#1ykwdb9), the
     prefix naming the word as the role words do, while `variables` spells it out and `hoistedVarDeclarations` holds
     a spelling policy/KeywordTerms.json lists for JavaScript's var keyword.
     */
    @Test(arguments: [
        (
            "vars", "whole",
            #"Identifier "vars" should not be abbreviated. Use "Variables" for variables, or a name saying it means JavaScript's var keyword."#,
        ),
        (
            "varsFoo", "prefix",
            #"Identifier "vars" should not be abbreviated. Use "Variables" for variables, or a name saying it means JavaScript's var keyword."#,
        ),
        (
            "envVars", "segment",
            #"Identifier "envVars" abbreviates "Vars". Use "Variables" for variables, or a name saying it means JavaScript's var keyword."#,
        ),
    ])
    func theVariablesAbbreviationAsksInEveryForm(name: String, form: String, want: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.form == form)
        #expect(finding.message == want + " " + Self.reasoning)
    }

    @Test func theVariablesSpelledOutAndTheKeywordTermReadClean() throws {
        let vocabulary = try Self.vocabulary()
        #expect(vocabulary.find("variables") == nil)
        #expect(vocabulary.find("environmentVariables") == nil)
        #expect(vocabulary.find("hoistedVarDeclarations") == nil)
    }

    /* `sb` fits more words than a list could hold, a scroll region's bottom among them, so every form asks what it holds. */
    @Test(arguments: [
        ("sb", "whole", #"Identifier "sb" should not be abbreviated. Spell out what it holds."#),
        ("sbBottom", "prefix", #"Identifier "sb" should not be abbreviated. Spell out what it holds."#),
        ("scrollSbOffset", "segment", #"Identifier "scrollSbOffset" abbreviates "Sb". Spell out what it holds."#),
    ])
    func unlistableWordAsksWhatItHolds(name: String, form: String, want: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.form == form)
        #expect(finding.message == want + " " + Self.reasoning)
    }

    /*
     The words go/ast, go/types and go/ir taught are judged only where the word ends, since each opens real words:
     Go's `TestAbbreviationSegmentsJudgeOnlyTheWholeWord`. `Cond` reads in `nextCond` and never in `Condition`.
     */
    @Test(arguments: [
        ("cond", #"Identifier "cond" should not be abbreviated. Use "condition" or a more descriptive name."#),
        ("nextCond", #"Identifier "nextCond" abbreviates "Cond". Use "nextCondition"."#),
        ("exprText", #"Identifier "exprText" should not be abbreviated. Use "expressionText"."#),
        (
            "BinOp",
            #"Identifier "BinOp" abbreviates "Op". Use "BinOperation", "BinOperator" or "BinOperand", whichever it means."#,
        ),
        (
            "recvType",
            #"Identifier "recvType" should not be abbreviated. Use "receiverType" or "receiveType", whichever it means."#,
        ),
    ])
    func aSyntaxTreeWordIsJudgedWhereItEnds(name: String, want: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.message == want + " " + Self.reasoning)
    }

    @Test(arguments: [
        "Condition", "readCondition", "ChangeSet", "widgetChannel", "OpenFile", "isOptional", "FunctionName",
        "ProgressBar", "SelectAll", "SelfReference", "TypeName", "isTypical", "AddressLine", "PredicateList",
    ])
    func aFullWordOpeningWithASyntaxTreeWordIsNone(name: String) throws {
        #expect(try Self.vocabulary().find(name) == nil, "\(name)")
    }

    /*
     A word is judged once, whatever case its first letter is in (#1t86wcj): `CharCodeAt` opens with the word
     `charCodeAt` opens with, and its suggestion keeps the capital. A capitalized name meets its prefix only where no
     other form reports, so `CharCodeAt`, `CfgLoader` and `MaxWidth` read their segment and `CharProps` its suffix, and
     the prefix is left a name whose segments an allowed segment silences, `CtxInnoDbRows`, where an advice-style one
     names the word as the name spells it and an early one keeps its allowed-segment guard. Each text is cohere-go's for the
     same name, so the two engines read one verdict.
     */
    @Test(arguments: [
        (
            "CharCodeAt", "segment", "char",
            #"Identifier "CharCodeAt" abbreviates "Char". Use "CharacterCodeAt"."#,
        ),
        (
            "ArgCount", "segment", "arg",
            #"Identifier "ArgCount" abbreviates "Arg". Use "ArgumentCount"."#,
        ),
        ("MsgPrinter", "segment", "msg", #"Identifier "MsgPrinter" abbreviates "Msg". Use "MessagePrinter"."#),
        /* `max` has a segment form (#p8vappq), so `MaxWidth` keeps its segment as `CfgLoader` does. */
        ("MaxWidth", "segment", "max", #"Identifier "MaxWidth" abbreviates "Max". Use "MaximumWidth"."#),
        (
            "ResBody", "segment", "res",
            #"Identifier "ResBody" abbreviates "Res". Use "ResultBody", "ResponseBody", "ResourceBody", "ReserveBody" or "ResolutionBody", whichever it means."#,
        ),
        (
            "CtxInnoDbRows", "prefix", "ctx",
            #"Identifier "CtxInnoDbRows" should not be abbreviated. Use "ContextInnoDbRows"."#,
        ),
        (
            "ArgInnoDbRows", "prefix", "arg",
            #"Identifier "Arg" should not be abbreviated. Use "argument", "commandArgument", or a more descriptive name."#,
        ),
        ("CfgLoader", "segment", "cfg", #"Identifier "CfgLoader" abbreviates "Cfg". Use "ConfigurationLoader"."#),
        (
            "DbValue", "segment", "db",
            #"Identifier "DbValue" abbreviates "Db". Use "DatabaseValue" or "DecibelsValue", whichever it means."#,
        ),
        (
            "CharProps", "suffix", "props",
            #"Identifier "CharProps" should not end with "Props". Use "CharProperties"."#,
        ),
        ("Max", "suffix", "max", #"Identifier "Max" should not end with "Max". Use "Maximum"."#),
    ])
    func aCapitalizedNameMeetsItsPrefixLast(name: String, form: String, abbreviation: String, want: String) throws {
        let finding = try #require(try Self.vocabulary().find(name))
        #expect(finding.form == form)
        #expect(finding.abbreviation == abbreviation)
        #expect(finding.message == want + " " + Self.reasoning)
    }

    /*
     The capitalized names cohere-go leaves quiet: an early prefix whose letters an allowed segment holds, a full word,
     and a run of capitals.
     */
    @Test(arguments: ["DbInnoDbRows", "Character", "Charcoal", "ARGCount", "Arguments", "Configuration"])
    func aCapitalizedNameWithNoAbbreviatedPrefixIsNone(name: String) throws {
        #expect(try Self.vocabulary().find(name) == nil, "\(name)")
    }

    /*
     Every prefix word in either case followed by each allowed segment, `dbInnoDbRows` and `DbInnoDbRows`, the one
     shape that reaches an early prefix's allowed-segment guard: a capitalized name reads the verdict its lowercase
     spelling reads, as Go's `TestFindAgreesWithThePrefixWalk` asks of its names.
     */
    @Test func aCapitalizedNameHoldingAnAllowedSegmentReadsItsLowercaseVerdict() throws {
        let vocabulary = try Self.vocabulary()
        let entries = vocabulary.earlyPrefixes + vocabulary.latePrefixes
        /* A vocabulary read wrongly would agree with anything. */
        #expect(entries.count >= 20)
        for entry in entries {
            for segment in vocabulary.allowedSegments {
                let lowercase = vocabulary.find(entry.abbreviation + segment + "Rows")
                let capitalized = vocabulary.find(
                    AbbreviationVocabulary.capitalized(entry.abbreviation) + segment + "Rows"
                )
                #expect(capitalized?.form == lowercase?.form, "\(entry.abbreviation)\(segment)")
                #expect(capitalized?.abbreviation == lowercase?.abbreviation, "\(entry.abbreviation)\(segment)")
            }
        }
    }

    @Test func allowedNamesAndSegmentsAreNotJudged() throws {
        let vocabulary = try Self.vocabulary()
        #expect(vocabulary.find("URLSearchParams") == nil)
        #expect(vocabulary.find("InnoDbMaximumIndexKeyBytes") == nil)
        #expect(vocabulary.find("properties") == nil)
        #expect(vocabulary.find("durationInMilliseconds") == nil)
    }

    @Test(arguments: [
        #"{"abbreviations": [{"abbreviation": "val", "expansions": ["value"], "suffx": {}}]}"#,
        #"{"abbreviations": [{"abbreviation": "val", "expansions": ["value"]}]}"#,
        #"{"abbreviations": [{"abbreviation": "val", "expansions": ["value"], "whole": {"style": "loud"}}]}"#,
        #"{"abbreviations": [{"abbreviation": "val", "whole": {"style": "plain"}}]}"#,
        #"{"abbreviations": [{"abbreviation": "val", "expansions": ["value"], "prefix": {"phase": "middle"}}]}"#,
        #"{"abbreviations": [{"abbreviation": "Val", "expansions": ["value"], "segment": {}}]}"#,
        #"{"abbreviations": [{"abbreviation": "val", "expansions": ["value"], "segment": {}}, {"abbreviation": "val", "expansions": ["value"], "segment": {}}]}"#,
        #"{"abbreviations": [{"abbreviation": "ms", "expansions": ["m"], "suffix": {"matcher": "seconds"}}]}"#,
        #"{"abbreviations": [{"abbreviation": "val", "expansions": ["value"], "whole": {"messageId": "noVal", "style": "plain"}}]}"#,
        #"{"abbreviations": [{"abbreviation": "val", "expansion": "value", "whole": {"style": "plain"}}]}"#,
        #"{"abbreviations": [{"abbreviation": "val", "expansions": [], "whole": {"style": "plain"}}]}"#,
        #"{"abbreviations": [{"abbreviation": "val", "expansions": ["value", ""], "segment": {}}]}"#,
        #"{"abbreviations": [{"abbreviation": "val", "expansions": "value", "whole": {"style": "plain"}}]}"#,
        #"{"abbreviations": [{"abbreviation": "val", "expansions": ["value"], "segment": {"style": "loud"}}]}"#,
        #"{"abbreviations": [{"abbreviation": "val", "expansions": ["value"], "segment": {"style": "advice"}}]}"#,
    ])
    func aMalformedFileIsRefused(file: String) {
        #expect(throws: (any Error).self) { try AbbreviationVocabulary.load(data: Data(file.utf8)) }
    }

    /*
     The compiled-in words are cohere's `policy/Abbreviations.json`, byte for byte. A word added to the file
     and not regenerated (`go run ./policy/tools/generate`) fails here, so the two languages cannot drift.
     */
    @Test func theCompiledInVocabularyIsPolicysFile() throws {
        let policyFile = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent()
            .appendingPathComponent("policy/Abbreviations.json")
        let onDisk = try Data(contentsOf: policyFile)
        #expect(!onDisk.isEmpty)
        #expect(Data(PolicyAbbreviations.file.utf8) == onDisk, "run go run ./policy/tools/generate")
    }

    /*
     The compiled-in name words are cohere's `policy/NameWords.json`, byte for byte, for the file-name rule to read as
     cohere-go's does. A word added to the file and not regenerated fails here.
     */
    @Test func theCompiledInNameWordsArePolicysFile() throws {
        let policyFile = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent()
            .appendingPathComponent("policy/NameWords.json")
        let onDisk = try Data(contentsOf: policyFile)
        #expect(!onDisk.isEmpty)
        #expect(Data(PolicyNameWords.file.utf8) == onDisk, "run go run ./policy/tools/generate")
        #expect(try AbbreviationVocabulary.compiledIn().find("docsData") == nil)
        #expect(try AbbreviationVocabulary.nameWordsCompiledIn().find("docsData")?.abbreviation == "docs")
    }

    /*
     The compiled-in brands are cohere's `policy/Brands.json`, byte for byte, for the casing rules to read as
     the TypeScript rule does. A brand added to the file and not regenerated fails here.
     */
    @Test func theCompiledInBrandsArePolicysFile() throws {
        let policyFile = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent()
            .appendingPathComponent("policy/Brands.json")
        let onDisk = try Data(contentsOf: policyFile)
        #expect(!onDisk.isEmpty)
        #expect(Data(PolicyBrands.file.utf8) == onDisk, "run go run ./policy/tools/generate")
    }

    @Test func declaredNamesAreJudgedAndReferencesAreNot() throws {
        let source = """
            struct Config {
                let maxBytes: Int
                func load(params: [Int], from src: String, max maximum: Int) -> Int {
                    let idx = params.count + Int.max
                    return idx
                }
            }
            """
        #expect(
            Self.flagged(ConsistencyNoAbbreviatedIdentifier(vocabulary: try Self.vocabulary()), source) == [
                "Config:1", "maxBytes:2", "params:3", "src:3", "idx:4",
            ]
        )
    }

    /*
     A shortened word that opens a capitalized declaration is judged as one that ends it is, as cohere-go's fixture
     has it (#1t86wcj).
     */
    @Test func aCapitalizedDeclarationIsJudgedByItsOpeningWord() throws {
        let source = """
            struct CharCodeAt {}
            func MsgPrinter() {}
            enum ArgCount {}
            func ParseCfg() {}
            struct Character {}
            """
        #expect(
            Self.flagged(ConsistencyNoAbbreviatedIdentifier(vocabulary: try Self.vocabulary()), source) == [
                "CharCodeAt:1", "MsgPrinter:2", "ArgCount:3", "ParseCfg:4",
            ]
        )
    }

    /* An override's name and single-name labels are the superclass's; a separate label is API and only the name after it is ours. */
    @Test func spellingsChosenElsewhereAreNotJudged() throws {
        let source = """
            class Pane: Base {
                override func setConfig(params: Int) {}
                override var maxWidth: Double { 1 }
                func requestOpenLink(source: String, params parameters: [String: String]) {}
                func update() {
                    if let config { use(config) }
                    let x = 1, i = 2
                }
            }
            """
        #expect(Self.flagged(ConsistencyNoAbbreviatedIdentifier(vocabulary: try Self.vocabulary()), source).isEmpty)
    }

    @Test func lowerCamelCaseIsSwiftFormatsOwnRule() throws {
        let source = """
            import XCTest
            let max_bytes = 1
            func LoadAll() {}
            final class ScrollTests: XCTestCase {
                func test_scrolls_to_bottom() {}
            }
            """
        #expect(
            Self.flagged(SwiftFormatRule.requireLowerCamelCase(brands: try Self.brands()), source) == [
                "max_bytes:2", "LoadAll:3",
            ]
        )
    }

    /* swift-format's text, made a sentence, then our reason, filed under the catalog's id. */
    @Test func lowerCamelCaseSaysSwiftFormatsWordsAndTheReason() throws {
        let findings = SwiftFormatRule.requireLowerCamelCase(brands: try Self.brands()).findings(
            in: Self.file("let max_bytes = 1")
        )
        #expect(findings.map(\.messageId) == ["alwaysUseLowerCamelCase"])
        #expect(
            findings.first?.message
                == "Rename the constant 'max_bytes' using lowerCamelCase. Swift spells values in lowerCamelCase and types in UpperCamelCase, so a reader tells which is which at a glance, and an underscore inside a name is a word boundary camel case already marks."
        )
    }

    /* A finding covers the name swift-format pointed at, from its first byte to its last, counted in UTF-8 bytes. */
    @Test func lowerCamelCaseCoversTheName() throws {
        let findings = SwiftFormatRule.requireLowerCamelCase(brands: try Self.brands()).findings(
            in: Self.file("let café = 1, max_bytes = 2")
        )
        let finding = try #require(findings.first)
        #expect(findings.count == 1)
        #expect(finding.line == 1 && finding.column == 16)
        #expect(finding.endLine == 1 && finding.endColumn == 25)
    }

    /* Types are UpperCamelCase with no `_` inside, which swift-format leaves alone, under their own message. */
    @Test func typesAreUpperCamelCase() throws {
        let source = """
            struct Order_Line<element_Type> {}
            final class lowercaseWidget {}
            enum Shape_Kind {}
            protocol Drawing_Surface { associatedtype canvas }
            actor Ledger_Writer {}
            typealias row_Index = Int
            struct OrderLine<Element> {}
            struct _Storage {}
            """
        #expect(
            Self.flagged(SwiftFormatRule.requireLowerCamelCase(brands: try Self.brands()), source) == [
                "Order_Line:1", "element_Type:1", "lowercaseWidget:2", "Shape_Kind:3", "Drawing_Surface:4", "canvas:4",
                "Ledger_Writer:5", "row_Index:6",
            ]
        )
        let finding = SwiftFormatRule.requireLowerCamelCase(brands: try Self.brands()).findings(
            in: Self.file("struct Order_Line {}")
        ).first
        #expect(finding?.messageId == "alwaysUseUpperCamelCaseForType")
        #expect(finding?.message.hasPrefix("Rename the struct 'Order_Line' using UpperCamelCase. Swift spells") == true)
        #expect(finding?.column == 8 && finding?.endColumn == 18)
    }

    /*
     A type may open with a brand policy/Brands.json lists, spelled as its owner spells it, alone or before an
     UpperCamelCase rest (us12), TypeScript's verdict. A brand spelled otherwise, a rest that opens lowercase or on an
     `_`, and a lowercase opening no brand explains are reported (us13), and a brand inside a name is ordinary casing.
     */
    @Test func aTypeMayOpenWithAListedBrand() throws {
        let source = """
            struct iMessageThing {}
            enum iMessage {}
            protocol iMessageThread {}
            struct SendIMessage {}
            struct iMessagething {}
            struct iMessage_Thing {}
            struct imessageThing {}
            struct fooThing {}
            """
        #expect(
            Self.flagged(SwiftFormatRule.requireLowerCamelCase(brands: try Self.brands()), source) == [
                "iMessagething:5", "iMessage_Thing:6", "imessageThing:7", "fooThing:8",
            ]
        )
        /* The same names with no brand read report every lowercase opening, so the passes above are the brands' doing. */
        #expect(
            Self.flagged(SwiftFormatRule.requireLowerCamelCase(brands: BrandVocabulary()), source) == [
                "iMessageThing:1", "iMessage:2", "iMessageThread:3", "iMessagething:5",
                "iMessage_Thing:6", "imessageThing:7", "fooThing:8",
            ]
        )
    }

    /* A value spelled exactly as the external name it reads is the owner's spelling, and is not judged. */
    @Test func aValueMirroringTheNameItReadsIsNotJudged() throws {
        let source = """
            import Darwin
            let DATABASE_URL = ProcessInfo.processInfo.environment["DATABASE_URL"] ?? ""
            let HOME_DIRECTORY = getenv("HOME_DIRECTORY")
            let PORT = Int(ProcessInfo.processInfo.environment["PORT"] ?? "") ?? 80
            let O_RDONLY = Darwin.O_RDONLY
            let O_WRONLY = (Darwin.O_WRONLY)
            func check(MAX_SIZE: Int?) {
                if let MAX_SIZE { use(MAX_SIZE) }
                guard let MAX_SIZE = MAX_SIZE else { return }
            }
            """
        #expect(
            Self.flagged(SwiftFormatRule.requireLowerCamelCase(brands: try Self.brands()), source) == ["MAX_SIZE:7"]
        )
    }

    /* The mirror is exact and read: a renamed upstream value, a key under another name, or a literal held is ours. */
    @Test func aValueThatMirrorsNothingIsJudged() throws {
        let source = """
            let O_RDONLY_MODE = O_RDONLY
            let DATABASE_ADDRESS = ProcessInfo.processInfo.environment["DATABASE_URL"]
            let API_KEY = "API_KEY"
            let SECRET_NAME = ["SECRET_NAME": 1]
            let TOKEN_VALUE = environment["\\(prefix)TOKEN_VALUE"]
            if let CACHE_SIZE = limits["cache_size"] {}
            """
        #expect(
            Self.flagged(SwiftFormatRule.requireLowerCamelCase(brands: try Self.brands()), source) == [
                "O_RDONLY_MODE:1", "DATABASE_ADDRESS:2", "API_KEY:3", "SECRET_NAME:4", "TOKEN_VALUE:5", "CACHE_SIZE:6",
            ]
        )
    }

    @Test func leadingUnderscoresAreSwiftFormatsOwnRule() {
        #expect(
            Self.flagged(SwiftFormatRule.noLeadingUnderscores, "let _cache = 1\nlet _ = 2\nfunc _reset() {}\n") == [
                "_cache:1", "_reset:3",
            ]
        )
    }
}
