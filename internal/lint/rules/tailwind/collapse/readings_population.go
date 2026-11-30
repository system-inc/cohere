package tailwind

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
)

// The populations of the readings oracle: every class whose reading, Tailwind's `{order, count}`, a test
// compares against, built here in Go so a test generates its own population and reads only the answers
// from testdata (#1mcvp3r).
//
// Ten fixtures once asked Tailwind that one question, each for a population of its own, and no answer
// differed between them. Each population was a pattern: the registry `getClassList()` advertises, and
// roots times a fixed list of shapes, or the classes a repository's tree writes. The patterns are written
// once, here, and tools/generate_readings asks Tailwind about their union, once per theme. The generator
// also builds every population again in Node from Tailwind's own `getClassList()` and `parseCandidate()`,
// and the corpus from the same tree, and fails unless the two agree class for class and in order, so the
// question asked of Tailwind is never smaller than the one these build.
//
// Built in a package file rather than a test file because the generator builds them too, and it cannot
// import a test.

// ReadingsPopulationNames are the populations a readings oracle may hold, in the order their union is
// built: a class keeps the place of the first population that holds it.
var ReadingsPopulationNames = []string{
	"registry", "descriptor", "wave1", "wave2b", "wave2c", "wave3", "wave4", "wave5", "corpus",
}

// ReadingsWave is one wave of framework roots and the shapes asked of each: its registry classes,
// the root with each suffix, and the negatives.
type ReadingsWave struct {
	// Name is the population's name, `wave1` and on.
	Name string `json:"name"`
	// Roots are the functional roots the wave's table holds, in the order its cases are listed.
	Roots []string `json:"roots"`
	// Suffixes are appended to each root, `''` asking the bare root.
	Suffixes []string `json:"suffixes"`
	// Negatives are appended to `-root`.
	Negatives []string `json:"negatives"`
}

// readingsSuffixesBase are the probe suffixes waves 2b on share: the bare root, the integers and names a
// table may hold, an arbitrary length and variable, the decimals that separate one bare-value predicate
// from another, and a modifier.
var readingsSuffixesBase = []string{
	"",
	"-4",
	"-0",
	"-1",
	"-50",
	"-90",
	"-100",
	"-sm",
	"-none",
	"-linear",
	"-[3px]",
	"-[var(--a)]",
	"-2.5",
	"-1.3",
	"/50",
}

// readingsSuffixesFractions add the fractions a ratio or a span reads, and one with a decimal numerator.
var readingsSuffixesFractions = []string{"-16/9", "-3/2", "-1.3/2", "-7/3"}

// readingsSuffixesSpacing are waves 4 and 5's shapes: the shared ones, the fractions, and the colour and
// spacing values their roots read. `-2.5` is listed twice, as the wave scripts listed it, and asked once.
var readingsSuffixesSpacing = concatenateReadingsSuffixes(readingsSuffixesBase, readingsSuffixesFractions, []string{
	"-red-500", "-current", "-transparent", "-px", "-0.5", "-2.5", "-full", "-3", "-2", "-8",
})

