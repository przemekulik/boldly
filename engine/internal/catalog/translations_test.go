// Test that the demo data's texts are complete: the database can't check translations (ADR 0021).

package catalog

import (
	"slices"
	"strings"
	"testing"

	"github.com/przemekulik/boldly/engine/internal/language"
	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// Every text has exactly our languages, none of them empty. A misspelled code, e.g. "lp", shows up here too.
func TestDemoDataIsTranslated(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)
	rows, err := pool.Query(t.Context(), `
		SELECT 'voyage ' || id, name FROM voyage
		UNION ALL SELECT 'cabin class ' || id, name FROM cabin_class
		UNION ALL SELECT 'trek type ' || id, name FROM trek_type`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	want := language.Codes()
	slices.Sort(want)
	checked := map[string]int{} // how many of each thing, so that a query that finds none is noticed
	for rows.Next() {
		var thing string // e.g. "voyage 00000003-…"
		var name language.Text
		if err := rows.Scan(&thing, &name); err != nil {
			t.Fatal(err)
		}
		checked[thing[:strings.LastIndex(thing, " ")]]++ // the part before the ID
		var got []string
		for code, text := range name {
			got = append(got, code)
			if text == "" {
				t.Errorf("%s: name in %q is empty", thing, code)
			}
		}
		slices.Sort(got) // a map has no order
		if !slices.Equal(got, want) {
			t.Errorf("%s: name is in %v, want %v", thing, got, want)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"voyage", "cabin class", "trek type"} {
		if checked[kind] == 0 {
			t.Errorf("found no %s to check", kind)
		}
	}
}
