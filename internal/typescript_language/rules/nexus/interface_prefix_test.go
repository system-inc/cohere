package nexus

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// prefixedNames are names with the interface prefix on, each beside the plain name an interface of it is told.
var prefixedNames = map[string]string{
	// Before a word.
	"IUser": "UserInterface", "IUserService": "UserServiceInterface", "IRepository": "RepositoryInterface",
	"IProps": "PropsInterface", "IState": "StateInterface", "IIconProps": "IconPropsInterface",
	"IOptions": "Options", "IInvoice": "InvoiceInterface", "IPayment": "PaymentInterface",
	"IPatient": "PatientInterface", "IDictionary": "DictionaryInterface", "IOrder": "OrderInterface",
	"IPayload": "PayloadInterface", "IDocument": "DocumentInterface", "ISearchResult": "SearchResultInterface",
	"ISubscription": "SubscriptionInterface", "IConfig": "ConfigInterface", "IBase": "BaseInterface",
	"IListener": "ListenerInterface", "ILocal": "LocalInterface", "IShape": "ShapeInterface",
	"IEvent": "EventInterface", "IError": "ErrorInterface", "IMap": "MapInterface",
	"IDisposable": "DisposableInterface", "IPosition": "PositionInterface", "IDevice": "DeviceInterface",
	"IPage": "PageInterface", "IPost": "PostInterface", "IIdea": "IdeaInterface", "IVehicle": "VehicleInterface",
	"ISettings": "SettingsInterface", "IOwner": "OwnerInterface", "IPlugin": "PluginInterface",
	"IThing": "ThingInterface", "IPadding": "PaddingInterface", "IFramework": "FrameworkInterface",
	"IMovieProject": "MovieProjectInterface", "IRacingSession": "RacingSessionInterface",
	"IHeartStation": "HeartStationInterface", "IStockPhoto": "StockPhotoInterface",
	"ICalendarEvent": "CalendarEventInterface", "IMachine": "MachineInterface",
	// Before an initialism spelled as a word.
	"IApiResponse": "ApiResponseInterface", "IHttpClient": "HttpClientInterface", "IUrlParts": "UrlPartsInterface",
	"IJsonValue": "JsonValueInterface", "ISqlQuery": "SqlQueryInterface", "IAwsConfig": "AwsConfigInterface",
	"IUiState": "UiStateInterface", "IUiTheme": "UiThemeInterface", "IDbConnection": "DbConnectionInterface",
	"IDbClient": "DbClientInterface", "IAiModel": "AiModelInterface", "IUi": "UiInterface",
	// Before an initialism in capitals.
	"IHTTPClient": "HttpClientInterface", "IAPIResponse": "ApiResponseInterface", "IUIState": "UiStateInterface",
	"IJSONValue": "JsonValueInterface", "IURLParts": "UrlPartsInterface", "IISOWeek": "IsoWeekInterface",
	"IHTTPAPIKey": "HttpApiKeyInterface", "IURL": "UrlInterface", "IHTTPv2Client": "HttpV2ClientInterface",
	"IOAuthConfig": "OAuthConfigInterface", "ISQLiteStore": "SqliteStoreInterface",
	"IUIDescriptor": "UiDescriptorInterface",
	// Known limits: the I is a word or a letter of its own, and nothing in the name says so.
	"INode": "NodeInterface", "IVec2": "Vec2Interface", "ISpyRound": "SpyRoundInterface",
	"IChingHexagram": "ChingHexagramInterface", "ICSSOptions": "CssOptions",
	// Known limits: brands policy/Brands.json doesn't hold.
	"IDealPayment": "DealPaymentInterface", "IHeartRadioStation": "HeartRadioStationInterface",
}