// ReadingsWaves are the six waves, their roots and shapes as generate_functional's wave scripts
// listed them. Wave 1's suffixes are its own: it was written before the shared list, and `-2.5` and
// `-1.3` were added to it when swapping opacity's predicate for the integer one survived.
var ReadingsWaves = []ReadingsWave{
	{
		Name: "wave1",
		Roots: []string{
			"align", "animate", "bg-position", "bg-size", "col", "col-end", "col-start", "columns", "contain",
			"cursor", "delay", "font-features", "grow", "list", "list-image", "mask-position", "mask-radial-at",
			"mask-size", "object", "opacity", "order", "origin", "outline-offset", "perspective",
			"perspective-origin", "row", "row-end", "row-start", "shrink", "tab", "will-change", "z", "zoom",
		},
		Suffixes: []string{
			"",
			"-4",
			"-0",
			"-1",
			"-auto",
			"-none",
			"-[3px]",
			"-[var(--a)]",
			"-1/2",
			"/50",
			"-2.5",
			"-1.3",
		},
		Negatives: []string{"-1", "-4"},
	},
	{
		Name: "wave2b",
		Roots: []string{
			"backdrop-blur", "backdrop-brightness", "backdrop-contrast", "backdrop-grayscale", "backdrop-hue-rotate",
			"backdrop-invert", "backdrop-opacity", "backdrop-saturate", "backdrop-sepia", "blur", "brightness",
			"contrast", "ease", "grayscale", "hue-rotate", "invert", "saturate", "sepia", "skew", "skew-x", "skew-y",
		},
		Suffixes:  readingsSuffixesBase,
		Negatives: []string{"-3"},
	},
	{
		Name: "wave2c",
		Roots: []string{
			"aspect", "auto-cols", "auto-rows", "col-span", "content", "divide-x", "divide-y", "font-stretch",
			"grid-cols", "grid-rows", "line-clamp", "mask-conic", "mask-linear", "mask-radial", "row-span",
			"tracking", "transition", "underline-offset",
		},
		Suffixes:  concatenateReadingsSuffixes(readingsSuffixesBase, readingsSuffixesFractions),
		Negatives: []string{"-3"},
	},
	{
		Name: "wave3",
		Roots: []string{
			"@container", "backdrop-filter", "bg", "bg-conic", "bg-linear", "bg-radial", "decoration", "drop-shadow",
			"duration", "fill", "filter", "flex", "font", "inset-ring", "inset-shadow", "mask", "outline", "ring",
			"ring-offset", "rotate", "scale", "shadow", "stroke", "text", "text-shadow", "transform",
		},
		Suffixes: concatenateReadingsSuffixes(readingsSuffixesBase, readingsSuffixesFractions, []string{
			"-red-500", "-red-500/50", "-current", "-inherit", "-transparent", "-xs", "-2xl", "-md", "-lg/none",
		}),
		Negatives: []string{"-3"},
	},
	{
		Name: "wave4",
		Roots: []string{
			"accent", "basis", "border-spacing", "border-spacing-x", "border-spacing-y", "caret", "divide", "gap",
			"gap-x", "gap-y", "indent", "leading", "placeholder", "scrollbar-thumb", "scrollbar-track", "size",
			"space-x", "space-y", "translate", "translate-x", "translate-y", "translate-z",
		},
		Suffixes:  readingsSuffixesSpacing,
		Negatives: []string{"-3"},
	},
	{
		Name: "wave5",
		Roots: []string{
			"block", "bottom", "end", "flex-grow", "flex-shrink", "h", "inline", "inset", "inset-be", "inset-bs",
			"inset-e", "inset-s", "inset-x", "inset-y", "left", "m", "max-block", "max-h", "max-inline", "max-w",
			"max-w-screen", "mb", "mbe", "mbs", "me", "min-block", "min-h", "min-inline", "min-w", "ml", "mr", "ms",
			"mt", "mx", "my", "p", "pb", "pbe", "pbs", "pe", "pl", "pr", "ps", "pt", "px", "py", "right", "rotate-x",
			"rotate-y", "rotate-z", "rounded", "rounded-b", "rounded-bl", "rounded-br", "rounded-e", "rounded-ee",
			"rounded-es", "rounded-l", "rounded-r", "rounded-s", "rounded-se", "rounded-ss", "rounded-t",
			"rounded-tl", "rounded-tr", "scale-x", "scale-y", "scale-z", "scroll-m", "scroll-mb", "scroll-mbe",
			"scroll-mbs", "scroll-me", "scroll-ml", "scroll-mr", "scroll-ms", "scroll-mt", "scroll-mx", "scroll-my",
			"scroll-p", "scroll-pb", "scroll-pbe", "scroll-pbs", "scroll-pe", "scroll-pl", "scroll-pr", "scroll-ps",
			"scroll-pt", "scroll-px", "scroll-py", "start", "top", "w",
		},
		Suffixes:  readingsSuffixesSpacing,
		Negatives: []string{"-3"},
	},
}

// concatenateReadingsSuffixes joins suffix lists into a new one.
func concatenateReadingsSuffixes(lists ...[]string) []string {
	var joined []string
	for _, list := range lists {
		joined = append(joined, list...)
	}
	return joined
}

