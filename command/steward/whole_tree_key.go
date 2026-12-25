package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/git_tree"
	"github.com/system-inc/cohere/internal/go_language/load/build"
	"github.com/system-inc/cohere/internal/testing/test_log"
	"github.com/system-inc/steward-go/source/gotest"
)

// wholeTreeProofVersion is the version of the rule a run is kept under: what wholeTreeReadsOutside refuses, which lines
// reach it, and which ends keep a pass (wholeTreeStage.proveDueReader). It goes up with any change that would refuse or
// not keep a run the rule before it kept.
const wholeTreeProofVersion = 2

// wholeTreeKey is a keyed reader's key at listing, the `HEAD` of the tree copied at root, and the inputs it reads as,
// for the integrate job's replay store (#zwaj870), or why it has none. Every part holds what an input is, never where
// it lies on this machine (#zbaxvhs, whole_tree_places.go), so the same tree copied and the same tools installed at
// other paths, a Mac's proof and Shackler's job, name one key, and a root whose own path a walk could read otherwise
// names none (wholeTreeRootShape). What the machine is beyond its tools is keyed by its operating system's build, host;
// the job's sandbox, the account and the file system's case are not, on purpose: the read proof holds every read a
// reader makes to what its key vouches for, all of it under the tree, the temporary root and the tools' own roots,
// which no sandbox we run denies, so a pass proven outside Shackler's sandbox read nothing there it would be
// refused. What it doesn't hold is a write: a reader writing outside its temporary root could pass on a Mac and be
// refused in the sandbox, and no whole tree reader writes outside it. Each part is one input:
//
//   - reader: its directory, so two readers never share a key.
//   - binary: the sha256 of the test binary that will run, built by go test -c under the run's own go, flags and
//     environment (wholeTreeBinaries), which holds every input of its build: each Go file and embedded file it links,
//     each module version go.work picks, the submodules' pins among them, the toolchain and its flags.
//   - run: how the binary is run, runner, its flags and its wrapper, so a change to either reruns it.
//   - root shape: whether the tree's root, as its test reads it, is reached through a link (wholeTreeRootShape).
//   - host os: the operating system's build the readers ran on (`sw_vers -buildVersion`), from host.
//   - proof: the version of the rule that decides which run is kept (wholeTreeProofVersion), so a stricter one replays
//     no pass an older rule kept.
//   - names: every path of the tree and its mode, so a file added, removed, renamed or made another kind moves it,
//     and an edit to one doesn't. This is what a walk's directory listings judge, read from git rather than from each
//     entry's size and time as go's test cache reads a listing. For a reader whose walks skip dot directories
//     (whole_tree_readers.Reader.SkipsDotDirectories) or directories by name
//     (whole_tree_readers.Reader.SkipsDirectories), every path but those below one, whose listings it never reads. For
//     a reader that declares the names its walks act on (whole_tree_readers.Reader.NamesJudged), only those paths, each
//     link and gitlink, and every directory holding one (gotest.NamesJudged.Keyed), so a folder of names it passes by
//     moves nothing; a name holding a character outside ASCII, which steward-go doesn't fold as a case-insensitive
//     volume does, is kept whatever they say. For a reader raced apart from the tree
//     (whole_tree_readers.Reader.RacedApart), only the paths it judges, none for one that judges none, since its proof
//     refuses it every other read of the tree.
//   - contents: the object of every path the reader judges by content, which its test reads as it runs, a judged
//     gitlink's commit among them, which holds all its submodule holds; and for a reader that starts go every path its
//     go child reads (goChildReadsOf) and every gitlink's commit, since its go child reads a submodule's modules
//     through go.work, each by construction. A Go file the reader judges by its header (JudgesGoHeaders), none under
//     a `testdata` segment, is held by the sha256 of its header span's keyed bytes (build.HeaderKeyed), read at root,
//     instead of its object: the span less the comments and spaces skipped after the last import, with the byte that
//     ends the span and the error of the header's parse, the one thing go/build takes from that run (#24pasb6). So an
//     edit past the span, or to a comment below the imports, leaves it, and the rule by its version
//     (build.HeaderSpanVersion) is in an input of its own.
//   - environment: each variable the reader declares, by the value its test will read, from value, which names the
//     wrapper's own by their roles, and each path in it from the tree's root or go's; a value naming a path anywhere
//     else gives the reader no key.
//   - verdict store: for a reader that keeps verdicts (whole_tree_readers.Reader.VerdictStore), that it does, and never
//     the store's directory or what it holds, which move how much its test judges afresh and never its answer
//     (#8036dsv).
//   - go: for a reader that starts go, the digest of that go's root (folderDigest), its `go env
//     -json` settings and its `GO` and `CGO_` variables, each with what the pool's load moves taken out and each path
//     in them path-free (wholeTreeGo.keyedSettings), from child.
//   - git: for a reader that starts git, that git's `git --version`, the sha256 of its bytes and of the script its
//     `PATH` finds it as, which carries the invocations it allows, with git's path written as a token
//     (wholeTreeGit.keyedScript), from git.
//   - cc: for a reader whose go child runs cc, that cc's name, the sha256 of its bytes and of its script with its paths
//     written as tokens, and on darwin the sha256 of the linker it runs and the SDK's version and build number
//     (wholeTreeCc), from cc. Its `CGO_`
//     settings are the go part's, with `GOGCCFLAGS` taken out there (poolMovedVariables), since go reports a build
//     directory of its own in it each run, and its rest follows `CC` and `GOARCH`, which this part and the settings
//     hold.
//   - repository: for a reader that reads the repository, the object format its config names, the one value
//     gitignore reads there (gitignore.ObjectFormat), and the sha256 of its info/exclude, which gitignore reads by
//     content (wholeTreeRepository), from repository. The index it reads the names part keys under the `HEAD`-match
//     a skip is decided under.
//
// A document or a script edited moves no part. A judges pattern that matches no path of the tree is an error, since a
// reader that judges nothing there either reads what its key can't see or names what it no longer reads, and so is an
// empty binary, which names no build. So is a JudgesGoHeaders pattern that matches no Go file it holds by its header,
// and a header it can't read.
func wholeTreeKey(
	root string,
	listing *treeListing,
	reader whole_tree_readers.Reader,
	value func(name string) string,
	binary string,
	runner string,
	child *wholeTreeGo,
	git *wholeTreeGit,
	cc *wholeTreeCc,
	repository *wholeTreeRepository,
	childReads func(entryPath string) bool,
	host string,
) (string, []string, error) {
	// A key with no binary vouches for no build, whatever its caller knows of why it has none.
	if strings.TrimSpace(binary) == "" {
		return "", nil, errors.New("it has no built binary to key on")
	}
	shape, refusal := wholeTreeRootShape(root)
	if refusal != "" {
		return "", nil, errors.New("its tree: " + refusal)
	}
	// The machine's own build, which every reader's answer may turn on and no other part names.
	if strings.TrimSpace(host) == "" {
		return "", nil, errors.New("the build of the readers said no operating system build")
	}
	// A reader that starts go is keyed on what its go child reads, which no test log shows; with no reading of the
	// tree's packages to say what that is, it gets no key.
	if reader.StartsGo != "" && childReads == nil {
		return "", nil, errors.New("it starts go, and what its go reads in the tree couldn't be read")
	}
	// A path below a directory the reader's walks never enter is no name any listing it reads shows, one its walks
	// pass by unread is no name they act on (gotest.NamesJudged.Keyed), and one a reader raced apart doesn't judge is
	// no name a read its proof allows could show (whole_tree_readers.Reader.NameUnkeyed).
	names, namesError := reader.JudgedNames().Key(listing.treeEntries(), reader.NameUnkeyed)
	if namesError != nil {
		return "", nil, namesError
	}
	contents := sha256.New()
	judged, headers, matched, headersMatched := 0, 0, map[string]bool{}, map[string]bool{}
	for _, entryPath := range slices.Sorted(maps.Keys(listing.objects)) {
		// The commit itself, which listing keeps under the empty path, is what every part already says of the tree.
		if entryPath == "" {
			continue
		}
		pattern, isJudged := reader.JudgedBy(entryPath)
		if isJudged {
			matched[pattern] = true
		}
		startsGoReads := reader.StartsGo != "" && (childReads(entryPath) ||
			listing.modes[entryPath] == git_tree.ModeGitlink)
		if !isJudged && !startsGoReads {
			continue
		}
		judged++
		headerPattern, isHeader := reader.GoHeaderJudgedBy(entryPath)
		// A link or a gitlink named like a Go file keeps its object: only a file's own bytes have a header to read.
		if !isHeader || (listing.modes[entryPath] != git_tree.ModeRegular &&
			listing.modes[entryPath] != git_tree.ModeExecutable) {
			fmt.Fprintf(contents, "%s %s\x00", listing.objects[entryPath], entryPath)
			continue
		}
		// The job reads a key only over a copied tree that is its `HEAD` alone (wholeTreeStage.plan), so the
		// bytes at root are the object's, and they are what the test and its go child read.
		source, readError := os.ReadFile(filepath.Join(root, filepath.FromSlash(entryPath)))
		if readError != nil {
			return "", nil, fmt.Errorf("reading the header of %s: %w", entryPath, readError)
		}
		header := sha256.Sum256(build.HeaderKeyed(source))
		fmt.Fprintf(contents, "header %s %s\x00", hex.EncodeToString(header[:]), entryPath)
		headersMatched[headerPattern] = true
		headers++
	}
	// Only the patterns written out are held to match: the build line kinds (JudgesBuildLineKinds) come from go/build's
	// own switch, and JudgesExtensions from the list its walk reads by, so a kind the tree holds no file of is no
	// mistyped pattern, and is judged once one lands.
	for _, pattern := range reader.Judges {
		if !matched[pattern] {
			return "", nil, fmt.Errorf("its judges pattern %q matches no path of the tree", pattern)
		}
	}
	for _, pattern := range reader.JudgesGoHeaders {
		// A pattern keying no header either names Go files the tree no longer holds or ones the key holds whole.
		if !headersMatched[pattern] {
			return "", nil, fmt.Errorf("its judgesGoHeaders pattern %q matches no Go file it keys by its header",
				pattern)
		}
	}
	runHash := sha256.Sum256([]byte(runner))
	inputs := []string{
		"reader " + reader.Directory,
		"binary " + binary,
		"run " + hex.EncodeToString(runHash[:]),
		"names " + names,
		"root shape " + shape,
		"host os " + host,
		fmt.Sprintf("proof version %d", wholeTreeProofVersion),
		fmt.Sprintf("contents %s, %d files", hex.EncodeToString(contents.Sum(nil)), judged),
	}
	if len(reader.JudgesGoHeaders) > 0 {
		// The integrate job runs main's steward over a merge's tree, so the span it cuts is main's rule. A merge
		// that moves the rule would be keyed by the rule it replaces, which only refusing a tree at another version
		// stops.
		copiedVersion, copiedVersionError := copiedHeaderSpanVersion(root)
		if copiedVersionError != nil {
			return "", nil, copiedVersionError
		}
		if copiedVersion != build.HeaderSpanVersion {
			return "", nil, fmt.Errorf(
				"the copied tree's HeaderSpanVersion is %d and this steward cuts spans by %d, "+
					"so its headers would be keyed by a rule the tree no longer holds",
				copiedVersion,
				build.HeaderSpanVersion,
			)
		}
		// A span cut under another rule would read as this one's without the rule's version in the key.
		inputs = append(inputs, fmt.Sprintf("go headers version %d, %d files", build.HeaderSpanVersion, headers))
	}
	// Go's root is named only beside the digest of what it holds, for a reader that starts go; any other reader's value
	// under it names a path no key can.
	places := wholeTreePlaces{tree: root}
	if child != nil && reader.StartsGo != "" {
		places.goRoot = child.root
	}
	for _, name := range reader.Environment {
		keyedValue, elsewhere := places.keyedVariable(name, value(name))
		if left := unnamedPathLeft(keyedValue); left != "" {
			elsewhere = append(elsewhere, left)
		}
		if len(elsewhere) > 0 {
			return "", nil, fmt.Errorf("its %s names %s, outside the tree and its go's root, which no key can name "+
				"without naming this machine", name, strings.Join(elsewhere, ", "))
		}
		inputs = append(inputs, "environment "+name+"="+keyedValue)
	}
	if reader.VerdictStore != "" {
		// That it keeps verdicts, never where or what the store holds, which moves no answer of its test's.
		inputs = append(inputs, "verdict store kept")
	}
	if reader.StartsGo != "" {
		// A reader that starts go with no go said for it would key a child nothing names.
		if child == nil {
			return "", nil, errors.New("it starts go, and the build of the readers said no go")
		}
		// What go is, never where it lies: everything beneath its root, which the job digests once.
		if child.toolchain == "" {
			return "", nil, errors.New("it starts go, and its go's toolchain wasn't digested")
		}
		settings, settingsError := child.keyedSettings(root)
		if settingsError != nil {
			return "", nil, settingsError
		}
		variables, variablesError := child.keyedVariables(root)
		if variablesError != nil {
			return "", nil, variablesError
		}
		inputs = append(inputs, "go toolchain "+child.toolchain, "go settings "+settings, "go variables "+variables)
		if reader.RacedApart {
			// Its go is the witness that holds it out of the tree, whose rule the template is; the tree's and go's
			// paths it is filled with are this job's and the go part's.
			inputs = append(inputs, "go held out of the tree "+textDigest(wholeTreeGoOutsideTemplate))
		}
	}
	if reader.StartsGit != "" {
		// A reader that starts git with no git said would run a git nothing names, from a `PATH` nothing set.
		if git == nil {
			return "", nil, errors.New("it starts git, and the build of the readers said no git")
		}
		// A git that may run nothing would be a script refusing every call, which no reader starts git to have.
		if len(reader.GitArguments) == 0 {
			return "", nil, errors.New("it starts git, and allows it no invocation")
		}
		script := git.keyedScript(reader.GitArguments)
		if reader.RacedApart {
			script = gitHeldOutOfTree(script, keyedTreeRole)
		}
		// Its version and digest say what git is; its path, which the script runs it by, only where it lies.
		inputs = append(inputs, "git version "+git.version, "git digest "+git.digest,
			"git script "+textDigest(script))
	}
	if reader.StartsCc != "" {
		// cc runs as go's child, under the `CGO_` settings the go part keys, so a reader that says it starts no go
		// would key a cc with no settings named.
		if reader.StartsGo == "" {
			return "", nil, errors.New("it says its go child runs cc, and it starts no go")
		}
		if cc == nil {
			return "", nil, errors.New("it runs cc, and the build of the readers said no cc")
		}
		// A CC go was handed as a whole path runs that file, which its digest says by what it is.
		name := cc.name
		if filepath.IsAbs(name) {
			name = keyedCcTool
		}
		inputs = append(inputs, "cc name "+name, "cc digest "+cc.digest, "cc script "+textDigest(cc.keyedScript),
			"cc linker "+cc.linker, "cc dsymutil "+cc.dsymutil, "cc strip "+cc.strip, "cc sdk version "+cc.sdkVersion,
			"cc sdk build "+cc.sdkBuild)
	}
	if reader.ReadsRepository != "" {
		// A reader that reads the repository with none read would key a config and an exclude nothing names.
		if repository == nil {
			return "", nil, errors.New("it reads the repository, and the copied tree's repository couldn't be read")
		}
		inputs = append(
			inputs,
			"repository object format "+repository.objectFormat,
			"repository exclude "+repository.exclude,
		)
	}
	// Every part names a path from a root or by its role, so a key whose text still holds one would stand for this
	// machine's path while claiming not to.
	for _, input := range inputs {
		if left := unnamedPathLeft(input); left != "" {
			return "", nil, fmt.Errorf("its key's input %q holds the path %s, which no key can name without naming "+
				"this machine", input, left)
		}
	}
	hash := sha256.Sum256([]byte(strings.Join(inputs, "\n")))
	return hex.EncodeToString(hash[:]), inputs, nil
}

