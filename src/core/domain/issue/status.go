package issue

type Status string

const (
	StatusBacklog    Status = "backlog"
	StatusTodo       Status = "todo"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
	StatusCancelled  Status = "cancelled"
)

func (s Status) IsProcessable() bool {
	switch s {
	case StatusBacklog, StatusTodo:
		return true
	default:
		return false
	}
}

func (s Status) String() string {
	return string(s)
}
