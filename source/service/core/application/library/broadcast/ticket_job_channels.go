package broadcast

import (
	"strings"

	"naokiagents/service/core/domain/utilities/array"
)

// TicketJobChannels maps ticket IDs to ticket:{id} topics (empty IDs skipped, deduped).
func TicketJobChannels(ticketIDs []string) []string {
	unique := make([]string, 0, len(ticketIDs))
	for _, id := range ticketIDs {
		id = strings.TrimSpace(id)
		if id == "" || array.Includes(unique, id) {
			continue
		}
		unique = append(unique, id)
	}
	return array.Map(unique, func(id string, _ int) string {
		return "ticket:" + id
	})
}