// unprefixedNames open with no interface prefix, or with one the rule can't tell from a name of its own.
var unprefixedNames = strings.Fields(`
	UserService Icon Item Image Index Input Invoice Identity Iterator2 Island I InodeInterface IbeamInterface
	IPAddress IPv4Address IPv6Address IPRange ISPInfo ICMPPacket IOError IOStats IO IPCMessage IOEither IOOption IORef
	ID IDs IDToken IDType IDsType IDPConfig IdPMetadata IAMRole IAMPolicy ISODateString ISO8601Duration IANATimeZone
	ISOWeek I18nConfig I18nMessages ICUMessage I2CBus I2CDevice IRQHandler IMUReading IRSensor IDBStoreOptions
	IDBWrapper IDBConnection IABTest IIRFilterSettings IOSVersion IOsVersionType ICSFile IOStream IIFEOptions
	IBAN IBANValidation ISINCode IRAAccount IPOListing IRRResult IOU INRAmount ICD10Code ICDCode ICUBed IVDose IVFCycle
	IUDevice IgGTest ITTicket ITDepartment ITAsset ISBN ISBN13 IMDBMovie IKEAProduct IBMPlexWeight IMAXShowing IATACode
	ISSN IIPhase IIIPhase IVPhase IFTTTRecipe IGMedia INGAccount
	IpAddress IoStats IdToken IsoDate IosVersion IcsFile IbanCheck IapiResponse IdbConnection
	IFrame IFrameProps IFrameMessage
	IPhone IPhoneModel IPadLayout ICloud ICloudAccount ITunesTrack IMessageBubble
	ICalEvent ICalFeed IMacModel IPodTrack IRobotVacuum
	IMessage IMessageHandler IMessageQueue IPhoneNumber IPhoneCall IPhoneBook IPhoneInput ICloudProvider ICloudStorage
	ICloudFunction ICloudWatchAlarm ITunesList ITunesFile IPadStart IPodSpec IFrameRate
	IOsProcess IIpRange IIoPort IVmHost IQaReport ITvShow IPrComment IS3Config
	IXAxis I2DSprite _IHidden I_Snake Iorder
	TShirt TShirtSize TVShow TCPSocket TLSOptions TTLCache TCell TItem TKey TableRow TUser TConfig
`)

// interfaceFindings is what subject says of one interface, name, alone in its file.
func interfaceFindings[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	name string,
) []rule.Diagnostic {
	test.Helper()
	source := "export interface " + name + " { id: string }\n"
	return rule_testing.Run(test, subject, interfacePrefixFile, source).Diagnostics
}

// Each name is judged alone in a file of its own, so its letters are all there is to read.
func TestInterfacePrefixIsReadFromTheName(test *testing.T) {
	test.Parallel()

	for name, suggestedName := range prefixedNames {
		found := interfaceFindings(test, ConsistencyNoInterfacePrefix, name)
		if len(found) != 1 {
			test.Errorf("%s gives %d findings, want 1", name, len(found))
			continue
		}
		if said := found[0].Message.Description; !strings.Contains(said, `Name it "`+suggestedName+`".`) {
			test.Errorf("%s is told %q, want it to name %s", name, said, suggestedName)
		}
	}
	for _, name := range unprefixedNames {
		for _, found := range interfaceFindings(test, ConsistencyNoInterfacePrefix, name) {
			test.Errorf("%s is told %q, want nothing", name, found.Message.Description)
		}
	}
}

// quotedNames finds the names a message quotes.
var quotedNames = regexp.MustCompile(`"([A-Za-z0-9]+)"`)

