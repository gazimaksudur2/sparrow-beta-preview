package controllers

import (
	"net/http"

	"github.com/beego/beego/v2/server/web"
)

const notFoundPage = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="theme-color" content="#f6f8fb">
  <title>Page not found</title>
  <style>
    :root {
      color-scheme: light;
      font-family: Inter, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
      color: #172033;
      background: #f6f8fb;
    }
    * { box-sizing: border-box; }
    body {
      display: grid;
      min-height: 100vh;
      margin: 0;
      padding: 24px;
      place-items: center;
      background:
        radial-gradient(ellipse at 50% 25%, rgba(31, 166, 166, .11), transparent 42%),
        #f6f8fb;
    }
    main {
      width: min(100%, 560px);
      padding: clamp(32px, 8vw, 64px);
      text-align: center;
      background: #fff;
      border: 1px solid #e7ebf1;
      border-radius: 24px;
      box-shadow: 0 24px 70px rgba(23, 32, 51, .08);
    }
    .code {
      margin: 0;
      color: #1fa6a6;
      font-size: clamp(76px, 20vw, 120px);
      font-weight: 800;
      letter-spacing: -.08em;
      line-height: 1;
    }
    h1 { margin: 22px 0 10px; font-size: clamp(24px, 5vw, 32px); }
    p { margin: 0 auto; max-width: 360px; color: #667085; line-height: 1.65; }
    a {
      display: inline-flex;
      min-height: 48px;
      align-items: center;
      justify-content: center;
      margin-top: 30px;
      padding: 0 24px;
      border-radius: 999px;
      background: #1fa6a6;
      color: #fff;
      font-weight: 700;
      text-decoration: none;
      transition: background-color .2s ease, transform .2s ease;
    }
    a:hover { background: #188f8f; transform: translateY(-1px); }
    a:focus-visible { outline: 3px solid #172033; outline-offset: 3px; }
  </style>
</head>
<body>
  <main>
    <p class="code" aria-hidden="true">404</p>
    <h1>We can’t find that page</h1>
    <p>The page may have moved, or the address might be incorrect. Let’s get you back to exploring.</p>
    <a href="/">Go to homepage</a>
  </main>
</body>
</html>`

// ErrorController serves branded HTML for Beego's HTTP error handlers.
type ErrorController struct {
	web.Controller
}

// Error404 renders a browser-friendly not-found page.
func (c *ErrorController) Error404() {
	c.Ctx.Output.Header("Content-Type", "text/html; charset=utf-8")
	c.Ctx.Output.SetStatus(http.StatusNotFound)
	c.Ctx.Output.Body([]byte(notFoundPage))
}

func writeNotFound(c *web.Controller) {
	c.Ctx.Output.Header("Content-Type", "text/html; charset=utf-8")
	c.Ctx.Output.SetStatus(http.StatusNotFound)
	c.Ctx.Output.Body([]byte(notFoundPage))
}
