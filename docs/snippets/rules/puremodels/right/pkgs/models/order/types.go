package order

import "time"

type Order struct {
	Title string
	Paid  *time.Time
}
