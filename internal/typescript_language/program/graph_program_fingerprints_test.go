package program_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// Fingerprints begun ahead of a walk are under way before it starts and are the ones it uses, so each is computed once
// (#t6fjv4v). A run that keeps no findings begins none, since its walk asks for none.
func TestAWalkUsesTheProgramFingerprintsBegunAheadOfIt(test *testing.T) {
	test.Parallel()
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"one.ts":        "export const one = 1;\n",
		"two.ts":        "export const two = 2;\n",
	})
	for name, keepsFindings := range map[string]bool{"a run that keeps findings": true, "one that keeps none": false} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			graph, buildError := program.Build(program.Options{
				ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
				CurrentDirectory:      root,
				Checkers:              2,
			})
			if buildError != nil {
				test.Fatal(buildError)
			}
			if keepsFindings {
				graph.FindingsReuse = program.NewFindingsReuse(
					program.HashRuleSet([]string{"ahead"}), nil, program.PathAnchor{})
			}
			var computed atomic.Int32
			begun := make(chan struct{}, 8)
			rules := rule_testing.EntriesOf(test, rule.Rule[rule.NoOptions]{
				Name:         "test-ahead",
				ProgramReads: rule.ReadsOtherFiles,
				ProgramFingerprint: func(rule.Program, rule.Given[rule.NoOptions]) [sha256.Size]byte {
					computed.Add(1)
					begun <- struct{}{}
					return sha256.Sum256([]byte("ahead"))
				},
				Run: func(rule.Context, rule.Given[rule.NoOptions]) rule.Listeners { return nil },
			})
			graph.BeginProgramFingerprints(graph.ProjectFiles(), rules)
			if keepsFindings {
				select {
				case <-begun:
				case <-time.After(30 * time.Second):
					test.Fatal("no fingerprint began before the walk did")
				}
			}
			if _, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules); walkError != nil {
				test.Fatal(walkError)
			}
			// Which waits for any begun that the walk didn't ask for, so the count is whole.
			graph.LetGo()
			want := int32(0)
			if keepsFindings {
				want = 1
			}
			if computed.Load() != want {
				test.Errorf("the fingerprint was computed %d times, want %d", computed.Load(), want)
			}
		})
	}
}

// A graph let go of while a fingerprint begun ahead is still being made waits for it, since it reads the program. A run
// that fixes something and rebuilds may let go of one before anybody asked for that fingerprint.
func TestAGraphLetGoWaitsForTheFingerprintsBegunAhead(test *testing.T) {
	test.Parallel()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "/project/tsconfig.json", CurrentDirectory: "/project", Checkers: 2,
		FileSystem: program.NewMemoryFileSystem(map[string]string{
			"/project/tsconfig.json": `{"compilerOptions": {"lib": ["ES2022"], "noEmit": true, "types": []}, ` +
				`"include": ["*.ts"]}`,
			"/project/one.ts": "export const one = 1;\n",
		}),
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	graph.FindingsReuse = program.NewFindingsReuse(program.HashRuleSet([]string{"ahead"}), nil, program.PathAnchor{})
	var read atomic.Int32
	begun := make(chan struct{})
	rules := rule_testing.EntriesOf(test, rule.Rule[rule.NoOptions]{
		Name:         "test-ahead",
		ProgramReads: rule.ReadsOtherFiles,
		ProgramFingerprint: func(viewed rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
			close(begun)
			// Long enough that a graph which doesn't wait has let go by now. One that waits passes however long it is.
			time.Sleep(50 * time.Millisecond)
			read.Store(int32(len(viewed.SourceFiles())))
			return [sha256.Size]byte{}
		},
		Run: func(rule.Context, rule.Given[rule.NoOptions]) rule.Listeners { return nil },
	})
	graph.BeginProgramFingerprints(graph.ProjectFiles(), rules)
	<-begun
	graph.LetGo()
	if read.Load() == 0 {
		test.Error("the graph let go of its program while a fingerprint was reading it")
	}
}

