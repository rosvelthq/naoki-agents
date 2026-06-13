package helpers

import (
	"errors"
	"fmt"
	"testing"
)

func TestIsUnworkable(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "sentinel",
			err:  ErrRepositoryInaccessible,
			want: true,
		},
		{
			name: "wrapped sentinel",
			err:  fmt.Errorf("bootstrap: %w", fmt.Errorf("%w: clone exit 128: remote: Repository not found", ErrRepositoryInaccessible)),
			want: true,
		},
		{
			name: "clone exit string",
			err:  errors.New("naokifileagent: clone exit 128: fatal: repository not found"),
			want: true,
		},
		{
			name: "repo missing in database",
			err:  errors.New("naokifileagent: repo abc not found"),
			want: true,
		},
		{
			name: "llm transport",
			err:  errors.New("503 LLM unavailable"),
			want: false,
		},
		{
			name: "nil",
			err:  nil,
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsUnworkable(tt.err); got != tt.want {
				t.Fatalf("IsUnworkable(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
