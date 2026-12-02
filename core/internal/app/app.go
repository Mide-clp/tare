// Package app holds the product's names, so a rename is one change here
// (plus the module path in go.mod, the binary name in the Makefile and the
// compose project name in compose.yaml).
package app

const (
	// DisplayName is the product name as shown to people.
	DisplayName = "Fillproof"
	// Slug is the lower-case name: database schema, user agent, file names.
	Slug = "fillproof"
	// Version is the build version.
	Version = "0.1.0"
)

// UserAgent is sent to outside services. It names only the product.
func UserAgent() string { return Slug + "/" + Version }
