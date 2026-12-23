package migrations

import "embed"

//go:embed *.sql
var files embed.FS

func Read(name string) ([]byte, error) { return files.ReadFile(name) }
