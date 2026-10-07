package environments

import (
	"fmt"
	"html"
	"net/url"
	"strings"

	envshared "naokiagents/service/core/application/library/environments"
)

// renderOpenEnvironmentHTML posts only to the entry host. Session handler then
// returns sibling-bootstrap HTML so iframe POSTs run with top-level = entry host
// (correct CHIPS partition for both Open-in-tab and workbench iframe).
// previewTools carries the /open tools=1 opt-in to the session mint.
func renderOpenEnvironmentHTML(entrySessionURL, accessToken, redirect string, previewTools bool) string {
	if redirect == "" {
		redirect = "/"
	}

	bootstrap := envBootstrapSiblingsRedirect(redirect)
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><title>Opening environment…</title></head>
<body>
`)
	fmt.Fprintf(&b, `<form id="naoki_entry" method="POST" action="%s">
<input type="hidden" name="access_token" value="%s">
<input type="hidden" name="redirect" value="%s">
%s</form>
<script>
document.getElementById('naoki_entry').submit();
</script>
</body>
</html>`,
		html.EscapeString(entrySessionURL),
		html.EscapeString(accessToken),
		html.EscapeString(bootstrap),
		previewToolsInput(previewTools),
	)
	return b.String()
}

func envBootstrapSiblingsRedirect(then string) string {
	then = strings.TrimSpace(then)
	if then == "" {
		then = "/"
	}
	return envshared.BootstrapSiblingsPath + "?then=" + url.QueryEscape(then)
}

// renderBootstrapSiblingsHTML mints sibling host cookies via hidden iframe POSTs
// while the browser top-level document is already on the entry host.
func renderBootstrapSiblingsHTML(siblingSessionURLs []string, accessToken, then string, previewTools bool) string {
	if then == "" {
		then = "/"
	}
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><title>Preparing environment…</title></head>
<body>
`)
	for i, u := range siblingSessionURLs {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		name := fmt.Sprintf("naoki_sib_%d", i)
		fmt.Fprintf(&b, `<iframe name="%s" style="display:none"></iframe>
<form id="%s" target="%s" method="POST" action="%s">
<input type="hidden" name="access_token" value="%s">
%s</form>
`, name, name, name, html.EscapeString(u), html.EscapeString(accessToken), previewToolsInput(previewTools))
	}
	fmt.Fprintf(&b, `<script>
(function () {
  var sibs = document.querySelectorAll('form[id^="naoki_sib_"]');
  var then = %q;
  var left = sibs.length;
  var done = false;
  function finish() {
    if (done) return;
    done = true;
    location.replace(then);
  }
  if (left === 0) { finish(); return; }
  for (var i = 0; i < sibs.length; i++) {
    (function (form) {
      var frame = document.getElementsByName(form.id)[0];
      if (!frame) { left--; if (left <= 0) finish(); return; }
      var armed = false;
      frame.addEventListener('load', function () {
        if (!armed) return;
        left--;
        if (left <= 0) finish();
      });
      armed = true;
      form.submit();
    })(sibs[i]);
  }
  // Safety net only — prefer iframe load handshake above.
  setTimeout(finish, 5000);
})();
</script>
</body>
</html>`, then)
	return b.String()
}

func previewToolsInput(on bool) string {
	if !on {
		return ""
	}
	return `<input type="hidden" name="tools" value="1">` + "\n"
}

func bootstrapThenPath(redirect string) (string, bool) {
	redirect = strings.TrimSpace(redirect)
	if !strings.HasPrefix(redirect, envshared.BootstrapSiblingsPath) {
		return "", false
	}
	raw := redirect
	if i := strings.IndexByte(redirect, '?'); i >= 0 {
		raw = redirect[i+1:]
	} else {
		return "/", true
	}
	q, err := url.ParseQuery(raw)
	if err != nil {
		return "/", true
	}
	then := strings.TrimSpace(q.Get("then"))
	if then == "" || !strings.HasPrefix(then, "/") || strings.HasPrefix(then, "//") {
		return "/", true
	}
	return then, true
}
