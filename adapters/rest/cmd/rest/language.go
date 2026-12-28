// The language of the catalog's texts: passing the client's wish on to the engine, which chooses (ADR 0021).

package main

import (
	"net/http"
	"strings"
)

// varyLanguage is the Vary header of every answer with texts: it tells caches to keep one answer per language.
const varyLanguage = "Accept-Language"

// joinLanguageHeaders wraps the API's addresses (next): a wish list split over several Accept-Language headers becomes
// one, joined with commas, which HTTP defines as the same list. The generated code accepts only one header and would
// answer 400, but a language is never a reason for an error.
func joinLanguageHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if lists := r.Header.Values("Accept-Language"); len(lists) > 1 {
			r.Header.Set("Accept-Language", strings.Join(lists, ","))
		}
		next.ServeHTTP(w, r)
	})
}

// askForLanguage puts the client's Accept-Language, unchanged, into the headers of a call to the engine. wish is nil
// when the client sent none; the engine then answers in English.
func askForLanguage(engineCall http.Header, wish *string) {
	if wish != nil {
		engineCall.Set("Accept-Language", *wish)
	}
}
