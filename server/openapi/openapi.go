// Package openapi holds the OpenAPI contract of the server.
// The Go code in internal/api is generated from openapi.yaml.
package openapi

import _ "embed"

// Spec is the raw OpenAPI document (YAML), embedded at build time.
//
//go:embed openapi.yaml
var Spec []byte
