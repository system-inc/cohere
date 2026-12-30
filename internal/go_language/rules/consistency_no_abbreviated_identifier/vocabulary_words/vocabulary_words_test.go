// Package vocabulary_words holds cohere-go/consistency-no-abbreviated-identifier's rows for words
// policy/Abbreviations.json has learned since its fixtures reached the 50 KB a test package's fixtures may hold, each
// word's fixture a package of its own here, beside the rule's reading of a test function named for a registered rule.
package vocabulary_words

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/check/analysistest"
	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_abbreviated_identifier"
)

// `sync` means synchronize, synchronous or synchronization, so it is found as a prefix and a segment, names all three
// and is never renamed (#h8xahnf). syncwords.go imports Go's standard sync package and uses its Mutex and WaitGroup,
// and declares full words that open with or hold `sync`'s letters, none carrying a want, so a rule that judged the
// package's names or read `Sync` inside `Synchronized` fails on a finding no want expects. Any rename offered fails
// too.
func TestASynchronizationWordNamesThreeMeaningsAndThePackageIsLeftAlone(test *testing.T) {
	test.Parallel()
	for _, rename := range renames(test, "syncwords") {
		test.Errorf("a word with three meanings offered a rename: %s", rename)
	}
}

// `max` and `min` are judged between two words as well as whole, as a prefix and as a suffix (#p8vappq). `max` has
// one spelling, which the Go engine offers as a rename, and `min` two, so it offers none (#km58hdb). maxwords.go also
// builds net/http's Cookie with its MaxAge and calls the built-in max and min, Go's spellings, and declares full
// words that open with the same letters, none carrying a want, so a rule that judged them fails on a finding no want
// expects. Its TestMaxLinesOptions is a product function, not a test, so it borrows no rule's name and is judged
// whole.
func TestMaximumBetweenWordsIsRenamedMinimumIsAskedAndGosSpellingsAreLeft(test *testing.T) {
	test.Parallel()
	want := []string{
		`Rename "getMaxAgeInMilliseconds" to "getMaximumAgeInMilliseconds" at its declaration and at every reference.`,
		`Rename "TestMaxLinesOptions" to "TestMaximumLinesOptions" at its declaration and at every reference.`,
	}
	if got := renames(test, "maxwords"); !slices.Equal(got, want) {
		test.Errorf("renames %q, want %q", got, want)
	}
}

// A word with a second common meaning names both and is never renamed (#km58hdb): a rename to the first would compile
// and say the wrong thing, a decibel gain read as a database. secondmeanings.go declares each in its second sense, and
// `levelDb`, which is a product and a level in decibels, beside the database products that are proper nouns and read
// clean. The words that keep one meaning are there to prove the renames run: `tmpPath`, and `valLoss`, whose validation
// is machine learning's own.
func TestAWordWithASecondCommonMeaningIsAskedAndNeverRenamed(test *testing.T) {
	test.Parallel()
	want := []string{
		`Rename "valLoss" to "valueLoss" at its declaration and at every reference.`,
		`Rename "tmpPath" to "temporaryPath" at its declaration and at every reference.`,
	}
	if got := renames(test, "secondmeanings"); !slices.Equal(got, want) {
		test.Errorf("renames %q, want %q", got, want)
	}
}

// `info` is judged in every form with its one spelling, which the Go engine offers as a rename (#p8vappq). infowords.go
// also names os.FileInfo as a type and calls log/slog's Info, the standard library's spellings, and declares words that
// open with the same letters, none carrying a want, so a rule that judged them fails on a finding no want expects.
func TestInformationIsRenamedInEveryFormAndTheLibrarysSpellingsAreLeft(test *testing.T) {
	test.Parallel()
	want := []string{
		`Rename "getPeriodInfo" to "getPeriodInformation" at its declaration and at every reference.`,
		`Rename "info" to "information" at its declaration and at every reference.`,
		`Rename "userInfoPanel" to "userInformationPanel" at its declaration and at every reference.`,
	}
	if got := renames(test, "infowords"); !slices.Equal(got, want) {
		test.Errorf("renames %q, want %q", got, want)
	}
}

