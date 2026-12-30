package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// abbreviatedFileNameReasoning is the sentence both of the rule's messages end on, the `reasoning` phrase of its
// message file, written out here so a rendered text is compared whole.
const abbreviatedFileNameReasoning = "A file's name is read on every path and every import, so the letters saved " +
	"when it was named are paid back by every reader who has to expand the word themselves and hope they expanded " +
	"it the way the author meant."

func TestConsistencyNoAbbreviatedFileNameFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		fileName string
		wantId   string
		message  string
	}{
		{
			"/project/source/cfg.ts",
			"abbreviatedFileName",
			`File name "cfg.ts" abbreviates "cfg". Spell it out as "configuration".`,
		},
		{
			"/project/source/msgPrinter.ts",
			"abbreviatedFileName",
			`File name "msgPrinter.ts" abbreviates "msg". Spell it out as "message".`,
		},
		{
			"/project/source/MsgPrinter.tsx",
			"abbreviatedFileName",
			`File name "MsgPrinter.tsx" abbreviates "msg". Spell it out as "message".`,
		},
		{
			"/project/source/msg-printer.ts",
			"abbreviatedFileName",
			`File name "msg-printer.ts" abbreviates "msg". Spell it out as "message".`,
		},
		// The test marker is set aside, so the word the name ends on is the name's own.
		{
			"/project/source/errorMsg.Test.ts",
			"abbreviatedFileName",
			`File name "errorMsg.Test.ts" abbreviates "msg". Spell it out as "message".`,
		},
		{
			"/project/source/posLabel.ts",
			"abbreviatedFileName",
			`File name "posLabel.ts" abbreviates "pos". Spell it out as "position" or "positive", whichever it means.`,
		},
		// `db` is a database or decibels, and `DynamoDb.ts` below, a product's own name, reads clean (#km58hdb).
		{
			"/project/source/GainDb.ts",
			"abbreviatedFileName",
			`File name "GainDb.ts" abbreviates "db". Spell it out as "database" or "decibels", whichever it means.`,
		},
		{
			"/project/source/fn.ts",
			"abbreviatedFileNameAdvice",
			`File name "fn.ts" abbreviates "fn". Use "callback", "handler", "factory", or a more descriptive name.`,
		},
		// `impl` asks for the plain name and offers no spelling, since `Implementation` would be as wrong (#ftpcgxt).
		{
			"/project/source/OrmDatabaseImpl.ts",
			"abbreviatedFileNameAdvice",
			`File name "OrmDatabaseImpl.ts" abbreviates "impl". Name it for what it is, without "Impl". Where its ` +
				`interface carries the "Interface" suffix, the class that implements it takes the plain name: ` +
				`"OrmDatabase" implements "OrmDatabaseInterface".`,
		},
		{
			"/project/source/OrmDatabaseImplLookup.Test.ts",
			"abbreviatedFileNameAdvice",
			`File name "OrmDatabaseImplLookup.Test.ts" abbreviates "impl". Name it for what it is, without "Impl". ` +
				`Where its interface carries the "Interface" suffix, the class that implements it takes the plain ` +
				`name: "OrmDatabase" implements "OrmDatabaseInterface".`,
		},
		// `sync` names synchronize, synchronous and synchronization, and asks which (#h8xahnf).
		{
			"/project/source/UserSync.ts",
			"abbreviatedFileName",
			`File name "UserSync.ts" abbreviates "sync". Spell it out as "synchronize", "synchronous" or ` +
				`"synchronization", whichever it means.`,
		},
		// `max` between two words (#p8vappq).
		{
			"/project/source/SessionMaxAge.ts",
			"abbreviatedFileName",
			`File name "SessionMaxAge.ts" abbreviates "max". Spell it out as "maximum".`,
		},
		// `info` as a name's last word (#p8vappq).
		{
			"/project/source/PeriodInfo.ts",
			"abbreviatedFileName",
			`File name "PeriodInfo.ts" abbreviates "info". Spell it out as "information".`,
		},
		// `admin` as a name's first word (#1jsseat).
		{
			"/project/source/AdminPanel.ts",
			"abbreviatedFileName",
			`File name "AdminPanel.ts" abbreviates "admin". Spell it out as "administrator".`,
		},
		// `gt` and `gte` as a name's first word, each reporting its own word (#szg7j0g).
		{
			"/project/source/GtCondition.ts",
			"abbreviatedFileName",
			`File name "GtCondition.ts" abbreviates "gt". Spell it out as "greaterThan".`,
		},
		{
			"/project/source/GteCondition.ts",
			"abbreviatedFileName",
			`File name "GteCondition.ts" abbreviates "gte". Spell it out as "greaterThanOrEqual".`,
		},
		// `cert` as a name's first word, and `certs` as its last, each reporting its own word (#k1ngcz8).
		{
			"/project/source/CertUtilities.ts",
			"abbreviatedFileName",
			`File name "CertUtilities.ts" abbreviates "cert". Spell it out as "certificate".`,
		},
		{
			"/project/source/TrustedCerts.ts",
			"abbreviatedFileName",
			`File name "TrustedCerts.ts" abbreviates "certs". Spell it out as "certificates".`,
		},
		// `temp` as a name's first word, and `temps` as its last, each naming both meanings and asking which
		// (#zv6sc9v).
		{
			"/project/source/TempFiles.ts",
			"abbreviatedFileName",
			`File name "TempFiles.ts" abbreviates "temp". Spell it out as "temporary" or "temperature", ` +
				`whichever it means.`,
		},
		{
			"/project/source/SensorTemps.ts",
			"abbreviatedFileName",
			`File name "SensorTemps.ts" abbreviates "temps". Spell it out as "temporaries" or "temperatures", ` +
				`whichever it means.`,
		},
		// `int` as a name's first word, and `ints` as its last, each giving its advice (#hgf0d5c).
		{
			"/project/source/IntParser.ts",
			"abbreviatedFileNameAdvice",
			`File name "IntParser.ts" abbreviates "int". ` +
				`Use "Integer" for an integer, or a name saying it means an interrupt.`,
		},
		{
			"/project/source/SortedInts.ts",
			"abbreviatedFileNameAdvice",
			`File name "SortedInts.ts" abbreviates "ints". Use "Integers" for integers, or a name saying it means ` +
				`interrupts.`,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyNoAbbreviatedFileName,
				testCase.fileName,
				"export const Value = 1;\n",
				consistencyNoFileNameAtProject,
			)
			rule_testing.ExpectFindings(test, result, testCase.wantId)
			want := testCase.message + " " + abbreviatedFileNameReasoning
			if got := result.Diagnostics[0].Message.Description; got != want {
				test.Errorf("message = %q, want %q", got, want)
			}
			if position := result.Diagnostics[0].Range; position.Pos() != 0 || position.End() != 0 {
				test.Errorf("finding at %d to %d, want zero width at the file's start", position.Pos(), position.End())
			}
		})
	}
}

