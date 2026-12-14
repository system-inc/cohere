package nexus

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/settings/workerd"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// workerdNodeGlobalIds are the names the rule refuses on workerd, each by the message that says what to use instead.
// The first five workerd defines for a worker with Node's globals (nodejs_compat in its v2 mode); the rest it never
// defines, since wrangler bundles an ES module, which has no CommonJS scope.
var workerdNodeGlobalIds = map[string]string{
	"Buffer":         "buffer",
	"process":        "process",
	"global":         "global",
	"setImmediate":   "immediate",
	"clearImmediate": "immediate",
	"__dirname":      "moduleScope",
	"__filename":     "moduleScope",
	"require":        "commonJs",
	"module":         "commonJs",
	"exports":        "commonJs",
}

// workerdNodeGlobalNames are workerdNodeGlobalIds' names in a fixed order.
var workerdNodeGlobalNames = func() []string {
	names := make([]string, 0, len(workerdNodeGlobalIds))
	for name := range workerdNodeGlobalIds {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}()

// workerdCompatibleGlobals are the names workerd defines for a worker with Node's globals.
var workerdCompatibleGlobals = map[string]bool{
	"Buffer":         true,
	"process":        true,
	"global":         true,
	"setImmediate":   true,
	"clearImmediate": true,
}

// correctnessNoNodeGlobalOnWorkerdTexts are the rule's messages by id, whose wording lives in
// `policy/messages/correctness-no-node-global-on-workerd.json`.
var correctnessNoNodeGlobalOnWorkerdTexts = func() map[string]policy.MessageHandle {
	texts := map[string]policy.MessageHandle{}
	for _, id := range []string{"buffer", "process", "global", "immediate", "moduleScope", "commonJs"} {
		texts[id] = policy.MessageOf("nexus/correctness-no-node-global-on-workerd", id)
	}
	return texts
}()

// WorkersOptions is never written in a config: its decoder refuses any option. It carries what the run found of the
// project's Cloudflare Workers, the one place a rule learns them.
type WorkersOptions struct {
	// ProjectRoot is the project's absolute root, slash separated, which a message names a worker's files from.
	ProjectRoot string `json:"-"`

	// Workers are the entries the project's wrangler configs run on workerd (rule.OptionsBase.Workers).
	Workers []workerd.Worker `json:"-"`
}

// decodeWorkersOptions takes the project's workers and root from the run, for a bare severity, and refuses any
// option element, as the config layer refuses one for a rule with no decoder. A run that found no workers decodes to
// none, and the rule then judges nothing.
func decodeWorkersOptions(raw []byte, base rule.OptionsBase) (WorkersOptions, error) {
	if len(raw) > 0 {
		return WorkersOptions{}, fmt.Errorf(
			"the rule takes no options, and the config gives it %s, which it would never read. "+
				"Which files run on workerd is read from each worker's wrangler config, so remove the options "+
				"or write the bare severity",
			raw,
		)
	}
	return WorkersOptions{
		ProjectRoot: strings.TrimSuffix(strings.ReplaceAll(base.ProjectRoot, `\`, "/"), "/"),
		Workers:     base.Workers,
	}, nil
}

// CorrectnessNoNodeGlobalOnWorkerd reports a Node global read in a file that runs on workerd, where it is undefined.
// Which files run there is read from each Cloudflare Worker's wrangler config: its `main` and every file that entry
// loads, whatever folder it sits in (workerdMembership). A test, a script or a container's entry is in no worker's
// closure, so it is Node's and never judged.
//
//	invalid: const region = process.env.REGION;        (in a file a worker's main loads)
//	invalid: const here = __dirname;                    (even under nodejs_compat)
//	valid:   const process = readSettings(); process.region
//	valid:   const region = environment.REGION;         (the worker's env binding)
//
// # Which names
//
// `Buffer`, `process`, `global`, `setImmediate` and `clearImmediate` are refused unless workerd defines Node's globals
// for the file: every worker that reaches it has nodejs_compat in its v2 mode, by its compatibility flags and date
// (workerd.Worker.NodeGlobals). `__dirname`, `__filename`, `require`, `module` and `exports` are refused always:
// wrangler bundles an ES module, which has no CommonJS scope, and no compatibility flag defines them.
//
// A reference is reported only when the checker resolves it to the global, never to a binding of the same name the
// program declares (a local, a parameter, an import), and only where it is read as a value: a type annotation emits
// nothing. A `typeof process` probe is reported too, since nexus is the one place the house probes for a runtime, and
// nexus's own files are never judged (source_name.IsNexusFile).
//
// # One finding per token
//
// In a program with nexus's byte encodings, nexus/consistency-no-node-buffer reports every `Buffer` already, so this
// rule leaves `Buffer` to it and says so in --coverage (SkipCovered). A project with no nexus has no other rule for
// it, and the finding is this rule's.
//
// # Which programs
//
// Only a program the run found workers in. A project with no wrangler config gets no listener on any file. The
// closure is the program's, and the rule's program fingerprint holds what its verdict reads of it: each worker's
// entry, config and mode, the byte encodings' files, and of the closure, only the files whose text names one of the
// globals, each with its mode and the worker a finding would name. A file whose text names none can hold no finding
// wherever it sits, so a file added to a worker's reach moves the fingerprint only when it names one.
//
// # No fix
//
// What replaces a Node global is a choice of the author's: the worker's env for `process.env`, bytes for `Buffer`,
// an import for `require`, or nodejs_compat in the worker's config.
var CorrectnessNoNodeGlobalOnWorkerd = rule.Rule[WorkersOptions]{
	Name: "nexus/correctness-no-node-global-on-workerd",

	// A reference is the global when the checker resolves it to no declaration the program makes.
	NeedsTypeChecker: true,

	// Whether the file runs on workerd is where the entries' imports resolve, other files' and this one's own when it
	// is an entry; the fingerprint names files from the run's directory; and whether nexus's byte encodings are there
	// is a compiler option and a file the program holds.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: correctnessNoNodeGlobalOnWorkerdFingerprint,

	// A program with no workers, nexus's own source, and a file that names none of the globals are declined.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[WorkersOptions]) rule.Listeners {
		settings, configured := options.Read()
		if !configured || len(settings.Workers) == 0 || ruleContext.TypeChecker == nil ||
			ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		if source_name.IsNexusFile(ruleContext.SourceFile.FileName().AsString()) {
			return nil
		}
		// Every reference names its global in the file's text, so a file naming none has none, and most files are
		// declined before the program is read.
		named := workerdNamedGlobals(ruleContext.SourceFile.Text())
		if len(named) == 0 {
			return nil
		}
		member, runsOnWorkerd := workerdMembership(ruleContext.Program, settings.Workers, ruleContext.SourceFile)
		if !runsOnWorkerd {
			return nil
		}
		refused := map[string]bool{}
		for _, name := range named {
			if !member.nodeGlobals || !workerdCompatibleGlobals[name] {
				refused[name] = true
			}
		}
		if len(refused) == 0 {
			return nil
		}
		bufferCovered := refused["Buffer"] && mapped_module.ProgramHas(ruleContext.Program, byteEncodingModule)
		coverNoted := false
		values := map[string]string{
			"entry":         workerdRelative(settings.ProjectRoot, member.worker.Entry),
			"configuration": workerdRelative(settings.ProjectRoot, member.worker.Configuration),
		}
		return rule.Listeners{
			ast.KindIdentifier: func(node *ast.Node) {
				if !refused[node.Text()] || !reference.IsValueReference(node) ||
					rule.IsDeclaredInASourceFile(reference.ReadSymbol(ruleContext.TypeChecker, node)) {
					return
				}
				if node.Text() == "Buffer" && bufferCovered {
					if !coverNoted {
						coverNoted = true
						ruleContext.SkipCovered(
							rule.CoverNodeBuffer,
							"Buffer in a program with nexus's byte encodings",
						)
					}
					return
				}
				id := workerdNodeGlobalIds[node.Text()]
				values["name"] = node.Text()
				ruleContext.ReportNode(node, rule.Message{
					Id:          id,
					Description: correctnessNoNodeGlobalOnWorkerdTexts[id].Render(values),
				})
			},
		}
	},
}

// workerdNamedGlobals are the globals the rule refuses that text names as a whole word, in the order
// workerdNodeGlobalNames lists them: a name with an identifier character on either side is another name.
func workerdNamedGlobals(text string) []string {
	var named []string
	for _, name := range workerdNodeGlobalNames {
		for offset := 0; ; {
			index := strings.Index(text[offset:], name)
			if index < 0 {
				break
			}
			start, end := offset+index, offset+index+len(name)
			if (start == 0 || !isIdentifierByte(text[start-1])) && (end == len(text) || !isIdentifierByte(text[end])) {
				named = append(named, name)
				break
			}
			offset = end
		}
	}
	return named
}

// isIdentifierByte says whether a byte can continue an identifier: a letter, a digit, `_`, `$`, or any byte of a
// character past ASCII, which a name may hold.
func isIdentifierByte(character byte) bool {
	return character == '_' || character == '$' || character >= 0x80 ||
		character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
		character >= '0' && character <= '9'
}

// workerdRelative is path from root, or path itself when it lies outside root.
func workerdRelative(root string, path string) string {
	if relative, inside := strings.CutPrefix(path, root+"/"); inside && root != "" {
		return relative
	}
	return path
}

// correctnessNoNodeGlobalOnWorkerdFingerprint is the rule's program fingerprint: the byte encodings' files, each
// worker's entry, config and mode, and each file of the closure whose text names one of the globals, with its mode
// and the worker a finding would name.
func correctnessNoNodeGlobalOnWorkerdFingerprint(
	program rule.Program,
	options rule.Given[WorkersOptions],
) [sha256.Size]byte {
	encodings := mapped_module.FilesFingerprint(program, []string{byteEncodingModule})
	hash := sha256.New()
	hash.Write(encodings[:])
	settings, configured := options.Read()
	if !configured || len(settings.Workers) == 0 {
		var combined [sha256.Size]byte
		copy(combined[:], hash.Sum(nil))
		return combined
	}
	workerFact := func(worker workerd.Worker) string {
		return fmt.Sprintf("%s\x00%s\x00%t", rule.FingerprintPath(program, worker.Entry),
			rule.FingerprintPath(program, worker.Configuration), worker.NodeGlobals)
	}
	for _, worker := range settings.Workers {
		hash.Write([]byte("worker\x00" + workerFact(worker) + "\x00"))
	}
	workerdClosureCache.Lock()
	closure := workerdClosureFor(program, settings.Workers)
	var members []string
	for _, member := range closure.members {
		if len(workerdNamedGlobals(member.file.Text())) == 0 {
			continue
		}
		members = append(members, fmt.Sprintf("%s\x00%t\x00%s",
			rule.FingerprintPath(program, member.file.FileName().AsString()), member.nodeGlobals,
			workerFact(member.worker)))
	}
	workerdClosureCache.Unlock()
	slices.Sort(members)
	for _, member := range members {
		hash.Write([]byte("member\x00" + member + "\x00"))
	}
	var combined [sha256.Size]byte
	copy(combined[:], hash.Sum(nil))
	return combined
}
