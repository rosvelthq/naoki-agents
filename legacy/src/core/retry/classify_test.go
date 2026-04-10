package retry

import (
	"fmt"
	"testing"
)

func TestClassifyHTTPStatus(t *testing.T) {
	cases := []struct {
		status int
		want   ErrorClass
	}{
		{408, ClassTimeout},
		{409, ClassTransient},
		{429, ClassRateLimit},
		{500, ClassServerError},
		{502, ClassServerError},
		{503, ClassServerError},
		{400, ClassBadRequest},
		{401, ClassUnauthorized},
		{403, ClassUnauthorized},
		{404, ClassNotFound},
		{418, ClassPermanent}, // I'm a teapot
	}
	for _, tc := range cases {
		got := ClassifyHTTPStatus(tc.status)
		if got != tc.want {
			t.Errorf("ClassifyHTTPStatus(%d) = %d, want %d", tc.status, got, tc.want)
		}
	}
}

func TestClassifyConnError(t *testing.T) {
	cases := []struct {
		err  string
		want ErrorClass
	}{
		{"connection reset by peer", ClassTransient},
		{"connection refused", ClassTransient},
		{"broken pipe", ClassTransient},
		{"unexpected EOF", ClassTransient},
		{"i/o timeout", ClassTransient},
		{"invalid request format", ClassPermanent},
		{"unknown error", ClassPermanent},
	}
	for _, tc := range cases {
		got := ClassifyConnError(fmt.Errorf("%s", tc.err))
		if got != tc.want {
			t.Errorf("ClassifyConnError(%q) = %d, want %d", tc.err, got, tc.want)
		}
	}
}

func TestClassifyConnError_Nil(t *testing.T) {
	if got := ClassifyConnError(nil); got != ClassPermanent {
		t.Errorf("nil error should be ClassPermanent, got %d", got)
	}
}

func TestParseRetryAfter(t *testing.T) {
	// Integer seconds.
	if d := ParseRetryAfter("5"); d != 5*1e9 {
		t.Errorf("got %v, want 5s", d)
	}
	// Empty string.
	if d := ParseRetryAfter(""); d != 0 {
		t.Errorf("empty should be 0, got %v", d)
	}
	// Negative.
	if d := ParseRetryAfter("-1"); d != 0 {
		t.Errorf("negative should be 0, got %v", d)
	}
	// Garbage.
	if d := ParseRetryAfter("xyz"); d != 0 {
		t.Errorf("garbage should be 0, got %v", d)
	}
}

func TestIsPromptTooLong(t *testing.T) {
	cases := []struct {
		msg  string
		want bool
	}{
		{"This model's maximum context length is 128000 tokens", true},
		{"prompt is too long", true},
		{"context length exceeded", true},
		{"invalid api key", false},
		{"rate limited", false},
	}
	for _, tc := range cases {
		if got := IsPromptTooLong(tc.msg); got != tc.want {
			t.Errorf("IsPromptTooLong(%q) = %v, want %v", tc.msg, got, tc.want)
		}
	}
}
