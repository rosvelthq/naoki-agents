package llmmodelpolicy

import (
	"errors"
	"testing"
)

func configured() Policy {
	return Policy{
		Models: []Model{
			{ID: "gemini/gemini-3.6-flash", Enabled: true},
			{ID: "openai/gpt-5.6-terra", Enabled: false},
			{ID: "anthropic/claude-haiku-4-5", Enabled: true},
		},
		Defaults: map[Purpose]string{PurposeSession: "anthropic/claude-haiku-4-5"},
	}
}

func TestResolve(t *testing.T) {
	cases := []struct {
		name, requested, processDefault string
		purpose                         Purpose
		policy                          Policy
		want                            string
		wantErr                         error
	}{
		{name: "unconfigured keeps request", requested: "openai/gpt-5.6-terra", policy: Policy{}, want: "openai/gpt-5.6-terra"},
		{name: "unconfigured uses process default", processDefault: "gemini/gemini-3.6-flash", policy: Policy{}, want: "gemini/gemini-3.6-flash"},
		{name: "enabled request in bare form", requested: "gemini-3.6-flash", policy: configured(), want: "gemini-3.6-flash"},
		{name: "enabled request via another connection", requested: "GEMINI:gemini-3.6-flash/3.6", policy: configured(), want: "GEMINI:gemini-3.6-flash/3.6"},
		{name: "disabled request", requested: "openai/gpt-5.6-terra", policy: configured(), wantErr: ErrModelNotEnabled},
		{name: "model outside the copy", requested: "deepseek/deepseek-v4-pro", policy: configured(), wantErr: ErrModelNotEnabled},
		{name: "org default for purpose", purpose: PurposeSession, processDefault: "gemini/gemini-3.6-flash", policy: configured(), want: "anthropic/claude-haiku-4-5"},
		{name: "no org default: process default if enabled", purpose: PurposeChat, processDefault: "gemini/gemini-3.6-flash", policy: configured(), want: "gemini/gemini-3.6-flash"},
		{name: "process default disabled: first enabled", purpose: PurposeChat, processDefault: "openai/gpt-5.6-terra", policy: configured(), want: "gemini/gemini-3.6-flash"},
		{name: "nothing enabled", purpose: PurposeChat, policy: Policy{Models: []Model{{ID: "openai/gpt-5.6-terra"}}}, wantErr: ErrModelNotEnabled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.policy.Resolve(tc.requested, tc.purpose, tc.processDefault)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("model = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFind_PrefersExactProvider(t *testing.T) {
	p := Policy{Models: []Model{{ID: "vertex/shared-model"}, {ID: "gemini/shared-model", Enabled: true}}}
	m, ok := p.Find("gemini/shared-model")
	if !ok || m.ID != "gemini/shared-model" {
		t.Fatalf("Find = %+v %v", m, ok)
	}
}

func TestValidate(t *testing.T) {
	catalog := map[string]bool{"gemini/gemini-3.6-flash": true, "openai/gpt-5.6-terra": true}
	ok := Policy{
		Models:   []Model{{ID: "gemini/gemini-3.6-flash", Enabled: true}, {ID: "openai/gpt-5.6-terra"}},
		Defaults: map[Purpose]string{PurposeChat: "gemini/gemini-3.6-flash"},
	}
	if err := ok.Validate(catalog); err != nil {
		t.Fatal(err)
	}
	bad := []Policy{
		{Models: []Model{{ID: "made/up"}}},
		{Models: []Model{{ID: "gemini/gemini-3.6-flash"}, {ID: "GEMINI/gemini-3.6-flash"}}},
		{Models: []Model{{ID: "openai/gpt-5.6-terra"}}, Defaults: map[Purpose]string{PurposeChat: "openai/gpt-5.6-terra"}},
		{Models: []Model{{ID: "gemini/gemini-3.6-flash", Enabled: true}}, Defaults: map[Purpose]string{"nope": "gemini/gemini-3.6-flash"}},
	}
	for i, p := range bad {
		if err := p.Validate(catalog); !errors.Is(err, ErrInvalid) {
			t.Fatalf("case %d: err = %v, want ErrInvalid", i, err)
		}
	}
}
