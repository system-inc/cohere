package tailwind

import (
	"encoding/json"
	"slices"
	"testing"
)

// The readings oracle: Tailwind's reading, `{order, count}`, for every class of the populations a theme's
// tests ask about, recorded once per theme by tools/generate_readings (#1mcvp3r). It records no class
// name. A test builds the population again with ReadingsPopulation, checks the digest, and pairs each
// answer with its class by place.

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

// readingsOracle is a theme's oracle paired with the classes it answers.
type readingsOracle struct {
	document readingsOracleDocument
	system   *LoadedDesignSystem
	// classes are the population's union, in the order the answers run.
	classes []string
	// answers holds each class's index into document.Readings, -1 for a class Tailwind compiles to nothing.
	answers map[string]int
}

// reading is Tailwind's reading of a class, whether Tailwind read it at all, and whether the oracle asked.
func (oracle readingsOracle) reading(className string) (readingsOracleReading, bool, bool) {
	index, isAsked := oracle.answers[className]
	if !isAsked || index < 0 {
		return readingsOracleReading{}, false, isAsked
	}
	return oracle.document.Readings[index], true, true
}

// loadReadingsOracle reads a theme's oracle, builds its population again over the design system it was
// recorded on, and pairs the two, failing the test unless the population is the one the answers are for.
func loadReadingsOracle(test *testing.T, theme string) readingsOracle {
	test.Helper()

	var document readingsOracleDocument
	if decodeError := json.Unmarshal(oracleFixture(test, "readings_"+theme+".json"), &document); decodeError != nil {
		test.Fatalf("decode readings_%s: %v", theme, decodeError)
	}
	if document.TailwindVersion != "4.3.3" {
		test.Fatalf(
			"readings_%s was recorded from Tailwind %s and this port targets 4.3.3",
			theme,
			document.TailwindVersion,
		)
	}
	system := oracleSystem(test, document.EntryPoint)
	classes, populationError := ReadingsPopulation(system, document.Populations)
	if populationError != nil {
		test.Fatalf("readings_%s: %v", theme, populationError)
	}
	if len(classes) != document.Classes || ReadingsPopulationSha256(classes) != document.ClassesSha256 {
		test.Fatalf("readings_%s answers %d classes digesting to %s, and its populations %v build %d digesting to %s: "+
			"regenerate it with tools/generate_readings",
			theme, document.Classes, document.ClassesSha256, document.Populations, len(classes),
			ReadingsPopulationSha256(classes))
	}

	answers := make(map[string]int, len(classes))
	place := 0
	for _, run := range document.Answers {
		index, length := run[0], run[1]
		if index < -1 || index >= len(document.Readings) || length < 1 {
			test.Fatalf("readings_%s holds the run %v, which names no reading", theme, run)
		}
		for ; length > 0; length-- {
			if place >= len(classes) {
				test.Fatalf("readings_%s answers more than its %d classes", theme, len(classes))
			}
			answers[classes[place]] = index
			place++
		}
	}
	if place != len(classes) {
		test.Fatalf("readings_%s answers %d of its %d classes", theme, place, len(classes))
	}
	return readingsOracle{document: document, system: system, classes: classes, answers: answers}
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
			for _, className := range oracle.classes {
				if _, isRead, _ := oracle.reading(className); !isRead {
					nulls++
				}
			}
			test.Logf("readings_%s: %v, %d classes, %d compile to nothing, %d distinct readings in %d runs",
				theme, oracle.document.Populations, len(oracle.classes), nulls, len(oracle.document.Readings),
				len(oracle.document.Answers))
			if nulls == 0 || nulls == len(oracle.classes) {
				test.Errorf(
					"readings_%s has %d classes compiling to nothing of %d, so one side of the differential is empty",
					theme,
					nulls,
					len(oracle.classes),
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
// recorded. The descriptor population is the one its generator built before reducing it by reading, which
// readings.mjs checks against Tailwind's own build of it whenever the oracle is generated, so every case
// the reduction kept is in it, with more beside. Each old fixture is deleted with the move of its reader
// onto the oracle, and its half of this test with it.
func TestReadingsOracleHoldsEveryOldAnswer(test *testing.T) {
	test.Parallel()
	type oldReading = *readingsOracleReading
	expectAnswer := func(
		test *testing.T,
		oracle readingsOracle,
		fixture string,
		className string,
		recorded oldReading,
	) {
		test.Helper()
		reading, isRead, isAsked := oracle.reading(className)
		switch {
		case !isAsked:
			test.Errorf("%s asked about %q and the oracle does not", fixture, className)
		case recorded == nil && isRead:
			test.Errorf("%s recorded no reading for %q and the oracle reads %v", fixture, className, reading)
		case recorded != nil && !isRead:
			test.Errorf("%s recorded %v for %q and the oracle reads nothing", fixture, *recorded, className)
		case recorded != nil && (!slices.Equal(recorded.Order, reading.Order) || recorded.Count != reading.Count):
			test.Errorf("%s recorded %v for %q and the oracle reads %v", fixture, *recorded, className, reading)
		}
	}

	oracles := map[string]readingsOracle{}
	for _, theme := range readingsOracleThemes {
		oracles[theme] = loadReadingsOracle(test, theme)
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
			oracle, hasOracle := oracles[system.Name]
			if !hasOracle {
				test.Errorf("classorder records %s, which has no readings oracle", system.Name)
				continue
			}
			recordedClasses := make([]string, 0, len(system.RegistryCases))
			for _, registryCase := range system.RegistryCases {
				recordedClasses = append(recordedClasses, registryCase.ClassName)
				var recorded oldReading
				if registryCase.ReadingIndex >= 0 {
					recorded = &system.Readings[registryCase.ReadingIndex]
				}
				expectAnswer(test, oracle, "classorder "+system.Name, registryCase.ClassName, recorded)
			}
			built := ReadingsRegistryPopulation(ClassListInUpstreamOrder(BuildClassList(oracle.system)))
			if !slices.Equal(built, recordedClasses) {
				test.Errorf("the registry population on %s is %d classes and classorder recorded %d, "+
					"or the same in another order", system.Name, len(built), len(recordedClasses))
				continue
			}
			test.Logf("classorder %s: %d registry classes, the same classes in the same order", system.Name, len(built))
		}
	})

	test.Run("descriptor", func(test *testing.T) {
		test.Parallel()
		var fixture struct {
			Cases []struct {
				ClassName string     `json:"className"`
				Reading   oldReading `json:"reading"`
			} `json:"cases"`
		}
		if decodeError := json.Unmarshal(
			oracleFixture(test, "descriptor_fixtures_public.json"),
			&fixture,
		); decodeError != nil {
			test.Fatal(decodeError)
		}
		oracle := oracles["public"]
		for _, descriptorCase := range fixture.Cases {
			expectAnswer(test, oracle, "descriptor_fixtures_public", descriptorCase.ClassName, descriptorCase.Reading)
		}
		built := ReadingsDescriptorPopulation(ClassListInUpstreamOrder(BuildClassList(oracle.system)), oracle.system)
		test.Logf("descriptor: %d recorded cases, all in the %d classes the population builds before the old reduction",
			len(fixture.Cases), len(built))
	})

	for _, wave := range ReadingsWaves {
		test.Run(wave.Name, func(test *testing.T) {
			test.Parallel()
			var fixture struct {
				Cases []struct {
					Root      string     `json:"root"`
					ClassName string     `json:"className"`
					Reading   oldReading `json:"reading"`
				} `json:"cases"`
			}
			if decodeError := json.Unmarshal(
				oracleFixture(test, wave.Name+"_fixtures_public.json"),
				&fixture,
			); decodeError != nil {
				test.Fatal(decodeError)
			}
			oracle := oracles["public"]
			built := ReadingsWavePopulation(
				wave,
				ClassListInUpstreamOrder(BuildClassList(oracle.system)),
				oracle.system,
			)
			if len(built) != len(fixture.Cases) {
				test.Errorf("%s builds %d cases and its fixture recorded %d", wave.Name, len(built), len(fixture.Cases))
			}
			for index, recordedCase := range fixture.Cases {
				if index < len(built) &&
					(built[index].Root != recordedCase.Root || built[index].ClassName != recordedCase.ClassName) {
					test.Errorf("%s case %d is %q under %s, and its fixture recorded %q under %s", wave.Name, index,
						built[index].ClassName, built[index].Root, recordedCase.ClassName, recordedCase.Root)
				}
				expectAnswer(test, oracle, wave.Name+"_fixtures_public", recordedCase.ClassName, recordedCase.Reading)
			}
			test.Logf("%s: %d cases built, %d recorded", wave.Name, len(built), len(fixture.Cases))
		})
	}
}
