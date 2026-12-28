// Test for a rule the database keeps by itself: cabin class names on one ship (migration 00016).

package catalog

import (
	"testing"

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// The English name decides: a different translation doesn't make a second Berth on the same ship allowed.
func TestSecondCabinClassWithSameEnglishNameIsRefused(t *testing.T) {
	pool := testdb.New(t, testdb.Empty)
	const insert = `INSERT INTO cabin_class (starship_id, seq, name, guests_per_cabin, cabin_count)
		VALUES ('00000001-0000-7000-8000-0000000000aa', $1, $2, 4, 10)`
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO starship (id, name, registry)
		VALUES ('00000001-0000-7000-8000-0000000000aa', 'Test Ship', 'BSV-0001')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), insert, 1, `{"en": "Berth", "pl": "Koja"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), insert, 2, `{"en": "Berth", "pl": "Kuszetka"}`); err == nil {
		t.Error("the second Berth was accepted, want it refused")
	}
}
