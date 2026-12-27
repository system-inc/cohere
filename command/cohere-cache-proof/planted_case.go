package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/tools/txtar"

	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// plantedCases are small projects with one edit each, every one an edit that once replayed a stale answer or was tried
// in the hunt for one: a type behind a module the tsconfig doesn't name, a package.json's `type`, an import that loads
// a module earlier, a comment. A case is a txtar file. Its comment's first line says what it plants, and each line
// after it is a setting, `name: value` (plantedCase). Its files are the project before the edit, `before/<path>`, and
// what the edit does, `after/<path>` for a file written and `removed/<path>` for one taken away. A hole that needs more
// than one edit to open has the ones before it, `earlier-1/<path>`, then `earlier-2/<path>`, each run over but not
// compared. A name ending in ` -> <target>` is a symbolic link.
//
//go:embed testdata/planted/*.txtar
var plantedCases embed.FS

// plantedCase is one planted project and its edit.
type plantedCase struct {
	name string
	// about is what the case plants, in a sentence.
	about string
	// directory is where in the project cohere runs, `in`, the project's root when the case names none.
	directory string
	// still is why the edit moves no cold answer, `still`: a control, held to stay one. Every other case's edit must
	// move it, since a cache that replayed everything would pass a case that doesn't.
	still string
	// steady is why no cold run may give the stale answer either, `steady`. A step a cold run explains (walk.explain)
	// passes in any other case, and here it differs: the case is about a rule whose answer moves from run to run, which
	// some number of checkers always explains.
	steady string
	// open is the task of each hole this case shows that isn't closed yet, by the road it shows on: `open: <task> on
	// <road>`, one line a road, since a hole can show on one road alone. Its difference is said and doesn't fail, and
	// once the road agrees the mark itself fails, so it comes off with the fix. On every other road a difference fails.
	open map[string]string
	// sometimes is the roads an open hole shows on in some runs and not in others, `open: <task> on <road>, sometimes`:
	// agreeing there is no news. A case whose hole comes and goes on every road it names is run again until it shows
	// (runUntilShown), since nothing else would say that it has closed.
	sometimes map[string]bool
	// shows is what the open hole's difference is made of, `shows`, one part a line (differencePart). Any other part is
	// a hole of its own behind the known one, and fails.
	shows []string
	// empty is why the case can test no cache on a road, `empty: <why> on <road>`, one line a road. The step is said
	// and doesn't fail, and once a cache is tested there the mark itself fails, so it can't outlive its reason.
	empty map[string]string
	// types is how many files' types the caches hold before the edit, `types`, for a case with a runtime: a file counts
	// once in each program that checks it, so one program's count would hide what another's cache lacked. Zero for a
	// case of one program, whose files say it.
	types int
	// moved are the files whose types the last earlier edit moves without writing them, `moved`, one path a line: each
	// imports what that edit wrote, so its types are checked afresh before the planted edit too. They are named and not
	// worked out, since in another case the importer is the very file whose old answer the cache has to hold. A case
	// whose caches held every type without them fails, so the names can't outlive their reason.
	moved []string
	// language is the language of a case that is no TypeScript project, `language`: it gets none of the files a
	// TypeScript case is given beside its own.
	language string
	// environment is added to every run's, `environment`, one variable a line, `{project}` in it the project's root.
	environment []string
	// earlier is how many edits are made before the planted one, in order, every road running over each.
	earlier int
	files   []txtar.File
}

// earlierPrefix opens the kind of a file an earlier edit writes, before its number.
const earlierPrefix = "earlier-"

// earlierKind is the kind of the files the earlier edit at index, from 0, writes.
func earlierKind(index int) string {
	return earlierPrefix + strconv.Itoa(index+1)
}

// readPlantedCases reads every case, in name order.
func readPlantedCases() ([]plantedCase, error) {
	const folder = "testdata/planted"
	entries, readError := plantedCases.ReadDir(folder)
	if readError != nil {
		return nil, readError
	}
	cases := make([]plantedCase, 0, len(entries))
	for _, entry := range entries {
		contents, fileError := plantedCases.ReadFile(path.Join(folder, entry.Name()))
		if fileError != nil {
			return nil, fileError
		}
		read, caseError := readPlantedCase(strings.TrimSuffix(entry.Name(), ".txtar"), contents)
		if caseError != nil {
			return nil, caseError
		}
		cases = append(cases, read)
	}
	return cases, nil
}

