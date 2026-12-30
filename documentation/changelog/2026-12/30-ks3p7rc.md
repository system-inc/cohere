A cached Go run notices an edit to a `staticcheck.conf` wherever a package's files say they are (#ks3p7rc). Two kinds of
package could go on showing the old findings: one whose every file imports "C", and one with a `//line` directive above
its package clause, as a generated parser names its grammar, when the edited file sat beside the grammar. A run with
`--no-cache` always said the right thing.
