package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// `admin` is judged in every form, with its one spelling, `administrator`, and its plural `admins` names
// `administrators` (#1jsseat). A dependency's `admin` called or set through the dependency's own type, and a key an
// External type declares, are spellings someone outside the project chose, and keep them through the allowances every
// word has; the package specifier that names the dependency is a string and never judged. Each row names the text
// every finding covers, in order, and the message the first one carries.
func TestConsistencyNoAbbreviatedIdentifierJudgesAdministratorInEveryForm(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         []string
		message      string
	}{
		{
			"Admin between two words",
			"export function getAdminUser() { return 1; }\n",
			[]string{"getAdminUser"},
			`Use "getAdministratorUser".`,
		},
		{"admin as the whole name", "export const admin = 1;\n", []string{"admin"}, `Use "administrator"`},
		{"Admin as a suffix", "export const isAdmin = true;\n", []string{"isAdmin"}, `Use "isAdministrator".`},
		{
			"Admin as a segment",
			"export const userAdminPanel = 1;\n",
			[]string{"userAdminPanel"},
			`Use "userAdministratorPanel".`,
		},
		{"admins, the plural", "export const admins: string[] = [];\n", []string{"admins"}, `Use "administrators"`},
		// Each form needs a word boundary after `admin`, so the full words that open with its letters read clean.
		{
			"words that hold admin's letters",
			"export const administrator = 1;\nexport const isAdministrator = true;\n" +
				"export class Administration {}\nexport const administered = 2;\n",
			nil,
			"",
		},
		// An outside service's `admin` keeps its spelling, and the project's own is judged at its declaration.
		{
			"an External interface's admin key",
			"interface DirectoryExternalInterface { admin: boolean } " +
				"export const directory: DirectoryExternalInterface = { admin: true };\n",
			nil,
			"",
		},
		{
			"control, an admin key of the project's own interface",
			"interface DirectoryShape { admin: boolean } export const directory: DirectoryShape = { admin: true };\n",
			[]string{"admin"},
			`Use "administrator"`,
		},
		// Calling a dependency's member declares nothing, and a literal typed by the dependency's interface takes
		// the dependency's spelling.
		{
			"a dependency's admin called and set",
			"import { directory, type GrantOptions } from 'directory-admin';\n" +
				"export const granted = directory.admin('reader');\n" +
				"export const options: GrantOptions = { admin: true };\n",
			nil,
			"",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			files := abbreviatedExternalContractFiles(testCase.source)
			files["node_modules/directory-admin/index.d.ts"] = "export interface GrantOptions { admin: boolean }\n" +
				"export declare const directory: { admin(name: string): boolean };\n"
			result := rule_testing.RunTypedFiles(test, ConsistencyNoAbbreviatedIdentifier, files, "subject.ts")
			covered := []string{}
			for _, diagnostic := range result.Diagnostics {
				covered = append(covered, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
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
