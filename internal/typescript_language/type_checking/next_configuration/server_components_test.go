package next_configuration

import (
	"crypto/sha256"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// serverComponentsProbe asks ServerComponentsOnly about every file of the fixture but its tsconfig, through a rule's
// view of the program run on the first of them, and reads ServerComponentsOnlyFingerprint beside it. It returns the
// files only the server holds, sorted.
func serverComponentsProbe(test *testing.T, files map[string]string) ([]string, [sha256.Size]byte) {
	test.Helper()
	return serverComponentsProbeUnder(test, files, "")
}

// serverComponentsProbeUnder is serverComponentsProbe with the project written into projectFolder below the fixture's
// directory (rule_testing.RunTypedFilesUnderFolder), or into the directory itself where it is empty.
func serverComponentsProbeUnder(
	test *testing.T,
	files map[string]string,
	projectFolder string,
) ([]string, [sha256.Size]byte) {
	test.Helper()
	names := slices.Sorted(maps.Keys(files))
	names = slices.DeleteFunc(names, func(name string) bool { return name == "tsconfig.json" })
	var only []string
	var fingerprint [sha256.Size]byte
	ran := false
	probe := rule.Rule[rule.NoOptions]{
		Name:         "probe/server-components-only",
		ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			for _, name := range names {
				file := ruleContext.Program.GetSourceFile(
					tspath.CombinePaths(rule.ProjectRoot(ruleContext.Program), name))
				if file == nil {
					test.Fatalf("the program holds no %s to ask about", name)
				}
				if ServerComponentsOnly(ruleContext.Program, file) {
					only = append(only, name)
				}
			}
			fingerprint = ServerComponentsOnlyFingerprint(ruleContext.Program)
			ran = true
			return nil
		},
	}
	if projectFolder == "" {
		rule_testing.RunTypedFiles(test, probe, files, names[0])
	} else {
		rule_testing.RunTypedFilesUnderFolder(test, probe, projectFolder, files, names[0],
			rule.Given[rule.NoOptions]{})
	}
	if !ran {
		test.Fatal("the probe never ran, so nothing was read")
	}
	return only, fingerprint
}

// serverComponentsFiles is a Next project of the given files beside compilerTsconfig.
func serverComponentsFiles(files map[string]string) map[string]string {
	project := map[string]string{"tsconfig.json": compilerTsconfig}
	maps.Copy(project, files)
	return project
}

// receiptModule is a module holding a component, which each row imports from one place or another.
const receiptModule = "export function Receipt() {\n    return <p>receipt</p>;\n}\n"

// pageImportingReceipt is an App Router page, a server component, rendering receiptModule's component.
const pageImportingReceipt = "import { Receipt } from '../components/Receipt';\n" +
	"export default function Page() {\n    return <Receipt />;\n}\n"

// nextDynamicDeclaration declares `next/dynamic`, which loads a module through an `import()` its callback makes.
const nextDynamicDeclaration = "declare module 'next/dynamic' {\n" +
	"    export default function dynamic(load: () => Promise<unknown>): () => null;\n}\n"

// The project's modules are those the compiler did not find by searching node_modules, by the program's answer
// (#cqzwpnc): under a root planted in a folder named node_modules, a page and the module only it imports are the
// server's alone, as under a plain root.
func TestServerComponentsOnlyReadsTheProjectWhereverItSits(test *testing.T) {
	test.Parallel()
	files := serverComponentsFiles(map[string]string{
		"app/page.tsx":           pageImportingReceipt,
		"components/Receipt.tsx": receiptModule,
	})
	for _, folder := range []string{rule_testing.PlainProjectFolder, "work/node_modules/project"} {
		test.Run(strings.ReplaceAll(folder, "/", "-"), func(test *testing.T) {
			test.Parallel()
			only, _ := serverComponentsProbeUnder(test, files, folder)
			if want := []string{"app/page.tsx", "components/Receipt.tsx"}; !slices.Equal(only, want) {
				test.Errorf("the server alone holds %v, want %v", only, want)
			}
		})
	}
}

