# Upgrading an existing demo database to this schema

The schema gained columns (`extra`, `breadcrumbs`, `categories`, `city`, `country`, ...) and the
category functions were fixed (crash when a breadcrumb chain contains several `city` entries).
Because everything in the DB is derived from `scraped/*.json`, the simplest upgrade is a rebuild:

    docker compose down -v && docker compose up -d      # re-applies db/schema.sql + db/roles.sql
    python3 db/load_category.py --dsn "postgresql://sparrow:sparrow@localhost:5432/sparrow" scraped/*.json

`scraped/*.json` must be the payloads exactly as the upstream API returned them (the loader never needs them edited).
