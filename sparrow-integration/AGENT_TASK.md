# Task brief: integrate the category database into sparrowPresto

> For the coding agent working in the local repo. Read this whole file first, then do **Phase 0 (discovery) before editing anything**. Make decisions from what the repo actually contains; where this brief and the repo disagree, the repo's conventions win unless a rule under "Hard constraints" says otherwise.

## 0. Prerequisites and working agreement (read first)

**0.1 Bundle check.** This brief depends on a bundle folder named `sparrow-integration/` (db/, scripts/, internal/categorydb/, controllers/, samples/, docker-compose.yml, INTEGRATION.md). Look for it in the repo root, the parent directory, or wherever the user placed it (search for `schema.sql` containing `CREATE SCHEMA IF NOT EXISTS app`). **If it is missing, stop and ask the user for it. Do not recreate those files from memory or from this brief.**

**0.2 Clarification protocol.** You are expected to resolve ambiguity yourself from the codebase first. Ask the user only about things the repo cannot answer. When you must ask:
* Finish Phase 0 first, then send **one consolidated message** (not a drip of questions) with numbered questions, each with your **proposed default** so the user can reply "defaults are fine".
* Do not edit files until the blocking questions are answered. Non-blocking questions: proceed on your default, state it in the final report.
* Questions you will likely need to ask (skip any you can answer from the repo):
  1. *(blocking)* Do you have the real TravelAPI base URL, Origin and API key available as env vars for scraping, or should I load the sample files from `samples/` and leave scraping for you? — default: use samples, skip scraping.
  2. *(blocking if D7 finds an existing DB)* Reuse the existing Postgres instance/database, or create a new `sparrow` database via docker compose? — default: new compose service.
  3. If a requested location is not in the DB, return 404 or fall back to the upstream TravelAPI call? — default: 404 (matches this brief); fallback only if the user says so.
  4. Keep the new endpoint inside the existing Beego app on the same port (client calls itself over HTTP), or call `categorydb` directly from the client and skip the HTTP hop? — default: same app, HTTP, via `categoryapiurl`.
  5. Is a different DB driver already in use (e.g. pgx)? — default: follow the repo; otherwise `lib/pq`.
* Never ask the user for something that is derivable (module path, config style, file locations, route table, test commands).

## 1. Goal

sparrowPresto (Beego v2 SSR + JSON API) currently gets category/listing data from an upstream **TravelAPI** (`travelapiurl`, e.g. `.../v1`). We are replacing **only the category-details call** with a local PostgreSQL-backed endpoint that returns the **same JSON shape**. The upstream `/location` (slug resolver) call must keep going to the real TravelAPI.

Data flow:

```
real TravelAPI --(scripts/scrape_categories.py, run manually)--> scraped/*.json
  --(db/load_category.py)--> PostgreSQL schema `app`
  --(SQL function app.category_details)--> internal/categorydb --> controllers/category.go
  GET /v1/category/details/:slug  <-- internal/travel client (category calls only)
```

## 2. Provided artifacts (already written and, where noted, tested)

Folder `sparrow-integration/` (see 0.1; copy/merge into the repo, do not overwrite existing files blindly):

| Path | Status | Notes |
|---|---|---|
| `db/schema.sql` | tested on PG16 | schema `app`: tables + functions `breadcrumbs`, `category_items`, `category_details` |
| `db/roles.sql` | tested | read-only role `sparrow_api` |
| `db/load_category.py` | tested | scraped JSON -> tables, idempotent; warns on unmapped keys |
| `scripts/scrape_categories.py`, `scripts/locations.txt` | tested vs. a mock | needs `TRAVEL_API_URL`, `TRAVEL_API_ORIGIN`, `X_API_KEY` env vars |
| `internal/categorydb/categorydb.go` + `_test.go` | tested vs. PG16 | `database/sql` + `lib/pq`; slug parsing + `Details()` |
| `controllers/category.go` | **NOT compiled** | Beego controller; adapt to repo conventions |
| `docker-compose.yml` | **NOT run** | Postgres 16, applies schema + roles on first start |
| `INTEGRATION.md` | reference | human step-by-step; same content as this brief in prose |
| `samples/*.json` | reference data | the three original API responses; used as fallback seed data and for the diff check |

## 3. Hard constraints (do not violate)

