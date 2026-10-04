package edit

import (
	"context"
	"errors"
	"naokiagents/services/conversations"
	"testing"
)

type fake struct{ editable bool }

func (f *fake) Edit(context.Context, conversations.EditUserMessage) (conversations.Message, bool, error) {
	return conversations.Message{}, f.editable, nil
}
func (f *fake) Delete(context.Context, conversations.DeleteUserMessage) (bool, error) {
	return f.editable, nil
}
func TestRejectsDifferentAuthor(t *testing.T) {
	u := New(&fake{})
	if _, err := u.Edit(context.Background(), conversations.EditUserMessage{}); !errors.Is(err, conversations.ErrNotEditable) {
		t.Fatalf("edit: %v", err)
	}
	if err := u.Delete(context.Background(), conversations.DeleteUserMessage{}); !errors.Is(err, conversations.ErrNotEditable) {
		t.Fatalf("delete: %v", err)
	}
}