// ReadingsDescriptorArbitraryShapes are the arbitrary values asked of every functional root, the
// population that separates one root's type ordering from another's: `[3px]` is a length and a
// position, `[red]` a colour and a family name, and an annotated value is inferred on what remains.
var ReadingsDescriptorArbitraryShapes = []string{
	"[3px]", "[red]", "[16/9]", "[50%]", "[2]", "[0.5]", "[var(--a)]", "[url(a.png)]", "[color:var(--a)]",
	"[length:3px]", "[url:x]", "[position:top]", "[image:none]", "[1fr]", "[calc(1px+2px)]", "[#fff]",
	"[oklch(0.5_0.2_30)]", "[serif]", "[45deg]", "[3px]/50", "[3px]/none", "[3px]/[0.5]", "[red]/50", "[red]/none",
	"[var(--a)]/[var(--b)]",
}

// ReadingsDescriptorBareShapes are the bare values asked of every functional root.
var ReadingsDescriptorBareShapes = []string{
	"4", "full", "none", "bold", "current", "inherit", "transparent", "25%", "1/2", "sm", "auto", "0",
}

// ReadingsDescriptorProperties are arbitrary properties, which are no utility at all and take the
// other branch of the lookup.
var ReadingsDescriptorProperties = []string{
	"[font:inherit]",
	"[color:red]",
	"[--custom:1]",
	"[display:flex]",
	"[nonsense:1]",
}

// ReadingsDescriptorModifierStride is how often the descriptor population samples a modifier the class
// list offers: every eleventh of the walk, a stride rather than a random sample so the population is
// the same on every run.
const ReadingsDescriptorModifierStride = 11

// readingsNumericModifier is a modifier that is a number, which the registry's themed probe skips.
var readingsNumericModifier = regexp.MustCompile(`^\d+$`)

// ReadingsRegistryPopulation is the registry, as the class-order differential asks it: every class the
// class list holds, in upstream's order, and after each one that takes modifiers a probe per modifier
// axis. `/50` is the alpha axis, `/[var(--a)]` reaches it through the parser's arbitrary branch, and
// the first modifier that is not a number is the themed axis; the bare class is the absent one.
func ReadingsRegistryPopulation(list []ClassListEntry) []string {
	population := newReadingsSet()
	for _, entry := range list {
		population.add(entry.Name)
		if len(entry.Modifiers) == 0 {
			continue
		}
		population.add(entry.Name + "/50")
		population.add(entry.Name + "/[var(--a)]")
		for _, modifier := range entry.Modifiers {
			if !readingsNumericModifier.MatchString(modifier) {
				population.add(entry.Name + "/" + modifier)
				break
			}
		}
	}
	return population.classes
}

// ReadingsDescriptorPopulation is the descriptor lookup's population: the class list's names, every
// eleventh modifier its walk offers, and every functional root those reach asked with each arbitrary
// and bare shape, bare, and with `/50`, plus the arbitrary properties, sorted as JavaScript sorts
// strings.
//
// A root is found the way the descriptor generator found it, by parsing each class and the class with
// `-4` after it and keeping a functional candidate's root.
func ReadingsDescriptorPopulation(list []ClassListEntry, system DesignSystem) []string {
	classes := newReadingsSet()
	var modifierClasses []string
	for _, entry := range list {
		classes.add(entry.Name)
		for _, modifier := range entry.Modifiers {
			modifierClasses = append(modifierClasses, entry.Name+"/"+modifier)
		}
	}
	for index := 0; index < len(modifierClasses); index += ReadingsDescriptorModifierStride {
		classes.add(modifierClasses[index])
	}

	roots := newReadingsSet()
	for _, className := range classes.classes {
		for _, probe := range []string{className, className + "-4"} {
			if root, isFunctional := readingsFunctionalRoot(probe, system); isFunctional {
				roots.add(root)
			}
		}
	}
	for _, root := range roots.classes {
		for _, shape := range ReadingsDescriptorArbitraryShapes {
			classes.add(root + "-" + shape)
		}
		for _, shape := range ReadingsDescriptorBareShapes {
			classes.add(root + "-" + shape)
		}
		classes.add(root)
		classes.add(root + "/50")
	}
	for _, property := range ReadingsDescriptorProperties {
		classes.add(property)
	}

	sorted := append([]string(nil), classes.classes...)
	sortAsJavaScriptStrings(sorted)
	return sorted
}

