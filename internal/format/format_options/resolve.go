package format_options

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

/*
 * Which options a directory is formatted with.
 *
 * Zero config applies the detected sets and the standard format (#bfxz13m): a tree with no
 * Cohere.ts, or settings that never say how to format, formats with the standard block that
 * cohere:typescript carries. A project going its own way sets a `format` block in its own settings,
 * applied over Prettier's defaults, so `{}` means Prettier's defaults.
 *
 * Our own tiers stay unified: a chain that extends a cohere:system-inc set
 * (configuration.InOurTiers, the predicate the lint loader shares) takes its block from the Nexus tier alone, and a
 * `format` key anywhere else in it is refused, naming the file, as is a Nexus tier without the block.
 *
 * So this resolves from the Cohere.ts at the root of the repository the directory is in, the one that
 * governs it for every language (#r1wsj43), and follows its `extends` chain as the lint loader does. A
 * repository that keeps none formats with the standard format, never with a parent repository's options, and a
 * Cohere.ts in a folder between is refused by name. Outside every repository the nearest Cohere.ts walking
 * up still governs, since there is no boundary to stop at. Prettier config left behind in its old place is
 * refused wherever the walk meets it, whatever it says: cohere reads format options from Cohere.ts
 * alone. A refusal says which file and why.
 */

// ErrorPrettierConfigurationRemains is a refusal over Prettier config left where cohere no longer reads it. A
// caller walking repositories it was not asked about (a nested one, pinned to its own adoption) can
// tell this apart from a config that is wrong.
var ErrorPrettierConfigurationRemains = errors.New("Prettier config remains where cohere no longer reads it")

// prettierConfigurationFiles are Prettier's config files, from its config searcher. Any of them, or a
// package.json carrying a "prettier" key, in a directory on the walk is options left behind.
var prettierConfigurationFiles = []string{
	"package.yaml",
	".prettierrc",
	".prettierrc.json",
	".prettierrc.yaml",
	".prettierrc.yml",
	".prettierrc.json5",
	".prettierrc.js",
	"prettier.config.js",
	".prettierrc.ts",
	"prettier.config.ts",
	".prettierrc.mjs",
	"prettier.config.mjs",
	".prettierrc.mts",
	"prettier.config.mts",
	".prettierrc.cjs",
	"prettier.config.cjs",
	".prettierrc.cts",
	"prettier.config.cts",
	".prettierrc.toml",
}

// Resolution is the options a directory formats with, and where they came from.
type Resolution struct {
	Options Options

	// Source is the Cohere.ts the options were resolved from, or empty when none was found and
	// Prettier's own defaults apply. The files it extends may have written some of them.
	Source string

	// FormatIgnore is the format block's `ignore` list: paths no repository formats, written once in the
	// Nexus tier beside the options. Each pattern reads as a line of an ignore file does. Declared says
	// the block has the key at all, which is what retires Structure's PrettierIgnoreDefaults and a
	// project's .prettierignore: once the format ignore list exists, the old files may only agree with it.
	FormatIgnore         []string
	FormatIgnoreDeclared bool

	// IgnorePatterns is the chain's `ignorePatterns`, the base's first, the one list lint and the format
	// walk share. Its globs are relative to Source's directory, as lint reads them.
	IgnorePatterns []string

	// Climb is the directories asked on the way to the answer, the asked one first.
	Climb *Climb
}

// PrettierDefaults are Prettier 3's own defaults, what a project's own `format` block is applied over:
// `{}` formats with exactly these.
//
// Not the standard format: a project that writes `"format": {}` chose tab width 2, print width 80 and double
// quotes, not the standard format's 4, 120 and single.
func PrettierDefaults() Options {
	return Options{
		TabWidth:        2,
		UseTabs:         false,
		Semi:            true,
		SingleQuote:     false,
		PrintWidth:      80,
		TrailingComma:   "all",
		BracketSpacing:  true,
		BracketSameLine: false,
		ArrowParens:     "always",
		EndOfLine:       "lf",
	}
}

// Resolve finds the Cohere.ts governing directory and applies its format block over
// Prettier's defaults.
func Resolve(directory string) (Resolution, error) {
	return NewResolver().Resolve(directory)
}

// ResolveFile is the options one settings file's chain says, its own format block over those it extends, read
// whatever the file is named: what a directory holding it resolved to while that name was read. The converter that
// moves a Cohere.jsonc to Cohere.ts asks it, since the directory itself now refuses the Cohere.jsonc it moves.
func ResolveFile(path string) (Resolution, error) {
	return chainOf(path)
}

// resolved is one directory's answer, a refusal included, since a refusal is as much the answer for
// every directory below it as options are.
type resolved struct {
	resolution   Resolution
	resolveError error

	// boundary is the repository's root the answer was read at, "" outside every repository, for a plain folder
	// below it to name in its refusal.
	boundary string
}