// Every name a rule suggests for a prefixed name is one the prefix rule and the initialism rule both leave, and the
// name to take when the I belongs to the word is too. The suffix rule leaves what the prefix rule suggests.
func TestNoRuleRefusesANameAnotherSuggestsForAPrefixedOne(test *testing.T) {
	test.Parallel()

	isLeft := func(name string, saidBy string) {
		if len(interfaceFindings(test, ConsistencyNoInterfacePrefix, name)) != 0 {
			test.Errorf("%s suggests %s, which the prefix rule reports", saidBy, name)
		}
		if len(interfaceFindings(test, ConsistencyNoUppercaseInitialism, name)) != 0 {
			test.Errorf("%s suggests %s, which the initialism rule reports", saidBy, name)
		}
	}
	initialismsReported := 0
	for name := range prefixedNames {
		for _, found := range interfaceFindings(test, ConsistencyNoInterfacePrefix, name) {
			for _, quoted := range quotedNames.FindAllStringSubmatch(found.Message.Description, -1) {
				if quoted[1] == name || quoted[1] == interfacePrefix {
					continue
				}
				isLeft(quoted[1], "the prefix rule")
				if len(interfaceFindings(test, ConsistencyRequireTypeSuffix, quoted[1])) != 0 {
					test.Errorf("the prefix rule suggests %s, which the suffix rule reports", quoted[1])
				}
			}
		}
		for _, found := range interfaceFindings(test, ConsistencyNoUppercaseInitialism, name) {
			initialismsReported++
			_, suggestion, _ := strings.Cut(found.Message.Description, `Use "`)
			suggestion, _, isNamed := strings.Cut(suggestion, `"`)
			if !isNamed {
				test.Errorf("the initialism rule says %q of %s, want a name", found.Message.Description, name)
				continue
			}
			isLeft(suggestion, "the initialism rule")
		}
		for _, found := range interfaceFindings(test, ConsistencyRequireTypeSuffix, name) {
			for _, quoted := range quotedNames.FindAllStringSubmatch(found.Message.Description, -1) {
				if strings.HasPrefix(quoted[1], interfacePrefix) && quoted[1] != name && quoted[1] != "Interface" &&
					!strings.HasPrefix(prefixedNames[name], quoted[1][:2]) {
					test.Errorf("the suffix rule suggests %s for %s", quoted[1], name)
				}
			}
		}
	}
	if initialismsReported < 5 {
		test.Errorf("the initialism rule reported %d of the names, want the ones in capitals", initialismsReported)
	}
}

// interfacePrefixSubject is the one file a row of interfacePrefixFiles is about.
const interfacePrefixSubject = "source/Subject.tsx"

// runInterfacePrefixFiles runs one of the rules that read the prefix over a program interfacePrefixFiles makes. A row
// that takes one records what it asserts, so the rule's page data lists every message id.
type runInterfacePrefixFiles func(test *testing.T, files map[string]string) rule_testing.Result

func runPrefixRule(test *testing.T, files map[string]string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFiles(test, ConsistencyNoInterfacePrefix, files, interfacePrefixSubject)
}

func runSuffixRule(test *testing.T, files map[string]string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFiles(test, ConsistencyRequireTypeSuffix, files, interfacePrefixSubject)
}

func runInitialismRule(test *testing.T, files map[string]string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithOptionsFor(
		test,
		ConsistencyNoUppercaseInitialism,
		files,
		interfacePrefixSubject,
		func(directory string) ProjectRootOptions { return ProjectRootOptions{ProjectRoot: directory} },
	)
}

