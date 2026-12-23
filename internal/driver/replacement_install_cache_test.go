//go:build cohere_rules

package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// nexus/import-no-forbidden-source writes 'motion/react' over 'framer-motion' only where `motion` is installed and
// exports what the import takes. No file imports the new name yet, so nothing in the program holds either: a warm run
// after an install, or an upgrade that brings the name, has to find it out, say what a cold one says, and fix the file,
// and one after the package goes has to stop.
func TestAnInstallBringsBackTheFixThatWritesWhatItInstalled(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(
		`{"rules":{"nexus/import-no-forbidden-source":"error"}}`))
	fixture.write("node_modules/framer-motion/index.d.ts", "export declare const motion: string;\n")
	source := "import { motion } from 'framer-motion';\nexport const box: string = motion;\n"
	fixture.write("source/Box.ts", source)
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	const missing = "TypeScript finds no types for it"
	const lacking = "It doesn't export"
	reasonOf := func(output string) string {
		for _, reason := range []string{missing, lacking} {
			if strings.Contains(output, reason) {
				return reason
			}
		}
		return ""
	}
	// requireVerdict holds a warm run after a change to a cold one, and to why the import gets no fix, empty for one
	// that gets it.
	requireVerdict := func(change string, want string) {
		test.Helper()
		warm, warmExit := fixture.run(true, "--no-fix", "--json")
		cold, coldExit := fixture.run(false, "--no-fix", "--json")
		if ruleSettingsCacheFindings(warm) != ruleSettingsCacheFindings(cold) || warmExit != coldExit ||
			reasonOf(warm) != reasonOf(cold) {
			test.Errorf("after %s the warm run differs from a cold one (exit %d against %d):\n--- warm\n%s\n"+
				"--- cold\n%s", change, warmExit, coldExit, warm, cold)
		}
		if !strings.Contains(warm, `"rule":"nexus/import-no-forbidden-source"`) || reasonOf(warm) != want {
			test.Errorf("after %s the import is reported with the reason %q, want %q:\n%s", change, reasonOf(warm),
				want, warm)
		}
		ruleSettingsCacheRecord(fixture)
	}

	requireFixedTo := func(want string) {
		test.Helper()
		output, _ := fixture.run(true, "--fix")
		written, readError := os.ReadFile(filepath.Join(fixture.root, "source/Box.ts"))
		if readError != nil {
			test.Fatal(readError)
		}
		if string(written) != want {
			test.Fatalf("a fixing run left:\n%s\nwant:\n%s\nafter saying:\n%s", written, want, output)
		}
	}

	requireVerdict("recording with no motion installed", missing)
	requireFixedTo(source)
	fixture.write("node_modules/motion/react.d.ts", "export declare const m: string;\n")
	requireVerdict("installing a motion that lacks the name", lacking)
	requireFixedTo(source)
	fixture.write("node_modules/motion/react.d.ts", "export declare const motion: string;\n")
	requireVerdict("upgrading to one that has it", "")
	fixture.remove("node_modules/motion/react.d.ts")
	requireVerdict("removing motion", missing)
	fixture.write("node_modules/motion/react.d.ts", "export declare const motion: string;\n")
	requireFixedTo(strings.Replace(source, "framer-motion", "motion/react", 1))
}
