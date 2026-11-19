// Setup for all tests in this folder: a test database (see engine/internal/testdb),
// plus small helpers the test files here share.

package main

import (
	"flag"
	"os"
	"testing"

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

func TestMain(m *testing.M) {
	flag.Parse()
	stop := testdb.Start()
	code := m.Run()
	stop()
	os.Exit(code)
}

// --- Helpers ---

const service = "/boldly.catalog.v1.CatalogService/"