// interfacePrefixFiles is a typed program around one file: a component and a type of other files, and a package.
func interfacePrefixFiles(source string) map[string]string {
	return map[string]string{
		interfacePrefixSubject: source,
		"source/Other.tsx": "export function IAgreeCheckbox(properties: object) { return properties; }\n" +
			"export interface IUser { id: string }\nexport class IModel { id = ''; }\n" +
			"export interface PTerm { gain: number }\n" +
			"export type TUser = { id: string };\nexport abstract class AShape { area = 0; }\n",
		"source/Json.d.ts": "declare namespace JSX { interface Element { type: unknown } " +
			"interface IntrinsicElements { [name: string]: unknown } }\n",
		"node_modules/editor/package.json": `{ "name": "editor", "version": "1.0.0", "types": "index.d.ts" }`,
		"node_modules/editor/index.d.ts": "export interface IEditorOptions { language: string }\n" +
			"export interface Position { line: number }\n" +
			"declare global { interface IGlobalEditor { language: string } interface EditorTool { name: string } }\n",
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"module": "ESNext", "moduleResolution": "bundler", "moduleDetection": "force", "types": [], ` +
			`"jsx": "preserve" }, "include": ["source"] }`,
	}
}

// What a name's own file declares and imports is read beside the name. Each case lists the names reported, in order.
func TestInterfacePrefixIsReadBesideItsFile(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name     string
		source   string
		reported string
	}{
		{"a controller's three terms",
			"export interface PTerm { gain: number }\nexport interface ITerm { gain: number }\nexport interface DTerm { gain: number }\n",
			""},
		{"one of them alone", "export interface ITerm { gain: number }\n", "ITerm"},
		{"the terms with their suffix on",
			"export interface PTermInterface { gain: number }\nexport interface ITermInterface { gain: number }\n", ""},
		{"the terms with one renamed so far",
			"export interface PTerm { gain: number }\nexport interface ITermInterface { gain: number }\n", ""},
		{"a sibling another file declares",
			"import type { PTerm } from './Other';\nexport interface ITerm { gain: number }\nexport type TermsType = PTerm | ITerm;\n",
			""},
		{"a falling-block game's pieces",
			"export interface IPiece { turn: 0 }\nexport interface OPiece { turn: 0 }\nexport interface TPiece { turn: 0 }\n",
			""},
		{"a processor's caches and instruction formats",
			"export interface ICache { lines: number }\nexport interface DCache { lines: number }\n" +
				"export interface RType { rd: number }\nexport interface IType { rd: number }\n", ""},
		{"a radio's channels",
			"export interface IChannel { at: number }\nexport interface QChannel { at: number }\n", ""},
		{"steel sections, one of them a T",
			"export interface IBeam { depth: number }\nexport interface TBeam { depth: number }\n", ""},
		{"a video's frames", "export interface IFrame { kind: 'I' }\nexport interface PFrame { kind: 'P' }\n", ""},
		{"siblings in a namespace",
			"export namespace Control { export interface PTerm { gain: number } export interface ITerm { gain: number } }\n",
			""},
		{"a sibling in another scope",
			"export namespace Control { export interface PTerm { gain: number } }\nexport interface ITerm { gain: number }\n",
			"ITerm"},
		{"a letter that says a type alias",
			"export type TUser = { id: string };\nexport interface IUser { id: string }\n", "IUser"},
		{"an imported name whose letter may say a type alias",
			"import type { TUser } from './Other';\nexport interface IUser { user: TUser }\n", "IUser"},
		{"a letter that says an enum", "export enum EStatus { Open }\nexport interface IStatus { open: boolean }\n",
			"IStatus"},
		{"a letter that says a class", "export class CShape {}\nexport interface IShape { area: number }\n", "IShape"},
		{"a letter that says an abstract class",
			"export abstract class AShape {}\nexport interface IShape { area: number }\n", "IShape"},
		{"an imported name whose letter may say an abstract class",
			"import { AShape } from './Other';\nexport interface IShape { of: AShape }\n", "IShape"},
		{"an A that says no class",
			"export interface ABeam { depth: number }\nexport interface IBeam { depth: number }\n", ""},
		{"a chord beside a scale's second", "export type IChord = 'C';\nexport type IIChord = 'D';\n", ""},
		{"a chord beside a scale's third", "export type IChord = 'C';\nexport type IIIChord = 'E';\n", ""},
		{"a chord beside a scale's fourth", "export type IChord = 'C';\nexport type IVChord = 'F';\n", ""},
		{"a prefixed name beside a word whose first letter comes off the same way",
			"export interface XWindow { id: string }\nexport interface IWindow { id: string }\n", ""},
		{"names that go on from a letter of its own",
			"export interface HBeam { depth: number }\nexport interface IBeam { depth: number }\n" +
				"export interface IBeamConnection { bolts: number }\nexport type IBeam2 = 1;\n" +
				"export class IBeamAnalysisPlan {}\n", ""},
		{"names that go on from one, the suffix on each",
			"export interface HBeamInterface { depth: number }\nexport interface IBeamInterface { depth: number }\n" +
				"export interface IBeamConnectionInterface { bolts: number }\n", ""},
		{"a longer word than the letter's own", "export interface HBeam { depth: number }\n" +
			"export interface IBeam { depth: number }\nexport interface IBeamish { boy: string }\n", "IBeamish"},
		{"names that go on from a prefixed one",
			"export interface IUser { id: string }\nexport interface IUserPlan { id: string }\n", "IUser IUserPlan"},
		{"a name that goes on from a type the file doesn't have",
			"export interface HBeam { depth: number }\nexport interface IBeamConnection { bolts: number }\n",
			"IBeamConnection"},
		{"another name beside a letter of its own",
			"export interface PTerm { gain: 1 }\nexport interface ITerm { gain: 1 }\nexport interface IGain { of: 1 }\n",
			"IGain"},
		{"a constant with another letter",
			"export const PTerm = 1;\nexport interface ITerm { gain: number }\n", "ITerm"},
		{"a function's type parameters",
			"export interface Codec<IValue, OValue> { decode(input: IValue): OValue }\nexport interface IValue { id: string }\n",
			"IValue"},

		{"a component's props",
			"interface IAgreeCheckboxProps { checked: boolean }\nexport function IAgreeCheckbox(props: IAgreeCheckboxProps) { return props; }\n",
			""},
		{"a component's properties and options, the component a constant",
			"export interface ILikeButtonProperties { liked: boolean }\n" +
				"export interface ILikeButtonOptions { liked: boolean }\n" +
				"export const ILikeButton = (properties: ILikeButtonProperties) => properties.liked;\n", ""},
		{"a component's props with the suffix on",
			"export interface IBeamCursorPropsInterface { blinking: boolean }\nexport const IBeamCursor = (props: IBeamCursorPropsInterface) => props;\n",
			""},
		{"a component's props with no component", "export interface IAgreeCheckboxProps { checked: boolean }\n",
			"IAgreeCheckboxProps"},
		{"an imported component, rendered",
			"import { IAgreeCheckbox } from './Other';\nexport interface IAgreeCheckboxProps { checked: boolean }\n" +
				"export const agree = <IAgreeCheckbox />;\n", ""},
		{"an imported component's own type",
			"import { IAgreeCheckbox } from './Other';\nexport interface IAgreeCheckboxProps { of: typeof IAgreeCheckbox }\n",
			""},
		{"the options of an interface with the prefix",
			"export interface IUser { id: string }\n" +
				"export interface IUserOptions { user: IUser }\n", "IUser IUserOptions"},
		{"the options of an imported interface with the prefix",
			"import { IUser } from './Other';\nexport interface IUserOptions extends IUser { user: IUser }\n",
			"IUserOptions"},
		{"the options of an imported class with the prefix",
			"import { IModel } from './Other';\nexport interface IModelOptions { id: string }\n" +
				"export const model = new IModel();\n" +
				"export class Model extends IModel {}\n", "IModelOptions"},

		{"an export that renames a type", "interface Account { id: string }\nexport type { Account as IExported };\n",
			"IExported"},
		{"an export list that renames a type",
			"interface Account { id: string }\nexport { type Account as IOne, Account as ITwo };\n", "IOne ITwo"},
		{"a library's type renamed on its way out", "export type { Position as IPlace } from 'editor';\n", "IPlace"},
		{"exports that keep a name, or name a value",
			"const account = 1;\nexport { account as IAccount };\nexport type { IEditorOptions } from 'editor';\n" +
				"export { Position as IPlace } from 'editor';\n", ""},
		{"another file's export whose name is a type here too",
			"export interface Position { at: number }\nexport { Position as IPlace } from 'editor';\n", ""},
		{"an export list in another module's declaration",
			"declare module 'grid' {\n    interface Column { field: string }\n    export type { Column as IColumn };\n}\nexport {};\n",
			""},
		{"an import renamed",
			"import type { Position as IAlias } from 'editor';\nexport const line = (at: IAlias) => at.line;\n", ""},

		{"kinds of declaration",
			"export default interface IThing { name: string }\nexport class IModel { name = ''; }\n" +
				"export declare class IRemote { fetch(): void }\n" +
				"export namespace IShapes { export const count = 3; }\n" +
				"export interface I_Account { id: string }\n", "IThing IModel IRemote"},
		{"a library's global interface, merged into",
			"import 'editor';\ndeclare global { interface IGlobalEditor { spelling: boolean } }\n", ""},
		{"a library's module, merged into",
			"import 'editor';\ndeclare module 'editor' { interface IEditorOptions { count?: boolean } }\n", ""},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, ConsistencyNoInterfacePrefix,
				interfacePrefixFiles(testCase.source), interfacePrefixSubject)
			reported := []string{}
			for _, found := range result.Diagnostics {
				reported = append(reported, result.SourceFile.Text()[found.Range.Pos():found.Range.End()])
			}
			if !slices.Equal(reported, strings.Fields(testCase.reported)) {
				test.Errorf("reported %v, want %q", reported, testCase.reported)
			}
		})
	}
}

// A chord whose I is a numeral is left beside a scale's others, and still is once each of those has the name the
// initialism rule gives it.
func TestANumeralIsReadAsTheInitialismRuleSpellsIt(test *testing.T) {
	test.Parallel()

	for _, name := range []string{"IIChord", "IIIChord", "IVChord"} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := "export type IChord = 'C';\nexport type " + name + " = 'D';\n"
			advice := runInitialismRule(test, interfacePrefixFiles(source))
			if len(advice.Diagnostics) != 1 {
				test.Fatalf("the initialism rule reports %d names, want %s alone", len(advice.Diagnostics), name)
			}
			_, opening, _ := strings.Cut(advice.Diagnostics[0].Message.Description, `Use "`)
			suggestedName, _, isSuggested := strings.Cut(opening, `"`)
			if !isSuggested {
				test.Fatalf("it says %q, want a name to use", advice.Diagnostics[0].Message.Description)
			}
			for _, spelled := range []string{source, strings.Replace(source, name, suggestedName, 1)} {
				for _, found := range runPrefixRule(test, interfacePrefixFiles(spelled)).Diagnostics {
					test.Errorf("in %q the prefix rule says %q, want nothing", spelled, found.Message.Description)
				}
			}
		})
	}
}

