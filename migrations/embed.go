// Package migrations содержит встроенные SQL-скрипты миграций базы данных.
package migrations

import "embed"

// FS предоставляет доступ к файлам миграций через embed.FS.
//
//go:embed *.sql
var FS embed.FS
