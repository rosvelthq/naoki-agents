package fork

import "naokiagents/services/conversations"

// ForkedEvent is the row the parent gains when a fork is cut from it: the
// child and the position it keeps, so the link reads from the parent too.
func ForkedEvent(childID string, at int64) (conversations.NewMessage, error) {
	payload, err := conversations.NewPayload(conversations.EventView{
		Kind: conversations.EventForked, ToThreadID: childID, AtPosition: &at,
	}, nil)
	if err != nil {
		return conversations.NewMessage{}, err
	}
	row := conversations.NewMessage{Type: conversations.TypeEvent, Payload: payload}
	if err := row.Validate(); err != nil {
		return conversations.NewMessage{}, err
	}
	return row, nil
}
