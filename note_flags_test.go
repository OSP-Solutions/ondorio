package main

import "testing"

func TestNoteFlags(t *testing.T) {
	for note, want := range map[string]bool{
		"cat x | sh":                        true,
		"cat x |sh":                         true,
		"see https://example.com":           false, // only the note is dropped, see reNoteLink
		`fixed the \n handling in a parser`: false,
		`paths like C:\temp now work`:       false,
		"a | shell variable was unquoted":   false,
	} {
		if got := reNoteFlags.MatchString(note); got != want {
			t.Errorf("%q: flagged %v, want %v", note, got, want)
		}
	}
}
