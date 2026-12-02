package strace_events_test

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/modules/strace_events"
)

// The differential holds this package against Adamic's parser (adamic_copy_test.go), line by line.
// Each line is read both ways into a reading: the call it finishes, if any, field by field, and what
// the consumer keys on in its arguments, walked argument by argument (a descriptor and its decoded
// path, then a quoted path, then the next argument), each path as that consumer keys it. Where the
// consumer's reading differs from this package's, the difference must be one of the known classes
// below, and it must be on the consumer's ledger (ledger_test.go) with its class and what it changes
// for the consumer. The corpus is testdata alone, so each class is held by a line of it on the ledger.

// A differenceClass is why a consumer reads a line otherwise than strace wrote it.
type differenceClass int

const (
	unclassified differenceClass = iota
	// quotedArguments is a call whose arguments a consumer ends inside a quoted string, at a `) = 1` in
	// a shell's command line, or reads past a quote that never closes.
	quotedArguments
	// escapedPath is a path strace escaped that a consumer keys as spelled, or decodes otherwise than
	// strace escaped it: \76 is `>`, and Go's strconv.Unquote refuses it.
	escapedPath
	// resumedSpace is whitespace after a `resumed>` marker that a consumer keeps in the call's arguments.
	resumedSpace
	// lineForm is a line a consumer's grammar refuses though strace prints it so: a `[pid N]` or no pid,
	// whitespace around the line, or a call whose name holds a capital, and the resumption of a call
	// whose unfinished half was such a line.
	lineForm
	// malformedText is a path holding what strace never writes, which this package marks Malformed:
	// a consumer that refuses the trace there reads it otherwise, and so does one that keys it.
	malformedText
)

var differenceClassNames = map[differenceClass]string{
	unclassified:    "unclassified",
	quotedArguments: "quotedArguments",
	escapedPath:     "escapedPath",
	resumedSpace:    "resumedSpace",
	lineForm:        "lineForm",
	malformedText:   "malformedText",
}

func (class differenceClass) String() string {
	return differenceClassNames[class]
}

// A direction is what a difference changes for the consumer that reads the line otherwise.
type direction int

const (
	// missedRead is a read the consumer never sees, so a product keyed without it is served stale.
	missedRead direction = iota + 1
	// misKeyedPath is a path the consumer keys as a name no file on disk has, or as another file.
	misKeyedPath
	// harmless changes no key: the consumer refuses the trace, or reads the same paths either way.
	harmless
)

// A consumer is a consumer's parser, run one line at a time beside this package's.
type consumer struct {
	name string
	// read is the consumer's reading of a line, the arguments of the call it finished, and whether it
	// finished one.
	read func(text string) (string, string, bool)
	// module is this package's reading of a line as the consumer would be handed it.
	module func(line strace_events.Line, call strace_events.Call, isCall bool) string
	// spelled is this package's reading with every escaped path decoded as the consumer decodes it: a
	// difference that vanishes there is the consumer's escapes alone.
	spelled func(line strace_events.Line, call strace_events.Call, isCall bool) string
}

// A difference is one line a consumer reads otherwise than this package.
type difference struct {
	line, oracle, module string
	class                differenceClass
}

// unescaped is a path as this package hands it to be keyed, or "malformed" where it marks the text
// as holding what strace never writes, which the consumer then keys or refuses.
func unescaped(text strace_events.Text) string {
	if text.Malformed {
		return "malformed"
	}
	return text.Unescaped
}

// moduleWalk is a call's arguments as this package's helpers read them, each decoded descriptor path
// and each quoted path through decoded. A descriptor that ends the arguments reads only when it names
// a path, as Adamic's descriptorPath reads one.
func moduleWalk(arguments string, decoded func(strace_events.Text) string) string {
	pieces := []string{}
	rest := arguments
	for step := 0; step < 4 && rest != ""; step++ {
		after, isDescriptor := rest, false
		if descriptor, descriptorRest, found := strace_events.DescriptorArgument(rest); found &&
			rest != descriptor.Name {
			pieces = append(
				pieces,
				fmt.Sprintf("descriptor %s %q", descriptor.Name, decoded(descriptor.Path)),
			)
			after, isDescriptor = descriptorRest, true
		}
		if text, quotedRest, isQuoted := strace_events.QuotedArgument(after); isQuoted {
			pieces = append(pieces, fmt.Sprintf("path %q", decoded(text)))
			rest = strace_events.NextArgument(quotedRest)
			continue
		}
		if !isDescriptor {
			break
		}
		rest = after
	}
	return "[" + strings.Join(pieces, "; ") + "]"
}

