package markdown

import (
	"testing"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/format/markdown/markdown_testing"
)

// markersAsWritten are texts that format to themselves under every option set and proseWrap: emphasis and strong
// keep the markers the source wrote (#ztfxyw0), both kinds side by side, in every block that holds them, nested
// in each other, and where a marker's neighbour is the other marker, an escape or a letter.
var markersAsWritten = []string{
	"*a* and _b_, **c** and __d__\n",
	"- *a* and _b_\n- **c** and __d__\n",
	"1. *a* and _b_\n2. **c** and __d__\n",
	"# *a* _b_ **c** __d__\n",
	"> *a* _b_ **c** __d__\n",
	"| *a* | _b_ | **c** | __d__ |\n| --- | --- | ----- | ----- |\n| _e_ | *f* | __g__ | **h** |\n",
	"*a _b_ c*\n",
	"_a *b* c_\n",
	"__a *b* c__\n",
	"**a _b_ c**\n",
	"***x***\n",
	"___x___\n",
	"**_x_**\n",
	"__*x*__\n",
	"*__x__*\n",
	"_**x**_\n",
	"1*2*3\n",
	"a**b**c\n",
	"*a*b\n",
	"中文 _强调_ 中文\n",
	"*\\_a*\n",
	"_\\*a_\n",
	"**\\_a**\n",
	"__\\*a__\n",
	"_a\\__\n",
	"*a\\**\n",
}

// markersAcrossReflow are texts whose lines proseWrap always and never join or wrap: the whitespace beside a marker
// changes, a line break between CJK and Latin included, and the emphasis must parse as the source wrote it.
var markersAcrossReflow = []string{
	"中文\n_强调_\n",
	"_强调_\n中文\n",
	"abc\n_def_\nghi\n",
	"*a\nb*\n",
	"_a\nb_\n",
	"__a\nb__\n",
	"x _a b c d e f g h i j k l m n o p q r s t u v w x y z a b c d e f g h i j k l m n o p q r s t u v w x y z_ y\n",
}

// TestEmphasisAndStrongKeepTheirMarkers holds the printer to the markers the source wrote (#ztfxyw0): every text
// in markersAsWritten formats to itself, and every text in either list keeps its emphasis and strong, each with
// the marker it opened with (markdown_testing.MarkersAsWritten), and formats to itself a second time.
func TestEmphasisAndStrongKeepTheirMarkers(test *testing.T) {
	test.Parallel()
	asWritten := map[string]bool{}
	for _, text := range markersAsWritten {
		asWritten[text] = true
	}
	for variantIndex, options := range formatVariants {
		for _, proseWrap := range []string{"preserve", "always", "never"} {
			for _, input := range append(append([]string{}, markersAsWritten...), markersAcrossReflow...) {
				formatted, formatError := formatWithProseWrap(input, options, proseWrap, nil)
				if formatError != nil {
					test.Errorf("variant %d, %s, %q: %v", variantIndex, proseWrap, input, formatError)
					continue
				}
				if asWritten[input] && formatted != input {
					test.Errorf("variant %d, %s, %q: %s", variantIndex, proseWrap, input,
						differential.FirstDifference(input, formatted))
				}
				if writtenError := markdown_testing.MarkersAsWritten(input, formatted); writtenError != nil {
					test.Errorf("variant %d, %s, %q formatted to %q: %v", variantIndex, proseWrap, input, formatted,
						writtenError)
				}
				// Formatted output formats to itself, or every run rewrites what the last one wrote.
				again, againError := formatWithProseWrap(formatted, options, proseWrap, nil)
				if againError != nil || again != formatted {
					test.Errorf("variant %d, %s, %q: formatted again (%v): %s", variantIndex, proseWrap, input,
						againError, differential.FirstDifference(formatted, again))
				}
			}
		}
	}
}
