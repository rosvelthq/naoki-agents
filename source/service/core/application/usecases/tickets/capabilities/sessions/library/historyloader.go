package library

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/thread"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// MessagesToLLM decodes persisted thread rows into LLM history, applying image
// attachments when an attachments service is wired.
func MessagesToLLM(ctx context.Context, rows []ticket.Message, attachments interfaces.MessageAttachmentsService, model string) ([]output.LLMMessage, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	var attByMsg map[string][]thread.MessageAttachment
	if attachments != nil {
		ids := make([]string, 0, len(rows))
		for _, row := range rows {
			if row.ID != "" {
				ids = append(ids, row.ID)
			}
		}
		if len(ids) > 0 {
			m, err := attachments.ListForMessages(ctx, ids)
			if err != nil {
				return nil, err
			}
			attByMsg = m
		}
	}

	out := make([]output.LLMMessage, 0, len(rows))
	for _, row := range rows {
		msg, ok := DecodeMessage(row)
		if !ok {
			continue
		}
		if attachments != nil && row.Author == ticket.AuthorUser && row.ID != "" {
			if atts, ok := attByMsg[row.ID]; ok && len(atts) > 0 {
				if err := attachments.ApplyToUserMessage(ctx, &msg, atts, model); err != nil {
					return nil, err
				}
			}
		}
		out = append(out, msg)
	}
	return out, nil
}
