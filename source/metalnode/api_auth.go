package main

import (
	"bufio"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"naokiagents/services/ecosystem"
)

type apiToken struct {
	label  string
	digest [sha256.Size]byte
}

type apiAuthLogKey struct{ route, ip, label string }

type nodeAPIAuth struct {
	mode   string
	tokens []apiToken
	mu     sync.Mutex
	logged map[apiAuthLogKey]time.Time
}

// Invalid configuration never prevents the daemon from adopting live VMs
// (adoption does not go through the API). It fails open only while auth is
// optional: required, or a mode that is not understood, rejects every request
// but /healthz until the configuration is fixed.
func loadNodeAPIAuth(mode, path string) *nodeAPIAuth {
	if mode == "" || mode == "off" {
		return nil
	}
	var tokens []apiToken
	var err error
	if mode != "optional" && mode != "required" {
		err = fmt.Errorf("NAOKI_NODE_API_AUTH must be off, optional or required")
	} else {
		tokens, err = readAPITokensFile(path)
	}
	if err != nil && mode == "optional" {
		log.Printf("WARNING: api auth: DISABLED (behaving as off): %v", err)
		return nil
	}
	if err != nil {
		log.Printf("WARNING: api auth: REJECTING ALL API REQUESTS until fixed: %v", err)
		return &nodeAPIAuth{mode: "required"}
	}
	log.Printf("api auth: mode=%s loaded %d token label(s)", mode, len(tokens))
	return &nodeAPIAuth{mode: mode, tokens: tokens}
}

func readAPITokensFile(path string) ([]apiToken, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open token file: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat token file: %w", err)
	}
	if err := validateAPITokensFile(info); err != nil {
		return nil, err
	}
	return parseAPITokens(f)
}

func validateAPITokensFile(info os.FileInfo) error {
	if !info.Mode().IsRegular() {
		return fmt.Errorf("token file must be a regular file")
	}
	if info.Mode().Perm()&0044 != 0 {
		return fmt.Errorf("token file is group/world readable (mode %04o); use 0600", info.Mode().Perm())
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 {
		return fmt.Errorf("token file must be root-owned")
	}
	return nil
}

func parseAPITokens(r io.Reader) ([]apiToken, error) {
	var tokens []apiToken
	scanner := bufio.NewScanner(r)
	for line := 1; scanner.Scan(); line++ {
		text := strings.TrimSpace(scanner.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		label, token, ok := strings.Cut(text, ":")
		label, token = strings.TrimSpace(label), strings.TrimSpace(token)
		if !ok || label == "" || token == "" || strings.ContainsAny(token, " \t\r\n") {
			return nil, fmt.Errorf("invalid token file entry at line %d (expected label:token)", line)
		}
		tokens = append(tokens, apiToken{label: label, digest: sha256.Sum256([]byte(token))})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read token file: %w", err)
	}
	if len(tokens) == 0 {
		return nil, fmt.Errorf("token file has no tokens")
	}
	return tokens, nil
}

func (a *nodeAPIAuth) wrap(mux *http.ServeMux) http.Handler {
	if a == nil {
		return mux
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/healthz" {
			mux.ServeHTTP(w, r)
			return
		}
		_, pattern := mux.Handler(r)
		ip := r.RemoteAddr
		if host, _, err := net.SplitHostPort(ip); err == nil {
			ip = host
		}
		headers := r.Header.Values("Authorization")
		if len(headers) == 0 && a.mode == "optional" {
			if a.shouldLog(apiAuthLogKey{route: pattern, ip: ip}, time.Now()) {
				log.Printf("api auth: unauthenticated caller route=%q remote_ip=%q", pattern, ip)
			}
			mux.ServeHTTP(w, r)
			return
		}
		var label string
		matched := 0
		if len(headers) == 1 {
			fields := strings.Fields(headers[0])
			if len(fields) == 2 && strings.EqualFold(fields[0], "Bearer") {
				digest := sha256.Sum256([]byte(fields[1]))
				// Compare fixed-size digests against every token, even after a match.
				for _, token := range a.tokens {
					equal := subtle.ConstantTimeCompare(digest[:], token.digest[:])
					matched |= equal
					if equal == 1 {
						label = token.label
					}
				}
			}
		}
		if matched == 0 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeErr(w, http.StatusUnauthorized, ecosystem.CodeUnauthenticated, "bearer token required or invalid")
			return
		}
		if slog.Default().Enabled(r.Context(), slog.LevelDebug) && a.shouldLog(apiAuthLogKey{route: pattern, ip: ip, label: label}, time.Now()) {
			slog.DebugContext(r.Context(), "api auth: authenticated caller", "label", label, "route", pattern, "remote_ip", ip)
		}
		mux.ServeHTTP(w, r)
	})
}

// Keep at most the current hour's callers; source ports and path IDs do not
// create distinct entries. Forwarded headers are deliberately not trusted.
func (a *nodeAPIAuth) shouldLog(key apiAuthLogKey, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.logged == nil {
		a.logged = make(map[apiAuthLogKey]time.Time)
	}
	for k, last := range a.logged {
		if now.Sub(last) >= time.Hour {
			delete(a.logged, k)
		}
	}
	if _, ok := a.logged[key]; ok {
		return false
	}
	a.logged[key] = now
	return true
}
