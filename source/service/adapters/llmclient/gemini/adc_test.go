package gemini

import (
	"context"
	"testing"
)

func TestTokenSourceFromCredentialsJSON_invalid(t *testing.T) {
	t.Parallel()
	_, err := tokenSourceFromCredentialsJSON(context.Background(), []byte(`{not-json`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestTokenSourceFromCredentialsJSON_emptyObject(t *testing.T) {
	t.Parallel()
	_, err := tokenSourceFromCredentialsJSON(context.Background(), []byte(`{}`))
	if err == nil {
		t.Fatal("expected error for empty credentials object")
	}
}
