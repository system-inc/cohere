package settings_file

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/disk_reads"
	"github.com/system-inc/cohere/internal/gitignore"
)

/*
 * Which settings file governs a directory (#r1wsj43): the Cohere.ts at the root of the repository the
 * directory is in, a clone's or a submodule's, found as git finds a repository (gitignore.RepositoryOf). A repository
 * that keeps none is judged by cohere's defaults, and a nested repository reads nothing of its parent's unless its own
 * file extends it.
 *
 * A settings file in any other folder is no boundary. It is refused by name (RefusePlainFolders), so nothing hides
 * debt one folder down: inside one repository a narrower scope is an override in the root's file.
 *
 * A directory outside the run's repository, one a tsconfig's `include` or a path alias reaches in a sibling tree, is
 * the one exception: it takes the run's settings, the anchor's, and no settings file of the repository it sits in is
 * read, since nobody ran cohere there (GoverningResolver.For).
 *
 * Outside every repository, in a fixture or a tarball, there is no root to refuse a folder's file against, so the
 * nearest settings file governs, as the format walk has always read it: a folder below the run's project root holding
 * one is a boundary of its own, and the nearest directory at or above the project root holding one stands in for the
 * repository's root, the project root itself when none does.
 */

// ErrorPlainFolderSettings is the error a settings file in a plain folder is refused with: no reader reads it, so its
// settings would look in force and apply to nothing.
var ErrorPlainFolderSettings = errors.New("is not at a repository's root, where cohere reads settings")

// Governing is the settings file that governs a directory, and the settings files met on the way to it.
type Governing struct {
	// Directory is the boundary: the root of the repository the directory is in, or outside every repository the
	// directory standing in for one (NewGoverningResolver).
	Directory string

	// File is the settings file in Directory, there or not (PathIn), and Present whether it is there.
	File    string
	Present bool

	// Repository is whether Directory is a repository's root, false for a directory standing in outside every
	// repository.
	Repository bool

	// Between is each settings file, under either of FileNames, in a folder from the asked directory up to Directory,
	// Directory's own left out, nearest first. Each is refused (RefusePlainFolders), unless the caller knows nothing
	// reads it.
	Between []string
}

// GoverningResolver answers Governing for the directories of one run, remembering each directory's answer and
// building it from its parent's, so a tree of many directories reads each one once.
//
// Answers are kept for the resolver's life, one run: a settings file or a `.git` appearing mid-run is not seen until
// the next.
type GoverningResolver struct {
	// anchor is the run's project root, absolute, and anchorRepository the repository it is in, or, when it is in
	// none, the nearest directory at or above it holding a settings file, the anchor itself when none does
	// (nearestSettingsDirectory).
	anchor           string
	anchorRepository string

	// outsideRepositories is whether the anchor is in no repository, where every folder holding a settings file is a
	// boundary.
	outsideRepositories bool

	// listing, when set, answers that a folder holds no settings file and no `.git`. See WithListing.
	listing gitignore.Listing

	mutex       sync.Mutex
	byDirectory map[string]governingAnswer
}

// governingAnswer is one directory's answer, a refusal included, since a boundary that can't be read is as much the
// answer for every directory below it as its file is.
type governingAnswer struct {
	governing Governing
	refusal   error
}

// NewGoverningResolver starts a resolver for a run whose project root is anchor, an absolute path.
func NewGoverningResolver(anchor string) *GoverningResolver {
	cleanAnchor := absoluteClean(anchor)
	anchorRepository := gitignore.RepositoryOf(cleanAnchor)
	outsideRepositories := anchorRepository == ""
	if outsideRepositories {
		anchorRepository = nearestSettingsDirectory(cleanAnchor)
	}
	return &GoverningResolver{
		anchor:              cleanAnchor,
		anchorRepository:    anchorRepository,
		outsideRepositories: outsideRepositories,
		byDirectory:         map[string]governingAnswer{},
	}
}

// WithListing has the resolver, which it returns, take a listed folder's word that it holds no settings file and no
// `.git`, as a stat of either would then fail. One the listing names is still asked of the disk. A run asks of every
// folder its program reaches, and has listed them all by then. Handed one before the first question, since answers are
// kept.
func (resolver *GoverningResolver) WithListing(listing gitignore.Listing) *GoverningResolver {
	resolver.listing = listing
	return resolver
}