// readPlantedCase reads one case's file, refusing a setting or a file it doesn't know, since a misspelled one would
// leave the case proving less than it says.
func readPlantedCase(name string, contents []byte) (plantedCase, error) {
	archive := txtar.Parse(contents)
	about, settings, _ := strings.Cut(strings.TrimSpace(string(archive.Comment)), "\n")
	read := plantedCase{name: name, about: about, files: archive.Files, open: map[string]string{},
		sometimes: map[string]bool{}, empty: map[string]string{}}
	if about == "" {
		return plantedCase{}, fmt.Errorf("%s says nothing of what it plants on its first line", name)
	}
	for line := range strings.Lines(settings) {
		setting, value, _ := strings.Cut(strings.TrimSpace(line), ": ")
		switch setting {
		case "in":
			read.directory = value
		case "still":
			read.still = value
		case "steady":
			read.steady = value
		case "open", "empty":
			mark, isSometimes := strings.CutSuffix(value, ", sometimes")
			at := strings.LastIndex(mark, " on ")
			if at < 1 || !slices.Contains(roadNames, mark[at+len(" on "):]) || isSometimes && setting != "open" {
				return plantedCase{}, fmt.Errorf("%s marks %q %s, and it needs the road it is so on, `... on <road>`, "+
					"one of %s", name, value, setting, strings.Join(roadNames, ", "))
			}
			marked := read.open
			if setting == "empty" {
				marked = read.empty
			}
			marked[mark[at+len(" on "):]] = mark[:at]
			if isSometimes {
				read.sometimes[mark[at+len(" on "):]] = true
			}
		case "shows":
			read.shows = append(read.shows, value)
		case "types":
			count, countError := strconv.Atoi(value)
			if countError != nil || count < 1 {
				return plantedCase{}, fmt.Errorf("%s has %q for types, which is a count of files", name, value)
			}
			read.types = count
		case "moved":
			read.moved = append(read.moved, value)
		case "language":
			read.language = value
		case "environment":
			read.environment = append(read.environment, value)
		default:
			return plantedCase{}, fmt.Errorf("%s has the setting %q, and in, still, steady, open, shows, "+
				"empty, types, moved, language and environment are the ones there are", name, setting)
		}
	}
	if (len(read.open) > 0) != (len(read.shows) > 0) {
		return plantedCase{}, fmt.Errorf("%s needs open and shows together: a mark that doesn't say what it excuses "+
			"would excuse anything", name)
	}
	edits := 0
	earlier := map[string]bool{}
	for _, file := range archive.Files {
		if strings.HasSuffix(source_name.TreatedAs(file.Name), "/Cohere.ts") &&
			bytes.Contains(file.Data, []byte("runtimes:")) && read.types == 0 {
			return plantedCase{}, fmt.Errorf("%s has a runtime and needs types, how many files' types its programs "+
				"hold before the edit", name)
		}
		kind, inside, _ := strings.Cut(file.Name, "/")
		isEarlier := strings.HasPrefix(kind, earlierPrefix)
		if !isEarlier && !slices.Contains([]string{"before", "after", "removed"}, kind) || !filepath.IsLocal(inside) {
			return plantedCase{}, fmt.Errorf("%s holds %q, which is no before/, earlier-1/, after/ or removed/ path",
				name, file.Name)
		}
		if isEarlier {
			earlier[kind] = true
		} else if kind != "before" {
			edits++
		}
	}
	for number := range len(earlier) {
		if kind := earlierKind(number); !earlier[kind] {
			return plantedCase{}, fmt.Errorf("%s has %d earlier edits and none is %s/: they are numbered from 1 with "+
				"no gap, since they are made in that order", name, len(earlier), kind)
		}
	}
	read.earlier = len(earlier)
	for _, moved := range read.moved {
		if read.earlier == 0 || !slices.ContainsFunc(archive.Files, func(file txtar.File) bool {
			return file.Name == "before/"+moved
		}) {
			return plantedCase{}, fmt.Errorf("%s says %s is moved, and that is a before/ file an earlier edit moves",
				name, moved)
		}
	}
	if edits == 0 {
		return plantedCase{}, fmt.Errorf("%s plants no edit: it holds no after/ or removed/ file", name)
	}
	return read, nil
}

