// Package product_names is the products that run our shared libraries, read from cohere's policy/ProductNames.json,
// and the one reading of a name, a comment or a string against them: which word or domain names a product (#4de1x11,
// Kirk's ruling on #1ddjmw7).
//
// A word is read case-sensitively and whole, as one of the words file_name_words.WordsOf cuts a name into, so `PhiApi`,
// `isPhi`, `AHRA_ROOT` and `loomJob` say a product and lowercase `phi`, `heirloom` and `nahrávání` never do. A
// comment's or a string's text is cut into tokens first (proseTokens), the shape a name takes in a sentence, and each
// token is read as a name is, whole only where no letter of any script touches it, so Vietnamese `Phiên` is one word
// and never `Phi`. A domain is read in a text wherever no letter or digit stands on
// either side of it, so `www.phi.health` says Phi and `phi.healthy` does not.
//
// nexus/boundary-no-product-name reads it, on in the library sets alone. Where a name sits, and whose it is, is that
// rule's to decide; this package reads only letters.
package product_names

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/policy"
)

// vocabularyFile is the file's shape. Unknown keys are refused when it is read, so a misspelled key is a startup
// failure rather than a product that silently says nothing.
type vocabularyFile struct {
	About    string     `json:"about"`
	Products []*Product `json:"products"`
}

// Product is one product and the spellings that name it.
type Product struct {
	// Product is the product's name as a finding says it.
	Product string `json:"product"`
	// Words are the whole words of a name that name the product, each compared case-sensitively.
	Words []string `json:"words"`
	// Domains are the product's domains, read in a comment's or a string's text.
	Domains []string `json:"domains"`
	// Reason is why these spellings and no others, for the next reader of the file. No finding prints it.
	Reason string `json:"reason"`
}

// Finding is a product a name, a token or a text names: the product, and the word or domain that names it as the
// text spells it.
type Finding struct {
	Product *Product
	Word    string
}

// TextFinding is a product named in a comment's or a string's text: the finding, what in the text names it, the whole
// token holding a word or the domain, and where that starts in the text.
type TextFinding struct {
	Finding
	Text   string
	Offset int
}

// Policy is policy's file, read once. An invalid file panics at startup, which is the loud failure: a vocabulary read
// wrongly would quietly judge less than it appears to.
var Policy = mustLoad(policy.ProductNamesFile())

func mustLoad(data []byte) *Vocabulary {
	loaded, loadError := Load(data)
	if loadError != nil {
		// Invariant: the file is embedded and its test loads it, so a refusal here is a broken build, not a state any
		// run can recover from.
		panic(fmt.Sprintf("policy/ProductNames.json: %v", loadError))
	}
	return loaded
}

// Load reads a product-names file, refusing an unknown key and any product the rule would read as something other
// than meant: no name or no reason, a product with neither words nor domains, which no reading could find, a word that
// WordsOf would never cut out whole, such as `AhraOS`, which it cuts into `Ahra` and `OS`, a word listed twice, and a
// domain that is not lowercase letters, digits, dots and hyphens with a dot inside.
func Load(data []byte) (*Vocabulary, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var file vocabularyFile
	if decodeError := decoder.Decode(&file); decodeError != nil {
		return nil, decodeError
	}
	loaded := &Vocabulary{productOfWord: map[string]*Product{}}
	for index, product := range file.Products {
		if strings.TrimSpace(product.Product) == "" || strings.TrimSpace(product.Reason) == "" {
			return nil, fmt.Errorf("product %d (%q): a product needs its name and a reason", index, product.Product)
		}
		if len(product.Words) == 0 && len(product.Domains) == 0 {
			return nil, fmt.Errorf("product %q has neither words nor domains, so nothing would ever name it",
				product.Product)
		}
		for _, word := range product.Words {
			if !slices.Equal(file_name_words.WordsOf(word), []string{word}) {
				return nil, fmt.Errorf("product %q: %q is not one word as a name's words are cut, so it would never "+
					"be found whole", product.Product, word)
			}
			if loaded.productOfWord[word] != nil {
				return nil, fmt.Errorf("product %q: %q is listed twice", product.Product, word)
			}
			loaded.productOfWord[word] = product
		}
		for _, domain := range product.Domains {
			if !isDomain(domain) {
				return nil, fmt.Errorf("product %q: domain %q must be lowercase letters, digits, dots and hyphens, "+
					"with a dot inside", product.Product, domain)
			}
		}
		loaded.Products = append(loaded.Products, product)
	}
	return loaded, nil
}

// isDomain reports whether text is a lowercase domain: letters, digits, dots and hyphens, with a dot inside.
func isDomain(text string) bool {
	inside := strings.Trim(text, ".")
	if inside != text || !strings.Contains(inside, ".") {
		return false
	}
	return strings.TrimLeft(text, "abcdefghijklmnopqrstuvwxyz0123456789.-") == ""
}
