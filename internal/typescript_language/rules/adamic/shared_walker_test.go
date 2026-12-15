package adamic

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// sharedWalkerFixture has a hole for each of the three rules that share a file's flow.Walker, several of
// them at one node: the call's four arguments are three rules' sites at once.
const sharedWalkerFixture = `interface Animal { name: string }
interface Dog extends Animal { bark(): string }
interface Options { x: number; y?: number }
class Shelter { admit(animal: Animal): string { return animal.name; } }
class DogShelter { admit(dog: Dog): string { return dog.bark(); } }
class Box<T> { item: T; constructor(item: T) { this.item = item; } }

declare const dogs: Dog[];
declare const kennel: { pet: Dog };
declare const dogBox: Box<Dog>;
declare const narrow: { x: number };
declare const dogShelter: DogShelter;

function take(animals: Animal[], pen: { pet: Animal }, box: Box<Animal>, options: Options): void {
	console.log(String(animals.length + pen.pet.name.length) + String(box.item.name) + String(options.x));
}

export function run(): Shelter {
	take(dogs, kennel, dogBox, narrow);
	const animals: Animal[] = dogs;
	const options: Options = narrow;
	const box: Box<Animal> = dogBox;
	console.log(String(animals.length + options.x) + box.item.name);
	return dogShelter;
}
`

// TestTheRulesSharingAWalkerReportWhatEachReportsAlone: the three rules share one walker per file, which
// finds a node's sites once for all of them and remembers the checker's answers (#m6tyg79). Run together
// through the walk a real run uses, one file cache and one dispatch, they report exactly what each reports
// walked alone, so the sharing changes what is asked, never what is found.
func TestTheRulesSharingAWalkerReportWhatEachReportsAlone(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeAdamicSupport(test)(directory)
	if writeError := os.WriteFile(
		filepath.Join(directory, "Case.ts"),
		[]byte(sharedWalkerFixture),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	walk := func(entries ...rule.Entry) []string {
		test.Helper()
		graph, buildError := program.Build(
			program.Options{
				ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
				CurrentDirectory:      directory,
			},
		)
		if buildError != nil {
			test.Fatalf("building: %v", buildError)
		}
		if diagnostics := graph.Program.GetSemanticDiagnostics(context.Background(), nil); len(diagnostics) > 0 {
			test.Fatalf("the fixture has %d type errors, so it is not a program tsc accepts", len(diagnostics))
		}
		result, walkError := graph.Walk(
			context.Background(),
			graph.ProjectFiles(),
			entries,
		)
		if walkError != nil {
			test.Fatalf("walking: %v", walkError)
		}
		findings := []string{}
		for _, diagnostic := range result.Diagnostics {
			findings = append(
				findings,
				fmt.Sprintf(
					"%s %d-%d %s: %s",
					filepath.Base(diagnostic.SourceFile.FileName().AsString()),
					diagnostic.Range.Pos(),
					diagnostic.Range.End(),
					diagnostic.RuleName,
					diagnostic.Message.Description,
				),
			)
		}
		sort.Strings(findings)
		return findings
	}

	entries := []rule.Entry{
		rule_testing.EntryOf(test, InvariantMutable),
		rule_testing.EntryOf(test, NominalClass),
		rule_testing.EntryOf(test, NoOptionalWidening),
	}
	alone := []string{}
	for _, entry := range entries {
		found := walk(entry)
		if len(found) == 0 {
			test.Fatalf("%s found nothing walked alone, so sharing is untested for it", entry.Name)
		}
		alone = append(alone, found...)
	}
	sort.Strings(alone)
	together := walk(entries...)
	if !reflect.DeepEqual(together, alone) {
		test.Errorf("walked together the rules report\n  %q\nand walked alone\n  %q", together, alone)
	}
}
