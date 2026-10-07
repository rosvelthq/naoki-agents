package rewind

import "testing"

func TestWithoutDirectivesKeepsOnlyWhatThePersonTyped(t *testing.T) {
	in := "<naoki-directives>\n- The user is viewing the [web] workspace.\n</naoki-directives>\n\nAhora poné los títulos en verde."
	if got := withoutDirectives(in); got != "Ahora poné los títulos en verde." {
		t.Fatalf("got %q", got)
	}
	for _, plain := range []string{"hola", "", "<naoki-directives> sin cierre"} {
		if got := withoutDirectives(plain); got != plain {
			t.Fatalf("withoutDirectives(%q) = %q, want unchanged", plain, got)
		}
	}
	if got := RestoreMessage(withoutDirectives(in)); got != "Restore to before: «Ahora poné los títulos en verde.»" {
		t.Fatalf("commit subject = %q", got)
	}
}
