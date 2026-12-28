// The languages we have, and choosing the one that fits a request best.

package language

import (
	"slices"

	"golang.org/x/text/language" // reads Accept-Language and compares languages; used only in this package
)

// codes are the languages our texts exist in. A new language is one more code here, plus its texts (ADR 0021).
// English comes first: the first one is chosen when nothing fits.
var codes = []string{English, "pl"}

// matcher finds the best of our languages for a wish list. It is built once, when the program starts.
var matcher = newMatcher(codes)

// Codes returns the languages our texts exist in, as a copy, so that callers can't change our list.
func Codes() []string { return slices.Clone(codes) }

// Choose returns the code of our language that fits best. acceptLanguage is the value of an Accept-Language header:
// the client's wish list, e.g. "pl-PL,pl;q=0.9,en;q=0.7", where q says how much each one is wanted, from 0 to 1.
// Without a fitting language the answer is English, also for an empty or unreadable list: never an error.
func Choose(acceptLanguage string) string {
	// tags are the wishes, most wanted first. The two values we skip with _ are their q values, which the order
	// already reflects.
	tags, _, err := language.ParseAcceptLanguage(acceptLanguage)
	if err != nil {
		return English
	}
	// index is the position in codes of the best match, or 0, English, when nothing fits.
	_, index, _ := matcher.Match(tags...) // tags... passes the list's items as separate arguments
	return codes[index]
}

// --- Helpers ---

// newMatcher builds the library's matcher for the languages with these codes.
func newMatcher(codes []string) language.Matcher {
	tags := make([]language.Tag, len(codes)) // a Tag is the library's own form of a language code
	for i, code := range codes {
		tags[i] = language.MustParse(code) // stops the program at start-up if a code in our list is misspelled
	}
	return language.NewMatcher(tags)
}
