// Test that the demo data's texts are complete: the database can't check translations (ADR 0021).

package catalog

import (
	"slices"
	"testing"

	"github.com/przemekulik/boldly/engine/internal/language"
	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// Every text has exactly our languages, none of them empty. A misspelled code, e.g. "lp", shows up here too.
func TestDemoDataIsTranslated(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)
	rows, err := pool.Query(t.Context(), "SELECT id::text, name FROM voyage")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	want := language.Codes()
	slices.Sort(want)
	checked := 0
	for rows.Next() {
		var id string
		var name language.Text
		if err := rows.Scan(&id, &name); err != nil {
			t.Fatal(err)
		}
		checked++
		var got []string
		for code, text := range name {
			got = append(got, code)
			if text == "" {
				t.Errorf("voyage %s: name in %q is empty", id, code)
			}
		}
		slices.Sort(got) // a map has no order
		if !slices.Equal(got, want) {
			t.Errorf("voyage %s: name is in %v, want %v", id, got, want)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Error("found no voyages to check")
	}
}
