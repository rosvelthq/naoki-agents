package dependencyanalyzer

import (
	"fmt"
	"strings"
)

func validateTicketID(ticketID string) error {
	if strings.TrimSpace(ticketID) == "" {
		return fmt.Errorf("dependencyanalyzer: ticket id required")
	}
	return nil
}
