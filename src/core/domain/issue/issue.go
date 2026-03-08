package issue

import (
	"math"
	"time"
)

type Issue struct {
	ID          string
	ExternalID  string
	Title       string
	Description string
	Status      Status
	Priority    Priority
	DueDate     *time.Time
	Assignee    string
	Comments    []Comment
	Source      string
}

func (i *Issue) IsProcessable() bool {
	return i.Assignee != "" && i.Title != "" && i.Description != ""
}

// CalculateUrgency returns a score where higher values mean more urgent.
// Combines explicit priority with due-date proximity.
func (i *Issue) CalculateUrgency(now time.Time) int {
	score := int(i.Priority) * 100

	if i.DueDate != nil {
		hoursUntilDue := i.DueDate.Sub(now).Hours()
		switch {
		case hoursUntilDue <= 0:
			score += 400 // overdue
		case hoursUntilDue <= 24:
			score += 300
		case hoursUntilDue <= 72:
			score += 200
		case hoursUntilDue <= 168: // 1 week
			score += 100
		default:
			daysAway := hoursUntilDue / 24
			score += int(math.Max(0, 100-daysAway))
		}
	}

	return score
}
