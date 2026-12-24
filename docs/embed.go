package docs

import _ "embed"

// OpenAPISpec contains the OpenAPI 3.0.3 contract embedded directly into the binary.
//
//go:embed openapi.yaml
var OpenAPISpec []byte