// unrelatedFiles are the names of the files every case's project holds beside its own. When more than half of a
// project's files need checking again cohere checks them all, so a case of two files would never replay one.
var unrelatedFiles = []string{"Apple", "Birch", "Cedar", "Daisy", "Elder", "Fern", "Grass", "Hazel"}

// plantedSettings is the Cohere.ts of a case that names none: one rule that reads types, beside the sets cohere
// detects, which a file that names no set keeps.
const plantedSettings = `import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';

export default {
    rules: { '@typescript-eslint/no-unsafe-unary-minus': 'error' },
} satisfies CohereConfigurationInterface;
`

// plantedConfiguration is the tsconfig.json of a case that names none. Every config of a case is laid as cohere formats
// it: a run that writes would format it otherwise, and what it had kept would be of options no longer there.
const plantedConfiguration = `{
    "compilerOptions": {
        "target": "ES2022",
        "strict": true,
        "noEmit": true,
        "allowJs": true,
        "checkJs": true,
        "module": "esnext",
        "moduleResolution": "bundler"
    },
    "include": ["*.ts", "*.js"]
}
`

// layBefore writes the case's project into root as it is before the edit.
func (planted plantedCase) layBefore(root string) error {
	if planted.language != "" {
		return planted.write(root, "before")
	}
	project := filepath.Join(root, planted.directory)
	files := map[string]string{"Cohere.ts": plantedSettings, "tsconfig.json": plantedConfiguration}
	for _, name := range unrelatedFiles {
		files["Unrelated"+name+".ts"] = "export const unrelated" + name + " = 1;\n"
	}
	for name, text := range files {
		if writeError := writePlanted(project, name, []byte(text)); writeError != nil {
			return writeError
		}
	}
	return planted.write(root, "before")
}

// layAfter makes the edit in root.
func (planted plantedCase) layAfter(root string) error {
	for _, file := range planted.files {
		inside, isRemoved := strings.CutPrefix(file.Name, "removed/")
		if !isRemoved {
			continue
		}
		if removeError := os.Remove(filepath.Join(root, inside)); removeError != nil {
			return removeError
		}
	}
	return planted.write(root, "after")
}

// unrelatedEdit is the edit made before the planted one, to a file nothing imports.
const unrelatedEdit = "export const unrelatedApple = 2;\n"

// layUnrelated makes the edit that comes before the planted one, to a file nothing imports, in the project under root.
func (planted plantedCase) layUnrelated(root string) error {
	if planted.language != "" {
		return nil
	}
	return writePlanted(filepath.Join(root, planted.directory), "UnrelatedApple.ts", []byte(unrelatedEdit))
}

// layEarlier puts the project back as it stands after the unrelated edit and the first count of the earlier ones.
func (planted plantedCase) layEarlier(root string, count int) error {
	layError := errors.Join(planted.layBefore(root), planted.layUnrelated(root))
	for index := range count {
		layError = errors.Join(layError, planted.write(root, earlierKind(index)))
	}
	return layError
}

// layEdited puts the project back as it stands after every edit.
func (planted plantedCase) layEdited(root string) error {
	if layError := planted.layEarlier(root, planted.earlier); layError != nil {
		return layError
	}
	return planted.layAfter(root)
}

// write writes each file of the case under kind into root.
func (planted plantedCase) write(root string, kind string) error {
	for _, file := range planted.files {
		inside, isKind := strings.CutPrefix(file.Name, kind+"/")
		if !isKind {
			continue
		}
		if writeError := writePlanted(root, inside, file.Data); writeError != nil {
			return writeError
		}
	}
	return nil
}

// writePlanted writes one file under root, or makes the symbolic link a name with ` -> ` in it says. One that holds the
// contents already is left alone: writing it again would move its time, and cohere would look at it afresh, which
// hides a cache that never noticed the planted edit.
func writePlanted(root string, name string, contents []byte) error {
	inside, target, isLink := strings.Cut(name, " -> ")
	place := filepath.Join(root, inside)
	if makeError := os.MkdirAll(filepath.Dir(place), 0o755); makeError != nil {
		return makeError
	}
	if isLink {
		if held, readError := os.Readlink(place); readError == nil && held == target {
			return nil
		}
		if removeError := os.Remove(place); removeError != nil && !errors.Is(removeError, fs.ErrNotExist) {
			return removeError
		}
		return os.Symlink(target, place)
	}
	if held, readError := os.ReadFile(place); readError == nil && bytes.Equal(held, contents) {
		return nil
	}
	return os.WriteFile(place, contents, 0o644)
}

