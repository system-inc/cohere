package tailwind

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/lint/rules/tailwind/vendored"
	"github.com/system-inc/cohere/internal/testing/recorded"
	"github.com/system-inc/cohere/internal/testing/repository"
)

// The readings oracle: Tailwind's reading, `{order, count}`, for every class of the populations a theme's
// tests ask about, recorded once per theme by tools/generate_readings (#1mcvp3r). It records no class
// name. A test builds the population again with BuildReadingsPopulations, checks the digest, and pairs
// each answer with its class by place.

// readingsOracleThemes are the themes a readings oracle is recorded for, each kept as parts under
// testdata/readings_<theme>.
var readingsOracleThemes = []string{"public", "planted"}

// readingsOracleReading is one reading as the oracle records it.
type readingsOracleReading struct {
	Order []int `json:"order"`
	Count int   `json:"count"`
}

// readingsOracleDocument is a theme's oracle as recorded.
type readingsOracleDocument struct {
	TailwindVersion string                  `json:"tailwindVersion"`
	GroundTruth     string                  `json:"groundTruth"`
	EntryPoint      string                  `json:"entryPoint"`
	Populations     []string                `json:"populations"`
	Classes         int                     `json:"classes"`
	ClassesSha256   string                  `json:"classesSha256"`
	Readings        []readingsOracleReading `json:"readings"`
	Answers         [][2]int                `json:"answers"`
}

// readingsOracle is a theme's oracle paired with the populations it answers.
type readingsOracle struct {
	document    readingsOracleDocument
	populations ReadingsPopulations
	// answers holds each class's index into document.Readings, -1 for a class Tailwind compiles to nothing.
	answers map[string]int
}

// reading is Tailwind's reading of a class, nil when Tailwind compiles it to nothing, and whether the
// oracle asked about it at all.
func (oracle readingsOracle) reading(className string) (*readingsOracleReading, bool) {
	index, isAsked := oracle.answers[className]
	if !isAsked || index < 0 {
		return nil, isAsked
	}
	return &oracle.document.Readings[index], true
}

// readingsOracles are the oracles, each loaded once for the whole package. Not per test: pairing an oracle
// builds its theme's every population, the public descriptor population alone 64,151 classes parsed twice,
// and a dozen tests read the public oracle. What is shared is read-only once built, and each test still
// loads the design system it compares on through oracleSystem.
var readingsOracles = map[string]func() (readingsOracle, error){
	"public":  sync.OnceValues(func() (readingsOracle, error) { return pairReadingsOracle("public") }),
	"planted": sync.OnceValues(func() (readingsOracle, error) { return pairReadingsOracle("planted") }),
}

// loadReadingsOracle is a theme's oracle, failing the test when it does not pair with its population.
func loadReadingsOracle(test *testing.T, theme string) readingsOracle {
	test.Helper()
	load, hasOracle := readingsOracles[theme]
	if !hasOracle {
		test.Fatalf("no readings oracle is recorded for %s", theme)
	}
	oracle, loadError := load()
	if loadError != nil {
		test.Fatal(loadError)
	}
	return oracle
}