// ReadingsWaveCase is one class a wave asks about, under the root it was asked for.
type ReadingsWaveCase struct {
	Root      string `json:"root"`
	ClassName string `json:"className"`
	// FromRegistry is whether the class list offers the class under this root, rather than a suffix or a
	// negative inventing it. A table answering an invented class Tailwind declines costs nothing; one
	// answering a listed class Tailwind declines is a reading made up.
	FromRegistry bool `json:"fromRegistry"`
}

// ReadingsWavePopulation is a wave's cases: for each root in order, the class list's classes that parse
// to a functional candidate on it, in upstream's order, then the root with each suffix and the
// negatives, each class once per root.
func ReadingsWavePopulation(wave ReadingsWave, list []ClassListEntry, system DesignSystem) []ReadingsWaveCase {
	isWaveRoot := make(map[string]bool, len(wave.Roots))
	for _, root := range wave.Roots {
		isWaveRoot[root] = true
	}
	registryByRoot := map[string][]string{}
	for _, entry := range list {
		if root, isFunctional := readingsFunctionalRoot(entry.Name, system); isFunctional && isWaveRoot[root] {
			registryByRoot[root] = append(registryByRoot[root], entry.Name)
		}
	}

	var cases []ReadingsWaveCase
	for _, root := range wave.Roots {
		names := newReadingsSet()
		listed := map[string]bool{}
		for _, className := range registryByRoot[root] {
			names.add(className)
			listed[className] = true
		}
		for _, suffix := range wave.Suffixes {
			names.add(root + suffix)
		}
		for _, negative := range wave.Negatives {
			names.add("-" + root + negative)
		}
		for _, className := range names.classes {
			cases = append(cases, ReadingsWaveCase{Root: root, ClassName: className, FromRegistry: listed[className]})
		}
	}
	return cases
}

// readingsCorpusDepth is how many directories below its root the corpus scan descends, the depth
// generate_descriptors' extractor scans a repository to.
const readingsCorpusDepth = 8

// readingsCorpusClassAttribute is the attribute the corpus is read from. A regexp rather than a parser,
// as the extractor reads it: it misses template literals and `clsx` calls, and what it finds is the same
// sample of the classes a repository writes on every run.
var readingsCorpusClassAttribute = regexp.MustCompile(`className="([^"]*)"`)

// ReadingsCorpusPopulation is a repository's corpus, the classes it writes: every distinct class a
// `className="..."` attribute holds in the `.tsx` and `.ts` files under root, split on JavaScript's `\s`,
// sorted as JavaScript sorts strings. Directories whose names start with `.`, and `node_modules`, are
// skipped, and the scan stops readingsCorpusDepth directories down.
//
// It is the population that carries Tailwind's nulls, classes a repository writes that compile to
// nothing, which the registry never holds. Built from the tree itself rather than recorded, so the
// tree is the one copy of its class names.
func ReadingsCorpusPopulation(root string) ([]string, error) {
	classes := newReadingsSet()
	if scanError := scanReadingsCorpus(root, 0, classes); scanError != nil {
		return nil, scanError
	}
	sorted := append([]string(nil), classes.classes...)
	sortAsJavaScriptStrings(sorted)
	return sorted, nil
}

// scanReadingsCorpus adds the classes of one directory of the corpus, and of those below it.
//
// A directory or file that cannot be read fails the scan, where the extractor's Node scan passes over
// it: a corpus missing a file is a smaller question, and readings.mjs would refuse it anyway.
func scanReadingsCorpus(directory string, depth int, classes *readingsSet) error {
	if depth > readingsCorpusDepth {
		return nil
	}
	entries, readDirectoryError := os.ReadDir(directory)
	if readDirectoryError != nil {
		return fmt.Errorf("read the corpus: %w", readDirectoryError)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") || entry.Name() == "node_modules" {
			continue
		}
		path := filepath.Join(directory, entry.Name())
		if entry.IsDir() {
			if scanError := scanReadingsCorpus(path, depth+1, classes); scanError != nil {
				return scanError
			}
			continue
		}
		if !strings.HasSuffix(entry.Name(), ".tsx") && !strings.HasSuffix(entry.Name(), ".ts") {
			continue
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return fmt.Errorf("read the corpus: %w", readError)
		}
		for _, match := range readingsCorpusClassAttribute.FindAllSubmatch(contents, -1) {
			for _, className := range strings.FieldsFunc(string(match[1]), isJavaScriptSpace) {
				classes.add(className)
			}
		}
	}
	return nil
}

