package program_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// TestASecondDeclarationOfABrandsKeyReachesItsMint: adamic/no-unchecked-cast admits a brand's mint only while no
// other module declares its phantom key (#gvecn08), and the forger it must hear about is a file the mint never
// imports, so no import closure carries it. EmailAddress.ts mints its brand, admitted; then Forged.ts declares the
// same key, and the warm run, keyed on the run before, must refuse the mint exactly as a cold run does. Only the
// rule's program fingerprint, which names every file declaring a key, can move the mint's key here.
func TestASecondDeclarationOfABrandsKeyReachesItsMint(test *testing.T) {
	test.Parallel()
	var subject *rule.Entry
	for _, registered := range registry.All() {
		if registered.Name == "adamic/no-unchecked-cast" {
			found := registered
			subject = &found
		}
	}
	if subject == nil || !subject.HasProgramFingerprint {
		test.Fatal("adamic/no-unchecked-cast is not registered with a program fingerprint, so this proves nothing")
	}
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"EmailAddress.ts": "export type EmailAddressType = string & { readonly __emailAddress: undefined };\n" +
			"export function emailAddressFrom(text: string): EmailAddressType | undefined {\n" +
			"  return text.includes(\"@\") ? (text as unknown as EmailAddressType) : undefined;\n" +
			"}\n",
		"Reader.ts": "export const label: string = \"reader\";\n",
	})
	rules := append(findingsReuseRules(test), *subject)

	before, recorded := walkAndRecord(test, root, rules, nil)
	for _, diagnostic := range before.Diagnostics {
		if diagnostic.RuleName == subject.Name {
			test.Fatalf("the mint was refused before the forger came, so its refusal after proves nothing: %v",
				diagnosticKeys(before.Diagnostics))
		}
	}
	recordedMint := false
	for _, entry := range recorded.Entries {
		if filepath.Base(entry.Path) == "EmailAddress.ts" {
			for _, name := range entry.DerivedRules {
				recordedMint = recordedMint || name == subject.Name
			}
		}
	}
	if !recordedMint {
		test.Fatal("EmailAddress.ts was not recorded with the rule, so a stale replay is untested here")
	}

	if writeError := os.WriteFile(
		filepath.Join(root, "Forged.ts"),
		[]byte("export type ForgedType = string & { readonly __emailAddress: undefined };\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	after, _ := walkAndRecord(test, root, rules, recorded)
	truth := plainWalk(test, root, rules)

	refused := false
	for _, diagnostic := range truth.Diagnostics {
		if filepath.Base(diagnostic.SourceFile.FileName().AsString()) == "EmailAddress.ts" &&
			diagnostic.Message.Id == "brandKeyDeclaredInManyModules" {
			refused = true
		}
	}
	if !refused {
		test.Fatalf("a cold run with the forger doesn't refuse the mint, so the fixture proves nothing: %v",
			diagnosticKeys(truth.Diagnostics))
	}
	if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf("a warm run after a second file declared the brand's key differs from a cold run, so the "+
			"mint's admission replayed:\n warm %v\n cold %v",
			diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
}

// TestAGlobalPhantomAliasReachesAMappedBrandsMint: a mapped phantom brand's keys are sealed by every phantom-shaped
// mapped alias in the program (#x4mtxmv), and one a global declaration file holds is imported by no file, so no import
// closure carries it. Validated.ts mints its brand, admitted; then Globals.d.ts declares a phantom alias over plain
// string, which admits the minted key, and the warm run, keyed on the run before, must refuse the mint exactly as a
// cold run does.
func TestAGlobalPhantomAliasReachesAMappedBrandsMint(test *testing.T) {
	test.Parallel()
	var subject *rule.Entry
	for _, registered := range registry.All() {
		if registered.Name == "adamic/no-unchecked-cast" {
			found := registered
			subject = &found
		}
	}
	if subject == nil || !subject.HasProgramFingerprint {
		test.Fatal("adamic/no-unchecked-cast is not registered with a program fingerprint, so this proves nothing")
	}
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"Validated.ts": "export type ValidatedType<Base, Validation extends 'EmailAddress'> = Base & {\n" +
			"  readonly [Key in Validation]: undefined;\n" +
			"};\n" +
			"export function emailAddressFrom(raw: string): ValidatedType<string, 'EmailAddress'> | undefined {\n" +
			"  return raw.includes(\"@\") ? (raw as unknown as ValidatedType<string, 'EmailAddress'>) : undefined;\n" +
			"}\n",
		"Reader.ts": "export const label: string = \"reader\";\n",
	})
	rules := append(findingsReuseRules(test), *subject)

	before, recorded := walkAndRecord(test, root, rules, nil)
	for _, diagnostic := range before.Diagnostics {
		if diagnostic.RuleName == subject.Name {
			test.Fatalf("the mint was refused before the global alias came, so its refusal after proves nothing: %v",
				diagnosticKeys(before.Diagnostics))
		}
	}
	recordedMint := false
	for _, entry := range recorded.Entries {
		if filepath.Base(entry.Path) == "Validated.ts" {
			for _, name := range entry.DerivedRules {
				recordedMint = recordedMint || name == subject.Name
			}
		}
	}
	if !recordedMint {
		test.Fatal("Validated.ts was not recorded with the rule, so a stale replay is untested here")
	}

	if writeError := os.WriteFile(
		filepath.Join(root, "Globals.d.ts"),
		[]byte("type GlobalPhantomType<Key extends string> = string & { readonly [K in Key]: undefined };\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	after, _ := walkAndRecord(test, root, rules, recorded)
	truth := plainWalk(test, root, rules)

	refused := false
	for _, diagnostic := range truth.Diagnostics {
		if filepath.Base(diagnostic.SourceFile.FileName().AsString()) == "Validated.ts" &&
			diagnostic.Message.Id == "brandKeyDeclaredInManyModules" {
			refused = true
		}
	}
	if !refused {
		test.Fatalf("a cold run with the global alias doesn't refuse the mint, so the fixture proves nothing: %v",
			diagnosticKeys(truth.Diagnostics))
	}
	if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf("a warm run after a global declaration file sealed the brand's key differs from a cold run, so "+
			"the mint's admission replayed:\n warm %v\n cold %v",
			diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
}

// TestAGlobalConstraintUnionReachesAMappedBrandsMint: a mapped brand's keys are its constraint's literals, and a union
// a global script declares reaches the constraint with no import, so no import closure carries it. Validated.ts mints
// its brand for a key the script's union lists, admitted; the union is edited to drop the key, and the warm run must
// refuse the mint as a cold run does; then it is edited to list the key again, and the warm run must admit it again.
// The union sits in a global declaration file, in a source file with no import or export, which this project's
// tsconfig, detecting modules as TypeScript does, reads as a script, or in a module's `declare global` block.
func TestAGlobalConstraintUnionReachesAMappedBrandsMint(test *testing.T) {
	test.Parallel()
	asScript := func(union string) string { return union }
	inDeclareGlobal := func(union string) string { return "export {};\ndeclare global {\n  " + union + "}\n" }
	for script, wrap := range map[string]func(union string) string{
		"Globals.d.ts": asScript,
		"Globals.ts":   asScript,
		"Augment.ts":   inDeclareGlobal,
	} {
		test.Run(script, func(test *testing.T) {
			test.Parallel()
			globalConstraintUnionFlips(test, script, wrap)
		})
	}
}

// globalConstraintUnionFlips is TestAGlobalConstraintUnionReachesAMappedBrandsMint with the union in script, written
// there as wrap writes it.
func globalConstraintUnionFlips(test *testing.T, script string, wrap func(union string) string) {
	test.Helper()
	var subject *rule.Entry
	for _, registered := range registry.All() {
		if registered.Name == "adamic/no-unchecked-cast" {
			found := registered
			subject = &found
		}
	}
	if subject == nil || !subject.HasProgramFingerprint {
		test.Fatal("adamic/no-unchecked-cast is not registered with a program fingerprint, so this proves nothing")
	}
	listing := "type GlobalSchemaType = 'EmailAddress' | 'IpAddress';\n"
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		script:          wrap(listing),
		"Validated.ts": "export type ValidatedType<Base, Validation extends GlobalSchemaType> = Base & {\n" +
			"  readonly [Key in Validation]: undefined;\n" +
			"};\n" +
			"export function emailAddressFrom(raw: string): ValidatedType<string, 'EmailAddress'> | undefined {\n" +
			"  return raw.includes(\"@\") ? (raw as unknown as ValidatedType<string, 'EmailAddress'>) : undefined;\n" +
			"}\n",
		"Reader.ts": "export const label: string = \"reader\";\n",
	})
	rules := append(findingsReuseRules(test), *subject)
	mintRefused := func(diagnostics []rule.Diagnostic) bool {
		for _, diagnostic := range diagnostics {
			if diagnostic.RuleName == subject.Name &&
				filepath.Base(diagnostic.SourceFile.FileName().AsString()) == "Validated.ts" {
				return true
			}
		}
		return false
	}

	before, recorded := walkAndRecord(test, root, rules, nil)
	if mintRefused(before.Diagnostics) {
		test.Fatalf("the mint was refused while the union listed its key, so the flip proves nothing: %v",
			diagnosticKeys(before.Diagnostics))
	}
	for _, step := range []struct {
		union   string
		refused bool
	}{
		{"type GlobalSchemaType = 'IpAddress';\n", true},
		{listing, false},
	} {
		writeError := os.WriteFile(filepath.Join(root, script), []byte(wrap(step.union)), 0o644)
		if writeError != nil {
			test.Fatal(writeError)
		}
		after, next := walkAndRecord(test, root, rules, recorded)
		recorded = next
		truth := plainWalk(test, root, rules)
		if mintRefused(truth.Diagnostics) != step.refused {
			test.Fatalf("a cold run with the union %q decides the mint refused %v, want %v, so the fixture proves "+
				"nothing: %v", step.union, !step.refused, step.refused, diagnosticKeys(truth.Diagnostics))
		}
		if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
			test.Errorf("a warm run after the global union became %q differs from a cold run, so the mint's verdict "+
				"replayed:\n warm %v\n cold %v", step.union,
				diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
		}
	}
}
