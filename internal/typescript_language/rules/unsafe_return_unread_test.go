package rules

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

const (
	voidReturnRuleName   = "@typescript-eslint/strict-void-return"
	executorRuleName     = "no-promise-executor-return"
	unsafeReturnDeclared = `declare function ask(run: () => void | boolean): void;
declare function wait(run: Function): void;
declare let last: string | undefined;
`
)

// runUnsafeReturnRow holds how many findings no-unsafe-return and strict-void-return have of source, with the second
// set as setting and options say, beside no-misused-promises at an error.
func runUnsafeReturnRow(
	test *testing.T,
	source string,
	setting rule_testing.GuardSetting,
	options rule.Given[typescript.StrictVoidReturnOptions],
	wantUnsafe int,
	wantVoids int,
) {
	test.Helper()
	contents := promiseNobodyWaitsForDeclarations + unsafeReturnDeclared + source
	fileName := "file.ts"
	if strings.Contains(source, "/>") {
		fileName = "file.tsx"
	}
	files := map[string]string{fileName: contents, "library.d.ts": promiseNobodyWaitsForLibrary}
	guards := rule_testing.Guards{
		voidReturnRuleName: setting,
		promiseRuleName:    rule_testing.GuardOnEverywhere,
		executorRuleName:   rule_testing.GuardOffHere,
	}
	guardOptions := rule_testing.GuardOptions{
		voidReturnRuleName: rule.Bind(typescript.StrictVoidReturn, options),
		promiseRuleName: rule.Bind(typescript.NoMisusedPromises,
			rule.Given[typescript.NoMisusedPromisesOptions]{}),
	}
	unsafe := rule_testing.RunTypedFilesGuardedWithOptions(test, typescript.NoUnsafeReturn, files, fileName,
		rule.Given[rule.NoOptions]{}, guards, guardOptions).Diagnostics
	var voids []rule.Diagnostic
	if setting != rule_testing.GuardOffHere {
		voids = rule_testing.RunTypedFilesGuardedWithOptions(test, typescript.StrictVoidReturn, files, fileName,
			options, guards, guardOptions).Diagnostics
	}
	if text := rule_testing.FixtureText(contents); len(unsafe) != wantUnsafe || len(voids) != wantVoids {
		test.Errorf("no-unsafe-return reported %q, want %d; strict-void-return reported %q, want %d",
			reportedTexts(unsafe, text), wantUnsafe, reportedTexts(voids, text), wantVoids)
	}
}

// TestAnUnsafeReturnNobodyWantsHasOneFinding: where strict-void-return says that nobody wants the value,
// no-unsafe-return doesn't say beside it that the value is `any`, in each kind of place a function can stand in
// (#gz30c3q).
func TestAnUnsafeReturnNobodyWantsHasOneFinding(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"an argument":             `later(() => loose());`,
		"in brackets":             `later(() => (loose()));`,
		"a return":                `later(() => { return loose(); });`,
		"a function's return":     `later(function () { return loose(); });`,
		"an argument of a new":    `new Tab(() => loose());`,
		"an attribute":            `<Dialog onConfirm={() => loose()} />;`,
		"a property":              `const store: { stop: () => void } = { stop: () => loose() };`,
		"an object's method":      `const store: { stop: () => void } = { stop() { return loose(); } };`,
		"a class's method":        `class Door implements Panel { open() { return loose(); } }`,
		"a class's property":      `class Door implements Panel { open = () => loose(); }`,
		"a variable":              `const run: () => void = () => loose();`,
		"an assignment":           `let run = (): void => {}; run = () => loose();`,
		"given back":              `function make(): () => void { return () => loose(); }`,
		"given back by an arrow":  `const make: () => Task = () => () => loose();`,
		"an item of a list":       `const jobs: Task[] = [() => loose()];`,
		"an assignment, returned": `later(() => { return (last = loose()); });`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runUnsafeReturnRow(test, source, rule_testing.GuardOnEverywhere,
				rule.Given[typescript.StrictVoidReturnOptions]{}, 0, 1)
		})
	}
}

// TestAnUnsafeReturnNobodyElseSpeaksOfIsReported: wherever strict-void-return has nothing to say of the return itself,
// no-unsafe-return speaks as it does alone.
func TestAnUnsafeReturnNobodyElseSpeaksOfIsReported(test *testing.T) {
	test.Parallel()
	told := rule.Configured(typescript.StrictVoidReturnOptions{AllowReturnAny: true})
	bare := rule.Given[typescript.StrictVoidReturnOptions]{}
	for name, row := range map[string]struct {
		source  string
		setting rule_testing.GuardSetting
		options rule.Given[typescript.StrictVoidReturnOptions]
		voids   int
	}{
		"off":                         {`later(() => loose());`, rule_testing.GuardOffHere, bare, 0},
		"a warning":                   {`later(() => loose());`, rule_testing.GuardWarnsHere, bare, 1},
		"told to let any pass":        {`later(() => loose());`, rule_testing.GuardOnEverywhere, told, 0},
		"a value that is read":        {`const read: () => string = () => loose();`, rule_testing.GuardOnEverywhere, bare, 0},
		"a value that may be":         {`ask(() => loose());`, rule_testing.GuardOnEverywhere, bare, 0},
		"a Function":                  {`wait(() => loose());`, rule_testing.GuardOnEverywhere, bare, 0},
		"an async function":           {`later(async () => loose());`, rule_testing.GuardOnEverywhere, bare, 0},
		"inside a value nobody wants": {`later(() => () => loose());`, rule_testing.GuardOnEverywhere, bare, 1},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runUnsafeReturnRow(test, row.source, row.setting, row.options, 1, row.voids)
		})
	}
}

// TestAnUnsafeReturnThatIsKept: an assignment in a place that wants nothing back keeps its value, so nothing is said of
// it, whether strict-void-return is on or not. Where somebody reads what is given back, it's reported.
func TestAnUnsafeReturnThatIsKept(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source string
		unsafe int
	}{
		"kept":                         {`later(() => (last = loose()));`, 0},
		"kept, with no brackets":       {`later(() => last = loose());`, 0},
		"kept where there was none":    {`later(() => (last ??= loose()));`, 0},
		"kept by a library's listener": {`emitter.on('paid', (given) => (last = given));`, 0},
		"kept, and read":               {`const read: () => string = () => (last = loose());`, 1},
		"kept, and maybe read":         {`ask(() => (last = loose()));`, 1},
	} {
		for _, setting := range []rule_testing.GuardSetting{
			rule_testing.GuardOffHere, rule_testing.GuardOnEverywhere,
		} {
			test.Run(name+"/"+string(setting), func(test *testing.T) {
				test.Parallel()
				runUnsafeReturnRow(test, row.source, setting, rule.Given[typescript.StrictVoidReturnOptions]{},
					row.unsafe, 0)
			})
		}
	}
}
