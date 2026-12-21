package product_names

import (
	"slices"
	"strings"
	"testing"
)

// A name names a product where one of its words, cut as a name's words are, is a product's word exactly: case-sensitive
// and whole. Lowercase phi, the golden ratio, an ordinary word holding a product's letters, the bare word connected and
// a non-English word whose ASCII run only holds the letters say nothing.
func TestFindReadsAProductsWordsWholeAndCaseSensitively(test *testing.T) {
	test.Parallel()
	for name, product := range map[string]string{
		"PhiApi":       "Phi",
		"isPhi":        "Phi",
		"Phi":          "Phi",
		"ahra":         "ahra",
		"AhraOS":       "ahra",
		"AHRA_ROOT":    "ahra",
		"ahraSignal":   "ahra",
		"loomJob":      "Loom",
		"LoomRunner":   "Loom",
		"phi_calendar": "",
		"--phi":        "",
		"gapPhiSize":   "Phi",
		"golden-phi":   "",
		"isConnected":  "",
		"Connected":    "",
		"heirloom":     "",
		"Looming":      "",
		"nahrávání":    "",
		"PHI":          "",
		"sahra":        "",
	} {
		finding, found := Policy.Find(name)
		if product == "" {
			if found {
				test.Errorf("Find(%q) found %s in %q, want nothing", name, finding.Product.Product, finding.Word)
			}
			continue
		}
		if !found || finding.Product.Product != product {
			test.Errorf("Find(%q) = %+v, %v, want %s", name, finding, found, product)
		}
	}
}

// A comment's or a string's text names a product where a token names one, read as a name is, or a domain stands with no
// letter or digit beside it; each finding sits where its token or domain starts.
func TestFindInTextReadsTokensAndDomains(test *testing.T) {
	test.Parallel()
	const text = "Built for Phi and Ahra; see https://www.phi.health/x, ahra.ai, connected.app and ahra-signal. " +
		"Not phi, the golden ratio, nor isConnected, connected peers, phi.healthy, myahra.ai, nahrávání, Phiên or " +
		"Phiếu giảm giá."
	want := []string{"Phi", "Ahra", "phi.health", "ahra.ai", "connected.app", "ahra"}
	var got []string
	for _, found := range Policy.FindInText(text) {
		got = append(got, found.Text)
		if !strings.HasPrefix(text[found.Offset:], found.Text) && !strings.HasPrefix(
			strings.ToLower(text[found.Offset:]), found.Text) {
			test.Errorf("%q sits at %d, where the text reads %q", found.Text, found.Offset, text[found.Offset:])
		}
	}
	if !slices.Equal(got, want) {
		test.Errorf("FindInText found %q, want %q", got, want)
	}
}

// policy/ProductNames.json loads with Phi, ahra, Loom and Connected, Connected by its domains alone.
func TestThePolicyFileHoldsItsProducts(test *testing.T) {
	test.Parallel()
	var products []string
	for _, product := range Policy.Products {
		products = append(products, product.Product)
		if product.Product == "Connected" && len(product.Words) != 0 {
			test.Errorf("Connected lists words %q, but the bare word is ordinary English", product.Words)
		}
	}
	if !slices.Equal(products, []string{"Phi", "ahra", "Loom", "Connected"}) {
		test.Errorf("the policy holds %q", products)
	}
}

// Each one-place change that would read the file as something other than meant is refused, with its reason.
func TestLoadRefusesWhatWouldReadAsSomethingElse(test *testing.T) {
	test.Parallel()
	const minimal = `{"about": "a", "products": [{"product": "Phi", "words": ["Phi"], "domains": [], "reason": "r"}]}`
	if _, loadError := Load([]byte(minimal)); loadError != nil {
		test.Fatalf("the minimal file is refused (%v), so no refusal below would mean anything", loadError)
	}
	for _, refused := range []struct {
		name string
		file string
		want string
	}{
		{"unknown key", `{"products": [{"product": "Phi", "words": ["Phi"], "reason": "r", "x": 1}]}`, "unknown field"},
		{"no reason", `{"products": [{"product": "Phi", "words": ["Phi"]}]}`, "a reason"},
		{"nothing to find", `{"products": [{"product": "Phi", "reason": "r"}]}`, "neither words nor domains"},
		{
			"a word cut in two",
			`{"products": [{"product": "ahra", "words": ["AhraOS"], "reason": "r"}]}`,
			"not one word",
		},
		{
			"a word twice",
			`{"products": [{"product": "a", "words": ["Loom"], "reason": "r"}, ` +
				`{"product": "b", "words": ["Loom"], "reason": "r"}]}`,
			"listed twice",
		},
		{
			"a domain in capitals",
			`{"products": [{"product": "Phi", "domains": ["Phi.health"], "reason": "r"}]}`,
			"domain",
		},
		{"a domain without a dot", `{"products": [{"product": "Phi", "domains": ["phi"], "reason": "r"}]}`, "domain"},
	} {
		_, loadError := Load([]byte(refused.file))
		if loadError == nil || !strings.Contains(loadError.Error(), refused.want) {
			test.Errorf("%s: Load gave %v, want a refusal saying %q", refused.name, loadError, refused.want)
		}
	}
}