// newAdamicOracle is Adamic's grammar, keying every path through its unescape, as settle.go does.
func newAdamicOracle() consumer {
	parser := &adamicParser{}
	return consumer{
		name: "adamic",
		read: func(text string) (string, string, bool) {
			parts, isCall, status, isExit := parser.line(text)
			if isExit {
				return fmt.Sprintf("exit %q", status), "", false
			}
			if !isCall {
				return "no call", "", false
			}
			return fmt.Sprintf(
				"%s pid %q result %s opened %q errno %q arguments %q %s",
				parts.call, parts.pid, parts.value, adamicUnescape(parts.opened), parts.errno,
				parts.arguments, adamicWalk(parts.arguments),
			), parts.arguments, true
		},
		module: func(line strace_events.Line, call strace_events.Call, isCall bool) string {
			return moduleReadingForAdamic(line, call, isCall, unescaped)
		},
		spelled: func(line strace_events.Line, call strace_events.Call, isCall bool) string {
			return moduleReadingForAdamic(line, call, isCall, adamicSpelling)
		},
	}
}

// adamicSpelling is a path as Adamic keys it: through strconv.Unquote, or as spelled where that
// refuses it.
func adamicSpelling(text strace_events.Text) string {
	return adamicUnescape(text.Raw)
}

// moduleReadingForAdamic is this package's reading of a line in Adamic's terms, every path through
// decoded.
func moduleReadingForAdamic(
	line strace_events.Line,
	call strace_events.Call,
	isCall bool,
	decoded func(strace_events.Text) string,
) string {
	if line.Kind == strace_events.ExitLine {
		return fmt.Sprintf("exit %q", line.Exit.Status)
	}
	if !isCall {
		return "no call"
	}
	return fmt.Sprintf(
		"%s pid %q result %s opened %q errno %q arguments %q %s",
		call.Name, call.Pid, call.Result.Raw, decoded(call.Result.Opened), call.Result.Errno,
		call.Arguments, moduleWalk(call.Arguments, decoded),
	)
}

// adamicWalk is a call's arguments as Adamic's helpers read them: directoryArgument, or
// descriptorPath for a descriptor that ends them, then quotedArgument, then secondTarget's trim.
func adamicWalk(arguments string) string {
	pieces := []string{}
	rest := arguments
	for step := 0; step < 4 && rest != ""; step++ {
		after, isDescriptor := rest, false
		if match := adamicDirectory.FindStringSubmatch(rest); match != nil {
			pieces = append(pieces, fmt.Sprintf("descriptor %s %q", match[1], adamicUnescape(match[2])))
			after, isDescriptor = rest[len(match[0]):], true
		} else if match := adamicDescriptor.FindStringSubmatch(rest); match != nil && len(match[0]) == len(rest) {
			name := rest[:strings.IndexByte(rest, '<')]
			pieces = append(pieces, fmt.Sprintf("descriptor %s %q", name, adamicUnescape(match[1])))
			after, isDescriptor = "", true
		}
		if match := adamicQuoted.FindStringSubmatch(after); match != nil {
			pieces = append(pieces, fmt.Sprintf("path %q", adamicUnescape(match[1])))
			rest = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(after[len(match[0]):]), ","))
			continue
		}
		if !isDescriptor {
			break
		}
		rest = after
	}
	return "[" + strings.Join(pieces, "; ") + "]"
}

// compareTrace reads a trace's lines through this package and each consumer's parser in step, and
// reports every line a consumer reads otherwise, classified, to found.
func compareTrace(
	trace io.Reader,
	consumers []consumer,
	found func(consumer consumer, difference difference),
) error {
	scanner := bufio.NewScanner(trace)
	// strace's lines run as long as an execve's argv, so the buffer holds a line of up to 64 MiB.
	scanner.Buffer(make([]byte, 1<<20), 1<<26)
	joiner := &strace_events.Joiner{}
	for scanner.Scan() {
		text := scanner.Text()
		line := strace_events.ParseLine(text)
		call, isCall := joiner.Join(line)
		for _, consumer := range consumers {
			consumerReading, consumerArguments, consumerIsCall := consumer.read(text)
			moduleReading := consumer.module(line, call, isCall)
			if consumerReading == moduleReading {
				continue
			}
			class := classify(text, line, call, isCall, consumerArguments, consumerIsCall)
			if class == unclassified && strings.Contains(moduleReading, `"malformed"`) {
				class = malformedText
			}
			if class == unclassified && consumer.spelled(line, call, isCall) == consumerReading {
				class = escapedPath
			}
			found(consumer, difference{line: text, oracle: consumerReading, module: moduleReading, class: class})
		}
	}
	return scanner.Err()
}

