// Package web встраивает простой веб-клиент (одна HTML-страница).
package web

import _ "embed"

//go:embed index.html
var Index []byte
