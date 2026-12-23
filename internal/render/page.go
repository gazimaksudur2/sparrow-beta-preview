package render

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
)

// HeaderFragment is the subset of header.json needed for SSR.
type HeaderFragment struct {
	Language           string  `json:"language"`
	Header             string  `json:"header"`
	CSSFile            string  `json:"css_file"`
	TemplateCSSFile    string  `json:"template_css_file"`
	JSFile             string  `json:"js_file"`
	Favicon            *string `json:"favicon"`
	WidgetCode         string  `json:"widget_code"`
	GoogleTagManagerID string  `json:"google_tag_manager_id"`
	SiteName           string  `json:"site_name"`
}

// PageFragment is the subset of page JSON (home, privacy-policy, etc.) needed for SSR.
type PageFragment struct {
	Head Head `json:"head"`
	Body Body `json:"body"`
}

// Head holds page document head fields.
type Head struct {
	Title        string   `json:"title"`
	MetaInfo     MetaInfo `json:"meta_info"`
	JSFile       *string  `json:"js_file"`
	CSSFile      *string  `json:"css_file"`
	CanonicalURL string   `json:"canonical_url"`
}

// MetaInfo holds optional SEO / Open Graph fields.
type MetaInfo struct {
	MetaDescription *string `json:"meta_description"`
	MetaKeywords    *string `json:"meta_keywords"`
	OGTitle         string  `json:"og_title"`
	OGDescription   string  `json:"og_description"`
	OGImage         *string `json:"og_image"`
	OGURL           string  `json:"og_url"`
	PageType        string  `json:"page_type"`
}

// Body holds the page HTML content.
type Body struct {
	Content string `json:"content"`
	Class   string `json:"class"`
}

// FooterFragment is the subset of footer.json needed for SSR.
type FooterFragment struct {
	Footer string `json:"footer"`
}

// Document is the view model for the HTML template.
type Document struct {
	Language           string
	Title              string
	MetaDescription    string
	MetaKeywords       string
	CanonicalURL       string
	OGTitle            string
	OGDescription      string
	OGImage            string
	OGURL              string
	PageType           string
	CSSFiles           []string
	JSFiles            []string
	Favicon            string
	GoogleTagManagerID string
	WidgetCode         template.HTML
	BodyClass          string
	HeaderHTML         template.HTML
	BodyHTML           template.HTML
	FooterHTML         template.HTML
}

var pageTmpl = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html lang="{{.Language}}">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{.Title}}</title>
  {{- if .MetaDescription}}
  <meta name="description" content="{{.MetaDescription}}">
  {{- end}}
  {{- if .MetaKeywords}}
  <meta name="keywords" content="{{.MetaKeywords}}">
  {{- end}}
  {{- if .CanonicalURL}}
  <link rel="canonical" href="{{.CanonicalURL}}">
  {{- end}}
  {{- if .OGTitle}}
  <meta property="og:title" content="{{.OGTitle}}">
  {{- end}}
  {{- if .OGDescription}}
  <meta property="og:description" content="{{.OGDescription}}">
  {{- end}}
  {{- if .OGImage}}
  <meta property="og:image" content="{{.OGImage}}">
  {{- end}}
  {{- if .OGURL}}
  <meta property="og:url" content="{{.OGURL}}">
  {{- end}}
  {{- if .PageType}}
  <meta name="page-type" content="{{.PageType}}">
  {{- end}}
  {{- if .Favicon}}
  <link rel="icon" href="{{.Favicon}}">
  {{- end}}
  {{- range .CSSFiles}}
  <link rel="stylesheet" href="{{.}}">
  {{- end}}
  {{- if .GoogleTagManagerID}}
  <script>(function(w,d,s,l,i){w[l]=w[l]||[];w[l].push({'gtm.start':
  new Date().getTime(),event:'gtm.js'});var f=d.getElementsByTagName(s)[0],
  j=d.createElement(s),dl=l!='dataLayer'?'&l='+l:'';j.async=true;j.src=
  'https://www.googletagmanager.com/gtm.js?id='+i+dl;f.parentNode.insertBefore(j,f);
  })(window,document,'script','dataLayer','{{.GoogleTagManagerID}}');</script>
  {{- end}}
