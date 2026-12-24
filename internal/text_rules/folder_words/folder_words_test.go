package folder_words

import "testing"

// goSpelling is Go's, as cohere-go/consistency-require-separated-folder-words hands it in.
var goSpelling = Spelling{Separators: "_", Joiner: "_"}

// The split itself, in Go's spelling, on every folder the census of cohere reports and a few of a shop's, each with
// the spelling it asks for, and on the names it must leave alone: words a split would break, names already separated,
// and names that split no way because no word list holds them. An empty want is a name that passes.
func TestSeparated(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name string
		want string
	}{
		// The cohere census.
		{"textrules", "text_rules"},
		{"benchresults", "bench_results"},
		{"runoutput", "run_output"},
		{"docsdata", "docs_data"},
		{"mediaquery", "media_query"},
		{"formatfiles", "format_files"},
		{"formatoptions", "format_options"},
		{"oracletest", "oracle_test"},
		{"goengine", "go_engine"},
		{"cgotest", "cgo_test"},
		{"analysistest", "analysis_test"},
		{"driverutil", "driver_util"},
		{"inertvalue", "inert_value"},
		{"markertype", "marker_type"},
		{"gotypes", "go_types"},
		{"classmembers", "class_members"},
		{"consistentreturn", "consistent_return"},
		{"dotnotation", "dot_notation"},
		{"nextjs", "next_js"},
		{"regexpattern", "regex_pattern"},
		{"regexsyntax", "regex_syntax"},
		{"detectedsets", "detected_sets"},
		{"optionschema", "option_schema"},
		{"tooldirectory", "tool_directory"},
		{"crosscompile", "cross_compile"},
		{"gocache", "go_cache"},
		{"settingsschema", "settings_schema"},
		{"sqltext", "sql_text"},
		{"testfunctions", "test_functions"},
		{"sourcename", "source_name"},
		{"warningcomment", "warning_comment"},
		{"tsoptions", "ts_options"},
		{"tspath", "ts_path"},
		{"unicodeproperties", "unicode_properties"},
		// A shop's.
		{"ordertest", "order_test"},
		{"shelfinputs", "shelf_inputs"},
		{"orderlines", "order_lines"},
		{"pricecache", "price_cache"},
		{"jsonorders", "json_orders"},
		{"loanstatus", "loan_status"},
		{"printerqueue", "printer_queue"},
		{"labelprinter", "label_printer"},
		{"shelfbuilder", "shelf_builder"},
		// Ties go to the shorter first piece.
		{"gatesample", "gate_sample"},
		{"goplan", "go_plan"},
		// A brand is a word, whole or as a piece.
		{"imessage", ""},
		{"imessagebridge", "imessage_bridge"},
		// An added word, from policy/AddedWords.txt, is a word: a project's own name the lists lack.
		{"micromark", ""},
		{"staticcheck", ""},
		// An added word may be a technical word the lists lack, RFC 768's datagram among them, and a name that runs it
		// together with another word splits on it whole, not as dat_agram.
		{"datagram", ""},
		{"datagramsocket", "datagram_socket"},
		// Three pieces, two of them closed two-letter words.
		{"gouiengine", "go_ui_engine"},
		// Each part on its own, keeping the underscores already there, leading ones included, and lowercased.
		{"text_formatoptions", "text_format_options"},
		{"_formatoptions", "_format_options"},
		{"FormatOptions", "format_options"},
		{"formatoptions_test", "format_options_test"},
		// A plural of a word is one word, though the lists lack it, and only a whole part is read so: a name whose
		// last word is plural still runs its words together.
		{"automations", ""},
		{"webhooks", ""},
		{"hotfixes", ""},
		{"text_automations", ""},
		{"webhookhandlers", "webhook_handlers"},
		// Words a split would break.
		{"workspace", ""},
		{"charset", ""},
		{"gitignore", ""},
		{"changelog", ""},
		{"lowercase", ""},
		{"javascript", ""},
		{"toolchain", ""},
		// Already separated.
		{"format_options", ""},
		{"json_value", ""},
		// Names that split no way, so they pass. Without the three-letter minimum, acheck and withc would split as
		// ac_heck and wi_thc.
		{"vfs", ""},
		{"fmt", ""},
		{"sys", ""},
		{"jsx", ""},
		{"ucd", ""},
		{"cachedvfs", ""},
		{"osvfs", ""},
		{"unist", ""},
		{"graphql", ""},
		{"acheck", ""},
		{"withc", ""},
		{"stage1", ""},
		{"", ""},
		// The go tool's fixture folder, whose name is the go tool's: test and data, and no rule may ask for test_data.
		// Only the reserved spelling is, so a folder that holds it as one part still runs its words together.
		{"testdata", ""},
		{"testdata_cases", "test_data_cases"},
	}
	for _, testCase := range cases {
		got, runTogether := Separated(testCase.name, goSpelling)
		if testCase.want == "" {
			if runTogether {
				test.Errorf("%q is reported as %q, and it passes", testCase.name, got)
			}
			continue
		}
		if !runTogether || got != testCase.want {
			test.Errorf("%q is %q (reported %t), want %q", testCase.name, got, runTogether, testCase.want)
		}
	}
}

