package controllers

import (
	"bytes"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"path/filepath"

	"github.com/beego/beego/v2/server/web"

	"sparrowPresto/internal/home"
)

// ErrorController serves branded HTML for Beego's HTTP error handlers.
type ErrorController struct {
	web.Controller
}

// Error404 renders a browser-friendly not-found page.
func (c *ErrorController) Error404() {
	writeNotFound(&c.Controller)
}

func writeNotFound(c *web.Controller) {
	page, err := renderNotFoundPage()
	contentType := "text/html; charset=utf-8"
	if err != nil {
		log.Printf("render not-found page: %v", err)
		page = []byte(http.StatusText(http.StatusNotFound))
		contentType = "text/plain; charset=utf-8"
	}
	c.Ctx.Output.Header("Content-Type", contentType)
	c.Ctx.Output.SetStatus(http.StatusNotFound)
	c.Ctx.Output.Body(page)
}

func renderNotFoundPage() ([]byte, error) {
	root, err := home.RepoRoot()
	if err != nil {
		return nil, fmt.Errorf("find repository root: %w", err)
	}
	path := filepath.Join(root, "templates", "errors", "404.html")
	page, err := template.ParseFiles(path)
	if err != nil {
		return nil, fmt.Errorf("parse not-found template %q: %w", path, err)
	}
	var output bytes.Buffer
	if err := page.Execute(&output, nil); err != nil {
		return nil, fmt.Errorf("render not-found template: %w", err)
	}
	return output.Bytes(), nil
}
