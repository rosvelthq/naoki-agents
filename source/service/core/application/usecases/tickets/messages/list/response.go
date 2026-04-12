package list

import "time"

type MessageItem struct {
	ID        string
	Author    string
	Message   string
	CreatedAt time.Time
}

type Response struct {
	Items []MessageItem
	Total int
}