// walkPlanted runs every planted case, jobs at once, each in a folder of its own under work, and returns their steps.
// Each case's lines are shown together, in the cases' order.
func walkPlanted(given options, cases []plantedCase, record io.Writer, output io.Writer) ([]step, error) {
	type ended struct {
		steps          []step
		shown, written bytes.Buffer
		failure        error
	}
	results := make([]ended, len(cases))
	next := make(chan int)
	var workers sync.WaitGroup
	for range given.jobs {
		workers.Go(func() {
			for index := range next {
				result := &results[index]
				result.steps, result.failure = runUntilShown(given, cases[index], &result.written, &result.shown)
			}
		})
	}
	for index := range cases {
		next <- index
	}
	close(next)
	workers.Wait()
	steps, failures := []step{}, []error{}
	for index := range results {
		result := &results[index]
		steps = append(steps, result.steps...)
		_, recordError := record.Write(result.written.Bytes())
		_, showError := output.Write(result.shown.Bytes())
		if result.failure != nil {
			failures = append(failures, fmt.Errorf("the planted case %s: %w", cases[index].name, result.failure))
		}
		failures = append(failures, recordError, showError)
	}
	return steps, errors.Join(failures...)
}

// showingRuns is how many times a case whose hole comes and goes is run before not seeing it says that it has closed.
// The one it was made for shows on the bare road in 22 runs of 23 (#4xc7d6v), so five that miss it are no chance.
const showingRuns = 5

// runUntilShown runs one case, and runs it again, in a folder of its own, while a road it marks as open was run and
// nothing showed on any, which only a hole that comes and goes allows (judge). One that never shows fails: its marks
// come off.
func runUntilShown(given options, planted plantedCase, record io.Writer, shown io.Writer) ([]step, error) {
	steps := []step{}
	for number := range showingRuns {
		again := given
		if number > 0 {
			again.work = filepath.Join(given.work, fmt.Sprintf("again-%d", number+1))
		}
		made, runError := runPlanted(again, planted, record, shown)
		steps = append(steps, made...)
		hasNews := slices.ContainsFunc(made, func(each step) bool {
			return slices.Contains([]outcome{outcomeOpen, outcomeDiffers, outcomeEmpty, outcomeMisstated}, each.Outcome)
		})
		isLookedFor := slices.ContainsFunc(made, func(each step) bool { return planted.open[each.Road] != "" })
		if runError != nil || hasNews || !isLookedFor {
			return steps, runError
		}
	}
	closed := step{Tree: planted.name, Road: strings.Join(slices.Sorted(maps.Keys(planted.open)), " and "),
		Outcome: outcomeMisstated, Account: steps[len(steps)-1].Account, Explanation: fmt.Sprintf(
			"a hole that comes and goes didn't show in %d runs: take the case's open marks off", showingRuns)}
	last := &walk{record: record, shown: shown}
	recordError := last.recordStep(closed)
	return append(steps, closed), recordError
}

// runPlanted lays one case, fills each road's cache, makes the edit and compares. The cache is filled over an edit
// to a file nothing imports too, and then over each of the case's earlier edits, so the planted edit meets a cache that
// has already answered in part.
//
// The roads that write have a project of their own (roadsApart).
func runPlanted(given options, planted plantedCase, record io.Writer, shown io.Writer) ([]step, error) {
	steps := []step{}
	for _, group := range []struct {
		folder string
		writes bool
	}{{"reading", false}, {"writing", true}} {
		made, runError := runPlantedRoads(given, planted, group.folder, group.writes, record, shown)
		steps = append(steps, made...)
		if runError != nil {
			return steps, runError
		}
	}
	return steps, nil
}

