// Package language holds texts that exist in several languages (ADR 0021).
package language

// English is the complete language: every text has it, so it is shown when a translation is missing.
const English = "en"

// Text is one text in several languages: a map from a language's code to the text in it, e.g. "pl" to the Polish
// text. The database stores it as JSON of the same shape, which the database driver reads straight into the map.
type Text map[string]string

// In returns the text in the language with this code, or in English if it has no translation.
func (t Text) In(code string) string {
	// Reading a map gives a second value, ok: whether the key was there.
	if translated, ok := t[code]; ok {
		return translated
	}
	return t[English]
}
