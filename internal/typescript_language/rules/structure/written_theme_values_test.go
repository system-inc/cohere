package structure

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A value written in braces is judged as one written without, through every choice between written values. The rows
// that report nothing write Brand where only evaluating would tell what the property is given.
func TestAValueWrittenInBracesIsJudged(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		value    string
		reported []string
	}{
		"no braces":              {`"Brand"`, []string{"Brand"}},
		"a string":               {`{'Brand'}`, []string{"Brand"}},
		"a string the theme has": {`{'Solid'}`, []string{}},
		"an escape in a string":  {`{'\u0042rand'}`, []string{"Brand"}},
		// In braces `&#111;` is five characters of a JavaScript string, and in quotes it's the letter o.
		"a character reference in braces": {`{'S&#111;lid'}`, []string{"S&#111;lid"}},
		"a character reference in quotes": {`"S&#111;lid"`, []string{}},
		"a template":                      {"{`Brand`}", []string{"Brand"}},
		"a template with a hole":          {"{`Bra${end}`}", []string{}},
		"parentheses":                     {`{('Brand')}`, []string{"Brand"}},
		"as const":                        {`{'Brand' as const}`, []string{"Brand"}},
		"as a type":                       {`{'Brand' as unknown as 'Solid'}`, []string{"Brand"}},
		"satisfies":                       {`{'Brand' satisfies string}`, []string{"Brand"}},
		"the first arm":                   {`{isOn ? 'Brand' : 'Solid'}`, []string{"Brand"}},
		"the second arm":                  {`{isOn ? 'Solid' : 'Brand'}`, []string{"Brand"}},
		"both arms":                       {`{isOn ? 'Brand' : 'Neon'}`, []string{"Brand", "Neon"}},
		"an arm and a name":               {`{isOn ? chosen : 'Brand'}`, []string{"Brand"}},
		"after ||":                        {`{chosen || 'Brand'}`, []string{"Brand"}},
		"before ||":                       {`{'Brand' || chosen}`, []string{"Brand"}},
		"after ??":                        {`{chosen ?? 'Brand'}`, []string{"Brand"}},
		"before ??":                       {`{'Brand' ?? chosen}`, []string{"Brand"}},
		"through each other": {
			"{((isOn ? (chosen ?? 'Brand') : isOn ? `Neon` : 'Soft') as 'Solid') || ('Loud' satisfies string)}",
			[]string{"Brand", "Neon", "Loud"},
		},

		"nothing before ||":                {`{'' || 'Solid'}`, []string{}},
		"an empty template before ||":      {"{`` || 'Solid'}", []string{}},
		"nothing in an arm before ||":      {`{(isOn ? 'Solid' : '') || 'Soft'}`, []string{}},
		"nothing in parentheses before ||": {`{(('') as '') || 'Soft'}`, []string{}},
		"nothing after ?? before ||":       {`{(chosen ?? '') || 'Soft'}`, []string{}},
		"nothing before two ||":            {`{(chosen || '') || 'Soft'}`, []string{}},
		"a value beside nothing before ||": {`{(isOn ? 'Brand' : '') || 'Soft'}`, []string{"Brand"}},
		"nothing":                          {`""`, []string{""}},
		"nothing after ||":                 {`{chosen || ''}`, []string{""}},
		"nothing after two ||":             {`{chosen || (chosen || '')}`, []string{""}},
		"nothing before ??":                {`{'' ?? 'Solid'}`, []string{""}},
		"nothing after ??":                 {`{chosen ?? ''}`, []string{""}},
		"nothing in an arm":                {`{isOn ? 'Solid' : ''}`, []string{""}},

		"after &&":                 {`{isOn && 'Brand'}`, []string{}},
		"after && and before ||":   {`{(isOn && 'Brand') || 'Solid'}`, []string{}},
		"a condition's own string": {`{chosen === 'Brand' ? 'Solid' : 'Soft'}`, []string{}},
		"a name":                   {`{chosen}`, []string{}},
		"a sum":                    {`{'Bra' + 'nd'}`, []string{}},
		"a call's argument":        {`{pick('Brand')}`, []string{}},
		"an object's member":       {`{({ tag: 'Brand' }).tag}`, []string{}},
		"after a comma":            {`{(chosen, 'Brand')}`, []string{}},
		"nothing in the braces":    {`{}`, []string{}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectThemeJudgment(test, tagLibrary(map[string]string{
				dayFolder + "Row.tsx": "import { Tag } from '../tags/Tag';\ndeclare const isOn: boolean;\n" +
					"declare const chosen: 'Solid' | undefined;\ndeclare const end: string;\n" +
					"declare function pick(from: string): 'Solid';\n" +
					"export const judged = <Tag variant=" + row.value + " />;\n" +
					"export const beside = <Tag variant=\"Beside\" />;\n",
			}), dayFolder+"Row.tsx", append(row.reported, "Beside"), []string{})
		})
	}
}

// A finding on a value in braces is at the string that's wrong, not at the whole of what the property is given.
func TestAValueInBracesIsReportedWhereItsWritten(test *testing.T) {
	test.Parallel()
	source := "import { Tag } from '../tags/Tag';\ndeclare const isOn: boolean;\n" +
		"export const a = <Tag variant={isOn ? 'Solid' : 'Brand'} />;\n"
	result := rule_testing.RunTypedFiles(test, BoundaryNoProjectThemeValue,
		tagLibrary(map[string]string{dayFolder + "Row.tsx": source}), dayFolder+"Row.tsx")
	rule_testing.ExpectFindings(test, result, "forbiddenThemeValue")
	place := result.Diagnostics[0].Range
	if marked := source[place.Pos():place.End()]; marked != "'Brand'" {
		test.Errorf("the finding marks %q, want the string alone", marked)
	}
}
