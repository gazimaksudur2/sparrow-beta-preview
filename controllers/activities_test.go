package controllers

import "testing"

func TestAuthorizeAPIKey(t *testing.T) {
	cases := []struct {
		name     string
		provided string
		expected string
		want     bool
	}{
		{name: "match", provided: "changeme", expected: "changeme", want: true},
		{name: "trim match", provided: "  changeme  ", expected: "changeme", want: true},
		{name: "wrong key", provided: "wrong", expected: "changeme", want: false},
		{name: "missing provided", provided: "", expected: "changeme", want: false},
		{name: "missing expected", provided: "changeme", expected: "", want: false},
		{name: "both empty", provided: "", expected: "", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := authorizeAPIKey(tc.provided, tc.expected); got != tc.want {
				t.Fatalf("authorizeAPIKey(%q,%q)=%v want %v", tc.provided, tc.expected, got, tc.want)
			}
		})
	}
}
