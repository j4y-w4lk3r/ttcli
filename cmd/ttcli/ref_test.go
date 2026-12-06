package main

import "testing"

func TestRefIDFromPastedReference(t *testing.T) {
	cases := map[string]string{
		"[9] Exam: final project, room 2 · school · 0123456789abcdef01234567": "0123456789abcdef01234567",
		"0123456789abcdef01234567":   "0123456789abcdef01234567",
		"[9] Exam":                   "",
		"x0123456789abcdef012345671": "",
	}
	for in, want := range cases {
		if got := refID(in); got != want {
			t.Fatalf("%q: got %q, want %q", in, got, want)
		}
	}
}