</head>
<body{{if .BodyClass}} class="{{.BodyClass}}"{{end}}>
  {{- if .GoogleTagManagerID}}
  <noscript><iframe src="https://www.googletagmanager.com/ns.html?id={{.GoogleTagManagerID}}"
  height="0" width="0" style="display:none;visibility:hidden"></iframe></noscript>
  {{- end}}
  {{.HeaderHTML}}
  {{.BodyHTML}}
  {{.FooterHTML}}
  {{- range .JSFiles}}
  <script src="{{.}}" defer></script>
  {{- end}}
  {{.WidgetCode}}
</body>
</html>`))

// Compose builds a full HTML document from raw header, page, and footer JSON bodies.
// extraCSS are optional local stylesheet hrefs appended after CDN CSS (e.g. home overrides).
func Compose(headerJSON, pageJSON, footerJSON []byte, extraCSS ...string) ([]byte, error) {
	return ComposeWithAssets(headerJSON, pageJSON, footerJSON, extraCSS, nil)
}

// ComposeWithAssets also appends local stylesheet and script URLs after CDN assets.
func ComposeWithAssets(headerJSON, pageJSON, footerJSON []byte, extraCSS, extraJS []string) ([]byte, error) {
	var header HeaderFragment
	if err := json.Unmarshal(headerJSON, &header); err != nil {
		return nil, fmt.Errorf("parse header fragment: %w", err)
	}

	var page PageFragment
	if err := json.Unmarshal(pageJSON, &page); err != nil {
		return nil, fmt.Errorf("parse page fragment: %w", err)
	}

	var footer FooterFragment
	if err := json.Unmarshal(footerJSON, &footer); err != nil {
		return nil, fmt.Errorf("parse footer fragment: %w", err)
	}

	lang := header.Language
	if lang == "" {
		lang = "en"
	}

	title := page.Head.Title
	if title == "" {
		title = header.SiteName
	}

	doc := Document{
		Language:           lang,
		Title:              title,
		MetaDescription:    deref(page.Head.MetaInfo.MetaDescription),
		MetaKeywords:       deref(page.Head.MetaInfo.MetaKeywords),
		CanonicalURL:       page.Head.CanonicalURL,
		OGTitle:            page.Head.MetaInfo.OGTitle,
		OGDescription:      page.Head.MetaInfo.OGDescription,
		OGImage:            deref(page.Head.MetaInfo.OGImage),
		OGURL:              page.Head.MetaInfo.OGURL,
		PageType:           page.Head.MetaInfo.PageType,
		Favicon:            deref(header.Favicon),
		GoogleTagManagerID: header.GoogleTagManagerID,
		WidgetCode:         template.HTML(header.WidgetCode),
		BodyClass:          page.Body.Class,
		HeaderHTML:         template.HTML(header.Header),
		BodyHTML:           template.HTML(page.Body.Content),
		FooterHTML:         template.HTML(footer.Footer),
	}

	for _, href := range []string{header.CSSFile, header.TemplateCSSFile, deref(page.Head.CSSFile)} {
		if href != "" {
			doc.CSSFiles = append(doc.CSSFiles, href)
		}
	}
	for _, href := range extraCSS {
		if href != "" {
			doc.CSSFiles = append(doc.CSSFiles, href)
		}
	}
	for _, src := range []string{header.JSFile, deref(page.Head.JSFile)} {
		if src != "" {
			doc.JSFiles = append(doc.JSFiles, src)
		}
	}
	for _, src := range extraJS {
		if src != "" {
			doc.JSFiles = append(doc.JSFiles, src)
		}
	}

	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, doc); err != nil {
		return nil, fmt.Errorf("execute page template: %w", err)
	}
	return buf.Bytes(), nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
