package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// weatherStandIn stands in for a weather service's client, a package the project does not own, whose reading spells the
// temperature `temp` and its low `tempMin`, as OpenWeather's response does.
const weatherStandIn = "declare module 'weather-client' {\n" +
	"    interface Reading { temp: number; tempMin: number; humidity: number }\n" +
	"    function describe(reading: Reading): string;\n" +
	"}\n"

// weatherFiles is a typed program around one subject file with the weather client's declarations installed and loaded,
// so a subject's literal takes the client's Reading as its contextual type rather than an unresolved one.
func weatherFiles(source string) map[string]string {
	return map[string]string{
		"subject.ts": source,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"types": ["weather-client"] }, "include": ["subject.ts"] }`,
		"node_modules/@types/weather-client/index.d.ts": weatherStandIn,
	}
}

// `temp` is refused as `tmp` is, and we say temporary and temperature both, so every form names both and asks
// which, with no fix, and its plural `temps` names both plurals (#zv6sc9v). Another system's `temp` keeps its spelling
// by its type and its position, never by a list of names: a key the weather client's Reading declares, written in a
// literal it types, text inside a string such as an environment variable's name, and a member of an External type. A
// shorthand `{ temp }` handed to the client writes the client's key from a binding the project declared, so the binding
// is judged where it is declared and the key is not. Each row names the text every finding covers, in order, and the
// message the first one carries.
func TestConsistencyNoAbbreviatedIdentifierAsksWhetherAWordMeansTemporaryOrTemperature(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         []string
		message      string
	}{
		{
			"temp as the whole name",
			"export const temp = 21;\n",
			[]string{"temp"},
			`Use "temporary" or "temperature", whichever it means, or a more descriptive name.`,
		},
		{
			"a temp parameter, judged at its declaration and not at its read",
			"export function double(temp: number) { return temp * 2; }\n",
			[]string{"temp"},
			`Use "temporary" or "temperature", whichever it means`,
		},
		{
			"temp as a prefix",
			"export const tempPath = '/scratch';\n",
			[]string{"tempPath"},
			`Use "temporaryPath" or "temperaturePath", whichever it means.`,
		},
		{
			"Temp as a suffix",
			"export const cpuTemp = 60;\n",
			[]string{"cpuTemp"},
			`Use "cpuTemporary" or "cpuTemperature", whichever it means.`,
		},
		{
			"Temp as a segment",
			"export function writeTempFile() { return 1; }\n",
			[]string{"writeTempFile"},
			`Use "writeTemporaryFile" or "writeTemperatureFile", whichever it means.`,
		},
		{
			"temps, the plural",
			"export const temps: number[] = [];\n",
			[]string{"temps"},
			`Use "temporaries" or "temperatures", whichever it means`,
		},
		// Each form needs a word boundary after `temp`, and a suffix or a segment its capital, so the full words and
		// the words that only hold its letters read clean.
		{
			"words that hold temp's letters",
			"export const temporaryPath = 1;\nexport const responseTemperature = 2;\nexport const template = 3;\n" +
				"export const tempo = 4;\nexport const isTemporal = true;\nexport const retryAttempt = 5;\n" +
				"export const contempt = 6;\nexport const TEMP_DIRECTORY = 7;\n",
			nil,
			"",
		},
		// The weather client's Reading declares `temp` and `tempMin`, and a literal it types writes the client's keys.
		{
			"the weather client's temp and tempMin keys",
			"import { describe } from 'weather-client';\n" +
				"export const text = describe({ temp: 21, tempMin: 18, humidity: 40 });\n",
			nil,
			"",
		},
		// A key the Reading does not declare is the project's, which shows the stand-in resolves: an unresolved
		// contextual type would leave every key unjudged.
		{
			"control, a key the weather client's Reading does not declare",
			"import { describe } from 'weather-client';\n" +
				"export const text = describe({ temp: 21, tempMin: 18, humidity: 40, tempHigh: 25 });\n",
			[]string{"tempHigh"},
			`Use "temporaryHigh" or "temperatureHigh", whichever it means.`,
		},
		// The shorthand's keys are the client's, and the bindings they read are the project's, judged at their
		// declarations only.
		{
			"a shorthand temp handed to the weather client",
			"import { describe } from 'weather-client';\nconst temp = 21;\nconst tempMin = 18;\n" +
				"export const text = describe({ temp, tempMin, humidity: 40 });\n",
			[]string{"temp", "tempMin"},
			`Use "temporary" or "temperature", whichever it means`,
		},
		// A string is text, never a name, so an environment variable's name and a command's flag keep their spelling.
		{
			"an environment variable's TEMP and a command's --temp-dir flag",
			"export const environmentNames = ['TEMP', 'TMPDIR'];\nexport const flags = ['--temp-dir', '/scratch'];\n",
			nil,
			"",
		},
		// An outside service's `temp` keeps its spelling, and the project's own is judged at its declaration.
		{
			"an External interface's temp key",
			"interface SensorExternalInterface { temp: number; tempMin: number } " +
				"export const sensor: SensorExternalInterface = { temp: 21, tempMin: 18 };\n",
			nil,
			"",
		},
		{
			"control, a temp key of the project's own interface",
			"interface SensorShape { temp: number } export const sensor: SensorShape = { temp: 21 };\n",
			[]string{"temp"},
			`Use "temporary" or "temperature", whichever it means`,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				weatherFiles(testCase.source),
				"subject.ts",
			)
			covered := []string{}
			for _, diagnostic := range result.Diagnostics {
				covered = append(covered, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
				// A word with two meanings is never fixed, since only its author knows which one is meant.
				if len(diagnostic.Fixes) != 0 {
					test.Errorf("a finding offered a fix at %q", covered[len(covered)-1])
				}
			}
			if strings.Join(covered, ",") != strings.Join(testCase.want, ",") {
				test.Fatalf("expected findings at %v, got %v", testCase.want, covered)
			}
			if testCase.message == "" {
				return
			}
			description := result.Diagnostics[0].Message.Description
			if !strings.Contains(description, testCase.message) {
				test.Errorf("expected the message to contain %q, got %q", testCase.message, description)
			}
		})
	}
}