// NewResolver starts a Resolver that remembers nothing yet.
func NewResolver() *Resolver {
	return &Resolver{byDirectory: map[string]resolved{}}
}

// chains is every settings file's resolution this process has read, keyed by the settings file, each
// kept with the contents of the files its chain was read from.
var chains = struct {
	mutex  sync.Mutex
	byPath map[string]chainEntry
}{byPath: map[string]chainEntry{}}

// chainOf is resolveChain, remembered. A remembered resolution is used only while every file of its
// chain still reads byte for byte what it was resolved from, so an edit anywhere in the chain, its
// `extends` included, is a fresh resolution. Reading a chain's few files back costs far less than
// parsing them, the settings files being small beside the rule sets they extend. A refusal is not
// remembered: it ends the run.
func chainOf(path string) (Resolution, error) {
	chains.mutex.Lock()
	entry, present := chains.byPath[path]
	chains.mutex.Unlock()
	if present && entry.stillReads() {
		return entry.resolution, nil
	}

	sources, sourcesOfError := settings_chain.SourcesOf(path, "", "")
	if sourcesOfError != nil {
		return Resolution{}, sourcesOfError
	}
	files := map[string][]byte{}
	for _, source := range settings_file.SourcesOnDisk(sources) {
		contents, readError := os.ReadFile(source)
		if readError != nil {
			return Resolution{}, readError
		}
		files[source] = contents
	}
	resolution, resolveChainError := resolveChain(path)
	if resolveChainError != nil {
		return Resolution{}, resolveChainError
	}
	chains.mutex.Lock()
	chains.byPath[path] = chainEntry{resolution: resolution, files: files}
	chains.mutex.Unlock()
	return resolution, nil
}

// NexusTierSetName is the Nexus tier as the rule set cohere carries. Every set extends it, and its
// format block is the standard format, what zero config formats with.
const NexusTierSetName = settings_file.SetPrefix + "typescript"

// isNexusTier reports whether a chain source is the Nexus tier, the set every chain of ours reaches.
func isNexusTier(source string) bool {
	return source == NexusTierSetName
}

// resolveChain reads the format block path's `extends` chain says to format with.
//
// In our tiers (configuration.InOurTiers, shared with the lint loader so a project cannot be strict for
// one reader and free for the other) it is the Nexus tier's and only the Nexus tier's: formatting is unified, so a
// `format` key anywhere else in the chain is refused, naming the file, rather than merged over it, and a Nexus tier
// without the block is refused rather than formatted with anything.
//
// Outside them (#bfxz13m), the project goes its own way: the most derived file of
// the chain with a `format` block decides, applied over Prettier's defaults, and its `ignore` is the
// format ignore list when it has one. A chain with no block formats in the standard format, the block cohere:typescript
// carries, whether or not the chain names that set.
//
// The chain is read by the lint loader's own ReadLayers rather than by a second walk of `extends` here,
// so the two readers cannot disagree about which files a configuration is made of. Its layers alone are
// read for a block: the tsconfig a project's library was found through is a source of the chain, keyed
// beside it, but no settings file.
func resolveChain(path string) (Resolution, error) {
	layers, readLayersError := settings_chain.ReadLayers(path, "", "", nil)
	if readLayersError != nil {
		return Resolution{}, readLayersError
	}
	// The project's own file first and each base after the file that extends it, as SourcesOf lists them.
	sources := make([]string, 0, len(layers))
	for index := len(layers) - 1; index >= 0; index-- {
		sources = append(sources, layers[index].Path)
	}

	blocks := make([]json.RawMessage, len(sources))
	for index, source := range sources {
		contents, sourceContentsError := settings_chain.SourceContents(source)
		if sourceContentsError != nil {
			return Resolution{}, sourceContentsError
		}
		var settings map[string]json.RawMessage
		if decodeError := json.Unmarshal(contents, &settings); decodeError != nil {
			return Resolution{}, fmt.Errorf("%s is not valid JSON: %w", source, decodeError)
		}
		blocks[index] = settings["format"]
	}

	var resolution Resolution
	if settings_file.InOurTiers(sources) {
		var nexusTier string
		var block json.RawMessage
		for index, source := range sources {
			if !isNexusTier(source) {
				if blocks[index] != nil {
					return Resolution{}, fmt.Errorf(
						"%s has a \"format\" block; formatting is unified in our tiers, and only the Nexus tier (%s) holds the format block, so remove it here",
						source,
						NexusTierSetName,
					)
				}
				continue
			}
			nexusTier = source
			if blocks[index] != nil {
				block = blocks[index]
			}
		}
		if nexusTier == "" {
			return Resolution{}, fmt.Errorf(
				"%s does not extend the Nexus tier (%s), which holds the format block, so it does not say how to format",
				path,
				NexusTierSetName,
			)
		}
		if block == nil {
			return Resolution{}, fmt.Errorf(
				"%s, the Nexus tier %s extends, has no \"format\" block, so the chain does not say how to format",
				nexusTier,
				path,
			)
		}
		var blockResolutionError error
		resolution, blockResolutionError = blockResolution(nexusTier, block)
		if blockResolutionError != nil {
			return Resolution{}, blockResolutionError
		}
	} else {
		var standardResolutionError error
		resolution, standardResolutionError = standardResolution()
		if standardResolutionError != nil {
			return Resolution{}, standardResolutionError
		}
		// SourcesOf lists the project's own file first and each base after the file that extends it, so the
		// first block found is the most derived.
		for index := range sources {
			if blocks[index] == nil || isNexusTier(sources[index]) {
				continue
			}
			own, blockResolutionError := blockResolution(sources[index], blocks[index])
			if blockResolutionError != nil {
				return Resolution{}, blockResolutionError
			}
			resolution.Options = own.Options
			if own.FormatIgnoreDeclared {
				resolution.FormatIgnore = own.FormatIgnore
			}
			break
		}
	}

	resolution.Source = path
	var ignorePatternsOfError error
	resolution.IgnorePatterns, ignorePatternsOfError = settings_chain.IgnorePatternsOf(path)
	if ignorePatternsOfError != nil {
		return Resolution{}, ignorePatternsOfError
	}
	return resolution, nil
}

