// Package api holds the OpenAPI contract. Update openapi.yaml in the same PR as the handler.
package api

import _ "embed"

//go:embed openapi.yaml
var OpenAPI []byte