// `admin` is judged in every form with its one spelling, and its plural `admins` with its own, each of which the Go
// engine offers as a rename (#1jsseat). adminwords.go also calls the Admin function of a package standing in for a
// dependency and sets its Options.Admin, the dependency's spellings, and declares words that open with the same
// letters, none carrying a want, so a rule that judged them fails on a finding no want expects.
func TestAdministratorIsRenamedInEveryFormAndTheDependencysSpellingsAreLeft(test *testing.T) {
	test.Parallel()
	want := []string{
		`Rename "getAdminUser" to "getAdministratorUser" at its declaration and at every reference.`,
		`Rename "admin" to "administrator" at its declaration and at every reference.`,
		`Rename "isAdmin" to "isAdministrator" at its declaration and at every reference.`,
		`Rename "userAdminPanel" to "userAdministratorPanel" at its declaration and at every reference.`,
		`Rename "admins" to "administrators" at its declaration and at every reference.`,
	}
	if got := renames(test, "adminwords"); !slices.Equal(got, want) {
		test.Errorf("renames %q, want %q", got, want)
	}
}

// `gt`, `gte` and `lt` are judged in every form, each with its one spelling, which the Go engine offers as a rename
// (#szg7j0g). comparisonwords.go also calls the Gt, Gte and Lt functions of a package standing in for a query builder,
// the dependency's spellings, and declares words that hold the same letters and `lte`, which is no entry, none
// carrying a want, so a rule that judged them fails on a finding no want expects.
func TestTheComparisonWordsAreRenamedInEveryFormAndTheDependencysSpellingsAreLeft(test *testing.T) {
	test.Parallel()
	want := []string{
		`Rename "gt" to "greaterThan" at its declaration and at every reference.`,
		`Rename "whereGteValue" to "whereGreaterThanOrEqualValue" at its declaration and at every reference.`,
		`Rename "ltValue" to "lessThanValue" at its declaration and at every reference.`,
		`Rename "isGt" to "isGreaterThan" at its declaration and at every reference.`,
	}
	if got := renames(test, "comparisonwords"); !slices.Equal(got, want) {
		test.Errorf("renames %q, want %q", got, want)
	}
}

// `cert` is judged in every form with its one spelling, and its plural `certs` with its own, each of which the Go
// engine offers as a rename (#k1ngcz8). certificatewords.go also calls the LoadCert function of a package standing in
// for a dependency and sets its Options.Cert, names the standard library's x509.CertPool and calls its
// AppendCertsFromPEM, all other systems' spellings, and declares words that hold the same letters, none carrying a
// want, so a rule that judged them fails on a finding no want expects. The rename of `cert` follows the variable
// through the types, so the Options.Cert key it is set to, the dependency's field, keeps its spelling.
func TestCertificateIsRenamedInEveryFormAndOtherSystemsSpellingsAreLeft(test *testing.T) {
	test.Parallel()
	want := []string{
		`Rename "readCertFile" to "readCertificateFile" at its declaration and at every reference.`,
		`Rename "cert" to "certificate" at its declaration and at every reference.`,
		`Rename "certPem" to "certificatePem" at its declaration and at every reference.`,
		`Rename "serverCert" to "serverCertificate" at its declaration and at every reference.`,
		`Rename "certs" to "certificates" at its declaration and at every reference.`,
	}
	if got := renames(test, "certificatewords"); !slices.Equal(got, want) {
		test.Errorf("renames %q, want %q", got, want)
	}
}

// `temp` means temporary or temperature, so it is judged in every form, names both and is never renamed, and its
// plural `temps` names both plurals (#zv6sc9v). temporarywords.go also calls the CurrentTemp function of a package
// standing in for a weather client and sets its Reading.Temp, and calls the standard library's os.TempDir,
// os.CreateTemp and os.MkdirTemp, all other systems' spellings, and declares words that hold the same letters, none
// carrying a want, so a rule that judged them fails on a finding no want expects. A `tmp` beside them, whose one
// spelling the Go engine renames, is the one rename offered, so a fix that reached a word with two meanings adds one.
func TestTemporaryOrTemperatureIsAskedAndNeverRenamed(test *testing.T) {
	test.Parallel()
	want := []string{`Rename "tmpPath" to "temporaryPath" at its declaration and at every reference.`}
	if got := renames(test, "temporarywords"); !slices.Equal(got, want) {
		test.Errorf("renames %q, want %q", got, want)
	}
}