// TestServerComponentsOnlyFollowsTheImportGraph: a module is only the server's when an App Router entry or a server
// project entry reaches it and no `'use client'` file, browser project entry or Pages Router page does, whatever lies
// between.
func TestServerComponentsOnlyFollowsTheImportGraph(test *testing.T) {
	test.Parallel()
	rows := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name: "a module only a page imports, and the page",
			files: map[string]string{
				"app/page.tsx":           pageImportingReceipt,
				"components/Receipt.tsx": receiptModule,
			},
			want: []string{"app/page.tsx", "components/Receipt.tsx"},
		},
		{
			name: "a module a client file imports too",
			files: map[string]string{
				"app/page.tsx":           pageImportingReceipt,
				"components/Receipt.tsx": receiptModule,
				"components/Basket.tsx": "'use client';\nimport { Receipt } from './Receipt';\n" +
					"export function Basket() {\n    return <Receipt />;\n}\n",
			},
			want: []string{"app/page.tsx"},
		},
		{
			name: "a module a client file reaches through another",
			files: map[string]string{
				"app/page.tsx":           pageImportingReceipt,
				"components/Receipt.tsx": receiptModule,
				"components/Lines.ts":    "export { Receipt } from './Receipt';\n",
				"components/Basket.tsx": "'use client';\nimport { Receipt } from './Lines';\n" +
					"export function Basket() {\n    return <Receipt />;\n}\n",
			},
			want: []string{"app/page.tsx"},
		},
		{
			name: "a module a client file reaches only by a dynamic import",
			files: map[string]string{
				"app/page.tsx": "import { Chart } from '../components/Chart';\n" +
					"export default function Page() {\n    return <Chart />;\n}\n",
				"components/Chart.tsx": "export function Chart() {\n    return <svg />;\n}\n",
				"components/Basket.tsx": "'use client';\nimport dynamic from 'next/dynamic';\n" +
					"const LazyChart = dynamic(() => import('./Chart'));\n" +
					"export function Basket() {\n    return <LazyChart />;\n}\n",
				"next-dynamic.d.ts": nextDynamicDeclaration,
			},
			want: []string{"app/page.tsx"},
		},
		{
			name: "a client file imported by a page",
			files: map[string]string{
				"app/page.tsx":           pageImportingReceipt,
				"components/Receipt.tsx": "'use client';\n" + receiptModule,
			},
			want: []string{"app/page.tsx"},
		},
		{
			name: "a module a client file imports only as a type",
			files: map[string]string{
				"app/page.tsx":           pageImportingReceipt,
				"components/Receipt.tsx": receiptModule,
				"components/Basket.tsx": "'use client';\nimport type { Receipt } from './Receipt';\n" +
					"export function Basket(properties: { line: typeof Receipt }) {\n" +
					"    return <p>{String(properties.line)}</p>;\n}\n",
			},
			want: []string{"app/page.tsx", "components/Receipt.tsx"},
		},
		{
			name: "server actions a client file calls",
			files: map[string]string{
				"app/page.tsx":           pageImportingReceipt,
				"components/Receipt.tsx": receiptModule,
				"actions/save.ts": "'use server';\nimport { Receipt } from '../components/Receipt';\n" +
					"export async function save() {\n    return String(Receipt);\n}\n",
				"components/Basket.tsx": "'use client';\nimport { save } from '../actions/save';\n" +
					"export function Basket() {\n    return <button onClick={save}>save</button>;\n}\n",
			},
			want: []string{"app/page.tsx", "components/Receipt.tsx"},
		},
		{
			name: "a module nothing imports",
			files: map[string]string{
				"components/Receipt.tsx": receiptModule,
			},
			want: nil,
		},
		{
			name: "a module a Pages Router page imports",
			files: map[string]string{
				"pages/index.tsx":        pageImportingReceipt,
				"components/Receipt.tsx": receiptModule,
			},
			want: nil,
		},
		{
			name: "a module middleware imports",
			files: map[string]string{
				"src/middleware.ts":      "import { Receipt } from '../components/Receipt';\nexport const seen = Receipt;\n",
				"components/Receipt.tsx": receiptModule,
			},
			want: []string{"components/Receipt.tsx", "src/middleware.ts"},
		},
		{
			name: "a module proxy imports",
			files: map[string]string{
				"proxy.ts":               "import { Receipt } from './components/Receipt';\nexport const seen = Receipt;\n",
				"components/Receipt.tsx": receiptModule,
			},
			want: []string{"components/Receipt.tsx", "proxy.ts"},
		},
		{
			name: "a module a page and instrumentation-client both import",
			files: map[string]string{
				"app/page.tsx":           pageImportingReceipt,
				"components/Receipt.tsx": receiptModule,
				"src/instrumentation-client.ts": "import { Receipt } from '../components/Receipt';\n" +
					"export const seen = Receipt;\n",
			},
			want: []string{"app/page.tsx"},
		},
		{
			name: "a layout under src/app",
			files: map[string]string{
				"src/app/layout.tsx": "import { Receipt } from '../../components/Receipt';\n" +
					"export default function Layout() {\n    return <Receipt />;\n}\n",
				"components/Receipt.tsx": receiptModule,
			},
			want: []string{"components/Receipt.tsx", "src/app/layout.tsx"},
		},
		{
			name: "a file under app Next doesn't read by name",
			files: map[string]string{
				"app/Receipt.tsx": receiptModule,
			},
			want: nil,
		},
	}
	for _, row := range rows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			only, _ := serverComponentsProbe(test, serverComponentsFiles(row.files))
			if !slices.Equal(only, row.want) {
				test.Errorf("only the server holds %v, want %v", only, row.want)
			}
		})
	}
}

// TestServerComponentsOnlyFingerprintFollowsReach: the fingerprint is the set of modules only the server holds, so
// an import that brings one into a browser bundle moves it, and an edit that changes no reach holds it.
func TestServerComponentsOnlyFingerprintFollowsReach(test *testing.T) {
	test.Parallel()
	base := map[string]string{
		"app/page.tsx":           pageImportingReceipt,
		"components/Receipt.tsx": receiptModule,
		"components/Basket.tsx":  "'use client';\nexport function Basket() {\n    return <p>basket</p>;\n}\n",
	}
	with := func(name string, text string) map[string]string {
		files := maps.Clone(base)
		files[name] = text
		return serverComponentsFiles(files)
	}
	_, plain := serverComponentsProbe(test, serverComponentsFiles(base))

	_, moved := serverComponentsProbe(test, with("components/Basket.tsx",
		"'use client';\nimport { Receipt } from './Receipt';\nexport function Basket() {\n    return <Receipt />;\n}\n"))
	if moved == plain {
		test.Error("a client file importing a server-only module left the fingerprint unchanged")
	}

	held := map[string]map[string]string{
		"an edit to the page's body": with("app/page.tsx",
			pageImportingReceipt+"export const revalidate = 60;\n"),
		"an edit to a client file that imports nothing new": with("components/Basket.tsx",
			"'use client';\nexport function Basket() {\n    return <p>basket, edited</p>;\n}\n"),
	}
	for name, files := range held {
		if _, fingerprint := serverComponentsProbe(test, files); fingerprint != plain {
			test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't change", name)
		}
	}
}
