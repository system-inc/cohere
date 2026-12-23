package generated_project

import (
	"cmp"
	_ "embed" // for go:embed
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
)

// seriesText is what a series adds to its project.
//
//go:embed series.txtar
var seriesText []byte

// The hub's member the readers ask about, as it stands and once it can be missing.
const (
	hubFirstMember = "    readonly identifier: string;\n"
	pinnedSure     = "    readonly pinned: boolean;\n"
	pinnedMaybe    = "    readonly pinned: boolean | undefined;\n"
)

// passagePath is the file one reader in three reaches the hub through, which the project's tsconfig doesn't name.
const passagePath = "shared/Passage.ts"

// filesToAReader is how many of a project's files there are for each reader a series adds, and for each loose file.
const filesToAReader = 40

// Commit is one step of a series.
type Commit struct {
	// Message says what the commit does.
	Message string
	// Files is each file it adds or changes, by path, with its whole text after it.
	Files []File
	// Removed is each file it takes out, by path.
	Removed []string
}

// kindsOfCommit is how many kinds of commit Series makes, in turn.
const kindsOfCommit = 4

// Series is a history over the project of size files made from seed: the commit that adds it, then count more. What the
// project holds beside is in series.txtar. The same size, seed and count give the same commits, every state of them
// type-checks, and the files with a fix waiting have one at each.
//
// Four kinds of commit come in turn, so a series of four holds one of each:
//
//   - one file changes, that a few import or none do
//   - the hub's `pinned` can be missing, or no longer can, which moves the readers' findings with it
//   - nine files change at once: the hub, the middle and the leaf, and six modules from anywhere in the project
//   - a finding comes to a file that reaches nothing edited, or goes again, and files are removed or put back
func Series(size int, seed uint64, count int) ([]Commit, error) {
	project, generateError := Generate(size, seed)
	if generateError != nil {
		return nil, generateError
	}
	parts := filesOf(seriesText)
	made := &series{
		random:       rand.NewPCG(seed, 1),
		project:      project,
		now:          map[string]string{},
		first:        map[string]string{},
		isPinnedSure: true,
	}
	for _, file := range project.Files {
		made.first[file.Path] = file.Text
	}
	for _, path := range []string{"Cohere.ts", passagePath} {
		made.first[path] = parts[path]
	}
	for number := range max(1, size/filesToAReader) {
		reader := parts["READER"]
		if number%3 == 0 {
			reader = parts["READER-OUTSIDE"]
		}
		made.first[fmt.Sprintf("source/waiting/Reader%03d.ts", number+1)] =
			strings.NewReplacer("NUMBER", fmt.Sprintf("%03d", number+1)).Replace(reader)
		made.first[fmt.Sprintf("source/waiting/Loose%03d.ts", number+1)] =
			strings.NewReplacer("NUMBER", fmt.Sprint(number+1)).Replace(parts["LOOSE"])
	}
	made.first[hubPath] = made.pinned(made.first[hubPath])
	made.modules, made.unimported = modulesOf(made.first)
	commits := []Commit{made.commit("a project of "+fmt.Sprint(size)+" files", maps.Clone(made.first))}
	for number := range count {
		commits = append(commits, made.next(number))
	}
	return commits, nil
}

// series is a history being made.
type series struct {
	random  *rand.PCG
	project Project
	// first is every file as the first commit has it, and now as the last commit made does.
	first map[string]string
	now   map[string]string
	// modules are the project's numbered modules, and unimported those nothing imports, which can be taken out.
	modules    []string
	unimported []string
	// isPinnedSure is whether the hub's `pinned` is always there now.
	isPinnedSure bool
}

// modulesOf is the path of each numbered module of files, sorted, and those of them no file imports.
func modulesOf(files map[string]string) (modules []string, unimported []string) {
	imported := map[string]bool{}
	for _, text := range files {
		for line := range strings.Lines(text) {
			if _, from, isImport := strings.Cut(line, " from '@project/"); isImport {
				imported[strings.TrimSuffix(strings.TrimSpace(from), "';")] = true
			}
		}
	}
	for _, path := range slices.Sorted(maps.Keys(files)) {
		if !strings.HasPrefix(path, "source/areas/") {
			continue
		}
		modules = append(modules, path)
		if !imported[path[:strings.LastIndex(path, ".")]] {
			unimported = append(unimported, path)
		}
	}
	return modules, unimported
}