// `int` is judged in every form, and its plural `ints`, each giving advice naming integer, since a name may mean an
// interrupt, so the Go engine renames neither (#hgf0d5c). integerwords.go also names the builtin types int8 through
// uint64, calls strconv's ParseInt, FormatInt, Atoi and Itoa, reads math.MaxInt, implements math/rand's Source with
// its Int63, embeds math/big's Int, and declares bytesToBigInt and toInt32, which quote JavaScript's and ECMAScript's
// whole names, all the platform's spellings, and words that hold the same letters, none carrying a want, so a rule
// that judged them fails on a finding no want expects. A lowercase `int64` opening a name is the builtin's spelling,
// since a prefix needs a capital after the word. Any rename offered fails too.
func TestIntegerIsAdvisedInEveryFormAndThePlatformsSpellingsAreLeft(test *testing.T) {
	test.Parallel()
	for _, rename := range renames(test, "integerwords") {
		test.Errorf("a word with two meanings offered a rename: %s", rename)
	}
}

// A shortened word between two others is found (#fkcn31w), and renamed where it has one spelling. `sig` and `ext` have
// three meanings each and `opts` is a verb too, so the Go engine renames none of them. middlewords.go also names
// x509's ExtKeyUsage and calls filepath.Ext and flag.Arg, Go's spellings, and declares words that hold the same
// letters, none carrying a want, so a rule that judged them fails on a finding no want expects.
func TestAShortenedWordInTheMiddleIsRenamedAndGosSpellingsAreLeft(test *testing.T) {
	test.Parallel()
	want := []string{
		`Rename "signArgsShape" to "signArgumentsShape" at its declaration and at every reference.`,
		`Rename "avgRating" to "averageRating" at its declaration and at every reference.`,
		`Rename "submitBtn" to "submitButton" at its declaration and at every reference.`,
		`Rename "readConfigKind" to "readConfigurationKind" at its declaration and at every reference.`,
	}
	if got := renames(test, "middlewords"); !slices.Equal(got, want) {
		test.Errorf("renames %q, want %q", got, want)
	}
}

// A Go test function named for a registered rule holds the rule's name, which is the registry's and judged no more
// than the file named for it is (#p8vappq): TestMaxLinesOptions and TestNoVarFires pass. The words around the rule's
// name are the test's own, so TestMaxLinesCfg is still reported, as are TestMaxAgeIsKept, which names no rule, and a
// helper beside them, which is no test function.
func TestATestNamedForARuleHoldsTheRulesName(test *testing.T) {
	test.Parallel()
	renames(test, "rulenamed")
}

// renames runs the rule over one fixture package, failing on any finding its wants do not expect, and answers the
// renames its findings offer, in order.
func renames(test *testing.T, fixture string) []string {
	test.Helper()
	results := analysistest.Run(
		errorsOnly{test},
		analysistest.TestData(),
		consistency_no_abbreviated_identifier.Analyzer,
		fixture,
	)
	offered := []string{}
	for _, result := range results {
		for _, diagnostic := range result.Diagnostics {
			for _, fix := range diagnostic.SuggestedFixes {
				offered = append(offered, fix.Message)
			}
		}
	}
	return offered
}

// errorsOnly hands analysistest.Run a reporter that isn't a testing.TB. Given a testing.TB, Run first proves the go
// command works by building a throwaway program, and a runner of prebuilt test binaries refuses a test that builds.
// Loading the fixtures needs only go list.
type errorsOnly struct{ test *testing.T }

func (reporter errorsOnly) Errorf(format string, arguments ...any) {
	reporter.test.Helper()
	reporter.test.Errorf(format, arguments...)
}