// runPlantedRoads is runPlanted for the roads that write, or for those that don't, in folder under the case's own.
func runPlantedRoads(
	given options,
	planted plantedCase,
	folder string,
	writes bool,
	record io.Writer,
	shown io.Writer,
) ([]step, error) {
	work := filepath.Join(given.work, "planted", planted.name, folder)
	taking := roadsApart(given, filepath.Join(work, "caches"), writes)
	if len(taking) == 0 {
		return nil, nil
	}
	project, caches, kept := filepath.Join(work, "project"), filepath.Join(work, "caches"), filepath.Join(work, "kept")
	for _, folder := range []string{project, caches, kept} {
		if makeError := os.MkdirAll(folder, 0o755); makeError != nil {
			return nil, makeError
		}
	}
	if layError := planted.layBefore(project); layError != nil {
		return nil, layError
	}
	root := filepath.Join(project, planted.directory)
	taken := &walk{root: root, roads: taking, kept: kept, record: record, shown: shown,
		lastCold: map[string]answer{}, restore: func() error { return planted.layBefore(project) },
		caches: func() ([]string, error) {
			folders, folderError := laidTree{root: project}.cacheFolders()
			return append(folders, caches), folderError
		}}
	for index := range taken.roads {
		for _, variable := range planted.environment {
			taken.roads[index].environment = append(taken.roads[index].environment,
				strings.ReplaceAll(variable, "{project}", project))
		}
	}
	if settleError := taken.settle(); settleError != nil {
		return nil, settleError
	}
	before := map[string]account{}
	for made := range planted.earlier + 1 {
		taken.restore = func() error { return planted.layEarlier(project, made) }
		edit := planted.layUnrelated
		if made > 0 {
			edit = func(root string) error { return planted.write(root, earlierKind(made-1)) }
		}
		if writeError := edit(project); writeError != nil {
			return nil, writeError
		}
		for _, each := range taken.roads {
			settled, held, runError := taken.runBeforeEdit(each)
			if runError != nil {
				return nil, runError
			}
			taken.lastCold[each.name], before[each.name] = settled, held
		}
	}
	if editError := planted.layAfter(project); editError != nil {
		return nil, editError
	}
	taken.judge = func(made *step, by road) {
		planted.judge(made, by)
		planted.judgeEmpty(made, by, before[by.name])
	}
	taken.restore = func() error { return planted.layEdited(project) }
	compareError := taken.compare(planted.name)
	return taken.steps, compareError
}

// judge holds a step to what its case says of itself: an edit that moves the cold answer unless it is a control, and
// a difference only while its hole is open. A road that writes is held to the second alone: it answers with what each
// rewritten file holds, which every edit to one moves.
//
// A case that isn't what it says is misstated, unless its cached run differs from the cold one: that is the cache's.
//
// Mutates: made its outcome, explanation and differences become what the case makes of them
func (planted plantedCase) judge(made *step, by road) {
	if planted.steady != "" && made.Outcome == outcomeExplained {
		made.Outcome = outcomeDiffers
		made.Differences = append(made.Differences, "no cold run may give the cached answer here: "+planted.steady)
	}
	if !by.cold.writes && made.ColdMoved == (planted.still != "") {
		said := "the edit didn't move the cold answer, so the case proves nothing: say why under still, or plant " +
			"another"
		if planted.still != "" {
			said = "the case is a control and its edit moved the cold answer"
		}
		if made.Outcome == outcomeDiffers {
			made.Differences = append(made.Differences, said)
			return
		}
		made.Outcome, made.Explanation = outcomeMisstated, said
		return
	}
	open, isOpen := planted.open[by.name]
	if !isOpen {
		return
	}
	if made.Outcome == outcomeAgrees && planted.sometimes[by.name] {
		return
	}
	if made.Outcome == outcomeAgrees {
		made.Outcome = outcomeMisstated
		made.Explanation = "the hole of " + open + " no longer shows: take the case's open mark off"
		return
	}
	beyond := []string{}
	for _, line := range made.Differences {
		if part := differencePart(line); !slices.Contains(planted.shows, part) {
			beyond = append(beyond, "beyond the hole of "+open+", which the case doesn't say it shows: "+part)
		}
	}
	if len(beyond) > 0 {
		made.Outcome = outcomeDiffers
		made.Differences = append(made.Differences, beyond...)
		return
	}
	made.Outcome, made.Explanation = outcomeOpen, "a hole known and not closed yet, "+open
}