// StandardOptions are the standard format's options, read from the block cohere:typescript carries, what zero config
// formats with, for a program that writes files a format check reads and has no directory of its own to resolve them
// from: a generator (see native.FormatStandard). It reads a set, so it needs the carried sets installed; a printer's
// test that installs none formats with format_testing.StandardForPrinterTests, which native's tests hold equal to it.
func StandardOptions() (Options, error) {
	resolution, standardResolutionError := standardResolution()
	if standardResolutionError != nil {
		return Options{}, standardResolutionError
	}
	return resolution.Options, nil
}

// standardResolution is the standard format and ignore list, from the block cohere:typescript carries: what
// zero config formats with. It names no Source, since no settings file chose it.
func standardResolution() (Resolution, error) {
	contents, sourceContentsError := settings_chain.SourceContents(NexusTierSetName)
	if sourceContentsError != nil {
		return Resolution{}, sourceContentsError
	}
	var settings map[string]json.RawMessage
	if decodeError := json.Unmarshal(contents, &settings); decodeError != nil {
		return Resolution{}, fmt.Errorf("%s is not valid JSON: %w", NexusTierSetName, decodeError)
	}
	block, present := settings["format"]
	if !present {
		return Resolution{}, fmt.Errorf(
			"%s carries no \"format\" block, so cohere has no standard format",
			NexusTierSetName,
		)
	}
	resolution, blockResolutionError := blockResolution(NexusTierSetName, block)
	if blockResolutionError != nil {
		return Resolution{}, blockResolutionError
	}
	// The standard block always declares its list, an empty one included, so the walk never treats zero config as
	// a chain that forgot to say.
	resolution.FormatIgnoreDeclared = true
	return resolution, nil
}

// blockResolution is one format block applied over Prettier's defaults, with its `ignore` list.
func blockResolution(source string, block json.RawMessage) (Resolution, error) {
	options, applyFormatBlockError := applyFormatBlock(source, block, PrettierDefaults())
	if applyFormatBlockError != nil {
		return Resolution{}, applyFormatBlockError
	}
	resolution := Resolution{Options: options}

	var keys map[string]json.RawMessage
	if decodeError := json.Unmarshal(block, &keys); decodeError != nil {
		return Resolution{}, fmt.Errorf("%s: the \"format\" block is not a JSON object: %w", source, decodeError)
	}
	if raw, present := keys["ignore"]; present {
		if decodeError := json.Unmarshal(raw, &resolution.FormatIgnore); decodeError != nil {
			return Resolution{}, fmt.Errorf(
				"%s: the format block's \"ignore\" is not a list of patterns: %w",
				source,
				decodeError,
			)
		}
		resolution.FormatIgnoreDeclared = true
	}
	return resolution, nil
}

// prettierConfigurationIn names the Prettier config in a directory, if any: a package.json carrying a
// "prettier" key, or one of Prettier's config files. It says whether there is one, then whether a package.json is
// there.
func prettierConfigurationIn(directory string) (string, bool, bool, error) {
	manifestPath := filepath.Join(directory, "package.json")
	contents, readError := os.ReadFile(manifestPath)
	holdsManifest := !errors.Is(readError, os.ErrNotExist)
	if readError == nil {
		var manifest map[string]json.RawMessage
		if decodeError := json.Unmarshal(contents, &manifest); decodeError != nil {
			return "", false, holdsManifest, fmt.Errorf("%s is not valid JSON: %w", manifestPath, decodeError)
		}
		if _, present := manifest["prettier"]; present {
			return manifestPath + " (its \"prettier\" key)", true, holdsManifest, nil
		}
	}
	for _, candidate := range prettierConfigurationFiles {
		path := filepath.Join(directory, candidate)
		if _, statError := os.Stat(path); statError == nil {
			return path, true, holdsManifest, nil
		}
	}
	return "", false, holdsManifest, nil
}

