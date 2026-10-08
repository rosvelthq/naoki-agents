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

type mergeRoundTripper func(*http.Request) (*http.Response, error)

func (f mergeRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestMergePR_NotMergedReturnsProviderMessage(t *testing.T) {
	p := newProvider(gh.NewClient(&http.Client{Transport: mergeRoundTripper(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodPut {
			t.Fatalf("method = %s, want PUT", r.Method)
		}
		if r.URL.Path != "/repos/acme/repo/pulls/7/merge" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"merged":false,"message":"required status checks must pass"}`)),
			Request:    r,
		}, nil
	})}), nil)

	err := p.MergePR(context.Background(), "acme", "repo", 7, vcs.MergeMethodSquash)
	var notMerged *vcs.PullRequestNotMergedError
	if !errors.As(err, &notMerged) {
		t.Fatalf("err = %v, want PullRequestNotMergedError", err)
	}
	if notMerged.Message != "required status checks must pass" {
		t.Fatalf("message = %q", notMerged.Message)
	}
}
