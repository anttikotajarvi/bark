#!/usr/bin/env python3
# Example hook: looks up a product. Takes --id and --min-stock flags; prints JSON on stdout.
import argparse
import json
import sys

CATALOG = {
    "P1": {"description": "Blue widget", "stock_qty": 12},
    "P2": {"description": "Red widget, \"large\"", "stock_qty": 0},
}

parser = argparse.ArgumentParser()
parser.add_argument("--id", required=True)
parser.add_argument("--min-stock", type=int, default=0)
args = parser.parse_args()

product = CATALOG.get(args.id)
if product is None:
    print(f"no product {args.id!r}", file=sys.stderr)
    sys.exit(1)
json.dump(dict(product, stock_qty=max(product["stock_qty"], args.min_stock)), sys.stdout)