// Names spelled in full, the role markers a tool reads, and the files whose names are not the project's: Next.js's
// own, the one it writes, a generated file, and those under a folder of someone else's.
func TestConsistencyNoAbbreviatedFileNameStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []string{
		"/project/source/messagePrinter.ts",
		// A database product keeps its name, as InnoDB does (#km58hdb).
		"/project/source/DynamoDb.ts",
		"/project/source/configuration.ts",
		// Words that only hold `impl`'s letters, and `Implementation`, which is no abbreviation (#ftpcgxt).
		"/project/source/OrmSimpleArrayTransformer.ts",
		"/project/source/ImplementationNotes.ts",
		"/project/source/NoImplicitCoercionRule.ts",
		// Words that hold `sync`'s letters (#h8xahnf).
		"/project/source/UserSynchronization.ts",
		"/project/source/AsyncQueue.ts",
		// Words that hold `max`'s, `min`'s and `info`'s letters (#p8vappq), and `admin`'s (#1jsseat).
		"/project/source/SessionMaximumAge.ts",
		"/project/source/AdministratorPanel.ts",
		"/project/source/PeriodInformation.ts",
		"/project/source/Administration.ts",
		// The comparison words spelled out, words that hold `lt`'s letters, and `lte`, which is no entry (#szg7j0g).
		"/project/source/GreaterThanOrEqualCondition.ts",
		"/project/source/AlternateFilter.ts",
		"/project/source/LteSignal.ts",
		// `cert` spelled out, and words that hold its letters (#k1ngcz8).
		"/project/source/CertificateUtilities.ts",
		"/project/source/UncertainConcert.ts",
		"/project/source/CertbotRenewal.ts",
		// `temp` spelled out, and words that hold its letters (#zv6sc9v).
		"/project/source/TemporaryFiles.ts",
		"/project/source/SensorTemperature.ts",
		"/project/source/TemplateRenderer.ts",
		"/project/source/RetryAttempt.ts",
		"/project/source/TemporalPlainDate.ts",
		// `int` spelled out, and words that hold its letters (#hgf0d5c).
		"/project/source/IntegerParser.ts",
		"/project/source/IntervalTimer.ts",
		"/project/source/InternalInterface.ts",
		"/project/source/IntentHint.ts",
		"/project/source/PrintPoint.ts",
		"/project/source/IntlFormatter.ts",
		// A platform's whole name, read in a file's name as in an identifier (#hgf0d5c).
		"/project/source/BigIntCodec.ts",
		"/project/source/ParseIntOptions.ts",
		"/project/next.config.ts",
		"/project/vitest.config.mts",
		"/project/next-env.d.ts",
		"/project/app/page.tsx",
		"/project/app/opengraph-image2.tsx",
		"/project/source/MsgPrinter.Generated.ts",
		"/project/node_modules/library/cfg.ts",
		"/project/source/testdata/cfg.ts",
	}
	for _, fileName := range cases {
		test.Run(fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyNoAbbreviatedFileName,
				fileName,
				"export const Value = 1;\n",
				consistencyNoFileNameAtProject,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}
