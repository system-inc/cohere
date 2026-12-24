package nexus

// unimportedNexusSubject is the file a fixture of unimportedNexus judges.
const unimportedNexusSubject = "source/Case.ts"

// unimportedNexusTsconfig is a project that maps nexus and lists its own source alone, so nexus's files are in the
// program only when the source imports them.
const unimportedNexusTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022", "DOM"],
		"module": "ESNext",
		"moduleResolution": "bundler",
		"moduleDetection": "force",
		"types": [],
		"noEmit": true,
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["source/**/*.ts"]
}`

// unimportedNexus is a fixture whose project has nexus on disk with modules, by their paths under its source folder,
// and imports none of them, judging source. A message names what the project can import, whether or not it does yet.
func unimportedNexus(source string, modules ...string) map[string]string {
	files := map[string]string{"tsconfig.json": unimportedNexusTsconfig, unimportedNexusSubject: source}
	for _, module := range modules {
		files["libraries/nexus/source/"+module+".ts"] = "export {};\n"
	}
	return files
}
