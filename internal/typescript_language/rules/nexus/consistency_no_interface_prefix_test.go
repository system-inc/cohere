package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const interfacePrefixFile = "/repository/source/Order.ts"

// Every kind of type is reported at its name, exported or not, and told the name with the prefix off, which is one
// nexus/consistency-require-type-suffix accepts.
func TestConsistencyNoInterfacePrefixFires(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name          string
		sourceText    string
		reported      string
		suggestedName string
	}{
		{"an exported interface", "export interface IOrderInterface { id: string }\n", "IOrderInterface",
			"OrderInterface"},
		{"an interface of the file's own", "interface IOrderInterface { id: string }\n", "IOrderInterface",
			"OrderInterface"},
		{"an interface with no suffix", "export interface IOrder { id: string }\n", "IOrder", "OrderInterface"},
		{"an exported type alias", "export type IOrderType = { id: string };\n", "IOrderType", "OrderType"},
		{"a type alias of the file's own, with no suffix", "type IOrder = { id: string };\n", "IOrder", "OrderType"},
		{"an exported class", "export class IOrder {}\n", "IOrder", "Order"},
		{"a class of the file's own", "class IOrder {}\n", "IOrder", "Order"},
		{"a class expression's name", "export const order = class IOrder {};\n", "IOrder", "Order"},
		{"a class ending in Implementation", "export class IOrderImplementation {}\n", "IOrderImplementation", "Order"},
		{"an exported enum", "export enum IStatus { Open }\n", "IStatus", "Status"},
		{"an enum of the file's own", "enum IStatus { Open }\n", "IStatus", "Status"},
		{"an interface in a namespace", "export namespace Shop { interface IOrderInterface { id: string } }\n",
			"IOrderInterface", "OrderInterface"},
		{"a name with External after its role word", "export type IOrderTypeExternal = { id: string };\n",
			"IOrderTypeExternal", "OrderExternalType"},
		{"a word that opens with a brand's letters", "export interface IPaddingInterface { left: number }\n",
			"IPaddingInterface", "PaddingInterface"},
		{"a word that opens with the frame's letters", "export class IFramework {}\n", "IFramework", "Framework"},
		{"another word that opens with an F", "export interface IFrameworkInterface { name: string }\n",
			"IFrameworkInterface", "FrameworkInterface"},
		{"a capital outside ASCII", "export interface IÉtatInterface { id: string }\n", "IÉtatInterface",
			"ÉtatInterface"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoInterfacePrefix, interfacePrefixFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "interfacePrefix")
			found := result.Diagnostics[0]
			if at := result.SourceFile.Text()[found.Range.Pos():found.Range.End()]; at != testCase.reported {
				test.Errorf("the finding is at %q, want the name %q", at, testCase.reported)
			}
			want := `"` + testCase.reported + `" starts with an "I" that only says interface. Name it "` +
				testCase.suggestedName + `". If the "I" is part of its first word, spell that as one word, "`
			if !strings.HasPrefix(found.Message.Description, want) {
				test.Errorf("message = %q, want it to open %q", found.Message.Description, want)
			}
		})
	}
}

func TestConsistencyNoInterfacePrefixStaysSilent(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name       string
		sourceText string
	}{
		{"a name with no I", "export interface OrderInterface { id: string }\n"},
		{"a word that opens with I", "export type IdentifierType = string;\nexport class Invoice {}\n"},
		{"an initialism of two letters", "export interface IpAddressInterface { text: string }\n"},
		{"a plural initialism", "export type IDsType = string[];\n"},
		{"an initialism before a word", "export class IOStream {}\nexport class IDBStore {}\n"},
		{"a capital and one small letter", "export type IOsVersionType = string;\n"},
		{"I alone", "export interface I { id: string }\n"},
		{"the brands, their small i written as a capital",
			"export interface IMessageThreadInterface { id: string }\nexport type IPhoneModelType = string;\n" +
				"export class IPadLayout {}\nexport enum ICloudStatus { Signed }\n" +
				"export interface ITunesReceiptInterface { id: string }\n"},
		{"a brand and nothing after it", "export class IPhone {}\n"},
		{"a brand before a digit", "export type IPhone15ModelType = string;\n"},
		{"a brand as its owner spells it", "export class iPhoneModel {}\n"},
		{"HTML's iframe", "export interface IFrameProperties { source: string }\nexport class IFrame {}\n"},
		{"the prefix's letters inside a name", "export class SendIMessage {}\nexport class OrderIStatus {}\n"},
		// The rule judges a type's name alone.
		{"a variable", "export const IOrder = 1;\n"},
		{"a function", "export function IOrder() { return 1; }\n"},
		{"a type parameter", "export type ListType<IElement> = IElement[];\n"},
		{"a use of the name", "import type { IOrder } from './Order';\nexport type OrderType = IOrder;\n"},
		{"an anonymous class", "export const order = class {};\n"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test,
				rule_testing.Run(test, ConsistencyNoInterfacePrefix, interfacePrefixFile, testCase.sourceText))
		})
	}
}

