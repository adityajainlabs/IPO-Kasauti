"""Check 2: kya ek IPO ka category-wise live subscription aata hai?

Chalao:  python spikes/phase0/check_subscription.py            (pehla open IPO)
         python spikes/phase0/check_subscription.py MATANGI
"""
import sys

from nse import NseClient, save_sample

# NSE ke srNo -> hamari category. Sub-rows (1(a), 2.1(b) ...) abhi chhod rahe hain.
MAIN_ROWS = {
    "1": "QIB",
    "2": "NII",
    "2.1": "bNII (>10L)",
    "2.2": "sNII (2-10L)",
    "3": "Retail",
}


def num(x) -> float:
    try:
        return float(x)
    except (TypeError, ValueError):
        return 0.0


def main() -> None:
    nse = NseClient()
    if len(sys.argv) > 1:
        symbol = sys.argv[1].upper()
    else:
        current = nse.current_issues()
        if not current:
            print("Abhi koi IPO open nahi hai. Symbol argument do.")
            return
        symbol = current[0]["symbol"]

    data = nse.active_category(symbol)
    rows = [r for r in data.get("dataList", []) if r.get("srNo") != "Sr.No."]
    print(f"{symbol}: {len(rows)} rows, updateTime={data.get('updateTime')}\n")
    print(f"  {'Category':<16}{'Offered':>14}{'Bid':>16}{'Times':>10}")
    for r in rows:
        sr = (r.get("srNo") or "").strip()
        label = MAIN_ROWS.get(sr)
        if not label and "total" in (r.get("category") or "").lower():
            label = "TOTAL"
        if not label:
            continue
        print(f"  {label:<16}{num(r.get('noOfShareOffered')):>14,.0f}"
              f"{num(r.get('noOfSharesBid')):>16,.0f}{num(r.get('noOfTotalMeant')):>9.2f}x")

    save_sample(f"nse_active_category_{symbol}", data)
    print(f"\nSample saved: spikes/phase0/samples/nse_active_category_{symbol}.json")


if __name__ == "__main__":
    main()
