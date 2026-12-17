//go:build phase7qa

package storage

import _ "embed"

const Phase7 = true
const TablePrefix = "v9_"

//go:embed migrations/009_timing.sql
var timing string

func init() {
	migrations = append(migrations, timing)
}
