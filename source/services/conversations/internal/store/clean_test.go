package store

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCleanText(t *testing.T) {
	for in, want := range map[string]string{
		"ok":                         "ok",
		string([]byte{0xc3, 0xe2}):   "�",
		"a\x00b":                     "a�b",
		"ñandú":                      "ñandú",
		string([]byte{'x', 0xff, 0}): "x��",
	} {
		if got := CleanText(in); got != want {
			t.Errorf("CleanText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanJSON(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"untouched", `{"a":1}`, `{"a":1}`},
		{"nul escape in a value", `{"out":"a\u0000b"}`, `{"out":"a` + "�" + `b"}`},
		{"nul escape in a key", `{"k\u0000":1}`, `{"k` + "�" + `":1}`},
		{"invalid utf8 in a value", "{\"out\":\"x\xff\"}", `{"out":"x` + "�" + `"}`},
		// The six characters \u0000 written by a tool are text, not NUL.
		{"escaped backslash stays", `{"out":"\\u0000","n":1}`, `{"out":"\\u0000","n":1}`},
		// Numbers keep their exact text even when the payload is rewritten.
		{"numbers keep precision", `{"n":12345678901234567890,"s":"\u0000"}`, `{"n":12345678901234567890,"s":"` + "�" + `"}`},
		{"nested arrays", `{"a":[["\u0000"]]}`, `{"a":[["` + "�" + `"]]}`},
	}
	for _, c := range cases {
		got, err := CleanJSON([]byte(c.in))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		// Compared through float64 below a lost digit would pass unnoticed:
		// check the number's exact text first.
		if c.name == "numbers keep precision" && !strings.Contains(string(got), "12345678901234567890") {
			t.Fatalf("%s: number lost precision: %s", c.name, got)
		}
		var a, b any
		if err := json.Unmarshal(got, &a); err != nil {
			t.Fatalf("%s: output is not JSON: %s", c.name, got)
		}
		_ = json.Unmarshal([]byte(c.want), &b)
		if string(got) != c.want {
			ga, _ := json.Marshal(a)
			gb, _ := json.Marshal(b)
			if string(ga) != string(gb) {
				t.Errorf("%s: got %s, want %s", c.name, got, c.want)
			}
		}
	}
}