// textDigest is the sha256 of text, in hex.
func textDigest(text string) string {
	hash := sha256.Sum256([]byte(text))
	return hex.EncodeToString(hash[:])
}

// wholeTreeReadsOutside is every read of reader's test log, at root, the copied tree listing reads, that its key can't
// vouch for, each said as it reads, empty when the key covers them all. The log is gotest.TestReads' lines for the
// package: `open`, `stat` and `chdir` of a path, absolute or relative to where the test then stands, which starts at
// the package's directory, and `getenv` of a name. Without this a key that misses a read is a green that can lie, so
// the integrate job refuses an entry with any and records no pass for it.
//
// A read is vouched for when it is:
//   - the getenv of a variable reader declares;
//   - the open or stat of a directory of the tree, the root's included, whose listing the names part keys, or for a
//     reader declaring NamesJudged keys as far as its walks act on it, which its own package's test shows, since no
//     log can (whole_tree_readers.Reader.NamesJudged);
//   - of a path the tree doesn't hold and the disk doesn't either, an absence the names part keys;
//   - of a path below a file the tree holds, regular or executable, which can't exist while the tree holds the file,
//     an absence the names part keys too;
//   - of a path reader judges by content, or a stat of one it states by name (StatedByName);
//   - inside a submodule whose gitlink reader judges, whose commit the contents part keys.
//
// For a reader whose walks skip dot directories none of these vouches for a read of a dot directory of the tree or of
// a path below one, which its key leaves out, and likewise for a directory a reader's walks skip by name. For a reader
// declaring NamesJudged neither absence is vouched for but of a path its key would hold were it to arrive
// (absenceKeyed), since its names part keys no other. For a reader raced apart from the tree
// (whole_tree_readers.Reader.RacedApart) the tree's root, a directory and an absence are each vouched for only where it
// judges any name that could arrive there (whole_tree_readers.Reader.ApartReadKeyed), for the same reason.
//
// Outside root, a read is vouched for only under the roots outside names (wholeTreeOutside): the test's own temporary
// root, for a reader that starts go, that go's root, its build cache and the module versions a judged go.sum pins,
// and for a reader that starts git or runs cc, the scripts its `PATH` finds them as; or by the names it allows, the
// null device, the reader's own keyed binary, a stat on the way to a root or a pinned module version, and go.work above
// its temporary root. Anything else outside root, a path the disk holds and the tree doesn't, a path inside a submodule
// it doesn't judge, or a file of the tree reader doesn't judge, is not.
func wholeTreeReadsOutside(
	root string,
	listing *treeListing,
	reader whole_tree_readers.Reader,
	outside wholeTreeOutside,
	log []string,
) []string {
	// A whole tree reader's log holds a line for every file its test touched, and each line's proof compares its path
	// to a dozen roots by their real paths, so each distinct path is resolved once for this log (pathResolutions),
	// which holds still while it is read. outside is this call's own copy, so the memo ends with it.
	if outside.resolutions == nil {
		outside.resolutions = newPathResolutions(resolvedPath)
	}
	start := filepath.Join(root, filepath.FromSlash(reader.Directory))
	working := start
	var refused []string
	for _, line := range log {
		// Each log of a package gotest.TestReads joins starts at its directory again, a log a process.
		if line == gotest.LogHeaderLine {
			working = start
			continue
		}
		// The end of a whole log is no read (wholeTreeLogEnded).
		if line == "" || line == test_log.EndLine {
			continue
		}
		kind, value, _ := strings.Cut(line, " ")
		switch kind {
		case "getenv":
			// Neither folder's path is an input: the store's is named by the key's own inputs (readerVerdictStore) and
			// the pending one by the binary's place, and what either holds moves how much is judged afresh, never the
			// answer.
			if reader.VerdictStore != "" && (value == verdictStoreVariable || value == verdictPendingVariable) {
				continue
			}
			if !slices.Contains(reader.Environment, value) {
				refused = append(refused, line+": a variable it doesn't declare")
			}
			continue
		case "chdir":
			working = absoluteFrom(working, value)
			continue
		case "open", "stat":
		default:
			refused = append(refused, line+": a read no key can name")
			continue
		}
		if why := treeReadUnvouched(root, listing, reader, outside, absoluteFrom(working, value),
			kind == "stat"); why != "" {
			refused = append(refused, line+": "+why)
		}
	}
	return refused
}