// classify is why a consumer's reading of a line differs from this package's, or unclassified.
func classify(
	text string,
	line strace_events.Line,
	call strace_events.Call,
	isCall bool,
	oracleArguments string,
	oracleIsCall bool,
) differenceClass {
	switch {
	case isCall && oracleIsCall && call.Arguments != oracleArguments:
		if line.Kind == strace_events.ResumedLine && strings.TrimRight(oracleArguments, " \t") == call.Arguments {
			return resumedSpace
		}
		if strings.HasPrefix(call.Arguments, oracleArguments) && insideQuote(call.Arguments, len(oracleArguments)) {
			return quotedArguments
		}
		return unclassified
	case (isCall != oracleIsCall || line.Kind == strace_events.ExitLine) && strangeForm(text, line):
		return lineForm
	case isCall && !oracleIsCall && line.Kind == strace_events.ResumedLine:
		// The consumer refused the call's unfinished half, so its resumption joins nothing: the earlier
		// line's form is why, `[pid 23] openat(... <unfinished ...>` resumed as `23 <... openat resumed>`.
		return lineForm
	case !isCall && oracleIsCall && insideQuote(oracleArguments, len(oracleArguments)):
		return quotedArguments
	}
	return unclassified
}

// strangeForm is a line strace prints that a consumer's grammar may refuse: a pid that isn't bare
// digits, whitespace around the line, or a call whose name holds a capital.
func strangeForm(text string, line strace_events.Line) bool {
	bare := line.Pid != "" && strings.HasPrefix(text, line.Pid)
	return !bare || text != strings.TrimSpace(text) || strings.ToLower(line.Name) != line.Name
}

// insideQuote is whether text's first length bytes leave a quoted string open.
func insideQuote(text string, length int) bool {
	quoted := false
	for index := 0; index < length; index++ {
		switch {
		case quoted && text[index] == '\\':
			index++
		case text[index] == '"':
			quoted = !quoted
		}
	}
	return quoted
}

// inRepositoryCorpus is every trace in testdata, then the long lines longLines makes, by name. Each
// file is one trace:
//   - adamic-fixtures.txt is every strace line in adamic's internal/buildcache tests at a23ba096388c,
//     its straceLines first. A fixture line a test prefixes with its pid where it uses it is given
//     one, 12, and its format verbs are filled.
//   - edge-cases.txt is written by hand: every pid form, splits across pids, escapes, descriptors,
//     results of each kind, cut strings and garbage.
//   - public-traces.txt is written by hand in strace 6.8's format, as `strace -f -y -o` writes it for
//     a `go build` in /home/user/project: decoded descriptors, calls split around another process's
//     and joined, a signal, an exit, and a trace cut short right after a resumption's marker, whose
//     call never finishes.
//
// None is a trace taken from a machine, so none names a home directory but the stand-in /home/user. Two
// more are made here, by name: adamic's synthetic trace (adamicSyntheticTrace) and the long lines
// (longLines), since each is a pattern rather than a record.
func inRepositoryCorpus(test testing.TB) map[string]string {
	test.Helper()
	corpus := map[string]string{}
	entries, readError := os.ReadDir("testdata")
	if readError != nil {
		test.Fatal(readError)
	}
	for _, entry := range entries {
		content, fileError := os.ReadFile(filepath.Join("testdata", entry.Name()))
		if fileError != nil {
			test.Fatal(fileError)
		}
		corpus[entry.Name()] = string(content)
	}
	corpus["adamic synthetic"] = adamicSyntheticTrace()
	corpus["long lines"] = longLines()
	return corpus
}

