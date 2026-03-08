package issue

import "time"

type Comment struct {
	Author    string
	Body      string
	CreatedAt time.Time
}
