package controllers

import (
	"strings"
	"testing"
)

func TestRenderNotFoundPage(t *testing.T) {
	page, err := renderNotFoundPage()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Page not found",
		"We can’t find that page",
		"Go to homepage",
		"#943BA6",
	} {
		if !strings.Contains(string(page), want) {
			t.Errorf("rendered not-found page is missing %q", want)
		}
	}
}