// For is the settings file that governs directory. A boundary that holds a settings file cohere can't read for
// settings is refused (Refuse), as every reader of a directory's settings refuses it. A directory outside the anchor's
// repository answers as the anchor does: it is reached from the run's own tree, through a path alias or a link, and
// no repository there was asked to be judged.
func (resolver *GoverningResolver) For(directory string) (Governing, error) {
	answer := resolver.resolve(absoluteClean(directory))
	return answer.governing, answer.refusal
}

// resolve is For of a directory already absolute and clean, from memory where it can.
func (resolver *GoverningResolver) resolve(directory string) governingAnswer {
	resolver.mutex.Lock()
	known, present := resolver.byDirectory[directory]
	resolver.mutex.Unlock()
	if present {
		return known
	}
	answer := resolver.resolveHere(directory)
	resolver.mutex.Lock()
	resolver.byDirectory[directory] = answer
	resolver.mutex.Unlock()
	return answer
}

// resolveHere is one step of the walk up: a boundary answers with its own file, and any other directory answers as its
// parent does, with its own settings files added to Between.
func (resolver *GoverningResolver) resolveHere(directory string) governingAnswer {
	// The anchor is always within its repository, which is RepositoryOf it or the anchor itself, so this never asks
	// the anchor of itself.
	if !isWithin(directory, resolver.anchorRepository) {
		return resolver.resolve(resolver.anchor)
	}
	holdsRepository := !resolver.listing.Lacks(directory, ".git") && IsRepositoryRoot(directory)
	// Outside every repository a folder holding a settings file is its own boundary, as the format resolver reads it.
	looseBoundary := resolver.outsideRepositories && (isRegularFile(PathIn(directory)) || Refuse(directory) != nil)
	if holdsRepository || directory == resolver.anchorRepository || looseBoundary {
		if refusal := Refuse(directory); refusal != nil {
			return governingAnswer{refusal: refusal}
		}
		file := PathIn(directory)
		return governingAnswer{governing: Governing{
			Directory:  directory,
			File:       file,
			Present:    isRegularFile(file),
			Repository: holdsRepository,
		}}
	}
	parent := resolver.resolve(filepath.Dir(directory))
	if parent.refusal != nil {
		return parent
	}
	governing := parent.governing
	var here []string
	for _, name := range FileNames {
		if resolver.listing.Lacks(directory, name) {
			continue
		}
		if candidate := filepath.Join(directory, name); isRegularFile(candidate) {
			here = append(here, candidate)
		}
	}
	if len(here) > 0 {
		governing.Between = append(here, governing.Between...)
	}
	return governingAnswer{governing: governing}
}

// nearestSettingsDirectory is the nearest directory at or above anchor, which is in no repository, holding a settings
// file, or one Refuse refuses, so the refusal is the answer there, as the readers before boundaries refused each
// directory on their way up. anchor itself when none does.
func nearestSettingsDirectory(anchor string) string {
	for directory := anchor; ; {
		if Refuse(directory) != nil || isRegularFile(PathIn(directory)) {
			return directory
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return anchor
		}
		directory = parent
	}
}

// RefusePlainFolders refuses each settings file governing met in a plain folder, in words that name the file, the
// one that governs in its place, and the override that keeps its scope, each path relative to root where it is below
// it. Nil when there is none.
func RefusePlainFolders(governing Governing, root string) error {
	if len(governing.Between) == 0 {
		return nil
	}
	refusals := make([]error, 0, len(governing.Between))
	for _, file := range governing.Between {
		scope, scopeError := filepath.Rel(governing.Directory, filepath.Dir(file))
		pattern := "**"
		if scopeError == nil && scope != "." {
			pattern = filepath.ToSlash(scope) + "/**"
		}
		refusals = append(refusals, fmt.Errorf(
			"%s %w: each file is judged by the %s at its repository's root (%s), so write its rules there as an "+
				"override for %q, or delete it",
			relativeWhereBelow(root, file),
			ErrorPlainFolderSettings,
			FileName,
			relativeWhereBelow(root, governing.File),
			pattern,
		))
	}
	return errors.Join(refusals...)
}

