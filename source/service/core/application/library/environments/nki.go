package environments

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// NkiEndpoint is one service in an environment group.
//
// Slug names the NKI__SERVICE__<X>__* variables AND is the container's alias on the
// per-ticket Docker network (net_host). ContainerPort is the internal listen port,
// always present. RouteID is the public hostname UUID ({RouteID}.environments.…) and
// is set ONLY when the service declares an external `.port` token in IMAGE.PORTS; an
// internal-only service (net_port) leaves it empty and gets net_* vars but no public
// URL. PublicURL/PublicHost/PublicPort let an EnvironmentProvider supply its own
// public endpoint shape without coupling NKI to the platform proxy hostname.
type NkiEndpoint struct {
	Slug          string
	RouteID       string
	ContainerPort int
	PublicURL     string
	PublicHost    string
	PublicPort    int
}

// ParseNkiServiceRef extracts the service name and field from an nki service token,
// accepting sugar (${nki.service.web.port}, $nki.service.web.net_url:-x) and canonical
// (${NKI__SERVICE__WEB__PORT}) forms. field is one of port|host|url|net_port|net_host|net_url.
func ParseNkiServiceRef(token string) (name, field string, ok bool) {
	t := strings.TrimSpace(token)
	t = strings.TrimSuffix(strings.TrimPrefix(t, "${"), "}")
	t = strings.TrimPrefix(t, "$")
	if i := strings.Index(t, ":-"); i >= 0 { // drop compose default
		t = t[:i]
	}
	if rest, cut := strings.CutPrefix(t, "nki.service."); cut {
		segs := strings.SplitN(rest, ".", 2)
		if len(segs) == 2 && segs[0] != "" && segs[1] != "" {
			return segs[0], segs[1], true
		}
		return "", "", false
	}
	if rest, cut := strings.CutPrefix(t, "NKI__SERVICE__"); cut {
		segs := strings.SplitN(rest, "__", 2)
		if len(segs) == 2 && segs[0] != "" && segs[1] != "" {
			return strings.ToLower(strings.ReplaceAll(segs[0], "_", "-")), strings.ToLower(segs[1]), true
		}
	}
	return "", "", false
}

// NkiResolver resolves generative NKI__* references for one environment group.
//
// Values are group-scoped: every container sees the same mapping keyed by service
// slug, independent of which container consumes it. The resolver never invents a
// value for an unknown slug — the token is left verbatim so the failure stays visible.
type NkiResolver struct {
	bySlug map[string]nkiValue
	target string // development | preview | production
}

type nkiValue struct {
	url     string // proxy/public browser URL (RouteID host)
	host    string // proxy/public host (RouteID)
	netURL  string // internal Docker-network URL (http://<slug>:<containerPort>)
	netHost string // internal Docker-network alias (<slug>)
	netPort int    // internal container listen port
	port    string // optional public edge port
}

// nkiSugarRE matches a $-anchored ARN-like sugar reference: ${nki.<path>} or $nki.<path>.
// It stops at the first char outside the path class, so ${nki.a.b:-def} keeps its default.
var nkiSugarRE = regexp.MustCompile(`\$\{?nki\.[A-Za-z0-9_.\-]+`)

// nkiTokenRE matches a canonical ${NKI__...} / ${NKI__...:-default} token for
// boot-time value interpolation.
var nkiTokenRE = regexp.MustCompile(`\$\{(NKI__[A-Za-z0-9_]+)(:-[^}]*)?\}`)

// NewNkiResolver builds a group resolver. Variable *names* use Slug; the public
// URL/HOST *values* use RouteID; net_* values use the slug as the network alias.
func NewNkiResolver(environmentDomain, publicBaseURL, target string, endpoints []NkiEndpoint) *NkiResolver {
	bySlug := make(map[string]nkiValue, len(endpoints))
	for _, ep := range endpoints {
		slug := strings.TrimSpace(ep.Slug)
		if slug == "" || ep.ContainerPort <= 0 {
			continue
		}
		v := nkiValue{
			netURL:  "http://" + slug + ":" + strconv.Itoa(ep.ContainerPort),
			netHost: slug,
			netPort: ep.ContainerPort,
		}
		if strings.TrimSpace(ep.PublicURL) != "" && strings.TrimSpace(ep.PublicHost) != "" {
			v.url = strings.TrimSpace(ep.PublicURL)
			v.host = strings.TrimSpace(ep.PublicHost)
			if ep.PublicPort > 0 {
				v.port = strconv.Itoa(ep.PublicPort)
			}
		} else if routeID := strings.TrimSpace(ep.RouteID); routeID != "" {
			v.url = PublicURL(routeID, environmentDomain, publicBaseURL)
			v.host = PublicHost(routeID, environmentDomain)
			v.port = edgePortFromBaseURL(publicBaseURL)
		}
		bySlug[slug] = v
	}
	return &NkiResolver{
		bySlug: bySlug,
		target: strings.TrimSpace(target),
	}
}

