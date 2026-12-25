package doc

import "testing"

// Print gives a line comment a line of its own behind another, whether the other is written or still waits for its line
// to end, and changes nothing about one alone (#decpwp5).
func TestALineCommentTakesALineOfItsOwn(test *testing.T) {
	test.Parallel()
	comment := func(words string) Doc { return NewLabel(LineCommentLabel, Text(words)) }
	trailing := func(words string) Doc { return NewLineSuffix(Concat{Text(" "), comment(words)}) }
	for _, fixture := range []struct {
		name     string
		document Doc
		want     string
	}{
		{"one that waits until the text ends", Concat{Text("a"), trailing("// one"), Text(";")}, "a; // one"},
		{"two that wait", Concat{Text("a"), trailing("// one"), Text(";"), trailing("// two")}, "a; // one\n// two"},
		{"one that leads, behind one that waits",
			NewIndent(Concat{Text("a"), trailing("// one"), comment("// two"), Hardline, Text("b")}),
			"a // one\n  // two\n  b"},
		{"one on each of two lines", Concat{Text("a"), trailing("// one"), Hardline, Text("b"), trailing("// two")},
			"a // one\nb // two"},
	} {
		if printed := Print(fixture.document, Options{PrintWidth: 80, TabWidth: 2}); printed != fixture.want {
			test.Errorf("%s: prints %q, want %q", fixture.name, printed, fixture.want)
		}
	}
}
