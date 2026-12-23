package driver

import (
	"bufio"
	"fmt"
	"sort"
)

// notJudgedFiles is the files a lint record says the child's typed rules did not judge, sorted by path. A record that
// names one without its reason, twice, or among its crashes too is refused: the first says a file fell short and not
// how, and the others would count one file as two gaps.
func notJudgedFiles(record *contractLintRecord, language contractLanguage) ([]uncheckedContractFile, error) {
	crashed := make(map[string]bool, len(record.Crashes))
	for _, crash := range record.Crashes {
		crashed[crash.File] = true
	}
	named := make(map[string]bool, len(record.NotJudged))
	var files []uncheckedContractFile
	for _, notJudged := range record.NotJudged {
		if notJudged.File == "" || notJudged.Reason == "" {
			return nil, fmt.Errorf("the lint record names a file not judged with no file or no reason: %q since %q",
				notJudged.File, notJudged.Reason)
		}
		if crashed[notJudged.File] {
			return nil, fmt.Errorf("the lint record names %s as not judged and as crashed", notJudged.File)
		}
		if named[notJudged.File] {
			return nil, fmt.Errorf("the lint record names %s as not judged twice", notJudged.File)
		}
		named[notJudged.File] = true
		files = append(files, uncheckedContractFile{
			File:     notJudged.File,
			Reason:   notJudged.Reason,
			Language: language.Name,
		})
	}
	sort.Slice(files, func(first, second int) bool { return files[first].File < files[second].File })
	return files, nil
}

// printNotJudged says each reason the typed rules left files unjudged for once, with its count, in the human view, and
// under `--verbose` the files below it; `--json` lists them in the summary's gaps:
//
//	3 Swift files not judged by the typed rules, since the code there, or code it uses, doesn't type-check; ...
//
// The reason is the child's own clause, printed as it came, so a reason a child adds needs nothing here. The reason
// with the most files comes first.
func printNotJudged(invocation *cohereInvocation, out *bufio.Writer, files []uncheckedContractFile) {
	if invocation.output.Mode == outputJson {
		return
	}
	filesByReason := map[string][]uncheckedContractFile{}
	var reasons []string
	for _, file := range files {
		if filesByReason[file.Reason] == nil {
			reasons = append(reasons, file.Reason)
		}
		filesByReason[file.Reason] = append(filesByReason[file.Reason], file)
	}
	sort.Slice(reasons, func(first, second int) bool {
		if len(filesByReason[reasons[first]]) != len(filesByReason[reasons[second]]) {
			return len(filesByReason[reasons[first]]) > len(filesByReason[reasons[second]])
		}
		return reasons[first] < reasons[second]
	})
	for _, reason := range reasons {
		together := filesByReason[reason]
		language := together[0].Language
		fmt.Fprintf(out, "  %s not judged by the typed rules, since %s\n",
			counted(len(together), language+" file", language+" files"), reason)
		if invocation.output.Mode != outputVerbose {
			continue
		}
		for _, file := range together {
			fmt.Fprintf(out, "    %s\n", file.File)
		}
	}
}