// GitignoreLeavesOut reports whether the ignore files and index of the repository whose root is boundary leave file,
// below it, out, as git check-ignore answers. A run leaves such a file out, so it is never refused. False outside every
// repository, and where the ignore files can't be read, so an unreadable one never hides a settings file.
func GitignoreLeavesOut(boundary string, file string) bool {
	if !IsRepositoryRoot(boundary) {
		return false
	}
	relative, relativeError := filepath.Rel(boundary, file)
	if relativeError != nil || strings.HasPrefix(relative, "..") {
		return false
	}
	matcher, matcherError := gitignore.New(boundary)
	if matcherError != nil {
		return false
	}
	ignored, _, ignoredError := matcher.IgnoredPath(filepath.ToSlash(relative), false)
	return ignoredError == nil && ignored
}

// GitignoreDecision is GitignoreLeavesOut's answer with what it was read from, in one look: the `.gitignore` of
// boundary and of each directory down to the file's, and the repository's exclude file, each as it was found, and its
// index, "" when the reader takes none from it, which is then among IgnoreFiles. An edit to any of them changes the
// answer, and `git add -f` changes the index alone, without moving a directory a run read, so a cache replaying a run
// that left file out holds them as inputs (#r1wsj43).
type GitignoreDecision struct {
	LeavesOut   bool
	IgnoreFiles []gitignore.LookedFor
	Index       string
}

// DecideGitignore is the decision for file, below the repository whose root is boundary. It leaves nothing out and
// names nothing where GitignoreLeavesOut would be false for want of a repository or of ignore files it can read.
func DecideGitignore(boundary string, file string) GitignoreDecision {
	relative, relativeError := filepath.Rel(boundary, file)
	if !IsRepositoryRoot(boundary) || relativeError != nil || !filepath.IsLocal(relative) {
		return GitignoreDecision{}
	}
	reads := disk_reads.New()
	matcher, matcherError := gitignore.NewThrough(reads, boundary)
	if matcherError != nil {
		return GitignoreDecision{}
	}
	ignored, _, ignoredError := matcher.IgnoredPath(filepath.ToSlash(relative), false)
	if ignoredError != nil {
		return GitignoreDecision{}
	}
	decision := GitignoreDecision{LeavesOut: ignored}
	for directory := filepath.Dir(file); isWithin(directory, boundary); directory = filepath.Dir(directory) {
		decision.IgnoreFiles = gitignore.AppendLookedFor(decision.IgnoreFiles, reads,
			filepath.Join(directory, gitignore.IgnoreFileName))
		if directory == boundary {
			break
		}
	}
	marker := filepath.Join(boundary, ".git")
	if information, statError := os.Stat(marker); statError == nil {
		if excludePath, _ := gitignore.ExcludeFileOf(marker, information.IsDir()); excludePath != "" {
			decision.IgnoreFiles = gitignore.AppendLookedFor(decision.IgnoreFiles, reads, excludePath)
		}
	}
	// An index the reader takes nothing from is an input all the same, by its bytes or by its absence: a repository
	// that has never staged a file has none, and its first `git add -f` writes one.
	if matcher.IndexFallback() == nil {
		decision.Index = matcher.IndexFile()
	} else if matcher.IndexFile() != "" {
		decision.IgnoreFiles = gitignore.AppendLookedFor(decision.IgnoreFiles, reads, matcher.IndexFile())
	}
	return decision
}

// IsRepositoryRoot reports whether directory holds a `.git`, a clone's directory or a submodule's or worktree's file,
// asked as gitignore.RepositoryOf asks it, so a boundary is the repository git finds. Every reader that walks up to a
// directory's governing settings stops where this answers true.
func IsRepositoryRoot(directory string) bool {
	_, statError := os.Lstat(filepath.Join(directory, ".git"))
	return statError == nil
}

// isWithin reports whether path is directory or below it, both absolute and clean.
func isWithin(path string, directory string) bool {
	return path == directory || strings.HasPrefix(path, strings.TrimSuffix(directory, string(filepath.Separator))+
		string(filepath.Separator))
}

// relativeWhereBelow is path relative to root, slash-separated, when it is below root, and path as it is otherwise.
func relativeWhereBelow(root string, path string) string {
	relative, relativeError := filepath.Rel(root, path)
	if relativeError != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.ToSlash(relative)
}

// absoluteClean is path, which every caller hands absolute, made clean. It never resolves a relative path against the
// working directory: that is the process's, which every run in the process shares, and a run's paths are made
// absolute from its own directory before they reach here.
func absoluteClean(path string) string {
	return filepath.Clean(path)
}