// next is the commit after the last one made, number counting from none.
func (made *series) next(number int) Commit {
	files := maps.Clone(made.now)
	turn := number / kindsOfCommit
	switch number % kindsOfCommit {
	case 0:
		made.editModules(files, 1, number)
		return made.commit("one module changes", files)
	case 1:
		made.isPinnedSure = !made.isPinnedSure
		files[hubPath] = made.pinned(files[hubPath])
		return made.commit("the hub's pinned may be missing, or no longer may", files)
	case 2:
		// Each place turns between its edits, so one that was only noted is typed next.
		for _, place := range editedPlaces {
			name := place.name + []string{"-comment", "-type"}[turn%2]
			made.make(files, name)
		}
		made.editModules(files, 6, number)
		return made.commit("nine files change at once, all over the project", files)
	}
	if turn%2 == 0 {
		made.make(files, "getter-added")
		made.make(files, "member-retyped")
		for _, path := range made.pick(made.unimported, 3) {
			delete(files, path)
		}
		return made.commit("two findings come from afar, and files nothing imports go", files)
	}
	for _, name := range []string{"getter-added", "member-retyped"} {
		for _, file := range made.edit(name).Files {
			if text, isOriginal := made.first[file.Path]; isOriginal {
				files[file.Path] = text
			} else {
				delete(files, file.Path)
			}
		}
	}
	for _, path := range made.unimported {
		if _, isThere := files[path]; !isThere {
			files[path] = made.first[path]
		}
	}
	return made.commit("the two findings go, and the files come back", files)
}

// commit is what turns the last commit's files into files, which are the last commit's from here on.
func (made *series) commit(message string, files map[string]string) Commit {
	commit := Commit{Message: message}
	for path, text := range files {
		if held, isThere := made.now[path]; !isThere || held != text {
			commit.Files = append(commit.Files, File{Path: path, Text: text})
		}
	}
	for path := range made.now {
		if _, isThere := files[path]; !isThere {
			commit.Removed = append(commit.Removed, path)
		}
	}
	slices.SortFunc(commit.Files, func(one File, other File) int { return cmp.Compare(one.Path, other.Path) })
	slices.Sort(commit.Removed)
	made.now = files
	return commit
}

// pick is count of paths, each once, or every one when there are no more. The next pick is another.
func (made *series) pick(paths []string, count int) []string {
	left := slices.Clone(paths)
	var picked []string
	for len(picked) < count && len(left) > 0 {
		index := int(made.random.Uint64() % uint64(len(left)))
		picked = append(picked, left[index])
		left = slices.Delete(left, index, index+1)
	}
	return picked
}

// editModules makes one more edit to count modules, each another, in commit number.
//
// Mutates: files the edited modules' texts are written into it
func (made *series) editModules(files map[string]string, count int, number int) {
	for _, path := range made.pick(made.modules, count) {
		files[path] = made.editedModule(files[path], path, number)
	}
}

// edit is the project's edit named name.
func (made *series) edit(name string) Edit {
	return made.project.Edits[slices.IndexFunc(made.project.Edits, func(each Edit) bool { return each.Name == name })]
}

// make makes the project's edit named name over files.
//
// Mutates: files the edit's are written into it
func (made *series) make(files map[string]string, name string) {
	for _, file := range made.edit(name).Files {
		files[file.Path] = file.Text
		if file.Path == hubPath {
			files[file.Path] = made.pinned(file.Text)
		}
	}
}

// pinned is the hub's text with the member the readers ask about, as it stands now.
func (made *series) pinned(hub string) string {
	member := pinnedMaybe
	if made.isPinnedSure {
		member = pinnedSure
	}
	plain := strings.NewReplacer(pinnedSure, "", pinnedMaybe, "").Replace(hub)
	return strings.Replace(plain, hubFirstMember, hubFirstMember+member, 1)
}

// editedModule is a module's text after one more edit by commit number: a comment, a type others see, or a value. One
// taken out by an earlier commit comes back with it.
func (made *series) editedModule(text string, path string, number int) string {
	edited := text
	if edited == "" {
		edited = made.first[path]
	}
	name := path[strings.LastIndex(path, "/")+1 : strings.LastIndex(path, ".")]
	switch made.random.Uint64() % 3 {
	case 0:
		return edited + fmt.Sprintf("\n// Read again at step %d.\n", number)
	case 1:
		return edited + fmt.Sprintf("\nexport interface %sStep%dInterface {\n    readonly step: number;\n}\n", name,
			number)
	}
	return edited + fmt.Sprintf("\nexport const step%dOf%s = 'step %d';\n", number, name, number)
}
