package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"naokiagents/service/core/ports/output"
)

func TestListTree_FlatDirectory(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/o/r/contents/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"path": "go.mod", "type": "file", "size": 42, "sha": "aaa"},
			{"path": "cmd", "type": "dir", "sha": "bbb"},
		})
	})
	p, _ := newTestProvider(t, mux)

	got, err := p.ListTree(context.Background(), "o", "r", "main", "", false)
	if err != nil {
		t.Fatalf("ListTree: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d entries, want 2", len(got))
	}
	if got[0].Type != "blob" || got[0].Size != 42 || got[0].Path != "go.mod" {
		t.Errorf("entry[0] = %+v", got[0])
	}
	if got[1].Type != "tree" || got[1].Path != "cmd" {
		t.Errorf("entry[1] = %+v", got[1])
	}
}

func TestListTree_NotFoundReturnsErrFileNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/o/r/contents/missing", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	})
	p, _ := newTestProvider(t, mux)

	_, err := p.ListTree(context.Background(), "o", "r", "main", "missing", false)
	if !errors.Is(err, output.ErrFileNotFound) {
		t.Fatalf("err = %v, want ErrFileNotFound", err)
	}
}

func TestListTree_RecursiveFiltersByPath(t *testing.T) {
	mux := http.NewServeMux()
	// recursive=true resolves default branch first, then GET /git/trees/{ref}.
	mux.HandleFunc("/repos/o/r", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"default_branch": "main"})
	})
	mux.HandleFunc("/repos/o/r/git/trees/main", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tree": []map[string]any{
				{"path": "go.mod", "type": "blob", "size": 1, "sha": "x"},
				{"path": "src/main.go", "type": "blob", "size": 2, "sha": "y"},
				{"path": "src", "type": "tree", "sha": "z"},
				{"path": "docs/readme.md", "type": "blob", "size": 3, "sha": "w"},
			},
		})
	})
	p, _ := newTestProvider(t, mux)

	got, err := p.ListTree(context.Background(), "o", "r", "", "src", true)
	if err != nil {
		t.Fatalf("ListTree: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d entries, want 2 (src/* only); got=%+v", len(got), got)
	}
}

func TestGetFileContent_DecodesBase64(t *testing.T) {
	body := []byte("FROM golang:1.23\nRUN go build\n")
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/o/r/contents/Dockerfile", func(w http.ResponseWriter, r *http.Request) {
		// DownloadContents calls GetContents, which returns a single
		// file shape (object, not array) when the path is a file. The
		// helper then either inlines the base64 content or follows the
		// download URL. We inline the content for simplicity.
		_ = json.NewEncoder(w).Encode(map[string]any{
			"path":     "Dockerfile",
			"type":     "file",
			"size":     len(body),
			"sha":      "sha1",
			"name":     "Dockerfile",
			"encoding": "base64",
			"content":  base64.StdEncoding.EncodeToString(body),
		})
	})
	p, _ := newTestProvider(t, mux)

	got, err := p.GetFileContent(context.Background(), "o", "r", "main", "Dockerfile")
	if err != nil {
		t.Fatalf("GetFileContent: %v", err)
	}
	if string(got) != string(body) {
		t.Errorf("got %q, want %q", got, body)
	}
}

func TestGetFileContent_NotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/o/r/contents/missing", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	})
	p, _ := newTestProvider(t, mux)

	_, err := p.GetFileContent(context.Background(), "o", "r", "main", "missing")
	if !errors.Is(err, output.ErrFileNotFound) {
		t.Fatalf("err = %v, want ErrFileNotFound", err)
	}
}

