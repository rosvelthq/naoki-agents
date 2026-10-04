package threadprompt

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/services/conversations"
)

// The opening message is almost always the thread's first row; a small page
// keeps this per-turn lookup cheap.
const pageSize = 20

const (
	// ModeDefault leaves any mode: the agent works with no extra rules.
	ModeDefault = "default"
	// ModePlan shapes a ticket instead of executing it.
	ModePlan = "plan"
)

// modeRules is what each thread mode means to the agent. The server owns this
// text: clients only name the mode (CONTRACT §14), so the rules hold however
// long the thread grows.
var modeRules = map[string]string{
	ModePlan: strings.Join([]string{
		"PLAN MODE. This ticket is being shaped, not executed. Do not write code, run commands, or touch the workspace until the user asks you to.",
		"When the user agrees to write it up, call naoki_update_ticket with no ticket_id (it edits this session's own ticket) to set the title and description: the goal, the scope, and how it will be verified. Do not paste the ticket body back into the chat — the user is looking at it.",
	}, "\n"),
}

// KnownMode reports whether mode is one the server can inject.
func KnownMode(mode string) bool {
	_, ok := modeRules[mode]
	return ok || mode == ModeDefault
}

type State struct {
	Mode              string
	OpeningDirectives string
}

func Load(ctx context.Context, history interfaces.ConversationHistory, orgID, threadID string, tail []conversations.Message) (State, error) {
	state, err := history.ThreadState(ctx, conversations.GetThread{OrganizationID: orgID, ThreadID: threadID})
	if err != nil {
		return State{}, fmt.Errorf("thread prompt state: %w", err)
	}
	first, err := firstUser(ctx, history, orgID, threadID)
	if err != nil {
		return State{}, err
	}
	if first.ID == "" || contains(tail, first.ID) {
		return State{Mode: state.Mode}, nil
	}
	var view conversations.UserView
	if err := first.Payload.DecodeView(&view); err != nil {
		return State{}, fmt.Errorf("opening directives: %w", err)
	}
	return State{Mode: state.Mode, OpeningDirectives: directivesBlock(view.Text)}, nil
}

func Apply(system string, state State) string {
	if rules, ok := modeRules[strings.TrimSpace(state.Mode)]; ok {
		system += "\n\n## Thread mode\n" + rules
	}
	if state.OpeningDirectives != "" {
		system += "\n\n## Opening directives\n" + state.OpeningDirectives
	}
	return system
}

func firstUser(ctx context.Context, history interfaces.ConversationHistory, orgID, threadID string) (conversations.Message, error) {
	var after int64
	for {
		page, err := history.List(ctx, conversations.List{
			OrganizationID: orgID,
			ThreadID:       threadID,
			AfterPosition:  after,
			Limit:          pageSize,
		})
		if err != nil {
			return conversations.Message{}, fmt.Errorf("first user message: %w", err)
		}
		for _, row := range page.Messages {
			if row.Type == conversations.TypeUser {
				return row, nil
			}
		}
		if page.Next == 0 {
			return conversations.Message{}, nil
		}
		after = page.Next
	}
}

func directivesBlock(text string) string {
	const (
		open  = "<naoki-directives>"
		close = "</naoki-directives>"
	)
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, open) {
		return ""
	}
	if end := strings.Index(text, close); end >= 0 {
		return strings.TrimSpace(text[:end+len(close)])
	}
	return text
}

func contains(rows []conversations.Message, id string) bool {
	for _, row := range rows {
		if row.ID == id {
			return true
		}
	}
	return false
}