// pairReadingsOracle reads a theme's oracle, builds its populations again over the design system it was
// recorded on, and pairs the two, refusing unless the populations are the ones the answers are for.
func pairReadingsOracle(theme string) (readingsOracle, error) {
	contents, joinError := recorded.Join(filepath.Join("testdata", "readings_"+theme))
	if joinError != nil {
		return readingsOracle{}, fmt.Errorf("read readings_%s: %w", theme, joinError)
	}
	var document readingsOracleDocument
	if decodeError := json.Unmarshal(contents, &document); decodeError != nil {
		return readingsOracle{}, fmt.Errorf("decode readings_%s: %w", theme, decodeError)
	}
	if document.TailwindVersion != vendored.TailwindVersion {
		return readingsOracle{}, fmt.Errorf("readings_%s was recorded from Tailwind %s and this port targets %s",
			theme, document.TailwindVersion, vendored.TailwindVersion)
	}
	root, rootError := repository.Root()
	if rootError != nil {
		return readingsOracle{}, rootError
	}
	packageRoot, packageRootError := vendored.TailwindPackageRoot()
	if packageRootError != nil {
		return readingsOracle{}, packageRootError
	}
	system, loadError := LoadDesignSystem(LoadOptions{
		EntryPoint:          filepath.Join(root, filepath.FromSlash(document.EntryPoint)),
		TailwindPackageRoot: packageRoot,
	})
	if loadError != nil {
		return readingsOracle{}, fmt.Errorf("readings_%s: load %s: %w", theme, document.EntryPoint, loadError)
	}
	populations, populationError := BuildReadingsPopulations(system, document.Populations)
	if populationError != nil {
		return readingsOracle{}, fmt.Errorf("readings_%s: %w", theme, populationError)
	}
	classes := populations.Union
	if len(classes) != document.Classes || ReadingsPopulationSha256(classes) != document.ClassesSha256 {
		return readingsOracle{}, fmt.Errorf(
			"readings_%s answers %d classes digesting to %s, and its populations %v build %d digesting to %s: "+
				"regenerate it with tools/generate_readings",
			theme, document.Classes, document.ClassesSha256, document.Populations, len(classes),
			ReadingsPopulationSha256(classes))
	}

	answers := make(map[string]int, len(classes))
	place := 0
	for _, run := range document.Answers {
		index, length := run[0], run[1]
		if index < -1 || index >= len(document.Readings) || length < 1 {
			return readingsOracle{}, fmt.Errorf("readings_%s holds the run %v, which names no reading", theme, run)
		}
		for ; length > 0; length-- {
			if place >= len(classes) {
				return readingsOracle{}, fmt.Errorf("readings_%s answers more than its %d classes", theme, len(classes))
			}
			answers[classes[place]] = index
			place++
		}
	}
	if place != len(classes) {
		return readingsOracle{}, fmt.Errorf("readings_%s answers %d of its %d classes", theme, place, len(classes))
	}
	return readingsOracle{document: document, populations: populations, answers: answers}, nil
}

// readingsWave is a wave's cases from the public oracle, each with Tailwind's reading, in the shape the
// wave tests compare.
type readingsWave struct {
	EntryPoint string
	RootCount  int
	CaseCount  int
	Answered   int
	Cases      []readingsWaveCase
}

// readingsWaveCase is one class a wave asks about, under its root, with Tailwind's reading of it.
type readingsWaveCase struct {
	Root         string
	ClassName    string
	FromRegistry bool
	Reading      *readingsOracleReading
}

// loadReadingsWave is the named wave over the public theme. cases is how many the wave holds, the guard
// against a shortened shape list: ReadingsWaves is now the only place a wave's roots and suffixes are
// written, so a list that lost an entry would otherwise pass as a smaller comparison.
func loadReadingsWave(test *testing.T, name string, cases int) readingsWave {
	test.Helper()
	oracle := loadReadingsOracle(test, "public")
	built, isBuilt := oracle.populations.Waves[name]
	if !isBuilt {
		test.Fatalf("the public readings oracle answers no %s", name)
	}
	if len(built) != cases {
		test.Fatalf("%s holds %d cases and its roots and suffixes made %d when they were moved into Go; "+
			"a shortened shape list asks Tailwind a smaller question", name, len(built), cases)
	}

	wave := readingsWave{EntryPoint: oracle.document.EntryPoint, CaseCount: len(built)}
	roots := map[string]bool{}
	for _, waveCase := range built {
		reading, isAsked := oracle.reading(waveCase.ClassName)
		if !isAsked {
			test.Fatalf("%s asks about %q and the oracle does not", name, waveCase.ClassName)
		}
		if reading != nil {
			wave.Answered++
		}
		roots[waveCase.Root] = true
		wave.Cases = append(wave.Cases, readingsWaveCase{
			Root:         waveCase.Root,
			ClassName:    waveCase.ClassName,
			FromRegistry: waveCase.FromRegistry,
			Reading:      reading,
		})
	}
	wave.RootCount = len(roots)
	if wave.Answered == 0 || wave.Answered == wave.CaseCount {
		test.Fatalf("%s has %d of %d cases answered, so one side of the comparison is empty",
			name, wave.Answered, wave.CaseCount)
	}
	return wave
}

