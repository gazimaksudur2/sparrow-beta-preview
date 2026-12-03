package items

import (
	"path"
	"strings"
)

const HomeSlug = "home"

var reservedFirstSegments = map[string]struct{}{
	"api":     {},
	"static":  {},
	"healthz": {},
	"images":   {},
}

// PageSlug maps a request path to a CDN page slug.
// "/" → "home"; otherwise the last path segment (basename strategy).
func PageSlug(requestPath string) (string, bool) {
	p := normalizePath(requestPath)
	if p == "/" {
		return HomeSlug, true
	}

	trimmed := strings.Trim(p, "/")
	if trimmed == "" {
		return HomeSlug, true
	}

	parts := strings.Split(trimmed, "/")
	if len(parts) == 0 {
		return "", false
	}
	if _, reserved := reservedFirstSegments[parts[0]]; reserved {
		return "", false
	}

	slug := parts[len(parts)-1]
	if slug == "" || slug == "." || slug == ".." {
		return "", false
	}
	if slug == "header" || slug == "footer" {
		return "", false
	}
	if strings.Contains(slug, "\\") {
		return "", false
	}
	return slug, true
}

// Fragments returns the ordered CDN fragment slugs for a request path.
func Fragments(requestPath string) ([]string, bool) {
	slug, ok := PageSlug(requestPath)
	if !ok {
		return nil, false
	}
	return []string{"header", slug, "footer"}, true
}

// URL builds the CDN JSON URL for a fragment slug.
func URL(baseURL, slug string) string {
	base := strings.TrimRight(baseURL, "/")
	return base + "/" + slug + ".json"
}

func normalizePath(p string) string {
	if p == "" {
		return "/"
	}
	cleaned := path.Clean(p)
	if !strings.HasPrefix(cleaned, "/") {
		cleaned = "/" + cleaned
	}
	if cleaned != "/" {
		cleaned = strings.TrimRight(cleaned, "/")
	}
	return cleaned
}