// adamicSyntheticTrace is adamic's syntheticTrace, 200 lines of its mix, made as it makes them: line
// index of 200 is a kind by index%10, in package index%97 and file index%13, with each process cloned
// numbered from 1001. Three opens, two stats that miss, one that hits, a directory read, an open split
// around a thread's clone, a readlink of the binary, and a vfork clone whose child execs and exits.
// It was a testdata file, 38,263 bytes, until this wrote the same bytes, checked byte for byte when
// the file was removed (#1mcvp3r).
func adamicSyntheticTrace() string {
	// Not a machine path: the stand-in home the trace is written under, never read from disk.
	const root = "/home/user/levers/adamic"
	var trace strings.Builder
	child := 1001
	for index := range 200 {
		directory := fmt.Sprintf("%s/internal/package%d", root, index%97)
		file := fmt.Sprintf("%s/file%d.go", directory, index%13)
		switch index % 10 {
		case 0, 1, 2:
			fmt.Fprintf(&trace, "1000 openat(AT_FDCWD<%s>, %q, O_RDONLY|O_CLOEXEC) = 3<%s>\n", root, file, file)
		case 3, 4:
			fmt.Fprintf(&trace, "1000 newfstatat(AT_FDCWD<%s>, %q, 0xc0001a2b38, 0) = -1 ENOENT "+
				"(No such file or directory)\n", root, file+".missing")
		case 5:
			fmt.Fprintf(&trace, "1000 newfstatat(AT_FDCWD<%s>, %q, {st_mode=S_IFREG|0644, st_size=1234, ...}, "+
				"0) = 0\n", root, file)
		case 6:
			fmt.Fprintf(&trace, "1000 getdents64(3<%s>, 0xc000400000 /* 24 entries */, 8192) = 784\n", directory)
		case 7:
			fmt.Fprintf(&trace, "1000 openat(AT_FDCWD<%s>, %q, O_RDONLY|O_CLOEXEC <unfinished ...>\n", root, file)
			fmt.Fprintf(&trace, "1000 clone(child_stack=0xc000200000, flags=CLONE_VM|CLONE_FS|CLONE_FILES|"+
				"CLONE_SIGHAND|CLONE_THREAD|CLONE_SYSVSEM|CLONE_SETTLS, tls=0xc000100090) = %d\n", child)
			child++
			fmt.Fprintf(&trace, "1000 <... openat resumed>) = 4<%s>\n", file)
		case 8:
			fmt.Fprintf(&trace, "1000 readlinkat(AT_FDCWD<%s>, \"/proc/self/exe\", "+
				"\"/usr/lib/go/pkg/tool/linux_amd64/compile\", 128) = 40\n", root)
		default:
			fmt.Fprintf(&trace, "1000 clone3({flags=CLONE_VM|CLONE_VFORK|CLONE_CLEAR_SIGHAND, "+
				"exit_signal=SIGCHLD, stack=0x7f, stack_size=0x9000}, 88) = %d\n", child)
			fmt.Fprintf(&trace, "%d execve(\"/usr/lib/go/pkg/tool/linux_amd64/compile\", [\"compile\", \"-o\"], "+
				"0x7ffd /* 40 vars */) = 0\n", child)
			fmt.Fprintf(&trace, "%d +++ exited with 0 +++\n", child)
			child++
		}
	}
	return trace.String()
}

// longLines is a trace of lines far longer than a terminal's: a path of 100,000 bytes, opened and
// decoded, and an execve whose argv holds 20,000 arguments, split around another process's call.
func longLines() string {
	path := "/w/" + strings.Repeat("directory/", 10_000) + "file.txt"
	arguments := make([]string, 20_000)
	for index := range arguments {
		arguments[index] = fmt.Sprintf(`"argument-%d"`, index)
	}
	return strings.Join([]string{
		fmt.Sprintf(`50 openat(AT_FDCWD</w>, %q, O_RDONLY|O_CLOEXEC) = 3<%s>`, path, path),
		fmt.Sprintf(
			`50 execve("/usr/bin/tool", [%s], 0x7ffd /* 30 vars */ <unfinished ...>`,
			strings.Join(arguments, ", "),
		),
		`51 newfstatat(AT_FDCWD</w>, "beside.txt", 0x7ffd, 0) = -1 ENOENT (No such file or directory)`,
		`50 <... execve resumed>) = 0`,
	}, "\n") + "\n"
}

// ledgerKey is what identifies a ledger row: its line and both readings of it.
func ledgerKey(line, oracle, module string) string {
	return line + "\x00" + oracle + "\x00" + module
}

