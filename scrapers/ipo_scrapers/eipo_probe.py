"""eIPO ko UAT (ya production) par jaanchne ka chhota tool. Database ko haath nahi lagata.

Chalao (scrapers/ folder se, scrapers/.env me EIPO_* bhar kar):
    python -m ipo_scrapers.eipo_probe                    # login + ipomaster ka saar
    python -m ipo_scrapers.eipo_probe --symbol TESTIPO   # us issue ka subscription (demand, catwise)
    python -m ipo_scrapers.eipo_probe --save             # raw jawab eipo_samples/ me (git-ignored)

Sirf padhne wali calls. Login fail ho to dobara mat chalao jab tak wajah samajh na aaye:
5 galat password par NSE account lock kar deta hai.
"""
from __future__ import annotations

import argparse
import json
import logging
import sys
from collections import Counter
from pathlib import Path

from .eipo_client import EipoAuthError, EipoClient, EipoError, config_from_env
from .parse import today_ist
from .parse_eipo import parse_catwise, parse_demand, parse_ipo_master
from .sync_ipos import load_env, redact

SAMPLES = Path(__file__).resolve().parents[1] / "eipo_samples"


def _save(name: str, data) -> None:
    SAMPLES.mkdir(exist_ok=True)
    (SAMPLES / f"{name}.json").write_text(json.dumps(data, indent=2, ensure_ascii=False), encoding="utf-8")
    print(f"  saved eipo_samples/{name}.json")


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--symbol", help="is issue ka demand aur catwise bhi laao")
    ap.add_argument("--save", action="store_true", help="raw jawab eipo_samples/ me likho")
    args = ap.parse_args(argv)
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")

    load_env(Path(__file__).resolve().parents[1] / ".env")
    try:
        cfg = config_from_env()
    except ValueError as e:
        print(f"configuration galat: {e}", file=sys.stderr)
        return 2
    if cfg is None:
        print("EIPO_* set nahi hain (scrapers/.env.example dekho)", file=sys.stderr)
        return 2
    print(f"eIPO: {cfg.base_url}")

    today = today_ist()
    try:
        with EipoClient(cfg) as c:
            master = c.ipo_master()
            if args.save:
                _save("ipomaster", master)
            kinds = Counter(f"{r.get('issueType')}/{r.get('subType') or '-'}" for r in master)
            print(f"ipomaster: {len(master)} issues  {dict(kinds)}")
            for raw in master:
                row = parse_ipo_master(raw, today)
                if row:
                    print(f"  {row['status']:<9}{row['symbol']:<14}{row['board']:<10}"
                          f"{row['open_date']} -> {row.get('close_date')}  "
                          f"{row.get('price_min')}-{row.get('price_max')}  lot={row.get('lot_size')}  "
                          f"issueSize(raw)={raw.get('issueSize')}  isin={row.get('isin')}")
            if args.symbol:
                demand, catwise = c.demand(args.symbol), c.catwise(args.symbol)
                if args.save:
                    _save(f"demand_{args.symbol}", demand)
                    _save(f"catwise_{args.symbol}", catwise)
                print(f"catwise {args.symbol}:")
                for r in parse_catwise(catwise):
                    print(f"  {r['category']:<8}{r['sub_category'] or '-':<6}"
                          f"qty={r['quantity']:<14,}bids={r['bid_count']:,}")
                print(f"demand {args.symbol}: {len(parse_demand(demand))} price points")
    except EipoAuthError as e:
        print(f"login/auth fail: {redact(str(e), cfg.secrets)}  (dobara chalane se pehle jaancho)",
              file=sys.stderr)
        return 2
    except EipoError as e:
        print(f"eIPO error: {redact(str(e), cfg.secrets)}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
