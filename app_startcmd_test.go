package main

import "testing"

func TestAtPromptOnlyForCLIPrompts(t *testing.T) {
	cases := map[string]bool{
		"banner\r\nsw1#":                       true,
		"sw1>":                                 true,
		"\nroot@srv:~$ ":                       true,
		"User Access Verification\nUsername: ": false,
		"Password:":                            false,
		"Press RETURN to get started":          false,
		"":                                     false,
	}
	for text, want := range cases {
		if got := atPrompt(text); got != want {
			t.Errorf("atPrompt(%q) = %v, want %v", text, got, want)
		}
	}
}