// Another capital or two in front is no numeral the rule reads, so the I beside it is the prefix.
func TestOnlyTheFirstNumeralsShowALetterOfItsOwn(test *testing.T) {
	test.Parallel()

	for _, source := range []string{
		"export interface CIConfig { steps: number }\nexport interface IConfig { id: string }\n",
		"export interface VIINerveInterface { at: number }\nexport interface INerveInterface { at: number }\n",
	} {
		if found := runPrefixRule(test, interfacePrefixFiles(source)).Diagnostics; len(found) != 1 {
			test.Errorf("%d findings in %q, want the name with the prefix alone", len(found), source)
		}
	}
}

// A file is named for the type in it, so the initialism rule names a file without the prefix too. A file whose I is its
// own keeps it.
func TestTheInitialismRuleNamesAFileWithoutTheInterfacePrefix(test *testing.T) {
	test.Parallel()

	for fileName, suggestedName := range map[string]string{
		"source/IHTTPClient.ts": "HttpClient.ts",
		"source/IDBStore.ts":    "IdbStore.ts",
	} {
		result := rule_testing.RunTypedFilesWithOptionsFor(
			test,
			ConsistencyNoUppercaseInitialism,
			uppercaseInitialismFiles(fileName, "export const shown = 1;\n"),
			fileName,
			func(directory string) ProjectRootOptions { return ProjectRootOptions{ProjectRoot: directory} },
		)
		rule_testing.ExpectFindings(test, result, "uppercaseInitialismFileName")
		if said := result.Diagnostics[0].Message.Description; !strings.Contains(said, `"`+suggestedName+`"`) {
			test.Errorf("%s is told %q, want it to name %s", fileName, said, suggestedName)
		}
	}
}