1. **Do not change `db/schema.sql` semantics** (table/column names, function signatures). If you believe a change is needed, stop and report why instead of editing.
2. **Do not alter SSR/home rendering, CDN fetching, LRU cache or tile hydration behaviour.** Only the base URL used for category-details calls may change.
3. **`/location` calls keep using `travelapiurl`.** Only `/category/details/...` switches to the local base (`categoryapiurl`) when it is set; when unset, behaviour must be identical to today.
4. **Never log or commit secrets** (`xapikey`, DB passwords, real hostnames). Config values come from `conf/app.conf` with env overrides, following the repo's existing pattern (`CDN_BASE_URL`, `X_API_KEY`, ...). Add new keys `pgdsn` (env `PG_DSN`) and `categoryapiurl` (env `CATEGORY_API_URL`) the same way.
5. The Go app connects with the **read-only** role `sparrow_api`; only the loader uses the owner role.
6. The database JSON must be returned **byte-for-byte** (no unmarshal/re-marshal in the Go layer).
7. Don't add dependencies beyond `github.com/lib/pq` (a different `database/sql` Postgres driver is acceptable only if the repo already uses one).
8. Don't commit `scraped/` data or real credentials; add `scraped/` to `.gitignore`.

## 4. Phase 0 – Discovery (read-only; write findings to your plan before editing)

Answer each question from the code, then choose accordingly:

| # | Question | How to find it | Decision it drives |
|---|---|---|---|
| D1 | Go module path and Go version | `go.mod` | fix the import `sparrowPresto/internal/categorydb` in controller + test; check `go.mod`'s `go` line allows the code (no features newer than it) |
| D2 | How is config read (`web.AppConfig`, a helper in `internal/...`, env overrides)? | `conf/app.conf`, `main.go`, grep `X_API_KEY` | replicate for `pgdsn`/`categoryapiurl`; replace `web.AppConfig.DefaultString` in the controller if a helper exists |
| D3 | Where is the `/category/details/` URL built and which struct holds the base URL? | `grep -rn "category/details" .` (likely `internal/travel`) | implement "use `categoryapiurl` if set, else `travelapiurl`" **only** there |
| D4 | Is `/location` called by the same client/base field? | same package | make sure it still uses `travelapiurl` (split the base field if they share one) |
| D5 | How are routes registered and is there a catch-all/wildcard (the "other paths -> CDN slug" rule)? | `routers/`, `main.go` | register `GET /v1/category/details/:slug`; ensure it is **not** swallowed by the wildcard (specific routes must win — verify by test in Phase 3) |
| D6 | Existing controller conventions (error JSON shape, logging via `logs`/`log`, base controller, auth helper for `X-Api-Key` used by `get-activities`) | `controllers/` | align `CategoryController` with them; **reuse the existing API-key check** instead of duplicating if one exists |
| D7 | Is there an existing Postgres/DB layer, migrations tool or docker setup? | grep `database/sql`, `pgx`, `docker-compose`, `Makefile` | reuse instead of adding parallel infrastructure; if a compose file exists, merge the `postgres` service rather than replacing the file |
| D8 | How are tests run and is there a Makefile/task runner? | `Makefile`, `*_test.go` | add a `make`/task target only if the repo already uses one |
| D9 | Does the home hydration or `get-activities` depend on response fields or `?items=` semantics beyond what's below? | `internal/travel`, `internal/home`, `internal/items` | confirm the local response satisfies the parsing structs (see §6); report mismatches |

## 5. Phase 1 – Implementation plan (adapt to D1–D9)

1. **DB package**: place `internal/categorydb/` (adjust package path per D1). Keep `ParseLocationID`, `Open`, `Details`, `ErrNotFound`, `ErrBadSlug` API unchanged.
2. **Config**: add `pgdsn`, `categoryapiurl` to `conf/app.conf` (placeholders, no secrets) + env overrides per D2.
3. **Startup** (`main.go`): if `pgdsn` is non-empty, `categorydb.Open`, fail fast on error, close on shutdown, assign `controllers.CategoryStore`. If empty, the app must start normally and the endpoint returns 503.
4. **Controller + route**: implement `GET /v1/category/details/:slug` per the contract in §6, aligned with D6; register per D5.
5. **Client switch** (D3/D4): category calls use `categoryapiurl` when set; `/location` unchanged. Keep existing headers (`Accept`, `Origin`, `X-Api-Key`) and logging prefix `[travelapi]`.
6. **Infra**: add/merge `docker-compose.yml` (D7), `db/` and `scripts/` directories, `.gitignore` entry for `scraped/`.
7. **Docs**: update the README config table (new keys), JSON API table (new endpoint) and smoke-test section.

## 6. Endpoint contract (must hold)

`GET /v1/category/details/:slug` where `:slug` looks like `south-africa:northern-cape:kimberley:1819`; the **last `:` segment is the numeric LocationID** (the rest is cosmetic).

