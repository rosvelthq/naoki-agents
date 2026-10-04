package conversations

import (
	"reflect"
	"testing"
)

func TestParseAskInteraction(t *testing.T) {
	cases := []struct {
		name, tool, args string
		want             *Interaction
	}{
		{"choice with options", AskToolName, `{"question":" Color? ","kind":"choice","options":["rojo"," ","azul "]}`,
			&Interaction{Kind: "choice", Question: "Color?", Options: []string{"rojo", "azul"}, AllowCustom: true}},
		{"confirm by default, custom off", AskToolName, `{"question":"Ok?","allow_custom":false}`,
			&Interaction{Kind: "confirm", Question: "Ok?", Options: []string{}, AllowCustom: false}},
		{"unknown kind is confirm", AskToolName, `{"question":"Q","kind":"radio"}`,
			&Interaction{Kind: "confirm", Question: "Q", Options: []string{}, AllowCustom: true}},
		{"empty question", AskToolName, `{"question":"  "}`, nil},
		{"bad json", AskToolName, `{`, nil},
		{"other tool", "read_file", `{"question":"Q"}`, nil},
	}
	for _, c := range cases {
		if got := ParseAskInteraction(c.tool, []byte(c.args)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}
