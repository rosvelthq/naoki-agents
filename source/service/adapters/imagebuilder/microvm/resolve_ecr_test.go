package microvm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr"

	"naokiagents/service/core/ports/output"
)

type ecrResolveTransport func(*http.Request) (*http.Response, error)

func (f ecrResolveTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestResolveECRByFingerprintTag(t *testing.T) {
	fp := "sha256:" + strings.Repeat("a", 64)
	digest := "sha256:" + strings.Repeat("b", 64)
	for _, tc := range []struct {
		name, code     string
		status         int
		found, wantErr bool
	}{
		{name: "current digest", status: 200, found: true},
		{name: "expired", status: 400, code: "ImageNotFoundException"},
		{name: "manifest unknown", status: 400, code: "MANIFEST_UNKNOWN"},
		{name: "unauthorized", status: 403, code: "AccessDeniedException", wantErr: true},
		{name: "server failure", status: 500, code: "ServerException", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := ecr.NewFromConfig(aws.Config{Region: "us-east-1", Credentials: aws.AnonymousCredentials{}, RetryMaxAttempts: 1, HTTPClient: &http.Client{Transport: ecrResolveTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				var request struct {
					RepositoryName string `json:"repositoryName"`
					ImageIDs       []struct {
						Tag string `json:"imageTag"`
					} `json:"imageIds"`
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Fatal(err)
				}
				if request.RepositoryName != "environments" || len(request.ImageIDs) != 1 || request.ImageIDs[0].Tag != "naoki-"+strings.Repeat("a", 64) {
					t.Fatalf("request=%+v", request)
				}
				header := http.Header{"Content-Type": []string{"application/x-amz-json-1.1"}}
				body := `{"imageDetails":[{"imageDigest":"` + digest + `"}]}`
				if tc.code != "" {
					header.Set("X-Amzn-Errortype", tc.code)
					body = `{"__type":"` + tc.code + `","message":"registry response"}`
				}
				return &http.Response{StatusCode: tc.status, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}})
			builder, err := New(Config{NodeURL: "http://node.invalid", RegistryHost: "registry.invalid", Repository: "environments", UseECR: true})
			if err != nil {
				t.Fatal(err)
			}
			builder.ecr = client
			ref, found, err := builder.Resolve(context.Background(), fp)
			if found != tc.found || (err != nil) != tc.wantErr || calls != 1 {
				t.Fatalf("ref=%q found=%v err=%v calls=%d", ref, found, err, calls)
			}
			if found && ref != "registry.invalid/environments@"+digest {
				t.Fatalf("ref=%q", ref)
			}
			if tc.wantErr && !errors.Is(err, output.ErrInfrastructure) {
				t.Fatalf("missing infrastructure classification: %v", err)
			}
		})
	}
}
