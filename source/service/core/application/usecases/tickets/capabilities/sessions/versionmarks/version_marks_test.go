package versionmarks_test

import (
	"context"
	"sort"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/testutil"
	rewind "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/rewind"
	versionmarks "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/versionmarks"
	"naokiagents/services/conversations"
)

type lineageHistory struct {
	rows   map[string][]conversations.Message
	parent map[string]string
	cut    map[string]int64
}

func (h *lineageHistory) history(thread string) []conversations.Message {
	var out []conversations.Message
	if parent := h.parent[thread]; parent != "" {
		for _, row := range h.history(parent) {
			if row.Position != nil && *row.Position <= h.cut[thread] {
				out = append(out, row)
			}
		}
	}
	return append(out, h.rows[thread]...)
}

func (h *lineageHistory) GetMessage(_ context.Context, q conversations.GetMessage) (conversations.Message, error) {
	for _, rows := range h.rows {
		for _, row := range rows {
			if row.ID == q.MessageID && row.OrganizationID == q.OrganizationID {
				return row, nil
			}
		}
	}
	return conversations.Message{}, conversations.ErrNotFound
}

func (h *lineageHistory) List(_ context.Context, q conversations.List) (conversations.Page, error) {
	var all []conversations.Message
	for _, row := range h.history(q.ThreadID) {
		if row.Position != nil && *row.Position > q.AfterPosition {
			all = append(all, row)
		}
	}
	if len(all) <= q.Limit {
		return conversations.Page{Messages: all}, nil
	}
	page := conversations.Page{Messages: all[:q.Limit]}
	page.Next = *page.Messages[len(page.Messages)-1].Position
	return page, nil
}

func (h *lineageHistory) LatestEvents(context.Context, conversations.LatestEvents) (map[string]conversations.Message, error) {
	return nil, nil
}
func (h *lineageHistory) Tail(_ context.Context, q conversations.Tail) ([]conversations.Message, error) {
	rows := h.history(q.ThreadID)
	if len(rows) > q.MaxRows {
		rows = rows[len(rows)-q.MaxRows:]
	}
	return rows, nil
}
func (*lineageHistory) ThreadState(context.Context, conversations.GetThread) (conversations.ThreadState, error) {
	return conversations.ThreadState{}, nil
}
func (*lineageHistory) Append(context.Context, conversations.Append) ([]conversations.Message, error) {
	return nil, nil
}
func (*lineageHistory) ForkThread(context.Context, conversations.ForkThread) (conversations.Thread, error) {
	return conversations.Thread{}, nil
}
func (*lineageHistory) UpdateThread(context.Context, conversations.UpdateThread) (conversations.Thread, error) {
	return conversations.Thread{}, nil
}

type markStore struct {
	history *lineageHistory
	marks   map[string]conversations.VersionMark
}

func (s *markStore) ListVersionMarks(_ context.Context, q conversations.ListVersionMarks) ([]conversations.VersionMark, error) {
	visible := map[string]bool{}
	for _, row := range s.history.history(q.ThreadID) {
		visible[row.ID] = true
	}
	var out []conversations.VersionMark
	for turn, mark := range s.marks {
		if visible[turn] {
			out = append(out, mark)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TurnID < out[j].TurnID })
	return out, nil
}

func (s *markStore) SetVersionMark(_ context.Context, cmd conversations.SetVersionMark) (*conversations.VersionMark, error) {
	if cmd.Name == nil && !cmd.Favorite {
		delete(s.marks, cmd.TurnID)
		return nil, nil
	}
	mark := conversations.VersionMark{TurnID: cmd.TurnID, Name: cmd.Name, Favorite: cmd.Favorite, UpdatedAt: time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC)}
	s.marks[cmd.TurnID] = mark
	return &mark, nil
}

func TestMarkSetBeforeRestoreIsListedFromFork(t *testing.T) {
	org, parent, child, turn := "org", "parent", "child", "turn"
	position1, position2 := int64(1), int64(2)
	payload, err := conversations.NewPayload(conversations.EventView{Kind: conversations.EventTurnEnded, Status: conversations.TurnCompleted}, nil)
	if err != nil {
		t.Fatal(err)
	}
	history := &lineageHistory{
		rows: map[string][]conversations.Message{parent: {
			{OrganizationID: org, ID: turn, ThreadID: parent, Position: &position1, Type: conversations.TypeUser},
			{OrganizationID: org, ID: "ended", ThreadID: parent, Position: &position2, Type: conversations.TypeEvent, TurnID: &turn, Payload: payload},
		}},
		parent: map[string]string{child: parent}, cut: map[string]int64{child: position2},
	}
	validator := rewind.NewUseCase(&testutil.MockTicketRepository{}, &testutil.MockTicketMemberRepository{}, &testutil.MockSessionStateRepository{}, history, nil, rewind.Options{})
	store := &markStore{history: history, marks: map[string]conversations.VersionMark{}}
	uc := versionmarks.NewUseCase(validator, store)
	name := "before restore"
	if _, err := uc.Set(context.Background(), versionmarks.SetCommand{OrganizationID: org, ThreadID: parent, TicketID: "ticket", TurnID: turn, Name: &name, UpdatedBy: "account"}); err != nil {
		t.Fatal(err)
	}
	marks, err := uc.List(context.Background(), versionmarks.ListCommand{OrganizationID: org, ThreadID: child})
	if err != nil || len(marks) != 1 || marks[0].TurnID != turn || marks[0].Name == nil || *marks[0].Name != name {
		t.Fatalf("child marks = %#v, %v", marks, err)
	}
}