// absenceUnkeyed is why an absence a reader declaring NamesJudged read is refused: the path would arrive unkeyed.
const absenceUnkeyed = "an absence of a name its walks declare they pass by, so its key wouldn't move were it to arrive"

// heldApart is why a read of the tree by a reader raced apart from it is refused: its key holds no name or content that
// would move with what the read saw.
const heldApart = "a read of the tree, which its -race run is held apart from, so its key holds nothing of it"

// treeReadUnvouched is why reader's key can't vouch for an open of absolute, or a stat when stat is set, empty when it
// can (wholeTreeReadsOutside).
func treeReadUnvouched(
	root string,
	listing *treeListing,
	reader whole_tree_readers.Reader,
	outside wholeTreeOutside,
	absolute string,
	stat bool,
) string {
	// The repository's own files, inside the tree's root or a worktree's git directory outside it, are vouched or
	// refused as gitignore reads them, before any other allowance could excuse one.
	if why, isRepository := outside.repository.read(outside.resolutions, absolute, stat); isRepository {
		return why
	}
	relative, inTree := treeRelative(outside.resolutions, root, absolute)
	if !inTree {
		return outside.vouched(absolute, stat)
	}
	entryPath := filepath.ToSlash(relative)
	// A reader whose walks skip a directory by name has no path below it keyed, nor its listing, so its key vouches
	// for no read of it or below it, and a walk that comes to enter it is refused here (#sh1e777).
	if slices.ContainsFunc(reader.SkipsDirectories, func(directory string) bool {
		return strings.HasPrefix(entryPath, directory+"/") ||
			(entryPath == directory && listing.modes[entryPath] == git_tree.ModeTree)
	}) {
		return "in a directory its walks declare they skip by name, and so its key leaves out"
	}
	// A reader whose walks skip dot directories has no path below one keyed, nor the listing of one, so its key
	// vouches for no read of one or below it, and a walk that comes to enter one is refused here (#wk51swm).
	if reader.BelowSkipped(entryPath) || (reader.SkipsDotDirectories && entryPath != "." &&
		strings.HasPrefix(path.Base(entryPath), ".") && listing.modes[entryPath] == git_tree.ModeTree) {
		return "in a dot directory, which its walks declare they skip and so its key leaves out"
	}
	isDirectory := entryPath == "." || listing.holdsBelow(entryPath) || listing.modes[entryPath] == git_tree.ModeTree
	if reader.RacedApart && !reader.ApartReadKeyed(entryPath, isDirectory) {
		return heldApart
	}
	if isDirectory {
		return ""
	}
	for parent := path.Dir(entryPath); parent != "."; parent = path.Dir(parent) {
		switch listing.modes[parent] {
		case git_tree.ModeGitlink:
			// A judged gitlink's commit is in the key, and the job keys only a copied tree git calls clean, which a
			// submodule off its pin or edited is not.
			if _, isJudged := reader.JudgedBy(parent); isJudged {
				return ""
			}
			return "inside a submodule it doesn't judge, which its gitlink alone keys"
		case git_tree.ModeRegular, git_tree.ModeExecutable:
			// No path lies below a file, so while the tree holds the file this is an absence its names part keys
			// (#tbhxvrw: go's module probe stats `<embedded file>/go.mod`). It is decided from the listing, never from
			// the read's error, which an absence below a file gives as `ENOTDIR` and no excuse could trust. A symbolic
			// link is not one: a path below a link to a directory exists.
			if !absenceKeyed(reader, outside, entryPath) {
				return absenceUnkeyed
			}
			return ""
		}
	}
	if listing.objects[entryPath] == "" {
		if _, statError := os.Lstat(absolute); errors.Is(statError, fs.ErrNotExist) {
			if !absenceKeyed(reader, outside, entryPath) {
				return absenceUnkeyed
			}
			return ""
		}
		return "on the disk and not in the tree, so no part of the key names it"
	}
	if _, isJudged := reader.JudgedBy(entryPath); isJudged {
		return ""
	}
	if outside.childReads != nil && outside.childReads(entryPath) {
		return ""
	}
	if stat && slices.ContainsFunc(reader.StatedByName, func(pattern string) bool {
		return gotest.TreePatternMatches(pattern, entryPath)
	}) {
		return ""
	}
	return "a file of the tree it doesn't judge"
}