// judgeEmpty refuses a step that agrees and tested no cache, unless its case says why on the road. One that differs, a
// known hole included, was answered from a cache, so it is no empty one.
//
// Mutates: made it is given the account before the edit, and its outcome and explanation when it is empty
func (planted plantedCase) judgeEmpty(made *step, by road, before account) {
	held := before
	made.Before = &held
	if made.Outcome != outcomeAgrees && made.Outcome != outcomeExplained {
		return
	}
	found := planted.emptiness(by, before, made.Account)
	why, isMarked := planted.empty[by.name]
	switch {
	case isMarked && found == "":
		made.Outcome = outcomeMisstated
		made.Explanation = "the case tests a cache on this road now: take its empty mark off"
	case isMarked:
		made.Outcome, made.Explanation = outcomeSpared, "it tests no cache on this road: "+why
	case found != "":
		made.Outcome, made.Explanation = outcomeEmpty, "it tested no cache: "+found
	}
}

// emptiness says why a step by the road tested no cache, and nothing when it did. A cache is tested when it held the
// answer the edit makes wrong, so before the edit every file has to be answered from it but the ones edited just then
// (editedBefore): a file it doesn't keep, one with a fix waiting say, is one too few. What was replayed after the edit
// isn't asked: a run that checked everything again noticed.
//
// The findings are asked about only where lint ran before the edit and after it, since otherwise the answer that moved
// is a type error. They aren't asked about on one checker, where cohere keeps none and only the types can go stale.
// A file the case says an earlier edit moved is let off for its types alone (plantedCase.moved).
func (planted plantedCase) emptiness(by road, before account, after account) string {
	if before.ReplayedWhole {
		return ""
	}
	untouched, types := before.FilesInScope-planted.editedBefore(), before.TypesReplayed
	if planted.language != "" {
		types = before.FilesInScope
	}
	typesHeld := max(untouched, planted.types)
	if len(planted.moved) > 0 && types >= typesHeld {
		return fmt.Sprintf("it says %s moved, and every type was held without that: take the line off",
			strings.Join(planted.moved, " and "))
	}
	typesHeld -= len(planted.moved)
	isFindingsRoad := planted.language != "" || !by.cold.singleThreaded
	switch {
	case types < typesHeld:
		return fmt.Sprintf("before the edit %d files' types were replayed, of the %d nothing had touched", types,
			typesHeld)
	case isFindingsRoad && before.LintReached && after.LintReached && before.FilesReplayed < untouched:
		return fmt.Sprintf("before the edit %d files' findings were replayed, of the %d nothing had touched",
			before.FilesReplayed, untouched)
	}
	return ""
}

// sourceExtensions are the files a run judges, of those a case holds.
var sourceExtensions = []string{".a", ".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs", ".go"}

// editedBefore is how many files the last edit before the planted one wrote that a run judges: the unrelated file, or
// what the last earlier edit wrote. A case of another language has no unrelated edit.
func (planted plantedCase) editedBefore() int {
	if planted.earlier == 0 {
		if planted.language != "" {
			return 0
		}
		return 1
	}
	edited := 0
	for _, file := range planted.files {
		if strings.HasPrefix(file.Name, earlierKind(planted.earlier-1)+"/") &&
			slices.Contains(sourceExtensions, path.Ext(file.Name)) {
			edited++
		}
	}
	return edited
}

// differencePart is what difference, a line of a step's, is about, in words that hold from machine to machine and
// release to release: the exit codes, a printed line by its side, kind, rule and place, or a summary's field by name.
func differencePart(difference string) string {
	line := strings.TrimPrefix(difference, secondRun)
	for _, side := range []string{"cached only: ", "cold only: "} {
		printed, isPrinted := strings.CutPrefix(line, side)
		if !isPrinted {
			continue
		}
		var record struct {
			Kind, Rule, Path string
			Line             int
		}
		// A rewritten file's line goes on past its object, so the first value alone is read.
		if decodeError := json.NewDecoder(strings.NewReader(printed)).Decode(&record); decodeError != nil {
			return line
		}
		return fmt.Sprintf("%s%s %s %s:%d", side, record.Kind, record.Rule, path.Base(record.Path), record.Line)
	}
	if rest, isSummary := strings.CutPrefix(line, "summary "); isSummary {
		field, _, _ := strings.Cut(rest, ": cached ")
		return "summary " + field
	}
	return line
}
