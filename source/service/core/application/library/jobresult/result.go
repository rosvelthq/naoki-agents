// Package jobresult builds minimal orc_jobs.result JSON (event pointers only).
package jobresult

import "encoding/json"

func WithEventID(eventID string) json.RawMessage {
	if eventID == "" {
		return nil
	}
	b, err := json.Marshal(map[string]string{"event_id": eventID})
	if err != nil {
		return nil
	}
	return b
}

func WithEventIDs(ids []string) json.RawMessage {
	if len(ids) == 0 {
		return nil
	}
	if len(ids) == 1 {
		return WithEventID(ids[0])
	}
	b, err := json.Marshal(map[string][]string{"event_ids": ids})
	if err != nil {
		return nil
	}
	return b
}
