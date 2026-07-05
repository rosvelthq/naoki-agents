package environments

import (
	"fmt"
	"html"
)

func renderOpenEnvironmentHTML(sessionURL, accessToken, redirect string) string {
	if redirect == "" {
		redirect = "/"
	}
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><title>Opening environment…</title></head>
<body>
<form id="f" method="POST" action="%s">
<input type="hidden" name="access_token" value="%s">
<input type="hidden" name="redirect" value="%s">
</form>
<script>document.getElementById('f').submit();</script>
</body>
</html>`,
		html.EscapeString(sessionURL),
		html.EscapeString(accessToken),
		html.EscapeString(redirect),
	)
}
