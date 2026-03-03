// Package httpretry provides a thin wrapper around http.DefaultClient.Do that
// retries on HTTP 429 (rate-limit) and 5xx (server error) responses with
// exponential backoff and random jitter.
package httpretry

import (
	"math/rand"
	"net/http"
	"time"
)

const maxRetries = 3

// backoffFn is the sleep function used between retries.
// It is a variable so tests can replace it with a no-op.
var backoffFn = func(attempt int) {
	base := time.Second * (1 << attempt)
	jitter := time.Duration(rand.Int63n(int64(base / 2)))
	time.Sleep(base + jitter)
}

// Do calls newReq to build a fresh *http.Request, executes it, and retries up
// to maxRetries times when the server returns 429 or a 5xx status code.
// newReq is called once per attempt so the request body can be re-read each time.
func Do(newReq func() (*http.Request, error)) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		req, err := newReq()
		if err != nil {
			return nil, err
		}

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			if attempt < maxRetries {
				backoffFn(attempt)
				continue
			}
			return nil, err
		}

		if isRetryable(resp.StatusCode) && attempt < maxRetries {
			resp.Body.Close()
			backoffFn(attempt)
			continue
		}

		return resp, nil
	}
}

// isRetryable returns true for status codes that warrant a retry.
func isRetryable(code int) bool {
	return code == http.StatusTooManyRequests || (code >= 500 && code <= 599)
}