// A name someone else gave is left alone, whoever gave it, and the same name of the program's own is reported.
func TestConsistencyNoInterfacePrefixLeavesNamesGivenElsewhere(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		{"an interface merging with TypeScript's own IArguments",
			"export {};\n\ndeclare global {\n    interface IArguments {\n        extra: string;\n    }\n}\n", nil},
		{"a module's own interface of that name", "export interface IArguments {\n    extra: string;\n}\n",
			[]string{"interfacePrefix"}},
		{"what a module the program doesn't implement exports",
			"export {};\n\ndeclare module 'shop/http' {\n    export interface IRequest {\n" +
				"        url: string;\n    }\n    export type IMethod = 'Get';\n    export class ISession {}\n    export enum IState { Open }\n}\n",
			nil},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, ConsistencyNoInterfacePrefix,
				suffixMergeFiles(testCase.sourceText), suffixMergeFile)
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// A name that breaks this rule at its start and nexus/consistency-require-type-suffix at its end is reported by both,
// and both name the same plain name, which neither reports: following either message ends there.
func TestTheInterfacePrefixAndTypeSuffixRulesNameOneName(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name          string
		declare       func(name string) string
		reported      string
		suggestedName string
	}{
		{"an interface", func(name string) string { return "export interface " + name + " { id: string }\n" },
			"IOrder", "OrderInterface"},
		{"a type alias", func(name string) string { return "export type " + name + " = { id: string };\n" },
			"IOrder", "OrderType"},
		{"a class", func(name string) string { return "export class " + name + " {}\n" },
			"IOrderImplementation", "Order"},
		{"a name with External after its role word",
			func(name string) string { return "export type " + name + " = { id: string };\n" },
			"IOrderTypeExternal", "OrderExternalType"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			quotedName := `"` + testCase.suggestedName + `"`
			reported, suggested := testCase.declare(testCase.reported), testCase.declare(testCase.suggestedName)
			prefix := rule_testing.Run(test, ConsistencyNoInterfacePrefix, interfacePrefixFile, reported)
			suffix := rule_testing.Run(test, ConsistencyRequireTypeSuffix, interfacePrefixFile, reported)
			if len(prefix.Diagnostics) != 1 || len(suffix.Diagnostics) != 1 {
				test.Fatalf("the prefix rule reported %d and the suffix rule %d, want one each",
					len(prefix.Diagnostics), len(suffix.Diagnostics))
			}
			if said := prefix.Diagnostics[0].Message.Description; !strings.Contains(said, quotedName) {
				test.Errorf("the prefix rule says %q, want it to name %s", said, quotedName)
			}
			if said := suffix.Diagnostics[0].Message.Description; !strings.Contains(said, quotedName) {
				test.Errorf("the suffix rule says %q, want it to name %s", said, quotedName)
			}
			rule_testing.ExpectClean(test,
				rule_testing.Run(test, ConsistencyNoInterfacePrefix, interfacePrefixFile, suggested))
			rule_testing.ExpectClean(test,
				rule_testing.Run(test, ConsistencyRequireTypeSuffix, interfacePrefixFile, suggested))
		})
	}
}

// The suffix rule's name for an enum-shaped const comes with an alias for its type, and the prefix rule would report
// that alias with the prefix on, so the const's name is given without it. A brand's I stays.
func TestTheTypeSuffixRuleNamesAKindWithNoInterfacePrefix(test *testing.T) {
	test.Parallel()

	for sourceText, kindName := range map[string]string{
		"export const IOperator = { Add: 'Add' } as const;\n":     "OperatorKind",
		"export const IPhoneModel = { Mini: 'Mini' } as const;\n": "IPhoneModelKind",
	} {
		result := rule_testing.Run(test, ConsistencyRequireTypeSuffix, interfacePrefixFile, sourceText)
		rule_testing.ExpectFindings(test, result, "noConstEnumSuffix")
		want := `"` + kindName + `" with a paired "` + kindName + `Type"`
		if said := result.Diagnostics[0].Message.Description; !strings.Contains(said, want) {
			test.Errorf("the suffix rule says %q, want %s", said, want)
		}
	}
}
