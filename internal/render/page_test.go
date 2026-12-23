package render

import (
	"strings"
	"testing"
)

func TestComposeWithAssetsAppendsLocalAssets(t *testing.T) {
	header := []byte(`{"css_file":"/cdn/header.css","js_file":"/cdn/header.js"}`)
	page := []byte(`{"head":{"css_file":"/cdn/page.css","js_file":"/cdn/page.js"},"body":{"class":"property-page"}}`)
	footer := []byte(`{}`)

	html, err := ComposeWithAssets(
		header,
		page,
		footer,
		[]string{"/static/home.css"},
		[]string{"/static/home.js"},
	)
	if err != nil {
		t.Fatalf("ComposeWithAssets() error = %v", err)
	}

	output := string(html)
	if !strings.Contains(output, `<body class="property-page">`) {
		t.Errorf("body class missing from composed document:\n%s", output)
	}
	orderedAssets := []string{
		`href="/cdn/header.css"`,
		`href="/cdn/page.css"`,
		`href="/static/home.css"`,
		`src="/cdn/header.js"`,
		`src="/cdn/page.js"`,
		`src="/static/home.js"`,
	}
	lastIndex := -1
	for _, asset := range orderedAssets {
		index := strings.Index(output, asset)
		if index <= lastIndex {
			t.Errorf("asset %q missing or out of order in output:\n%s", asset, output)
		}
		lastIndex = index
	}
}
