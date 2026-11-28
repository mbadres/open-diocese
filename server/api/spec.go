// Package api holds the OpenAPI contract of the server.
// The Go code in internal/api is generated from openapi.yaml.
package api

import _ "embed"

// OpenAPI is the raw OpenAPI document (YAML), embedded at build time.
//
//go:embed openapi.yaml
var OpenAPI []byte
