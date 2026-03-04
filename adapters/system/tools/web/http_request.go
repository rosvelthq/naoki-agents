package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

const (
	httpRequestTimeout = 30 * time.Second
	httpResponseLimit = 100 * 1024 // 100KB response body cap for context window
)

func httpRequest(p map[string]interface{}) tools.Result {
	method := strings.TrimSpace(strings.ToUpper(params.PStr(p, "method")))
	if method == "" {
		return tools.Fail("http_request", "method is required")
	}
	rawURL := params.PStr(p, "url")
	if rawURL == "" {
		return tools.Fail("http_request", "url is required")
	}
	if _, err := url.Parse(rawURL); err != nil {
		return tools.Fail("http_request", "invalid url: %v", err)
	}
	bodyStr := params.PStr(p, "body")
	headersStr := params.PStr(p, "headers")
	allowInternal := params.PBool(p, "allow_internal")

	if !allowInternal && hostIsInternal(rawURL) {
		return tools.Fail("http_request", "request to private/localhost is not allowed (set allow_internal to true to permit)")
	}

	headers := make(map[string]string)
	if headersStr != "" {
		if err := json.Unmarshal([]byte(headersStr), &headers); err != nil {
			return tools.Fail("http_request", "headers must be a JSON object: %v", err)
		}
	}

	client := &http.Client{Timeout: httpRequestTimeout}
	var resp *http.Response
	var doErr error
	resp, doErr = doWithRetry(client, func() (*http.Request, error) {
		var bodyReader io.Reader
		if bodyStr != "" {
			bodyReader = bytes.NewReader([]byte(bodyStr))
		}
		req, err := http.NewRequest(method, rawURL, bodyReader)
		if err != nil {
			return nil, err
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		return req, nil
	})
	if doErr != nil {
		return tools.Fail("http_request", "request failed: %v", doErr)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, httpResponseLimit))
	if err != nil {
		return tools.Fail("http_request", "read response: %v", err)
	}
	truncated := ""
	if resp.ContentLength > 0 && int64(len(respBody)) >= httpResponseLimit {
		truncated = "\n\n... (response truncated)"
	}

	out := fmt.Sprintf("Status: %d %s\n", resp.StatusCode, resp.Status)
	for k, v := range resp.Header {
		if len(v) > 0 {
			out += fmt.Sprintf("%s: %s\n", k, strings.Join(v, ", "))
		}
	}
	out += "\n" + string(respBody) + truncated
	return tools.Ok("http_request", "%s", out)
}
