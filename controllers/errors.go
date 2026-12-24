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

func (c *ErrorController) Error500() {
	writeServerError(&c.Controller, http.StatusInternalServerError)
}

func (c *ErrorController) Error501() {
	writeServerError(&c.Controller, http.StatusNotImplemented)
}

func (c *ErrorController) Error502() {
	writeServerError(&c.Controller, http.StatusBadGateway)
}

func (c *ErrorController) Error503() {
	writeServerError(&c.Controller, http.StatusServiceUnavailable)
}

func (c *ErrorController) Error504() {
	writeServerError(&c.Controller, http.StatusGatewayTimeout)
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

func writeServerError(c *web.Controller, status int) {
	if status < 500 || status > 599 {
		log.Printf("invalid server error status %d; using %d", status, http.StatusInternalServerError)
		status = http.StatusInternalServerError
	}
	page, err := renderServerErrorPage(status)
	contentType := "text/html; charset=utf-8"
	if err != nil {
		log.Printf("render server-error page for status %d: %v", status, err)
		page = []byte(http.StatusText(http.StatusInternalServerError))
		contentType = "text/plain; charset=utf-8"
	}
	c.Ctx.Output.Header("Content-Type", contentType)
	c.Ctx.Output.SetStatus(status)
	c.Ctx.Output.Body(page)
}

func renderNotFoundPage() ([]byte, error) {
	return renderErrorPage("404.html", nil)
}

func renderServerErrorPage(status int) ([]byte, error) {
	return renderErrorPage("5xx.html", struct {
		StatusCode int
	}{StatusCode: status})
}

func renderErrorPage(fileName string, data any) ([]byte, error) {
	root, err := home.RepoRoot()
	if err != nil {
		return nil, fmt.Errorf("find repository root: %w", err)
	}
	path := filepath.Join(root, "templates", "errors", fileName)
	page, err := template.ParseFiles(path)
	if err != nil {
		return nil, fmt.Errorf("parse error template %q: %w", path, err)
	}
	var output bytes.Buffer
	if err := page.Execute(&output, data); err != nil {
		return nil, fmt.Errorf("render error template %q: %w", path, err)
	}
	return output.Bytes(), nil
}
