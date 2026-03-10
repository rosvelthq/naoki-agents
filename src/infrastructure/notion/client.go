package notion

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

const (
	defaultBaseURL    = "https://api.notion.com"
	defaultAPIVersion = "2022-06-28"
	defaultTimeout    = 30 * time.Second
	defaultMaxRetries = 3
)

// Config holds configuration for the Notion API client.
type Config struct {
	Token      string
	BaseURL    string
	APIVersion string
	Timeout    time.Duration
	MaxRetries int
}

func (c *Config) setDefaults() {
	if c.BaseURL == "" {
		c.BaseURL = defaultBaseURL
	}
	if c.APIVersion == "" {
		c.APIVersion = defaultAPIVersion
	}
	if c.Timeout == 0 {
		c.Timeout = defaultTimeout
	}
	if c.MaxRetries == 0 {
		c.MaxRetries = defaultMaxRetries
	}
}

// Client is an HTTP client for the Notion API.
type Client struct {
	cfg  Config
	http *http.Client
}

// NewClient creates a new Notion API client.
func NewClient(cfg Config) *Client {
	cfg.setDefaults()
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// QueryDatabase queries a Notion database with an optional filter.
func (c *Client) QueryDatabase(ctx context.Context, databaseID string, req QueryDatabaseRequest) (QueryResult, error) {
	var result QueryResult
	if err := c.doRequest(ctx, http.MethodPost, "/v1/databases/"+databaseID+"/query", req, &result); err != nil {
		return QueryResult{}, err
	}
	return result, nil
}

// GetPage retrieves a single page by ID.
func (c *Client) GetPage(ctx context.Context, pageID string) (Page, error) {
	var result Page
	if err := c.doRequest(ctx, http.MethodGet, "/v1/pages/"+pageID, nil, &result); err != nil {
		return Page{}, err
	}
	return result, nil
}

// GetBlocks retrieves child blocks of a block/page.
func (c *Client) GetBlocks(ctx context.Context, blockID string, startCursor *string) (BlocksResult, error) {
	path := "/v1/blocks/" + blockID + "/children"
	if startCursor != nil {
		path += "?start_cursor=" + *startCursor
	}
	var result BlocksResult
	if err := c.doRequest(ctx, http.MethodGet, path, nil, &result); err != nil {
		return BlocksResult{}, err
	}
	return result, nil
}

// CreateComment creates a comment on a page.
func (c *Client) CreateComment(ctx context.Context, pageID string, richText []RichText) error {
	req := CreateCommentRequest{
		Parent:   CommentParent{PageID: pageID},
		RichText: richText,
	}
	return c.doRequest(ctx, http.MethodPost, "/v1/comments", req, nil)
}

// ListComments lists comments on a block/page.
func (c *Client) ListComments(ctx context.Context, blockID string, startCursor *string) (CommentsResult, error) {
	path := "/v1/comments?block_id=" + blockID
	if startCursor != nil {
		path += "&start_cursor=" + *startCursor
	}
	var result CommentsResult
	if err := c.doRequest(ctx, http.MethodGet, path, nil, &result); err != nil {
		return CommentsResult{}, err
	}
	return result, nil
}

func (c *Client) doRequest(ctx context.Context, method, path string, reqBody any, result any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		data, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("notion: marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}

	url := c.cfg.BaseURL + path

	var lastErr error
	for attempt := 0; attempt <= c.cfg.MaxRetries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<uint(attempt-1)) * time.Second
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
		}

		httpReq, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
		if err != nil {
			return fmt.Errorf("notion: create request: %w", err)
		}
		httpReq.Header.Set("Authorization", "Bearer "+c.cfg.Token)
		httpReq.Header.Set("Notion-Version", c.cfg.APIVersion)
		if reqBody != nil {
			httpReq.Header.Set("Content-Type", "application/json")
		}

		// Reset body reader for retries.
		if reqBody != nil {
			data, _ := json.Marshal(reqBody)
			bodyReader = bytes.NewReader(data)
			httpReq.Body = io.NopCloser(bytes.NewReader(data))
		}

		httpResp, err := c.http.Do(httpReq)
		if err != nil {
			lastErr = fmt.Errorf("notion: http request: %w", err)
			continue
		}

		respBody, err := io.ReadAll(httpResp.Body)
		httpResp.Body.Close()
		if err != nil {
			lastErr = fmt.Errorf("notion: read response: %w", err)
			continue
		}

		if httpResp.StatusCode == http.StatusTooManyRequests {
			lastErr = fmt.Errorf("notion: rate limited (429)")
			if ra := httpResp.Header.Get("Retry-After"); ra != "" {
				if secs, err := strconv.Atoi(ra); err == nil {
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(time.Duration(secs) * time.Second):
					}
				}
			}
			continue
		}

		if httpResp.StatusCode >= 500 {
			lastErr = fmt.Errorf("notion: server error %d: %s", httpResp.StatusCode, string(respBody))
			continue
		}

		if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
			var apiErr APIError
			if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Message != "" {
				return fmt.Errorf("notion: API error %d: %s (%s)", httpResp.StatusCode, apiErr.Message, apiErr.Code)
			}
			return fmt.Errorf("notion: unexpected status %d: %s", httpResp.StatusCode, string(respBody))
		}

		if result != nil {
			if err := json.Unmarshal(respBody, result); err != nil {
				return fmt.Errorf("notion: unmarshal response: %w", err)
			}
		}
		return nil
	}

	return fmt.Errorf("notion: request failed after %d retries: %w", c.cfg.MaxRetries, lastErr)
}
