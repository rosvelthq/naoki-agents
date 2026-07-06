//go:build integration

package integration

import (
	"log"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// Run is for TestMain: os.Exit(integration.Run(m)).
// Waits until Auth responds at EXTERNALS__SUPABASE__URL (or default local) unless WAIT_SUPABASE_AUTH=1.
func Run(m *testing.M) int {
	loadPresentationEnvForTests()
	if os.Getenv("WAIT_SUPABASE_AUTH") != "1" {
		waitForSupabaseAuthReady()
	}
	return m.Run()
}

func waitForSupabaseAuthReady() {
	base := strings.TrimRight(os.Getenv("EXTERNALS__SUPABASE__URL"), "/")
	if base == "" {
		base = "http://127.0.0.1:11021"
	}
	health := base + "/auth/v1/health"
	client := &http.Client{Timeout: 5 * time.Second}
	log.Printf("e2e: waiting for Supabase Auth at %s …", health)
	const maxAttempts = 120
	progress := time.Now()
	for i := range maxAttempts {
		if i > 0 {
			time.Sleep(500 * time.Millisecond)
		}
		if i > 0 && time.Since(progress) >= 8*time.Second {
			log.Printf("e2e: still waiting for Auth (%d/%d) …", i, maxAttempts)
			progress = time.Now()
		}
		res, err := client.Get(health)
		if err == nil {
			code := res.StatusCode
			res.Body.Close()
			if code == http.StatusOK {
				log.Printf("e2e: Supabase Auth is ready")
				return
			}
		}
	}
	log.Fatalf("e2e: Supabase Auth did not become ready at %s after %d attempts (~%ds)",
		health, maxAttempts, maxAttempts/2)
}
