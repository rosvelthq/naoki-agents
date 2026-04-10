package issue

import (
	"math"
	"time"
)

type Issue struct {
	ID                string
	ProjectID         string
	IssTrackerID      string
	ExternalID        string
	Title             string
	Description       string
	Status            Status
	Priority          Priority
	DueDate           *time.Time
	Assignee          string
	Labels            []string
	Comments          []Comment
	ExternalUpdatedAt *time.Time
	SyncedAt          *time.Time
	Source            string
	SourceURL         string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

func (i *Issue) IsProcessable() bool {
	return len(i.MissingFields()) == 0
}

// MissingFields returns the names of required fields that are empty.
// Only title and assignee are hard requirements; description is optional
// because some trackers store it as page body (blocks) rather than a property.
func (i *Issue) MissingFields() []string {
	var missing []string
	if i.Title == "" {
		missing = append(missing, "title")
	}
	if i.Description == "" {
		missing = append(missing, "description")
	}
	if i.Assignee == "" {
		missing = append(missing, "assignee")
	}
	return missing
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