// A name in screaming snake case is most often an outside system's own, so its I is left on it, with a type's suffix
// after it or without one. The initialism rule leaves the name whole, as it leaves `HTTP_STATUS`.
func TestAScreamingSnakeCaseNameKeepsItsI(test *testing.T) {
	test.Parallel()

	for _, name := range []string{"IURL_MAP", "IHTTP_STATUS", "IUI_THEME", "IDB_CONFIG"} {
		for _, source := range []string{
			"export type " + name + " = { id: string };\n",
			"export interface " + name + " { id: string }\n",
			"export class " + name + " {}\n",
			"export enum " + name + " { Open }\n",
		} {
			rule_testing.ExpectClean(test,
				rule_testing.Run(test, ConsistencyNoInterfacePrefix, interfacePrefixFile, source))
			if covered := uppercaseInitialismFindings(test, "subject.ts", source); len(covered) != 0 {
				test.Errorf("the initialism rule reports %v in %q, want nothing", covered, source)
			}
		}
		for _, suffix := range []string{"Type", "Interface"} {
			rule_testing.ExpectClean(test, rule_testing.Run(test, ConsistencyNoInterfacePrefix, interfacePrefixFile,
				"export type "+name+suffix+" = { id: string };\n"))
		}
	}
}

// A name the language, the platform or an installed package gives as a global is not one to take, since a type of that
// name hides the global from the code around it. A type's suffix keeps most names clear of one.
func TestNoGlobalsNameIsSuggestedForAPrefixedOne(test *testing.T) {
	test.Parallel()

	isGlobal := func(name string) string { return `"` + name + `" is already the name of a global` }
	for _, testCase := range []struct {
		name   string
		run    runInterfacePrefixFiles
		source string
		says   string
	}{
		{"a class named as the language's", runPrefixRule, "export class IMap {}\n", isGlobal("Map")},
		{"a class named as the language's error", runPrefixRule,
			"export class IError { text = ''; }\n", isGlobal("Error")},
		{"an enum named as the platform's", runPrefixRule, "export enum IEvent { Open }\n", isGlobal("Event")},
		{"a class named as a type with no value", runPrefixRule, "export class IRecord {}\n", isGlobal("Record")},
		{"a class named as a value with no type", runPrefixRule, "export class IImage {}\n", isGlobal("Image")},
		{"a class expression, whose own body would lose it", runPrefixRule,
			"export const store = class IMap { held = new Map<string, string>(); };\n", isGlobal("Map")},
		{"a class in a namespace", runPrefixRule, "export namespace Shop { export class IMap {} }\n", isGlobal("Map")},
		{"an export", runPrefixRule,
			"interface Place { at: string }\nexport type { Place as IEvent };\n", isGlobal("Event")},
		{"a class named as an installed package's global", runPrefixRule,
			"import 'editor';\nexport class IEditorTool {}\n", isGlobal("EditorTool")},
		{"a class beside a type whose new name is the platform's", runPrefixRule,
			"export type Binary = 1;\nexport class IBinary {}\n", `, and this file already has a "Binary".`},
		{"an interface whose suffix the platform's name has", runPrefixRule,
			"export interface IResizeObserverOptions { box: string }\n", isGlobal("ResizeObserverOptions")},
		{"an interface", runPrefixRule, "export interface IMap { id: string }\n", `Name it "MapInterface".`},
		{"a type alias", runPrefixRule, "export type IError = { text: string };\n", `Name it "ErrorType".`},
		{"a class whose plain name no library has", runPrefixRule, "export class IOrder {}\n", `Name it "Order".`},
		{"a class beside the file's own type of the global's name", runPrefixRule,
			"export class Map {}\nexport class IMap {}\n", `this file already has a "Map"`},
		{"the initialism rule, which names no suffix", runInitialismRule,
			"export interface IJSONWebKey { kty: string }\n", isGlobal("JsonWebKey")},
		{"the initialism rule on a name no library has", runInitialismRule,
			"export interface IJSONWebLock { id: string }\n", `Use "JsonWebLock"`},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			files := interfacePrefixFiles(testCase.source)
			files["tsconfig.json"] = strings.Replace(files["tsconfig.json"], `"lib": ["ES2022"]`,
				`"lib": ["ES2022", "DOM"]`, 1)
			result := testCase.run(test, files)
			if len(result.Diagnostics) != 1 {
				test.Fatalf("%d findings, want 1", len(result.Diagnostics))
			}
			if said := result.Diagnostics[0].Message.Description; !strings.Contains(said, testCase.says) {
				test.Fatalf("it says %q, want %q in it", said, testCase.says)
			}
			rule_testing.RecordAssertedCase(test, result)
		})
	}
}

