// Package db embebe las migraciones SQL en el binario, para que
// "junkbox-backend migrate" las aplique sin goose instalado (DEPLOY-01).
package db

import "embed"

// Migrations son los archivos de db/migrations, en la raíz del FS como
// "migrations/<archivo>.sql".
//
//go:embed migrations/*.sql
var Migrations embed.FS