// A graph may be let go of at any moment after its fingerprints begin, before the first is under way or in the middle
// of them. One read of a program that is gone, on a goroutine nothing recovers, would end the process.
func TestAGraphLetGoOfAtAnyMomentEndsNothing(test *testing.T) {
	test.Parallel()
	const count = 40
	files := map[string]string{
		"/project/tsconfig.json": `{"compilerOptions": {"lib": ["ES2022"], "noEmit": true, "types": []}, ` +
			`"include": ["*.ts"]}`,
	}
	for index := range count {
		files[fmt.Sprintf("/project/file%d.ts", index)] = fmt.Sprintf("export const held%d = 1;\n", index)
	}
	var made atomic.Int32
	var rules []rule.Entry
	for index := range 8 {
		rules = append(rules, rule_testing.EntriesOf(test, rule.Rule[rule.NoOptions]{
			Name:         fmt.Sprintf("test-ahead-%d", index),
			ProgramReads: rule.ReadsOtherFiles,
			ProgramFingerprint: func(viewed rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
				if len(viewed.SourceFiles()) > count {
					made.Add(1)
				}
				return [sha256.Size]byte{}
			},
			Run: func(rule.Context, rule.Given[rule.NoOptions]) rule.Listeners { return nil },
		})...)
	}
	graphs := int32(0)
	for _, wait := range []time.Duration{0, 20 * time.Microsecond, 200 * time.Microsecond, time.Millisecond} {
		for range 15 {
			graph, buildError := program.Build(program.Options{
				ConfigurationFileName: "/project/tsconfig.json", CurrentDirectory: "/project",
				FileSystem: program.NewMemoryFileSystem(files), Checkers: 2,
			})
			if buildError != nil {
				test.Fatal(buildError)
			}
			graph.FindingsReuse = program.NewFindingsReuse(
				program.HashRuleSet([]string{"ahead"}), nil, program.PathAnchor{})
			graph.StartTypeGraph()
			graph.BeginProgramFingerprints(graph.ProjectFiles(), rules)
			// Longer each time, so some are let go of before the first fingerprint and some in the middle.
			time.Sleep(wait)
			graph.LetGo()
			graphs++
		}
	}
	if want := graphs * int32(len(rules)); made.Load() != want {
		test.Errorf("%d fingerprints read the whole program, want all %d", made.Load(), want)
	}
}

// Fingerprints begin for the files a run will walk alone. One that only another file asks for would be left reading
// after the run is over, with nobody waiting for it.
func TestNoFingerprintBeginsForAFileTheRunDoesNotWalk(test *testing.T) {
	test.Parallel()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "/project/tsconfig.json", CurrentDirectory: "/project", Checkers: 2,
		FileSystem: program.NewMemoryFileSystem(map[string]string{
			"/project/tsconfig.json": `{"compilerOptions": {"lib": ["ES2022"], "noEmit": true, "types": []}, ` +
				`"include": ["*.ts"]}`,
			"/project/one.ts": "export const one = 1;\n",
		}),
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	graph.FindingsReuse = program.NewFindingsReuse(program.HashRuleSet([]string{"ahead"}), nil, program.PathAnchor{})
	var made atomic.Int32
	graph.BeginProgramFingerprints(nil, rule_testing.EntriesOf(test, rule.Rule[rule.NoOptions]{
		Name:         "test-ahead",
		ProgramReads: rule.ReadsOtherFiles,
		ProgramFingerprint: func(rule.Program, rule.Given[rule.NoOptions]) [sha256.Size]byte {
			made.Add(1)
			return [sha256.Size]byte{}
		},
		Run: func(rule.Context, rule.Given[rule.NoOptions]) rule.Listeners { return nil },
	}))
	graph.LetGo()
	if made.Load() != 0 {
		test.Errorf("%d fingerprints were made for a run that walks no file", made.Load())
	}
}
