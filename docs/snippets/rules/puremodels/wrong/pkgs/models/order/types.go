package order

import "database/sql"

type Order struct {
	Title string
	Paid  sql.NullTime
}