// typeScriptSpelling is TypeScript's, as nexus/consistency-require-separated-folder-words hands it in.
var typeScriptSpelling = Spelling{Separators: "_-", Joiner: "-", CaseSeparates: true}

// With a hyphen among the separators, each hyphenated part is judged on its own, as each underscored one is, and a
// split takes the name's own separator, or the spelling's joiner where the name separates no two parts. A leading
// underscore separates no two parts, so it never chooses the joiner. Go's spelling separates on the underscore
// alone, so a hyphenated name there is one part, which splits no way, and passes, and a camel-cased one is one
// part lowercased.
func TestSeparatedBySpelling(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name     string
		spelling Spelling
		want     string
	}{
		{"formatoptions", typeScriptSpelling, "format-options"},
		{"net-worth", typeScriptSpelling, ""},
		{"profileimages-leaf", typeScriptSpelling, "profile-images-leaf"},
		{"by-formatoptions", typeScriptSpelling, "by-format-options"},
		{"text_formatoptions", typeScriptSpelling, "text_format_options"},
		{"_formatoptions", typeScriptSpelling, "_format-options"},
		{"_components", typeScriptSpelling, ""},
		// A capital after a lowercase letter separates where case does, and the name keeps its case. A part that
		// still runs together is split by case where it opens with a capital, or where the name separates by case
		// alone, so the split reads as the rest of the name does.
		{"serviceTypes", typeScriptSpelling, ""},
		{"ProfileImages", typeScriptSpelling, ""},
		{"serviceTypesprofileimages", typeScriptSpelling, "serviceTypesProfileImages"},
		{"ProfileJsonlines", typeScriptSpelling, "ProfileJsonLines"},
		{"Formatoptions", typeScriptSpelling, "FormatOptions"},
		{"networthTypes", typeScriptSpelling, "netWorthTypes"},
		{"Profile-formatoptions", typeScriptSpelling, "Profile-format-options"},
		// An acronym is kept whole before the word after it, as Swift's rule keeps it.
		{"URLSession", typeScriptSpelling, ""},
		{"HTMLParser", typeScriptSpelling, ""},
		{"JSONLINESReader", typeScriptSpelling, "JsonLinesReader"},
		// Go's spelling reads case as nothing: the name is lowercased whole, as it always was.
		{"serviceTypes", goSpelling, "service_types"},
		{"ProfileImages", goSpelling, "profile_images"},
		{"social-media-v2", typeScriptSpelling, ""},
		{"--", typeScriptSpelling, ""},
		{"profileimages-leaf", goSpelling, ""},
		// The go tool's fixture folder passes in TypeScript's spelling too, so neither rule asks for its own.
		{"testdata", typeScriptSpelling, ""},
	}
	for _, testCase := range cases {
		got, runTogether := Separated(testCase.name, testCase.spelling)
		if testCase.want == "" {
			if runTogether {
				test.Errorf("%q in %+v is reported as %q, and it passes", testCase.name, testCase.spelling, got)
			}
			continue
		}
		if !runTogether || got != testCase.want {
			test.Errorf(
				"%q in %+v is %q (reported %t), want %q",
				testCase.name,
				testCase.spelling,
				got,
				runTogether,
				testCase.want,
			)
		}
	}
}
