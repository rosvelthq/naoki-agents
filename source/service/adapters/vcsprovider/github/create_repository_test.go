package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"naokiagents/service/core/domain/vcs"

	gh "github.com/google/go-github/v68/github"
)

func TestCreateRepository_TakenNameIsAConflict(t *testing.T) {
	bodies := map[string]string{
		"already_exists": `{"message":"Repository creation failed.","errors":[{"resource":"Repository","code":"already_exists","field":"name"}]}`,
		"custom":         `{"message":"Repository creation failed.","errors":[{"resource":"Repository","code":"custom","field":"name","message":"name already exists on this account"}]}`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			p := newProvider(gh.NewClient(&http.Client{Transport: mergeRoundTripper(func(r *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusUnprocessableEntity,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(body)),
					Request:    r,
				}, nil
			})}), nil)

			_, err := p.CreateRepository(context.Background(), "acme", vcs.CreateRepoInput{Name: "my-app"})
			if !errors.Is(err, vcs.ErrRepoNameConflict) {
				t.Fatalf("err = %v, want ErrRepoNameConflict", err)
			}
		})
	}
}