// absenceKeyed reports whether reader's key would move were entryPath, a path the tree doesn't hold, to arrive as a
// file: when its names part would hold it (gotest.NamesJudged.AbsenceKeyed), always for a reader declaring no
// NamesJudged, whose names part holds every path, and for one that does, a path it would hold by its name, its ASCII
// letters folded, a path holding any other character, and one with a `.git` segment in any case, which the census and
// gitignore probe in every directory they enter for a repository of its own and git never holds in a tree; or when
// its contents part would, a path it judges or its go child reads. Any other is a name its walks pass by, whose
// absence its key can't vouch for.
func absenceKeyed(reader whole_tree_readers.Reader, outside wholeTreeOutside, entryPath string) bool {
	if reader.JudgedNames().AbsenceKeyed(entryPath) {
		return true
	}
	if _, isJudged := reader.JudgedBy(entryPath); isJudged {
		return true
	}
	return outside.childReads != nil && outside.childReads(entryPath)
}

// treeRelative is absolute's path below root, and whether it lies at or below root, read against root as given and
// then against root by its real path (#c0kw096). A test's log names a path as the kernel resolved its working
// directory, so on macOS a tree copied under /var, a link to /private/var, is read at /private/var: compared as given,
// every file of the tree would read as outside it. Only root is resolved, never absolute, so a read through a link
// inside the tree keeps the link's own path, which the names part keys by its mode. A root given by its real path
// and a log naming a path through a link above it is not found below root, and so is refused, never vouched. root is
// resolved by paths, a proof's memo (pathResolutions), or afresh when paths is nil.
func treeRelative(paths *pathResolutions, root string, absolute string) (string, bool) {
	for _, base := range []string{root, paths.resolved(root)} {
		relative, relativeError := filepath.Rel(base, absolute)
		if relativeError == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return relative, true
		}
	}
	return "", false
}

// absoluteFrom is name read from directory: name itself when absolute, else joined to directory, cleaned.
func absoluteFrom(directory string, name string) string {
	if filepath.IsAbs(name) {
		return filepath.Clean(name)
	}
	return filepath.Join(directory, name)
}
