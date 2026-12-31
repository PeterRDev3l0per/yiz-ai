package main

import "testing"

func TestNormalizeAnswerAcceptsSpanishAndTheOriginalWords(t *testing.T) {
	for answer, want := range map[string]string{
		"todos": "all", " Todas ": "all", "all": "all",
		"ninguno": "none", "none": "none",
		"renombrar": "rename", "rename": "rename", "r": "r",
		"saltar": "skip", "skip": "skip",
		"sí": "yes", "SI": "yes", "yes": "yes", "y": "y",
		// In the group menu "s" has always meant skip, so it stays as typed.
		"s": "s", "1,3": "1,3", "": "",
	} {
		if got := normalizeAnswer(answer); got != want {
			t.Errorf("normalizeAnswer(%q) = %q, want %q", answer, got, want)
		}
	}
}
