#!/usr/bin/env python3
"""Round-trip check: for each scraped payload, app.category_details(<id>) must reproduce it.

    python db/check_roundtrip.py --dsn postgresql://sparrow:sparrow@127.0.0.1:5432/sparrow scraped/*.json

Load the files first (db/load_category.py). Only two cosmetic differences are tolerated:
trailing zeros in timestamp fractions ('.002100' == '.0021') and int/float spelling (24 == 24.0).
Anything else is printed as: path | source value | database value. Exit code 1 if any file differs.
"""
import argparse, json, re, sys
from decimal import Decimal

import psycopg2

TS = re.compile(r"^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(\.\d+)?(Z|[+-]\d\d:\d\d)$")


def norm(v):
    if isinstance(v, bool) or v is None:
        return v
    if isinstance(v, (int, float)):
        return Decimal(str(v)).normalize()
    if isinstance(v, str):
        m = TS.match(v)
        return (m.group(1) + (m.group(2) or "").rstrip("0").rstrip(".") + m.group(3)) if m else v
    return v


def diff(a, b, path=""):
    if isinstance(a, dict) and isinstance(b, dict):
        for k in sorted(set(a) | set(b)):
            if k not in a:
                yield f"{path}/{k} | <absent in source> | {json.dumps(b[k])[:80]}"
            elif k not in b:
                yield f"{path}/{k} | {json.dumps(a[k])[:80]} | <absent in database output>"
            else:
                yield from diff(a[k], b[k], f"{path}/{k}")
    elif isinstance(a, list) and isinstance(b, list):
        if len(a) != len(b):
            yield f"{path} | list length {len(a)} | list length {len(b)}"
        for i, (x, y) in enumerate(zip(a, b)):
            yield from diff(x, y, f"{path}[{i}]")
    elif norm(a) != norm(b):
        yield f"{path} | {json.dumps(a)[:80]} | {json.dumps(b)[:80]}"


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--dsn", required=True)
    ap.add_argument("files", nargs="+")
    a = ap.parse_args()
    conn = psycopg2.connect(a.dsn)
    bad = 0
    with conn.cursor() as cur:
        for fn in a.files:
            src = json.load(open(fn))
            items = src.get("Result", {}).get("Items", [])
            cur.execute("SELECT app.category_details(%s, %s, %s, 0)",
                        (int(src["GeoInfo"]["LocationID"]), bool(items), max(24, len(items))))
            got = cur.fetchone()[0]
            if got is None:
                print(f"FAIL {fn}: category {src['GeoInfo']['LocationID']} is not in the database"); bad += 1; continue
            d = list(diff(src, got))
            print(f"{'OK  ' if not d else 'DIFF'} {fn}: {len(items)} items, {len(d)} differing paths")
            for line in d[:15]:
                print("      " + line)
            bad += bool(d)
    sys.exit(1 if bad else 0)


if __name__ == "__main__":
    main()