// ReadingsPopulations are the named populations built over one design system, and their union.
type ReadingsPopulations struct {
	// Registry, Descriptor and Corpus are those populations, nil when not asked for.
	Registry   []string
	Descriptor []string
	Corpus     []string
	// Waves are each wave asked for, by name.
	Waves map[string][]ReadingsWaveCase
	// Union is every class of them, each once, in the order of ReadingsPopulationNames: a class keeps the
	// place of the first population that holds it. It is what a readings oracle answers.
	Union []string
}

// BuildReadingsPopulations builds the named populations over a design system, and their union. corpusRoot
// is the tree the corpus population is read from, and may be empty when that population is not asked for.
func BuildReadingsPopulations(
	system *LoadedDesignSystem,
	names []string,
	corpusRoot string,
) (ReadingsPopulations, error) {
	list := ClassListInUpstreamOrder(BuildClassList(system))
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		wanted[name] = true
	}

	populations := ReadingsPopulations{Waves: map[string][]ReadingsWaveCase{}}
	union := newReadingsSet()
	for _, name := range ReadingsPopulationNames {
		if !wanted[name] {
			continue
		}
		delete(wanted, name)
		switch name {
		case "registry":
			populations.Registry = ReadingsRegistryPopulation(list)
			union.addAll(populations.Registry)
		case "descriptor":
			populations.Descriptor = ReadingsDescriptorPopulation(list, system)
			union.addAll(populations.Descriptor)
		case "corpus":
			if corpusRoot == "" {
				return ReadingsPopulations{}, fmt.Errorf("the corpus population is asked for with no corpus root")
			}
			corpus, corpusError := ReadingsCorpusPopulation(corpusRoot)
			if corpusError != nil {
				return ReadingsPopulations{}, corpusError
			}
			populations.Corpus = corpus
			union.addAll(populations.Corpus)
		default:
			for _, wave := range ReadingsWaves {
				if wave.Name != name {
					continue
				}
				populations.Waves[name] = ReadingsWavePopulation(wave, list, system)
				for _, waveCase := range populations.Waves[name] {
					union.add(waveCase.ClassName)
				}
			}
		}
	}
	for name := range wanted {
		return ReadingsPopulations{}, fmt.Errorf(
			"%q is no readings population; the populations are %v", name, ReadingsPopulationNames)
	}
	populations.Union = union.classes
	return populations, nil
}

// ReadingsPopulationSha256 is the digest a readings oracle records of the classes it answers: the
// SHA-256, in hex, of the classes a line each. A test that builds the population again and finds another
// digest is reading answers recorded for other classes, and fails rather than pairing them by place.
func ReadingsPopulationSha256(classes []string) string {
	var lines strings.Builder
	for _, className := range classes {
		lines.WriteString(className)
		lines.WriteString("\n")
	}
	sum := sha256.Sum256([]byte(lines.String()))
	return hex.EncodeToString(sum[:])
}

// readingsFunctionalRoot is the root of a class's first candidate when that candidate is functional,
// the parse the population generators asked Tailwind for.
func readingsFunctionalRoot(className string, system DesignSystem) (string, bool) {
	candidates := ParseCandidate(className, system)
	if len(candidates) == 0 || candidates[0].Kind != ParsedCandidateKindFunctional || candidates[0].Root == "" {
		return "", false
	}
	return candidates[0].Root, true
}

// sortAsJavaScriptStrings sorts as Array.prototype.sort sorts strings with no comparator: by UTF-16
// code unit, which differs from byte order only past the Basic Multilingual Plane.
func sortAsJavaScriptStrings(values []string) {
	units := make(map[string][]uint16, len(values))
	for _, value := range values {
		units[value] = utf16.Encode([]rune(value))
	}
	sort.SliceStable(values, func(left, right int) bool {
		leftUnits, rightUnits := units[values[left]], units[values[right]]
		for index := 0; index < len(leftUnits) && index < len(rightUnits); index++ {
			if leftUnits[index] != rightUnits[index] {
				return leftUnits[index] < rightUnits[index]
			}
		}
		return len(leftUnits) < len(rightUnits)
	})
}
