// Command healthz-meta decodes GET /healthz?meta=signature blobs.
//
// Usage:
//
//	go run -C scripts/service/healthz-meta . api.stg.rosvelt.com
//	go run -C scripts/service/healthz-meta . --signature 'FUMfGQZO…'
//
// Domain mode prints {"status":"ok","signature":{…}} (or signature as 404).
// --signature mode prints only the decoded MetaSignature JSON object.
package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Must match buildmeta.ObfuscationKey.
const obfuscationKey = "naoki-healthz-meta-v1"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "healthz-meta: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	sigFlag, domain, err := parseArgs(args)
	if err != nil {
		return err
	}

	if sigFlag != "" {
		plain, err := open(sigFlag)
		if err != nil {
			return err
		}
		var obj any
		if err := json.Unmarshal(plain, &obj); err != nil {
			return fmt.Errorf("decoded payload is not JSON: %w", err)
		}
		return writeJSON(os.Stdout, obj)
	}

	rawStatus, sigField, err := fetchSignature(domain)
	if err != nil {
		return err
	}

	out := map[string]any{"status": rawStatus}
	switch v := sigField.(type) {
	case nil:
		out["signature"] = nil
	case float64:
		// JSON numbers from encoding/json
		out["signature"] = int(v)
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			out["signature"] = v.String()
		} else {
			out["signature"] = n
		}
	case string:
		plain, err := open(v)
		if err != nil {
			return fmt.Errorf("decode signature: %w", err)
		}
		var obj any
		if err := json.Unmarshal(plain, &obj); err != nil {
			return fmt.Errorf("decoded payload is not JSON: %w", err)
		}
		out["signature"] = obj
	default:
		out["signature"] = v
	}
	return writeJSON(os.Stdout, out)
}

func parseArgs(args []string) (signature, domain string, err error) {
	if len(args) == 0 {
		return "", "", fmt.Errorf("usage: healthz-meta <domain> | healthz-meta --signature <blob>")
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			return "", "", fmt.Errorf("usage: healthz-meta <domain> | healthz-meta --signature <blob>")
		case a == "--signature":
			if i+1 >= len(args) {
				return "", "", fmt.Errorf("--signature requires a value")
			}
			return args[i+1], "", nil
		case strings.HasPrefix(a, "--signature="):
			return strings.TrimPrefix(a, "--signature="), "", nil
		case strings.HasPrefix(a, "-"):
			return "", "", fmt.Errorf("unknown flag %q", a)
		default:
			if domain != "" {
				return "", "", fmt.Errorf("unexpected extra arg %q", a)
			}
			domain = a
		}
	}
	if domain == "" {
		return "", "", fmt.Errorf("usage: healthz-meta <domain> | healthz-meta --signature <blob>")
	}
	return "", domain, nil
}

func fetchSignature(domain string) (status string, signature any, err error) {
	endpoint, err := healthzURL(domain)
	if err != nil {
		return "", nil, err
	}
	client := &http.Client{Timeout: 15 * time.Second}
	res, err := client.Get(endpoint)
	if err != nil {
		return "", nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "", nil, err
	}
	if res.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("GET %s: HTTP %d: %s", endpoint, res.StatusCode, truncate(string(body), 200))
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	var payload map[string]any
	if err := dec.Decode(&payload); err != nil {
		return "", nil, fmt.Errorf("parse healthz JSON: %w", err)
	}
	st, _ := payload["status"].(string)
	if st == "" {
		st = "ok"
	}
	return st, payload["signature"], nil
}

func healthzURL(domain string) (string, error) {
	d := strings.TrimSpace(domain)
	if d == "" {
		return "", fmt.Errorf("empty domain")
	}
	if strings.Contains(d, "://") {
		u, err := url.Parse(d)
		if err != nil {
			return "", err
		}
		if u.Path == "" || u.Path == "/" {
			u.Path = "/healthz"
		}
		q := u.Query()
		if q.Get("meta") == "" {
			q.Set("meta", "signature")
		}
		u.RawQuery = q.Encode()
		return u.String(), nil
	}
	d = strings.TrimSuffix(d, "/")
	return "https://" + d + "/healthz?meta=signature", nil
}

func open(signature string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(signature))
	if err != nil {
		return nil, fmt.Errorf("base64: %w", err)
	}
	out := make([]byte, len(raw))
	key := []byte(obfuscationKey)
	for i, b := range raw {
		out[i] = b ^ key[i%len(key)]
	}
	return out, nil
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
