package referencehints

import (
	"encoding/json"
	"testing"
)

func TestParse(t *testing.T) {
	t.Run("escaped quotes", func(t *testing.T) {
		refs := Parse(`before ⟦ctx {"label":"Heading","selector":"main > h1","note":"say \"hello\"","content":"Personas que viven"}⟧ after`)
		if len(refs) != 1 || refs[0].Note != `say "hello"` {
			t.Fatalf("Parse() = %#v", refs)
		}
	})

	t.Run("nested token", func(t *testing.T) {
		inner := token(t, Ref{Label: "Button", Selector: "button", Content: "Buy now"})
		outer := token(t, Ref{Label: "Card", Selector: "main > div", Note: "change " + inner})
		refs := Parse(outer)
		if len(refs) != 2 || refs[0].Label != "Card" || refs[1].Label != "Button" {
			t.Fatalf("Parse() = %#v", refs)
		}
	})

	t.Run("malformed and multiple", func(t *testing.T) {
		text := `⟦ctx {bad}⟧ ` + token(t, Ref{Label: "First", Selector: "main"}) + ` ⟦ctx {"label":}⟧ ` + token(t, Ref{Label: "Second", Selector: "footer"})
		refs := Parse(text)
		if len(refs) != 2 || refs[0].Label != "First" || refs[1].Label != "Second" {
			t.Fatalf("Parse() = %#v", refs)
		}
	})
}

func token(t *testing.T, ref Ref) string {
	t.Helper()
	data, err := json.Marshal(ref)
	if err != nil {
		t.Fatal(err)
	}
	return tokenOpen + string(data) + "⟧"
}