// rowSource is a difference as a ledger row's Go source, for a reviewer to judge and paste.
func rowSource(difference difference) string {
	return fmt.Sprintf(
		"{\n\tline:   %s,\n\toracle: %s,\n\tmodule: %s,\n\tclass:  %s,\n\tdirection: ?,\n},",
		goString(difference.line), goString(difference.oracle), goString(difference.module), difference.class,
	)
}

// goString is text as a Go literal, raw where it can be.
func goString(text string) string {
	if !strings.Contains(text, "`") && strconv.CanBackquote(text) {
		return "`" + text + "`"
	}
	return strconv.Quote(text)
}

// Every line of the in-repo corpus reads as each consumer reads it, except the lines on that
// consumer's ledger, each of which still differs, as the ledger says, for the reason it names. A
// difference no ledger row holds fails, printed as a row to judge; so does a row the corpus no longer
// produces, since a ledger that outlives its differences would hide the next one, and a row no class
// explains, since a difference is only known once its class says why. Each known class has a row on
// each consumer's ledger, so a slice of testdata holds every class, and a class whose last row goes
// fails here rather than standing unchecked.
func TestEveryDifferenceFromEachConsumerIsOnItsLedger(test *testing.T) {
	test.Parallel()
	corpus := inRepositoryCorpus(test)
	ledgers := map[string]map[string]ledgerRow{
		"adamic": keyedRows(test, adamicLedger),
	}
	seen := map[string]map[string]bool{"adamic": {}}
	// held is each class a line still differs as, on a row classed so: a row whose line now classifies
	// otherwise holds its class no longer.
	held := map[string]map[differenceClass]bool{"adamic": {}}
	counts := map[string]map[differenceClass]int{"adamic": {}}
	names := make([]string, 0, len(corpus))
	for name := range corpus {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		compareError := compareTrace(
			strings.NewReader(corpus[name]),
			[]consumer{newAdamicOracle()},
			func(consumer consumer, difference difference) {
				counts[consumer.name][difference.class]++
				key := ledgerKey(difference.line, difference.oracle, difference.module)
				row, onLedger := ledgers[consumer.name][key]
				if !onLedger {
					test.Errorf(
						"%s: %s reads a line otherwise, on no ledger row:\n%s",
						name, consumer.name, rowSource(difference),
					)
					return
				}
				seen[consumer.name][key] = true
				if row.class != difference.class {
					test.Errorf(
						"%s: %s ledger row %q is classed %s, and the line classifies as %s",
						name, consumer.name, row.line, row.class, difference.class,
					)
					return
				}
				held[consumer.name][row.class] = true
			},
		)
		if compareError != nil {
			test.Fatalf("%s: %v", name, compareError)
		}
	}
	for consumerName, ledger := range ledgers {
		for key, row := range ledger {
			if !seen[consumerName][key] {
				test.Errorf(
					"%s ledger row %q, classed %s, no longer differs: remove it",
					consumerName, row.line, row.class,
				)
			}
			if row.direction == 0 {
				test.Errorf("%s ledger row %q names no direction", consumerName, row.line)
			}
			if row.class == unclassified {
				test.Errorf("%s ledger row %q is a difference no class explains", consumerName, row.line)
			}
		}
		for class := quotedArguments; class <= malformedText; class++ {
			if !held[consumerName][class] {
				test.Errorf(
					"%s: no ledger row holds a line of testdata that differs as %s, so nothing pins that class: "+
						"add a slice that does",
					consumerName, class,
				)
			}
		}
		test.Logf("%s: %s", consumerName, classCounts(counts[consumerName]))
	}
}

// keyedRows is a ledger by its rows' keys, refusing a row twice.
func keyedRows(test *testing.T, ledger []ledgerRow) map[string]ledgerRow {
	test.Helper()
	keyed := map[string]ledgerRow{}
	for _, row := range ledger {
		key := ledgerKey(row.line, row.oracle, row.module)
		if _, twice := keyed[key]; twice {
			test.Errorf("ledger row %q is on its ledger twice", row.line)
		}
		keyed[key] = row
	}
	return keyed
}

// classCounts is each class's count, in the classes' order.
func classCounts(counts map[differenceClass]int) string {
	pieces := []string{}
	for class := unclassified; class <= malformedText; class++ {
		if counts[class] > 0 {
			pieces = append(pieces, fmt.Sprintf("%s %d", class, counts[class]))
		}
	}
	if len(pieces) == 0 {
		return "no differences"
	}
	return strings.Join(pieces, ", ")
}
