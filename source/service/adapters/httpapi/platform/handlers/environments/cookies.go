package environments

import (
	"net/http"
	"net/url"
	"strings"

	envshared "naokiagents/service/core/application/library/environments"
)

// WriteEnvironmentHostAccessCookie stores an environment-only session token as a
// host-only cookie (no Domain attribute): it is sent exclusively to the exact
// {port}--{environmentId}.environments.{domain} host that minted it. Ports of the
// same environment share the platform session, not the cookie — the workbench
// bootstraps each port host through POST /open, and a malicious preview can never
// receive another host's cookie.
//
// When secureCookies is true (HTTPS + CHIPS), two cookies are set: a non-partitioned
// cookie for first-party tab navigation on the environment host, and a Partitioned cookie
// for embedded iframe loads (top-level = workbench).
func WriteEnvironmentHostAccessCookie(w http.ResponseWriter, token string, secureCookies bool) {
	if token == "" {
		return
	}
	if secureCookies {
		writeEnvironmentAccessCookie(w, token, http.SameSiteLaxMode, false, true)
		writeEnvironmentAccessCookie(w, token, http.SameSiteNoneMode, true, true)
		return
	}
	writeEnvironmentAccessCookie(w, token, http.SameSiteLaxMode, false, false)
}

func writeEnvironmentAccessCookie(
	w http.ResponseWriter,
	token string,
	sameSite http.SameSite,
	partitioned, secure bool,
) {
	c := &http.Cookie{
		Name:     envshared.EnvironmentAccessCookieName(),
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		MaxAge:   envshared.EnvironmentAccessCookieMaxAge,
		SameSite: sameSite,
		Secure:   secure,
	}
	if partitioned {
		c.Partitioned = true
	}
	http.SetCookie(w, c)
}

// ClearEnvironmentHostAccessCookie removes environment session cookies (both variants when secure).
func ClearEnvironmentHostAccessCookie(w http.ResponseWriter, secureCookies bool) {
	clearEnvironmentAccessCookie(w, false, secureCookies)
	if secureCookies {
		clearEnvironmentAccessCookie(w, true, secureCookies)
	}
}

func clearEnvironmentAccessCookie(w http.ResponseWriter, partitioned, secure bool) {
	c := &http.Cookie{
		Name:     envshared.EnvironmentAccessCookieName(),
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
		Secure:   secure,
	}
	if partitioned {
		c.Partitioned = true
		c.SameSite = http.SameSiteNoneMode
	} else {
		c.SameSite = http.SameSiteLaxMode
	}
	http.SetCookie(w, c)
}

func stripAccessTokenQuery(rawQuery string) string {
	if strings.TrimSpace(rawQuery) == "" {
		return ""
	}
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		return rawQuery
	}
	q.Del("access_token")
	return q.Encode()
}

func redirectStripAccessToken(w http.ResponseWriter, r *http.Request) {
	u := *r.URL
	target := u.Path
	if cleaned := stripAccessTokenQuery(u.RawQuery); cleaned != "" {
		target += "?" + cleaned
	}
	http.Redirect(w, r, target, http.StatusFound)
}
