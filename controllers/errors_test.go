package controllers

import (
	"strconv"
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

func TestRenderServerErrorPage(t *testing.T) {
	for _, status := range []int{500, 501, 502, 503, 504, 599} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			page, err := renderServerErrorPage(status)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(page), `>`+strconv.Itoa(status)+`</p>`) {
				t.Errorf("rendered server-error page does not show status %d", status)
			}
			if !strings.Contains(string(page), "Something went wrong") {
				t.Error("rendered server-error page is missing its heading")
			}
		})
	}
}