// TestReadingsOracleAnswersItsPopulation holds each theme's oracle to the population its tests build: the
// same classes by digest, every one answered, and both answers a differential needs present, readings
// and classes Tailwind compiles to nothing.
func TestReadingsOracleAnswersItsPopulation(test *testing.T) {
	test.Parallel()
	for _, theme := range readingsOracleThemes {
		test.Run(theme, func(test *testing.T) {
			test.Parallel()
			oracle := loadReadingsOracle(test, theme)
			nulls := 0
			for _, className := range oracle.populations.Union {
				if reading, _ := oracle.reading(className); reading == nil {
					nulls++
				}
			}
			test.Logf("readings_%s: %v, %d classes, %d compile to nothing, %d distinct readings in %d runs",
				theme, oracle.document.Populations, len(oracle.populations.Union), nulls,
				len(oracle.document.Readings), len(oracle.document.Answers))
			if nulls == 0 || nulls == len(oracle.populations.Union) {
				test.Errorf(
					"readings_%s has %d classes compiling to nothing of %d, so one side of the differential is empty",
					theme,
					nulls,
					len(oracle.populations.Union),
				)
			}
		})
	}
}

// TestReadingsOracleHoldsEveryOldAnswer is the proof the oracle was built on, run while the fixtures it
// replaces are still here: each of their populations is built again in Go and found in the oracle, and
// every answer they recorded is the oracle's (#1mcvp3r).
//
// The class-order registry and each wave are the same classes in the same order as their fixture
// recorded, wave 3's under the same registry flag. The descriptor population is the one its generator
// built before reducing it by reading, which readings.mjs checks against Tailwind's own build of it
// whenever the oracle is generated, so every case the reduction kept is in it, with more beside. Each old
// fixture is deleted with the move of its reader onto the oracle, and its half of this test with it.
func TestReadingsOracleHoldsEveryOldAnswer(test *testing.T) {
	test.Parallel()
	expectAnswer := func(test *testing.T, oracle readingsOracle, fixture string, className string,
		recorded *readingsOracleReading,
	) {
		test.Helper()
		reading, isAsked := oracle.reading(className)
		switch {
		case !isAsked:
			test.Errorf("%s asked about %q and the oracle does not", fixture, className)
		case recorded == nil && reading != nil:
			test.Errorf("%s recorded no reading for %q and the oracle reads %v", fixture, className, *reading)
		case recorded != nil && reading == nil:
			test.Errorf("%s recorded %v for %q and the oracle reads nothing", fixture, *recorded, className)
		case recorded != nil && (!slices.Equal(recorded.Order, reading.Order) || recorded.Count != reading.Count):
			test.Errorf("%s recorded %v for %q and the oracle reads %v", fixture, *recorded, className, *reading)
		}
	}

	test.Run("classorder", func(test *testing.T) {
		test.Parallel()
		var fixture struct {
			Systems []struct {
				Name          string                  `json:"name"`
				Readings      []readingsOracleReading `json:"readings"`
				RegistryCases []struct {
					ClassName    string `json:"className"`
					ReadingIndex int    `json:"readingIndex"`
				} `json:"registryCases"`
			} `json:"systems"`
		}
		if decodeError := json.Unmarshal(
			oracleFixture(test, "classorder_fixtures.json"),
			&fixture,
		); decodeError != nil {
			test.Fatal(decodeError)
		}
		for _, system := range fixture.Systems {
			oracle := loadReadingsOracle(test, system.Name)
			recordedClasses := make([]string, 0, len(system.RegistryCases))
			for _, registryCase := range system.RegistryCases {
				recordedClasses = append(recordedClasses, registryCase.ClassName)
				var recorded *readingsOracleReading
				if registryCase.ReadingIndex >= 0 {
					recorded = &system.Readings[registryCase.ReadingIndex]
				}
				expectAnswer(test, oracle, "classorder "+system.Name, registryCase.ClassName, recorded)
			}
			if !slices.Equal(oracle.populations.Registry, recordedClasses) {
				test.Errorf("the registry population on %s is %d classes and classorder recorded %d, "+
					"or the same in another order", system.Name, len(oracle.populations.Registry), len(recordedClasses))
				continue
			}
			test.Logf("classorder %s: %d registry classes, the same classes in the same order",
				system.Name, len(oracle.populations.Registry))
		}
	})

	test.Run("descriptor", func(test *testing.T) {
		test.Parallel()
		var fixture struct {
			Cases []struct {
				ClassName string                 `json:"className"`
				Reading   *readingsOracleReading `json:"reading"`
			} `json:"cases"`
		}
		if decodeError := json.Unmarshal(
			oracleFixture(test, "descriptor_fixtures_public.json"),
			&fixture,
		); decodeError != nil {
			test.Fatal(decodeError)
		}
		oracle := loadReadingsOracle(test, "public")
		for _, descriptorCase := range fixture.Cases {
			expectAnswer(test, oracle, "descriptor_fixtures_public", descriptorCase.ClassName, descriptorCase.Reading)
		}
		test.Logf("descriptor: %d recorded cases, all in the %d classes the population builds before the old reduction",
			len(fixture.Cases), len(oracle.populations.Descriptor))
	})

	// The waves whose fixtures are still here; each leaves this list with its fixture.
	for _, wave := range ReadingsWaves {
		if !slices.Contains([]string{"wave2b", "wave2c", "wave3", "wave4", "wave5"}, wave.Name) {
			continue
		}
		test.Run(wave.Name, func(test *testing.T) {
			test.Parallel()
			var fixture struct {
				Cases []struct {
					Root         string                 `json:"root"`
					ClassName    string                 `json:"className"`
					FromRegistry *bool                  `json:"fromRegistry"`
					Reading      *readingsOracleReading `json:"reading"`
				} `json:"cases"`
			}
			if decodeError := json.Unmarshal(
				oracleFixture(test, wave.Name+"_fixtures_public.json"),
				&fixture,
			); decodeError != nil {
				test.Fatal(decodeError)
			}
			oracle := loadReadingsOracle(test, "public")
			built := oracle.populations.Waves[wave.Name]
			if len(built) != len(fixture.Cases) {
				test.Errorf("%s builds %d cases and its fixture recorded %d", wave.Name, len(built), len(fixture.Cases))
			}
			for index, recordedCase := range fixture.Cases {
				if index < len(built) && (built[index].Root != recordedCase.Root ||
					built[index].ClassName != recordedCase.ClassName) {
					test.Errorf("%s case %d is %q under %s, and its fixture recorded %q under %s", wave.Name, index,
						built[index].ClassName, built[index].Root, recordedCase.ClassName, recordedCase.Root)
				}
				// Wave 3 alone recorded whether the registry lists a class; the others leave it absent.
				if index < len(built) && recordedCase.FromRegistry != nil &&
					built[index].FromRegistry != *recordedCase.FromRegistry {
					test.Errorf("%s case %d, %q, is listed %t and its fixture recorded %t", wave.Name, index,
						recordedCase.ClassName, built[index].FromRegistry, *recordedCase.FromRegistry)
				}
				expectAnswer(test, oracle, wave.Name+"_fixtures_public", recordedCase.ClassName, recordedCase.Reading)
			}
			test.Logf("%s: %d cases built, %d recorded", wave.Name, len(built), len(fixture.Cases))
		})
	}
}
