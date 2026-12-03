# sparrowPresto (Beego v2 SSR + API)

Beego v2 application that dynamically resolves page routes to CDN JSON
fragments, concurrently fetches header/page/footer, caches the top 3 recent
responses (5-minute TTL), and composes full HTML pages. JSON API endpoints
expose health, cache, and route-resolution metadata.

## Layout

```
main.go                 # Beego entrypoint
conf/app.conf           # Beego config (includes cdnbaseurl)
controllers/            # SSR + JSON API controllers
routers/                # route registration
services/               # process bootstrap (CDN base URL, cache, client)
internal/               # reusable core (path resolve, cache, cdn, render)
static/                 # static assets served at /static/
images/                 # image assets served at /images/
```

## Dynamic SSR routing

CDN base URL comes from `cdnbaseurl` in `conf/app.conf` (override with
`CDN_BASE_URL`).

| Request path | Page slug | Fragments fetched |
|--------------|-----------|-------------------|
| `/` | `home` (only hardcoded page) | header, home, footer |
| `/privacy-policy` | `privacy-policy` (basename) | header, privacy-policy, footer |
| `/blog/untitled-post-wrurmp` | `untitled-post-wrurmp` (basename) | header, untitled-post-wrurmp, footer |
| `/anything-else` | basename of path | header, `{slug}`, footer |

If the page fragment CDN GET returns 404, the UI responds 404. Reserved
prefixes (`/api`, `/static`, `/healthz`) are not treated as pages.

## JSON API

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/health` | JSON health + CDN base URL |
| GET | `/api/v1/cache` | LRU cache size, TTL, keys (MRU→LRU) |
| GET | `/api/v1/routes` | Dynamic resolution rules |

Compatibility probe: `GET /healthz` → plain `ok`

## Run

From the repository root:

```bash
go run .
```

Optional environment variables:

- `PORT` — listen port (default `8080` from `conf/app.conf`)
- `CDN_BASE_URL` — overrides `cdnbaseurl` from config

Static assets: `/static/` and `/images/`.

Home `/` additionally loads `/static/css/home-overrides.css` (property-tile polish only).

## Smoke test

```bash
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/privacy-policy
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/site-terms
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/blog/untitled-post-wrurmp
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/no-such-page
curl -s http://localhost:8080/healthz
curl -s http://localhost:8080/api/v1/health
curl -s http://localhost:8080/api/v1/routes
curl -s http://localhost:8080/api/v1/cache
```

Expect `200` for known CDN pages and APIs, and `404` for missing CDN pages.

## Cache

In-memory LRU, max size **3**, TTL **5 minutes**, keyed by fragment slug
(`header`, `footer`, `home`, …). Header/footer stay hot across navigations while
page fragments rotate through the third slot.
