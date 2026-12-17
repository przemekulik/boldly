// Setup for all tests in this folder: a test database (see engine/internal/testdb).

package inventory

import (
	"flag"
	"os"
	"testing"

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// TestMain runs once for the whole package, around all the TestXxx functions.
func TestMain(m *testing.M) {
	flag.Parse() // needed before testing.Short() can be read
	stop := testdb.Start()
	code := m.Run()
	stop()
	os.Exit(code)
}
