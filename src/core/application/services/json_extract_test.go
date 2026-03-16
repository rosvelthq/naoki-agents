package services

import (
	"testing"
)

func TestExtractJSON(t *testing.T) {
	type testStruct struct {
		Name  string   `json:"name"`
		Items []string `json:"items"`
	}

	tests := []struct {
		name    string
		input   string
		want    testStruct
		wantErr bool
	}{
		{
			name:  "raw JSON",
			input: `{"name":"test","items":["a","b"]}`,
			want:  testStruct{Name: "test", Items: []string{"a", "b"}},
		},
		{
			name:  "JSON with markdown code fence",
			input: "```json\n{\"name\":\"test\",\"items\":[\"a\",\"b\"]}\n```",
			want:  testStruct{Name: "test", Items: []string{"a", "b"}},
		},
		{
			name:  "JSON with plain code fence",
			input: "```\n{\"name\":\"test\",\"items\":[\"a\",\"b\"]}\n```",
			want:  testStruct{Name: "test", Items: []string{"a", "b"}},
		},
		{
			name:  "JSON with prose before and after",
			input: "Based on my analysis, here are the findings:\n{\"name\":\"test\",\"items\":[\"a\",\"b\"]}\nI hope this helps.",
			want:  testStruct{Name: "test", Items: []string{"a", "b"}},
		},
		{
			name:  "JSON with leading prose and markdown fence",
			input: "Here are the results:\n```json\n{\"name\":\"test\",\"items\":[\"a\",\"b\"]}\n```\n",
			want:  testStruct{Name: "test", Items: []string{"a", "b"}},
		},
		{
			name:    "no JSON at all",
			input:   "This is just prose with no JSON content.",
			wantErr: true,
		},
		{
			name:  "multiline JSON in code fence",
			input: "```json\n{\n  \"name\": \"test\",\n  \"items\": [\n    \"a\",\n    \"b\"\n  ]\n}\n```",
			want:  testStruct{Name: "test", Items: []string{"a", "b"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got testStruct
			err := extractJSON(tt.input, &got)
			if (err != nil) != tt.wantErr {
				t.Errorf("extractJSON() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if err != nil {
				return
			}
			if got.Name != tt.want.Name {
				t.Errorf("Name = %q, want %q", got.Name, tt.want.Name)
			}
			if len(got.Items) != len(tt.want.Items) {
				t.Errorf("Items len = %d, want %d", len(got.Items), len(tt.want.Items))
			}
		})
	}
}

func TestStripCodeFences(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "no fences",
			input: `{"key": "value"}`,
			want:  `{"key": "value"}`,
		},
		{
			name:  "json fence",
			input: "```json\n{\"key\": \"value\"}\n```",
			want:  `{"key": "value"}`,
		},
		{
			name:  "plain fence",
			input: "```\n{\"key\": \"value\"}\n```",
			want:  `{"key": "value"}`,
		},
		{
			name:  "fence with leading text",
			input: "Here is the output:\n```json\n{\"key\": \"value\"}\n```",
			want:  `{"key": "value"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stripCodeFences(tt.input)
			if got != tt.want {
				t.Errorf("stripCodeFences() = %q, want %q", got, tt.want)
			}
		})
	}
}
