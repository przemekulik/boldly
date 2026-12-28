// Test that the demo data's texts are complete: the database can't check translations (ADR 0021) and doesn't limit a
// description's length (ADR 0022).

package catalog

import (
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/przemekulik/boldly/engine/internal/language"
	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// maxDescription is the most characters a description may have, in any language (ADR 0022 rule 2).
const maxDescription = 300

// Every text has exactly our languages, none of them empty, and no description is too long. A misspelled code, e.g.
// "lp", shows up here too.
func TestDemoDataIsTranslated(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)
	// Each query lists one kind of text: which row it belongs to, and the text.
	texts := map[string]string{
		"voyage name":             "SELECT id, name FROM voyage",
		"voyage description":      "SELECT id, description FROM voyage",
		"cabin class name":        "SELECT id, name FROM cabin_class",
		"cabin class description": "SELECT id, description FROM cabin_class",
		"trek type name":          "SELECT id, name FROM trek_type",
		"trek type description":   "SELECT id, description FROM trek_type",
		"starship description":    "SELECT id, description FROM starship",
		"destination description": "SELECT id, description FROM destination",
	}
	want := language.Codes()
	slices.Sort(want)
	for kind, query := range texts {
		t.Run(kind, func(t *testing.T) {
			rows, err := pool.Query(t.Context(), query)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			checked := 0 // so that a query that finds nothing is noticed
			for rows.Next() {
				var id string
				var text language.Text
				if err := rows.Scan(&id, &text); err != nil {
					t.Fatal(err)
				}
				checked++
				var got []string
				for code, translated := range text {
					got = append(got, code)
					if translated == "" {
						t.Errorf("%s: the text in %q is empty", id, code)
					}
					// Characters, not bytes: a Polish letter like ś takes two bytes. Names are far below the limit.
					if n := utf8.RuneCountInString(translated); n > maxDescription {
						t.Errorf("%s: the text in %q has %d characters, want at most %d", id, code, n, maxDescription)
					}
				}
				slices.Sort(got) // a map has no order
				if !slices.Equal(got, want) {
					t.Errorf("%s: the text is in %v, want %v", id, got, want)
				}
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			if checked == 0 {
				t.Error("found no texts to check")
			}
		})
	}
}