| Condition | Response |
|---|---|
| missing/wrong `X-Api-Key` (constant-time compare to `xapikey`) | `401 {"error":"unauthorized"}` |
| store not configured | `503 {"error":"category database not configured"}` |
| last segment not a positive integer | `400 {"error":"invalid category slug"}` |
| `items` not in `true,false,1,0` (e.g. `12`) | `400 {"error":"items must be true or false"}` |
| `items` omitted or false/0 | `200`, `GeoInfo` + `Result:{Count}` (no `Items`) |
| `items=true` | `200`, `GeoInfo` + `Result:{Count, UpdatedAt, Items[], NextCursor?}` |
| `cursor` (optional int, = previous `Result.NextCursor`) invalid/negative | `400 {"error":"invalid cursor"}` |
| location not scraped / unknown | `404 {"error":"category not found"}` |
| DB error | `500 {"error":"internal error"}` (log detail, never return it) |

SQL entry point (already implemented): `SELECT app.category_details($1 bigint, $2 bool include_items, $3 int limit=24, $4 int after_position)` → `jsonb`, `NULL` = not found. Items are ordered by source `position`; pagination is keyset on `position` (no OFFSET).

Response shape reference = the original samples (`GeoInfo`, `Result.Items[].{ID,Feed,Published,GeoInfo,Property,Partner}`, `Sts`, `Success`, …). `Property.FeatureImage` is a file name; image URL resolution stays in the existing app code.

## 7. Phase 2 – Local environment

```bash
docker compose up -d                              # or local PG13+: createdb + psql -f db/schema.sql db/roles.sql
pip install psycopg2-binary
python3 scripts/scrape_categories.py scripts/locations.txt --out scraped    # needs the 3 env vars; do NOT hardcode them
python3 db/load_category.py --dsn "postgresql://sparrow:sparrow@localhost:5432/sparrow" scraped/*.json
```
If the agent has no access to the real TravelAPI credentials, **skip scraping** and load the sample files from the bundle (`samples/CategoryWithItems.json` — location 1819, 24 items; `samples/CategoryWithoutItems.json` is the same location with no items, so load it **only** to test the no-items case and re-load the with-items file afterwards) instead; tell the user scraping still needs to be run.
If the loader prints `WARNING ... unmapped keys`, do not modify the schema; list the keys in the final report.

## 8. Phase 3 – Verification (all must pass; report actual output)

1. `go build ./... && go vet ./...`
2. `CATEGORYDB_TEST_DSN="postgres://sparrow_api:sparrow_api@localhost:5432/sparrow?sslmode=disable" go test ./internal/categorydb -v` (requires location 1819 loaded with items) plus the repo's existing tests (no regressions).
3. Run the app, then:
   ```bash
   B=http://localhost:8080; K='X-Api-Key: <xapikey>'; P=$B/v1/category/details/south-africa:northern-cape:kimberley:1819
   curl -s -H "$K" "$P?items=true" | jq '.Result.Count, (.Result.Items|length), .GeoInfo.LocationID'
   curl -s -H "$K" "$P"            | jq 'has("Result"), (.Result|has("Items"))'      # true,false
   curl -s -o /dev/null -w '%{http_code}\n' -H 'X-Api-Key: wrong' "$P?items=true"       # 401
   curl -s -o /dev/null -w '%{http_code}\n' -H "$K" "$B/v1/category/details/x:99999999?items=true"  # 404
   curl -s -o /dev/null -w '%{http_code}\n' -H "$K" "$P?items=12"                        # 400
   curl -s -o /dev/null -w '%{http_code}\n' -H "$K" "$B/v1/category/details/bad?items=true"          # 400
   ```
4. **Route precedence (D5)**: the first call above must return JSON, not CDN/HTML. Also confirm `/`, `/privacy-policy`, `/api/v1/health` still behave exactly as before.
5. **End-to-end**: with `categoryapiurl` set to the local base, `GET /api/v1/get-activities/<scraped location>` and `/` (home tile hydration) work; with `categoryapiurl` unset they behave as before. Confirm `/location` still hits the upstream base (check `[travelapi]` logs).
6. Diff check (against `samples/CategoryWithItems.json`, after loading it): `jq -S` of the endpoint output vs. the original sample JSON should differ at most in float/timestamp formatting (e.g. `.002100` vs `.0021`).

## 9. Out of scope (do not do)

Scraping on a schedule, implementing the location-slug resolver, caching layers, TLS/HA for Postgres, schema redesign, typed tables for `Image`/`ReviewScores` (stored as `jsonb` on purpose), changing the SSR/CDN code.

## 10. Final report format

Return: (a) files added/changed with one line each; (b) answers to D1–D9 and the decisions you took; (c) verification results (pass/fail + key output); (d) anything not verified (e.g. scraping skipped), unmapped-key warnings, and deviations from this brief with reasons.