// BlockKey is one key the format block accepts. The table is the decoder itself, and the settings
// schema (internal/settings/schema) is generated from it, so neither can learn a key the other lacks.
type BlockKey struct {
	Name string

	// Type is the key's JSON type: "integer", "boolean", "string", or "array" of patterns.
	Type string

	// Enum is the values a string key takes, when they are fixed. endOfLine's is enforced here; the
	// others are Prettier's, which the printers implement and nothing else.
	Enum []string

	// Decode decodes the key's value into the field it sets, nil for a key resolveChain reads itself.
	Decode func(options *Options, value json.RawMessage) error
}

// BlockKeys is every key of the format block, in the order the reference documents them.
var BlockKeys = []BlockKey{
	{
		Name: "printWidth",
		Type: "integer",
		Decode: func(options *Options, value json.RawMessage) error {
			return json.Unmarshal(value, &options.PrintWidth)
		},
	},
	{
		Name: "tabWidth",
		Type: "integer",
		Decode: func(options *Options, value json.RawMessage) error {
			return json.Unmarshal(value, &options.TabWidth)
		},
	},
	{
		Name: "useTabs",
		Type: "boolean",
		Decode: func(options *Options, value json.RawMessage) error {
			return json.Unmarshal(value, &options.UseTabs)
		},
	},
	{
		Name: "semi",
		Type: "boolean",
		Decode: func(options *Options, value json.RawMessage) error {
			return json.Unmarshal(value, &options.Semi)
		},
	},
	{
		Name: "singleQuote",
		Type: "boolean",
		Decode: func(options *Options, value json.RawMessage) error {
			return json.Unmarshal(value, &options.SingleQuote)
		},
	},
	{
		Name: "trailingComma",
		Type: "string",
		Enum: []string{"all", "es5", "none"},
		Decode: func(options *Options, value json.RawMessage) error {
			return json.Unmarshal(value, &options.TrailingComma)
		},
	},
	{
		Name: "bracketSpacing",
		Type: "boolean",
		Decode: func(options *Options, value json.RawMessage) error {
			return json.Unmarshal(value, &options.BracketSpacing)
		},
	},
	{
		Name: "bracketSameLine",
		Type: "boolean",
		Decode: func(options *Options, value json.RawMessage) error {
			return json.Unmarshal(value, &options.BracketSameLine)
		},
	},
	{
		Name: "arrowParens",
		Type: "string",
		Enum: []string{"always", "avoid"},
		Decode: func(options *Options, value json.RawMessage) error {
			return json.Unmarshal(value, &options.ArrowParens)
		},
	},
	{
		Name: "endOfLine",
		Type: "string",
		Enum: []string{"lf"},
		Decode: func(options *Options, value json.RawMessage) error {
			return json.Unmarshal(value, &options.EndOfLine)
		},
	},
	{Name: "ignore", Type: "array"},
}

func blockKeyNamed(name string) (BlockKey, bool) {
	for _, key := range BlockKeys {
		if key.Name == name {
			return key, true
		}
	}
	return BlockKey{}, false
}

// applyFormatBlock decodes one format block over the options given, refusing any key it would have to
// ignore.
func applyFormatBlock(path string, raw json.RawMessage, over Options) (Options, error) {
	var block map[string]json.RawMessage
	if decodeError := json.Unmarshal(raw, &block); decodeError != nil {
		return Options{}, fmt.Errorf("%s: the \"format\" block is not a JSON object: %w", path, decodeError)
	}

	applied := over
	options := &applied

	keys := make([]string, 0, len(block))
	for key := range block {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		value := block[key]
		blockKey, known := blockKeyNamed(key)
		if known && blockKey.Decode == nil {
			// The format ignore list rides in the format block but is no printing option: resolveChain
			// reads it.
			continue
		}
		if !known {
			return Options{}, fmt.Errorf(
				"%s: format option %q is not one cohere applies; add it to Options rather than formatting without it",
				path,
				key,
			)
		}
		if decodeError := blockKey.Decode(options, value); decodeError != nil {
			return Options{}, fmt.Errorf("%s: format option %q: %w", path, key, decodeError)
		}
	}

	if options.EndOfLine != "lf" {
		return Options{}, fmt.Errorf("%s sets endOfLine %q; only \"lf\" is supported", path, options.EndOfLine)
	}
	return applied, nil
}
