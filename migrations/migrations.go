// Package migrations встраивает SQL-миграции в бинарник приложения.
package migrations

import "embed"

// FS содержит файлы *.sql, применяемые по порядку имён.
//
//go:embed *.sql
var FS embed.FS
