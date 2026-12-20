package format_files

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// listedTree is a tree with everything the walk decides on: git's ignore files at two depths, the format ignore list
// and ignorePatterns, a nested clone and a submodule's gitlink, symbolic links to a file, a directory and
// nothing, a file of a type no formatter formats, and Adamic `.a` files, one held back and one in an ignored
// directory, so the hold-back and the ignore layer before it both decide something.
func listedTree(test *testing.T) string {
	test.Helper()
	root := settingsTree(test, `["pnpm-lock.yaml"]`, `["archived/**"]`, map[string]string{
		".gitignore":               "dist/\n*.log\n",
		"a.ts":                     "export const a = 1;\n",
		"pnpm-lock.yaml":           "lockfileVersion: 9\n",
		"debug.log":                "noise\n",
		"source/.gitignore":        "generated/\n!keep.log\n",
		"source/b.ts":              "export const b = 1;\n",
		"source/keep.log":          "kept\n",
		"source/generated/g.ts":    "export const g = 1;\n",
		"source/deep/c.md":         "# c\n",
		"source/deep/deeper/d.css": "a { b: c; }\n",
		"dist/built.ts":            "export const built = 1;\n",
		"dist/built.a":             "built\n",
		"source/x.a":               "x\n",
		"archived/old.md":          "# old\n",
		"vendor/.git/HEAD":         "ref: refs/heads/main\n",
		"vendor/theirs.ts":         "export const theirs = 1;\n",
		"library/.git":             "gitdir: ../.git/modules/library\n",
		"library/l.ts":             "export const l = 1;\n",
		"tool.go":                  "package tool\n",
	})
	for link, target := range map[string]string{
		"source/alias.ts": filepath.Join(root, "a.ts"),
		"zone.js":         filepath.Join(root, "source", "deep"),
		"dangling.ts":     filepath.Join(root, "missing.ts"),
	} {
		if symlinkError := os.Symlink(target, filepath.Join(root, link)); symlinkError != nil {
			test.Skipf("this filesystem cannot make symbolic links: %v", symlinkError)
		}
	}
	return root
}

