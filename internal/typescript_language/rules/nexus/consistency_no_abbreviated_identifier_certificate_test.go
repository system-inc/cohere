package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// nodeTlsStandIn stands in for @types/node's `node:tls`, a package the project does not own, whose options spell the
// certificate `cert` and ask for a client's with `requestCert`, inherited from SecureContextOptions as Node's are.
const nodeTlsStandIn = "declare module 'node:tls' {\n" +
	"    interface SecureContextOptions { cert?: string | string[]; key?: string | string[] }\n" +
	"    interface TlsOptions extends SecureContextOptions { requestCert?: boolean }\n" +
	"    interface Server { listen(port: number): Server }\n" +
	"    function createServer(options: TlsOptions): Server;\n" +
	"}\n"

// certificateFiles is a typed program around one subject file with Node's TLS declarations installed and loaded, so a
// subject's literal takes Node's options as its contextual type rather than an unresolved one.
func certificateFiles(source string) map[string]string {
	return map[string]string{
		"subject.ts": source,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"types": ["node"] }, "include": ["subject.ts"] }`,
		"node_modules/@types/node/index.d.ts": nodeTlsStandIn,
	}
}

// `cert` is judged in every form, with its one spelling, `certificate`, and its plural `certs` names `certificates`
// (#k1ngcz8). Another system's `cert` keeps its spelling by its type and its position, never by a list of names: a key
// Node's TLS options declare, written in a literal they type, text inside a string such as a command's flag, and a
// member of an External type. A shorthand `{ cert }` handed to Node writes Node's key from a binding the project
// declared, so the binding is judged where it is declared and the key is not; the rule offers no fix, so the rename
// is the author's, who keeps the key Node reads as `{ cert: certificate }`. Each row names the text every finding
// covers, in order, and the message the first one carries.
func TestConsistencyNoAbbreviatedIdentifierJudgesCertificateInEveryForm(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         []string
		message      string
	}{
		{"cert as the whole name", "export const cert = 'pem';\n", []string{"cert"}, `Use "certificate"`},
		{
			"a cert parameter, judged at its declaration and not at its read",
			"export function measure(cert: string) { return cert.length; }\n",
			[]string{"cert"},
			`Use "certificate"`,
		},
		{"cert as a prefix", "export const certPem = 'pem';\n", []string{"certPem"}, `Use "certificatePem".`},
		{"Cert as a suffix", "export const serverCert = 'pem';\n", []string{"serverCert"}, `Use "serverCertificate".`},
		{
			"Cert as a segment",
			"export function readCertFile() { return 1; }\n",
			[]string{"readCertFile"},
			`Use "readCertificateFile".`,
		},
		{
			"a cert member of the project's own class and interface",
			"export class TlsListener { cert = ''; }\nexport interface TlsShape { cert: string }\n",
			[]string{"cert", "cert"},
			`Use "certificate"`,
		},
		{"certs, the plural", "export const certs: string[] = [];\n", []string{"certs"}, `Use "certificates"`},
		// Each form needs a word boundary after `cert`, and a suffix or a segment its capital, so the full words and
		// the words that only hold its letters read clean.
		{
			"words that hold cert's letters",
			"export const certificate = 1;\nexport const serverCertificates = 2;\nexport const isCertain = true;\n" +
				"export const uncertainty = 3;\nexport const concertHall = 4;\nexport const certbotRenewal = 5;\n" +
				"export const TLS_CERT_PATH = 6;\n",
			nil,
			"",
		},
		// Node's options declare `cert` and `requestCert`, and a literal they type writes Node's keys.
		{
			"Node's TLS cert and requestCert keys",
			"import { createServer } from 'node:tls';\n" +
				"export const server = createServer({ cert: 'pem', key: 'pem', requestCert: true });\n",
			nil,
			"",
		},
		// A key Node's options do not declare is the project's, which shows the stand-in resolves: an unresolved
		// contextual type would leave every key unjudged.
		{
			"control, a key Node's TLS options do not declare",
			"import { createServer } from 'node:tls';\n" +
				"export const server = createServer({ cert: 'pem', certPem: 'pem' });\n",
			[]string{"certPem"},
			`Use "certificatePem".`,
		},
		// The shorthand's key is Node's, and the binding it reads is the project's, judged at its declaration only.
		{
			"a shorthand cert handed to Node's TLS options",
			"import { createServer } from 'node:tls';\nconst cert = 'pem';\nconst key = 'pem';\n" +
				"export const server = createServer({ cert, key });\n",
			[]string{"cert"},
			`Use "certificate"`,
		},
		{
			"control, a shorthand cert handed to the project's own options",
			"interface ListenerShape { cert: string }\nconst cert = 'pem';\n" +
				"export const listener: ListenerShape = { cert };\n",
			[]string{"cert", "cert"},
			`Use "certificate"`,
		},
		// A string is text, never a name, so a command's flags keep the command's spelling.
		{
			"a command's -cert-file flag",
			"export const commandArguments = ['-cert-file', 'server.pem', '--cert', 'client.pem'];\n",
			nil,
			"",
		},
		// An outside service's `cert` keeps its spelling, and the project's own is judged at its declaration.
		{
			"an External interface's cert key",
			"interface GatewayExternalInterface { cert: string; requestCert: boolean } " +
				"export const gateway: GatewayExternalInterface = { cert: 'pem', requestCert: true };\n",
			nil,
			"",
		},
		{
			"control, a cert key of the project's own interface",
			"interface GatewayShape { cert: string } export const gateway: GatewayShape = { cert: 'pem' };\n",
			[]string{"cert"},
			`Use "certificate"`,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				certificateFiles(testCase.source),
				"subject.ts",
			)
			covered := []string{}
			for _, diagnostic := range result.Diagnostics {
				covered = append(covered, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
				// The rule reports without renaming, so no fix can reach the key a shorthand writes.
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
