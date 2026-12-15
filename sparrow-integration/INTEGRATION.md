# Integrating the category database into sparrowPresto

Goal: scrape category data from the real TravelAPI once → store it in PostgreSQL → serve
`GET /v1/category/details/:slug` from your own Beego app with the same response shape → point the
SSR/`get-activities` code at it. `/location` keeps going to the real TravelAPI.

```
real TravelAPI ──(scrape once, Python)──► scraped/*.json ──(loader)──► PostgreSQL (schema `app`)
                                                                            │  app.category_details()
 Beego: GET /v1/category/details/:slug ◄── internal/categorydb ◄────────────┘
        ▲
 your internal/travel client  (category calls → local; /location → real TravelAPI)
```

## 0. Copy files into the project

| From this folder | To your repo |
|---|---|
| `db/` (schema.sql, roles.sql, load_category.py) | `db/` |
| `scripts/` | `scripts/` |
| `docker-compose.yml` | repo root |
| `internal/categorydb/` | `internal/categorydb/` |
| `controllers/category.go` | `controllers/category.go` |

In `controllers/category.go` and the test, replace the import `sparrowPresto/internal/categorydb` with the module path in **your** `go.mod`.

## 1. Start PostgreSQL (local)

```bash
docker compose up -d            # creates db `sparrow`, applies db/schema.sql and db/roles.sql on first start
docker compose exec postgres psql -U sparrow -d sparrow -c '\dt app.*'     # 11 tables expected
```
No Docker? Install PostgreSQL 13+ and run:
```bash
createdb sparrow && psql sparrow -f db/schema.sql && psql sparrow -f db/roles.sql
```
Two logins: `sparrow` (owner, used only for loading) and `sparrow_api` (read-only, used by the Go app).

## 2. Choose locations and scrape

Edit `scripts/locations.txt` (10–20 keywords, one per line), then use the **same values** as your `conf/app.conf`:
```bash
export TRAVEL_API_URL=https://<travel-api-host>/v1
export TRAVEL_API_ORIGIN=<value of travelapiorigin>
export X_API_KEY=<value of xapikey>
python3 scripts/scrape_categories.py scripts/locations.txt --out scraped
```
For each keyword it calls `/location` (slug + id), builds `south-africa:northern-cape:kimberley:1819`, calls `/category/details/<that>?items=true` and saves `scraped/<LocationID>.json`. Keep `scraped/` out of git (add to `.gitignore`) or commit it as your seed data – your choice.

## 3. Load into the database

```bash
pip install psycopg2-binary
python3 db/load_category.py --dsn "postgresql://sparrow:sparrow@localhost:5432/sparrow" scraped/*.json
```
Re-running is safe (upserts). Watch for `WARNING … unmapped keys` – it means the source sent a field the schema doesn't store yet.
Check:
```bash
psql "postgresql://sparrow:sparrow@localhost:5432/sparrow" -c \
 "select location_id, name from app.location l join app.category_stats using(location_id)" -c \
 "select app.category_details(1819) -> 'Result' ->> 'Count'"
```

## 4. Add the Go side

```bash
go get github.com/lib/pq@v1.10.9
```
`conf/app.conf`:
```ini
pgdsn          = postgres://sparrow_api:sparrow_api@localhost:5432/sparrow?sslmode=disable
categoryapiurl = http://localhost:8080/v1
```
(env overrides in the same style as your others: `PG_DSN`, `CATEGORY_API_URL`.)

`main.go` – before `web.Run()`:
```go
if dsn := web.AppConfig.DefaultString("pgdsn", ""); dsn != "" {
    st, err := categorydb.Open(dsn)
    if err != nil { log.Fatalf("categorydb: %v", err) }
    defer st.Close()
    controllers.CategoryStore = st
}
```
`routers/router.go`:
```go
web.Router("/v1/category/details/:slug", &controllers.CategoryController{}, "get:Details")
```
Behaviour of the endpoint (mirrors your README's TravelAPI contract): requires `X-Api-Key` (401), `items=true|false` (omitted = no items, `12` → 400), bad slug → 400, unscraped location → 404, optional `?cursor=<Result.NextCursor>` for the next page. The body is the database JSON returned byte-for-byte.

## 5. Point the client at it (category only)

Find where `internal/travel` builds the `/category/details/...` URL (`grep -rn "category/details" .`) and use
`categoryapiurl` as its base **when set**, falling back to `travelapiurl`. Leave the `/location` call on `travelapiurl` – the local service does not implement it. Everything that already calls category details (home tile hydration, `/api/v1/get-activities/:location`) then reads from your DB with no other change.

Optional: if the local endpoint returns 404 for a location you didn't scrape, fall back to the upstream call.

## 6. Smoke test

```bash
go run .
curl -s -H 'X-Api-Key: changeme' 'http://localhost:8080/v1/category/details/south-africa:northern-cape:kimberley:1819?items=true' | head -c 400
curl -s -H 'X-Api-Key: changeme' 'http://localhost:8080/v1/category/details/south-africa:northern-cape:kimberley:1819'          # no items
curl -s -o /dev/null -w '%{http_code}\n' -H 'X-Api-Key: wrong'   'http://localhost:8080/v1/category/details/x:1819?items=true'  # 401
curl -s -o /dev/null -w '%{http_code}\n' -H 'X-Api-Key: changeme' 'http://localhost:8080/v1/category/details/x:999999?items=true' # 404
curl -s -o /dev/null -w '%{http_code}\n' -H 'X-Api-Key: changeme' 'http://localhost:8080/v1/category/details/x:1819?items=12'      # 400
curl -s -H 'X-Api-Key: changeme' http://localhost:8080/api/v1/get-activities/ontario     # end-to-end via your own client
```
If `/v1/...` returns CDN/SSR content instead of JSON, your catch-all route is winning: register the `/v1` route before it or check how the wildcard is declared.

## 7. Day-2 operations
* **Add a location:** add a line to `locations.txt` → scrape → load. **Refresh:** re-scrape + re-load (offset 0 replaces that category's item list).
* **Backup / move:** `pg_dump -Fc sparrow > sparrow.dump`; restore with `pg_restore -d sparrow sparrow.dump`.
* **Reset:** `docker compose down -v && docker compose up -d`, then load again.

## What was and wasn't tested
* Tested here (PostgreSQL 16): schema, loader, `app.category_details` against both of your sample JSON files, the Go `categorydb` package + its tests (including a read-only role), the scraper against a mock of the API.
* **Not compiled/run here:** the Beego controller, router/`main.go` snippets, the `internal/travel` change (I haven't seen that code) and `docker-compose.yml` – I had no Beego/Docker available. Expect to adjust imports/config helper names.
