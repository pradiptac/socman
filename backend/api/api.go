// Package api embeds the published contract.
package api

import _ "embed"

//go:embed openapi.yaml
var OpenAPI []byte
