// Package previewagent is the preview agent: the script the environment proxy
// injects into previewed HTML documents so the Naoki app (a cross-origin parent
// frame) can pick elements and place comment pins, plus everything the proxy
// needs to inject and serve it.
//
// The agent itself is TypeScript (web/src/agent.ts; messages, caps and the
// protocol version in web/src/protocol.ts), bundled by esbuild into the
// committed dist/agent.min.js (go generate; TestBundleIsFresh keeps it in step).
// This package embeds that bundle and owns:
//
//   - the injection decision: RequestQualifies on the request (before the
//     upstream is asked), InjectResponse on the response;
//   - the streaming injector that splices the script tag into the document;
//   - the script itself: New renders it for the allowed app origins, and
//     Agent.ServeScript answers ScriptPath.
//
// What it does not own is who may see the agent: the session opt-in (POST
// /open tools=1, signed into the environment session cookie), authentication,
// RBAC and routing stay in the proxy, which passes the opt-in in and gates
// ScriptPath before calling ServeScript.
package previewagent

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

// ScriptPath serves the agent on every environment host. It lives under the
// proxy's reserved /_naoki/ prefix, so it never reaches the upstream app.
const ScriptPath = "/_naoki/agent.js"

// Placeholders the bundle carries until New fills them: a free identifier
// that becomes the JSON array of allowed origins, and a string literal's
// content that becomes the script's content hash.
const (
	originsPlaceholder = "__NAOKI_ALLOWED_ORIGINS__"
	versionPlaceholder = "__NAOKI_AGENT_VERSION__"
)

// Agent is the agent rendered for one set of allowed app origins. It is
// immutable and safe for concurrent use. A nil *Agent injects nothing.
type Agent struct {
	script  []byte
	version string
	tag     []byte
}

// New renders the embedded bundle with the app origins the agent accepts
// postMessage from (and replies to). Origins are embedded as given; callers
// validate and normalize them (see MergeOrigins).
func New(origins []string) (*Agent, error) {
	return render(bundle, origins)
}

func render(template []byte, origins []string) (*Agent, error) {
	if bytes.Count(template, []byte(originsPlaceholder)) != 1 ||
		!bytes.Contains(template, []byte(versionPlaceholder)) {
		return nil, errors.New("preview agent: bundle placeholders missing")
	}
	if origins == nil {
		origins = []string{}
	}
	// json.Marshal escapes <, > and & (and U+2028/U+2029), so the literal
	// cannot close the script element or break the statement it lands in.
	literal, err := json.Marshal(origins)
	if err != nil {
		return nil, err
	}
	script := bytes.Replace(template, []byte(originsPlaceholder), literal, 1)
	sum := sha256.Sum256(script)
	version := hex.EncodeToString(sum[:])[:12]
	script = bytes.ReplaceAll(script, []byte(versionPlaceholder), []byte(version))
	tag := []byte(`<script src="` + ScriptPath + `?v=` + version + `" data-naoki-agent defer></script>`)
	return &Agent{script: script, version: version, tag: tag}, nil
}

// Version is the content hash of the rendered script: the ?v= of the tag and
// the version the agent reports in ready.
func (a *Agent) Version() string { return a.version }

// Tag is the <script> element InjectResponse splices into documents.
func (a *Agent) Tag() string { return string(a.tag) }

// MergeOrigins concatenates origin lists in order, trimming blanks and
// dropping repeats: the app origins already trusted for session CORS plus the
// optional preview-tools list.
func MergeOrigins(lists ...[]string) []string {
	seen := make(map[string]struct{})
	out := []string{}
	for _, list := range lists {
		for _, o := range list {
			o = strings.TrimSpace(o)
			if o == "" {
				continue
			}
			if _, ok := seen[o]; ok {
				continue
			}
			seen[o] = struct{}{}
			out = append(out, o)
		}
	}
	return out
}