// diskListings is every directory under root as os.ReadDir lists it, ignored or not, the way discovery keeps
// them: by absolute path.
func diskListings(test *testing.T, root string) map[string][]os.DirEntry {
	test.Helper()
	listings := map[string][]os.DirEntry{}
	walkError := filepath.WalkDir(root, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || !entry.IsDir() {
			return pathError
		}
		entries, readDirectoryError := os.ReadDir(path)
		listings[path] = entries
		return readDirectoryError
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return listings
}

func listingOf(listings map[string][]os.DirEntry) func(directory string) ([]os.DirEntry, bool) {
	return func(directory string) ([]os.DirEntry, bool) {
		entries, listed := listings[filepath.Clean(directory)]
		return entries, listed
	}
}

// without is a copy of listings with name removed from directory's listing.
func without(listings map[string][]os.DirEntry, directory string, name string) map[string][]os.DirEntry {
	copied := make(map[string][]os.DirEntry, len(listings))
	for key, entries := range listings {
		copied[key] = entries
	}
	var kept []os.DirEntry
	for _, entry := range listings[directory] {
		if entry.Name() != name {
			kept = append(kept, entry)
		}
	}
	copied[directory] = kept
	return copied
}

// A walk read from listings is the walk of the disk (#g3046x5): every field of the Enumeration, with every
// directory listed, with half of them read from the disk instead, and with none. Each listing the walk reads
// decides something, so dropping one entry from a listing changes the answer: a file, a `.gitignore`, a
// `.git`. Those three mutants are the proof the listings are read at all.
func TestAWalkReadFromListingsIsTheWalkOfTheDisk(test *testing.T) {
	test.Parallel()
	root := listedTree(test)
	disk, enumerateError := Enumerate(root, handlesEveryLanguage)
	if enumerateError != nil {
		test.Fatal(enumerateError)
	}
	if len(disk.Files) < 4 || disk.SymbolicLinks != 3 || len(disk.NestedRepositories) != 2 || len(disk.Adamic) != 1 {
		test.Fatalf("the fixture's walk is too thin to prove anything: %+v", disk)
	}
	listings := diskListings(test, root)

	// Reversed, so a listing that is not sorted by name is read in Walk's order all the same.
	reversed := map[string][]os.DirEntry{}
	for directory, entries := range listings {
		backwards := make([]os.DirEntry, len(entries))
		for index, entry := range entries {
			backwards[len(entries)-1-index] = entry
		}
		reversed[directory] = backwards
	}
	half := map[string][]os.DirEntry{}
	index := 0
	for directory, entries := range listings {
		if index%2 == 0 {
			half[directory] = entries
		}
		index++
	}
	for name, listing := range map[string]map[string][]os.DirEntry{
		"every directory listed": listings,
		"half of them listed":    half,
		"none listed":            {},
		"every listing reversed": reversed,
	} {
		listed, enumerateListedError := EnumerateListed(root, handlesEveryLanguage, listingOf(listing))
		if enumerateListedError != nil {
			test.Fatalf("%s: %v", name, enumerateListedError)
		}
		if !reflect.DeepEqual(listed, disk) {
			test.Errorf(
				"%s: the listed walk differs from the walk of the disk\nlisted: %+v\ndisk:   %+v",
				name,
				listed,
				disk,
			)
		}
	}

	for name, mutant := range map[string]map[string][]os.DirEntry{
		"a file dropped":         without(listings, filepath.Join(root, "source"), "b.ts"),
		"a .gitignore dropped":   without(listings, filepath.Join(root, "source"), ".gitignore"),
		"a .git dropped":         without(listings, filepath.Join(root, "vendor"), ".git"),
		"a gitlink dropped":      without(listings, filepath.Join(root, "library"), ".git"),
		"a directory dropped":    without(listings, root, "source"),
		"an Adamic file dropped": without(listings, filepath.Join(root, "source"), "x.a"),
	} {
		listed, enumerateListedError := EnumerateListed(root, handlesEveryLanguage, listingOf(mutant))
		if enumerateListedError == nil && reflect.DeepEqual(listed, disk) {
			test.Errorf("%s: the listed walk still equals the disk's, so it did not read that listing", name)
		}
	}
}

// A walk read from listings skips a Go module's vendor directory as the walk of the disk does (#366nf1f), every
// listing held or none. The listing is read rather than the disk asked: a go.mod or go.work dropped from its
// directory's listing enters the vendor beside it, so one fewer vendor directory is counted skipped.
func TestAListedWalkSkipsAGoModulesVendorDirectoryAsTheDiskDoes(test *testing.T) {
	test.Parallel()
	for _, goVendorCase := range goVendorCases {
		root := writeTree(test, goVendorCase.files)
		disk, enumerateError := Enumerate(root, handlesEveryLanguage)
		if enumerateError != nil {
			test.Fatal(enumerateError)
		}
		listings := diskListings(test, root)
		for name, listing := range map[string]map[string][]os.DirEntry{
			"every directory listed": listings,
			"none listed":            {},
		} {
			listed, enumerateListedError := EnumerateListed(root, handlesEveryLanguage, listingOf(listing))
			if enumerateListedError != nil {
				test.Fatalf("%s, %s: %v", goVendorCase.name, name, enumerateListedError)
			}
			if !reflect.DeepEqual(listed, disk) {
				test.Errorf(
					"%s, %s: the listed walk differs from the walk of the disk\nlisted: %+v\ndisk:   %+v",
					goVendorCase.name,
					name,
					listed,
					disk,
				)
			}
		}
		for file := range goVendorCase.files {
			if filepath.Base(file) != "go.mod" && filepath.Base(file) != "go.work" {
				continue
			}
			directory := filepath.Join(root, filepath.Dir(file))
			if _, statError := os.Stat(filepath.Join(directory, "vendor")); statError != nil {
				continue
			}
			mutant := without(listings, directory, filepath.Base(file))
			listed, enumerateListedError := EnumerateListed(root, handlesEveryLanguage, listingOf(mutant))
			if enumerateListedError != nil {
				test.Fatalf("%s, %s dropped: %v", goVendorCase.name, file, enumerateListedError)
			}
			if listed.IgnoredByLayer[GoVendoredLayer] != disk.IgnoredByLayer[GoVendoredLayer]-1 {
				test.Errorf(
					"%s: %s dropped and the listed walk counted %d vendor directories skipped, want %d",
					goVendorCase.name,
					file,
					listed.IgnoredByLayer[GoVendoredLayer],
					disk.IgnoredByLayer[GoVendoredLayer]-1,
				)
			}
		}
	}
}
