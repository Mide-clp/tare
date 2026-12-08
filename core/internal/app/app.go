// Package app holds the product's names. A rename changes this file.
// A rename also changes the module path in go.mod, the binary name in the Makefile
// and the compose project name in compose.yaml.
package app

const (
	// DisplayName is the product name as shown to people.
	DisplayName = "Tare"
	// Slug is the lower-case name: database schema, binary, file names.
	Slug = "tare"
	// EnvPrefix starts the app's own environment variables (TARE_PUBLIC_MODE…).
	EnvPrefix = "TARE_"
	// Version is the build version.
	Version = "0.1.0"
)

// UserAgent is sent to outside services. It names only the product.
const UserAgent = "tare/0.1"
