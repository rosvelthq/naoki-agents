package web

import (
	"math/rand"
	"net/http"
	"time"
)

const maxHTTPRetries = 3

// doWithRetry runs the request with retries on 429 and 5xx.
// newReq is called once per attempt so the body can be re-read.
func doWithRetry(client *http.Client, newReq func() (*http.Request, error)) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		req, err := newReq()
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			if attempt < maxHTTPRetries {
				backoff(attempt)
				continue
			}
			return nil, err
		}
		if (resp.StatusCode == http.StatusTooManyRequests || (resp.StatusCode >= 500 && resp.StatusCode < 600)) && attempt < maxHTTPRetries {
			resp.Body.Close()
			backoff(attempt)
			continue
		}
		return resp, nil
	}
}

func backoff(attempt int) {
	base := time.Second * time.Duration(1<<uint(attempt))
	jitter := time.Duration(rand.Int63n(int64(base / 2)))
	time.Sleep(base + jitter)
}
