package create

import (
	"context"
	"naokiagents/services/conversations"
	"testing"
)

type fake struct{ got conversations.CreateThread }

func (f *fake) Create(_ context.Context, c conversations.CreateThread) (conversations.Thread, error) {
	f.got = c
	return conversations.Thread{Type: c.Type}, nil
}
func TestExecutePassesCompleteCommand(t *testing.T) {
	f := &fake{}
	cmd := conversations.CreateThread{OrganizationID: "o", Type: conversations.ThreadChat, Members: []string{"owner", "member"}}
	got, err := New(f).Execute(context.Background(), cmd)
	if err != nil || got.Type != cmd.Type || len(f.got.Members) != 2 {
		t.Fatalf("got %+v command %+v: %v", got, f.got, err)
	}
}
