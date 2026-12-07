// Package rest holds the REST adapter's contract, openapi.yaml, packed into the program when it is built, so the
// running adapter can serve it without the file next to it.
package rest

import _ "embed" // needed for the //go:embed line below

// OpenAPI is the content of openapi.yaml, as it was when the program was built.
//
//go:embed openapi.yaml
var OpenAPI []byte
