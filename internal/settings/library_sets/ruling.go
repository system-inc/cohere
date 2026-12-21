package library_sets

import (
	"github.com/system-inc/cohere/internal/settings"
)

// ruling is one rule's place in a library's union: its setting, and the chains it came from.
type ruling struct {
	setting settings.RuleSetting
	// enabledBy is the chains that turn the rule on, empty for a rule only cohere:typescript turns on.
	enabledBy []string
	// offIn is the chains that turn off a rule cohere:typescript turns on.
	offIn []string
	// decidedBy is the kind of ranking row that chose the stricter of options set differently, empty where every
	// input gave the same.
	decidedBy RankingKind
	// agreementReason is the row's Reason where decidedBy is RankingChainsAgreement, which the departure says.
	agreementReason string
	// declaredReason is a LibraryOptions row's Reason where one gives the rule its options, which the departure says.
	declaredReason string
}

// reason is the departure a library set gives for a rule it sets differently from cohere:typescript.
func (ruling ruling) reason(library Library, chainNames []string) string {
	from := generatedFrom(library, chainNames)
	switch {
	case ruling.declaredReason != "":
		return from + "a LibraryOptions row gives it these options over that reading, at error: " +
			ruling.declaredReason
	case len(ruling.enabledBy) == 0:
		return from + librarySetBase + " turns it on and " + joinWords(ruling.offIn) + " " +
			verbFor(ruling.offIn, "turns", "turn") + " it off, and off is looser, so it is on, at error."
	case len(ruling.offIn) > 0:
		return from + joinWords(ruling.enabledBy) + " " + verbFor(ruling.enabledBy, "turns", "turn") +
			" it on as written here and " + joinWords(ruling.offIn) + " " + verbFor(ruling.offIn, "turns", "turn") +
			" it off, and off is looser, so it is on, at error."
	case ruling.decidedBy == RankingAllowance:
		return from + everyOne(chainNames) + " turns it on, and this keeps only the allowances all of them and " +
			librarySetBase + " grant, at error."
	case ruling.decidedBy == RankingRestriction:
		return from + everyOne(chainNames) + " turns it on, and this keeps every restriction any of them or " +
			librarySetBase + " names, at error."
	case ruling.decidedBy == RankingChainsAgreement:
		return from + everyOne(chainNames) + " turns it on as written here, and this keeps that form over " +
			librarySetBase + "'s, at error: " + ruling.agreementReason
	}
	return from + everyOne(chainNames) + " turns it on as written here, at error."
}

// everyOne is how a reason names all of a library's chains as the subject of a sentence.
func everyOne(chainNames []string) string {
	if len(chainNames) == 1 {
		return "it"
	}
	return "every one of them"
}

// generatedFrom opens every reason a library set gives: where the set came from, and the ruling it follows.
func generatedFrom(library Library, chainNames []string) string {
	chains := "the consumer chains that judge"
	if len(chainNames) == 1 {
		chains = "the one consumer chain that judges"
	}
	return "Generated as the strictest reading of " + chains + " the code of " + library.Name + ", " +
		joinWords(chainNames) + " (" + ticket + "): "
}

// verbFor is singular for one name and plural for more.
func verbFor(names []string, singular string, plural string) string {
	if len(names) == 1 {
		return singular
	}
	return plural
}