// The message never offers a name the file has, and what the suffix and initialism rules suggest follows the same
// reading of the file.
func TestInterfacePrefixSaysWhatTheFileAllows(test *testing.T) {
	test.Parallel()

	const taken = `, and this file already has a "`
	for _, testCase := range []struct {
		name   string
		run    runInterfacePrefixFiles
		source string
		says   string
	}{
		{"an enum beside the plain one", runPrefixRule, "export enum Status { Open }\nexport enum IStatus { Active }\n",
			taken + `Status". Give it a name that says how the two differ.`},
		{"a class beside an interface that gives its name up", runPrefixRule,
			"interface Order { id: string }\nexport class IOrder implements Order { id = ''; }\n",
			`This file already has a "Order". Rename that to "OrderInterface" first, then name this one "Order".`},
		{"a class ending in Implementation beside one", runPrefixRule,
			"export interface Order { id: string }\nexport class IOrderImplementation implements Order { id = ''; }\n",
			`Rename that to "OrderInterface" first, then name this one "Order".`},
		{"a type alias beside an interface that gives its name up", runPrefixRule,
			"export interface OrderType { id: string }\nexport type IOrder = { of: OrderType };\n",
			`Rename that to "OrderTypeInterface" first, then name this one "OrderType".`},
		{"a class beside an interface whose new name the file has", runPrefixRule,
			"export interface OrderInterface { id: string }\nexport interface Order { id: string }\nexport class IOrder {}\n",
			taken + `Order".`},
		{"a class beside a function of the plain name", runPrefixRule,
			"export function Order() { return 1; }\nexport class IOrderImplementation {}\n", taken + `Order".`},
		{"an interface extending the plain one", runPrefixRule,
			"export interface OrderInterface { id: string }\nexport interface IOrder extends OrderInterface { lines: string[] }\n",
			taken + `OrderInterface".`},
		{"an interface beside an import of the plain name", runPrefixRule,
			"import type { Position as PlaceInterface } from 'editor';\nexport interface IPlace { at: PlaceInterface }\n",
			taken + `PlaceInterface".`},
		{"an interface beside the class that implements it", runPrefixRule,
			"export interface IUser { id: string }\nexport class User implements IUser { id = ''; }\n",
			`Name it "UserInterface".`},
		{"a class expression in a constant of the plain name", runPrefixRule, "export const Order = class IOrder {};\n",
			`Name it "Order".`},
		{"an export that could keep the type's name", runPrefixRule,
			"class Account {}\nexport type { Account as IAccount };\n", `Name it "Account".`},
		{"an export of a type exported already", runPrefixRule,
			"export interface Account { id: string }\nexport type { Account as IAccount };\n", taken + `Account".`},
		{"a name whose words split at a guess", runPrefixRule, "export interface IOrderABCart { id: string }\n",
			`No name is suggested, since where this name's words split is a guess.`},
		{"a word the I belongs to", runPrefixRule, "export interface INode { links: number }\n",
			`If the "I" is part of its first word, spell that as one word, "InodeInterface".`},

		{"the suffix rule beside a sibling letter", runSuffixRule,
			"export interface PTermInterface { gain: number }\nexport interface ITerm { gain: number }\n",
			`Rename to "ITermInterface"`},
		{"the initialism rule beside the plain name", runInitialismRule,
			"export interface ApiResponse { id: string }\nexport interface IAPIResponse { status: number }\n",
			`This file already has a "ApiResponse", so give it a name that says how the two differ`},
		{"the initialism rule beside an interface that gives its name up", runInitialismRule,
			"export interface ApiResponse { id: string }\nexport class IAPIResponse {}\n",
			`This file already has a "ApiResponse". Rename that to "ApiResponseInterface" first, then name this one ` +
				`"ApiResponse": `},
		{"the initialism rule on a name whose words split at a guess", runInitialismRule,
			"export interface IOrderABCart { id: string }\n", "No spelling is suggested"},
		{"the initialism rule", runInitialismRule,
			"export interface IAPIResponse { status: number }\n", `Use "ApiResponse"`},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := testCase.run(test, interfacePrefixFiles(testCase.source))
			if len(result.Diagnostics) != 1 {
				test.Fatalf("%d findings, want 1", len(result.Diagnostics))
			}
			if said := result.Diagnostics[0].Message.Description; !strings.Contains(said, testCase.says) {
				test.Fatalf("it says %q, want %q in it", said, testCase.says)
			}
			rule_testing.RecordAssertedCase(test, result)
		})
	}
}
