package appvars

import (
	"context"
	"log"
	"time"
)

func nextUTCHour(now time.Time) time.Duration {
	n := now.UTC()
	next := time.Date(n.Year(), n.Month(), n.Day(), n.Hour()+1, 0, 0, 0, time.UTC)
	d := next.Sub(n)
	if d <= 0 {
		return time.Hour
	}
	return d
}

// RunHourly reloads the overlay at the top of every UTC hour until ctx is done.
func RunHourly(ctx context.Context, reload func(context.Context) error) {
	timer := time.NewTimer(nextUTCHour(time.Now()))
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			// Schedule the next boundary before reloading so a slow reload does
			// not shift every subsequent run away from the UTC hour boundary.
			timer.Reset(nextUTCHour(time.Now()))
			if err := reload(ctx); err != nil {
				log.Printf("appvars: hourly load: %v", err)
			}
		}
	}
}