// Flatten returns the auto-injected env vars for every known slug:
// NKI__SERVICE__<X>__URL / __HOST / __PORT / __NET_URL / __NET_HOST / __NET_PORT,
// plus the group-level NKI__TARGET. Group-scoped and identical across every container,
// so the app reads its wiring from env instead of sniffing Host.
func (r *NkiResolver) Flatten() map[string]string {
	if r == nil {
		return nil
	}
	out := make(map[string]string, len(r.bySlug)*6+1)
	for slug, v := range r.bySlug {
		p := "NKI__SERVICE__" + nkiEnvSegment(slug) + "__"
		// Public vars only for externally routed services (url set ⇒ routed).
		if v.url != "" {
			out[p+"URL"] = v.url
			out[p+"HOST"] = v.host
			if v.port != "" {
				out[p+"PORT"] = v.port
			}
		}
		out[p+"NET_URL"] = v.netURL
		out[p+"NET_HOST"] = v.netHost
		out[p+"NET_PORT"] = strconv.Itoa(v.netPort)
	}
	if r.target != "" {
		out["NKI__TARGET"] = r.target
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// resolveValue flattens any nki.<path> sugar to canonical, then interpolates
// ${NKI__...} (honoring :-defaults) from the group map. Unknown canonical tokens are
// left verbatim so the failure stays visible. Non-nki input is returned untouched.
func (r *NkiResolver) resolveValue(raw string) string {
	if r == nil {
		return raw
	}
	s := FlattenNkiSugar(raw)
	if !strings.Contains(s, "${NKI__") {
		return s
	}
	flat := r.Flatten()
	return nkiTokenRE.ReplaceAllStringFunc(s, func(m string) string {
		sub := nkiTokenRE.FindStringSubmatch(m)
		if val, ok := flat[sub[1]]; ok {
			return val
		}
		if sub[2] != "" { // ":-default"
			return sub[2][2:]
		}
		return m
	})
}

// ApplyNkiEnv resolves any nki references already present in env values (sugar or
// canonical), then injects the group-scoped NKI__* vars. Auto-injected keys never
// overwrite an explicit key of the same name.
func ApplyNkiEnv(env map[string]string, r *NkiResolver) {
	if env == nil || r == nil {
		return
	}
	for k, v := range env {
		if nv := r.resolveValue(v); nv != v {
			env[k] = nv
		}
	}
	for k, v := range r.Flatten() {
		if _, exists := env[k]; !exists {
			env[k] = v
		}
	}
}

// FlattenNkiSugar rewrites $-anchored ARN-like sugar (${nki.service.web.net_url},
// $nki.target) to the canonical wire form (${NKI__SERVICE__WEB__NET_URL},
// $NKI__TARGET). Purely syntactic — no resolver needed — so it can run on RUN script
// bodies where the container shell resolves the canonical name from injected env.
func FlattenNkiSugar(raw string) string {
	if !strings.Contains(raw, "nki.") {
		return raw
	}
	return nkiSugarRE.ReplaceAllStringFunc(raw, func(m string) string {
		brace := strings.HasPrefix(m, "${")
		path := strings.TrimPrefix(strings.TrimPrefix(m, "${"), "$")
		canon := nkiPathToCanonical(path)
		if brace {
			return "${" + canon
		}
		return "$" + canon
	})
}

// nkiPathToCanonical maps "nki.service.web-admin.net_url" → "NKI__SERVICE__WEB_ADMIN__NET_URL".
func nkiPathToCanonical(path string) string {
	segs := strings.Split(path, ".")
	if len(segs) < 2 { // needs at least "nki" + one segment
		return path
	}
	segs = segs[1:] // drop leading "nki"
	for i, s := range segs {
		segs[i] = nkiEnvSegment(s)
	}
	return "NKI__" + strings.Join(segs, "__")
}

// nkiEnvSegment upper-cases and underscores one path segment (web-admin → WEB_ADMIN),
// matching the slug→env convention used elsewhere.
func nkiEnvSegment(s string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(s), "-", "_"))
}

func edgePortFromBaseURL(base string) string {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil {
		return ""
	}
	return publicPort(u)
}
