package typescript

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

/*
 * Decorator metadata turns a type position into a runtime reference.
 *
 * Under `emitDecoratorMetadata`, a decorated declaration's types are serialized into
 * `design:paramtypes`, `design:type` and `design:returntype`, and a type naming a class is emitted as
 * a reference to that class. Rewriting such an import to `import type` erases the binding, the
 * metadata becomes `Object`, and nothing fails until a framework reads it at run time.
 *
 * The shapes model a library's loan desk: `@CatalogEntity` classes take a `BookLoanRequest` (a class)
 * in their constructors, and the framework behind the decorators reads the metadata at run time to
 * learn each field's type. The tree this was found on reported over a thousand findings here against
 * ESLint's zero.
 *
 * The compiler keeps an import for metadata only when it names a value and is not a const enum, so
 * an interface in the same position still reports: under `isolatedModules` tsc itself demands
 * `import type` for it (TS1272). The last case is the control proving the option is what silences
 * the class.
 */

// decoratorMetadataConfiguration is the harness's default plus the three options a decorator-based
// project sets.
const decoratorMetadataConfiguration = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"module": "esnext",
		"moduleDetection": "force",
		"types": [],
		"experimentalDecorators": true,
		"emitDecoratorMetadata": %s,
		"isolatedModules": true
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

const decoratorMetadataTypes = `export class BookLoanRequest { title = ''; }
export class Ordinary { title = ''; }
export interface BookLoanShape { title: string; }
export const enum BookFormat { Hardcover, Paperback }
`

const decoratorMetadataDecorators = `export function CatalogEntity(): ClassDecorator { return () => {}; }
export function CatalogField(): PropertyDecorator { return () => {}; }
export function CatalogAction(): MethodDecorator { return () => {}; }
export function CatalogArgument(): ParameterDecorator { return () => {}; }
`

func runDecoratorMetadata(test *testing.T, subject string, emitDecoratorMetadata bool) rule_testing.Result {
	test.Helper()
	enabled := "false"
	if emitDecoratorMetadata {
		enabled = "true"
	}
	return rule_testing.RunTypedFilesWithSetupAndOptions(test, ConsistentTypeImports, map[string]string{
		"LoanTypes.ts":  decoratorMetadataTypes,
		"decorators.ts": decoratorMetadataDecorators,
		"BookLoan.ts":   subject,
	}, "BookLoan.ts", DefaultConsistentTypeImportsOptions(), func(directory string) {
		configuration := []byte(fmt.Sprintf(decoratorMetadataConfiguration, enabled))
		if writeError := os.WriteFile(
			filepath.Join(directory, "tsconfig.json"),
			configuration,
			0o644,
		); writeError != nil {
			test.Fatalf("writing the decorator metadata tsconfig: %v", writeError)
		}
	})
}

func TestConsistentTypeImportsKeepsDecoratorMetadataReferences(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name   string
		source string
		ids    []string
	}{
		{
			name: "a decorated class's constructor takes an imported class",
			source: `import { CatalogEntity } from './decorators';
import { BookLoanRequest } from './LoanTypes';
@CatalogEntity()
export class BookLoan {
    constructor(input: BookLoanRequest, position: number) { void input; void position; }
}
`,
		},
		{
			name: "the same file still reports an ordinary type-only import",
			source: `import { CatalogEntity } from './decorators';
import { BookLoanRequest } from './LoanTypes';
import { Ordinary } from './LoanTypes';
@CatalogEntity()
export class BookLoan {
    constructor(input: BookLoanRequest) { void input; }
}
export let other: Ordinary;
`,
			ids: []string{"typeOverValue"},
		},
		{
			name: "a decorated property's type",
			source: `import { CatalogField } from './decorators';
import { BookLoanRequest } from './LoanTypes';
export class BookLoan {
    @CatalogField()
    input!: BookLoanRequest;
}
`,
		},
		{
			name: "a decorated method's parameter and return types",
			source: `import { CatalogAction } from './decorators';
import { BookLoanRequest, Ordinary } from './LoanTypes';
declare const stored: unknown;
export class LoanDesk {
    @CatalogAction()
    create(input: BookLoanRequest): Ordinary { void input; return stored as Ordinary; }
}
`,
		},
		{
			name: "a decorated getter's return type",
			source: `import { CatalogAction } from './decorators';
import { BookLoanRequest } from './LoanTypes';
declare const stored: unknown;
export class BookLoan {
    @CatalogAction()
    get input(): BookLoanRequest { return stored as BookLoanRequest; }
}
`,
		},
		{
			// The checker falls back to the opposite accessor's annotation when the decorated one has
			// none, so an unannotated setter is serialized from its getter.
			name: "a decorated setter without an annotation takes its getter's",
			source: `import { CatalogAction } from './decorators';
import { Ordinary } from './LoanTypes';
declare const stored: unknown;
export class BookLoan {
    get value(): Ordinary { return stored as Ordinary; }
    @CatalogAction()
    set value(next) { void next; }
}
`,
		},
		{
			name: "a decorated parameter serializes its whole signature",
			source: `import { CatalogArgument } from './decorators';
import { BookLoanRequest } from './LoanTypes';
export class LoanDesk {
    create(@CatalogArgument() position: number, input: BookLoanRequest) { void position; void input; }
}
`,
		},
		{
			name: "an interface in a decorated signature still reports, as tsc's TS1272 demands",
			source: `import { CatalogEntity } from './decorators';
import { BookLoanShape } from './LoanTypes';
@CatalogEntity()
export class BookLoan {
    constructor(input: BookLoanShape) { void input; }
}
`,
			ids: []string{"typeOverValue"},
		},
		{
			name: "a class joined with null under strict null checks serializes as Object, so it reports",
			source: `import { CatalogField } from './decorators';
import { BookLoanRequest } from './LoanTypes';
export class BookLoan {
    @CatalogField()
    input!: BookLoanRequest | null;
}
`,
			ids: []string{"typeOverValue"},
		},
		{
			name: "a const enum is inlined, so it reports",
			source: `import { CatalogField } from './decorators';
import { BookFormat } from './LoanTypes';
export class BookLoan {
    @CatalogField()
    format!: BookFormat;
}
`,
			ids: []string{"typeOverValue"},
		},
		{
			name: "an undecorated class keeps no metadata, so it reports",
			source: `import { BookLoanRequest } from './LoanTypes';
export class BookLoan {
    constructor(input: BookLoanRequest) { void input; }
}
`,
			ids: []string{"typeOverValue"},
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runDecoratorMetadata(test, testCase.source, true)
			if len(testCase.ids) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.ids...)
		})
	}

	// The control. Without the option nothing reaches run time, so the class import that is silent
	// above is an ordinary type-only import and reports.
	test.Run("the same constructor without emitDecoratorMetadata reports", func(test *testing.T) {
		test.Parallel()
		result := runDecoratorMetadata(test, `import { CatalogEntity } from './decorators';
import { BookLoanRequest } from './LoanTypes';
@CatalogEntity()
export class BookLoan {
    constructor(input: BookLoanRequest) { void input; }
}
`, false)
		rule_testing.ExpectFindings(test, result, "typeOverValue")
	})
}
