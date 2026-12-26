// Package openapi содержит встроенную OpenAPI/Swagger спецификацию сервиса GophKeeper.
package openapi

import _ "embed"

// SwaggerSpec содержит JSON-описание REST API, сгенерированное из gophkeeper.proto.
//
//go:embed gophkeeper.swagger.json
var SwaggerSpec []byte
