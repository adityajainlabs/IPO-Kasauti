"""Check 3: kya registrar (Bigshare) par PAN se allotment status milta hai?

Chalao:
  python spikes/phase0/check_bigshare_allotment.py                 # companies ki list
  python spikes/phase0/check_bigshare_allotment.py 610             # dummy PAN se (NOTFOUND aana chahiye)
  python spikes/phase0/check_bigshare_allotment.py 610 --ask-pan   # asli PAN poochega (kahin save nahi hota)

PAN ko kabhi command line par ya file me mat likho: --ask-pan use karo.
"""
import getpass
import json
import re
import sys

import requests

PAGE = "https://ipo.bigshareonline.com/ipo_status.html"
API = "https://ipo.bigshareonline.com/Data.aspx/FetchIpodetails"
UA = ("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 "
      "(KHTML, like Gecko) Chrome/131.0 Safari/537.36")
DUMMY_PAN = "ABCDE1234F"


def companies(session: requests.Session) -> list[tuple[str, str]]:
    html = session.get(PAGE, timeout=25).text
    m = re.search(r'<select[^>]*id="ddlCompany".*?</select>', html, re.S)
    if not m:
        raise RuntimeError("ddlCompany dropdown nahi mila: page badal gaya hai")
    opts = re.findall(r'<option[^>]*value="([^"]*)"[^>]*>(.*?)</option>', m.group(0), re.S)
    return [(v, n.strip()) for v, n in opts if v not in ("", "0")]


def check(session: requests.Session, company_id: str, pan: str) -> dict:
    payload = {
        "Applicationno": "", "Company": company_id, "SelectionType": "PN",
        "PanNo": pan, "txtcsdl": "", "txtDPID": "", "txtClId": "",
        "ddlType": "", "lang": "en",
    }
    r = session.post(API, data=json.dumps(payload), timeout=25,
                     headers={"Content-Type": "application/json; charset=utf-8", "Referer": PAGE})
    r.raise_for_status()
    return r.json()["d"]


def main() -> None:
    s = requests.Session()
    s.headers["User-Agent"] = UA
    comps = companies(s)

    args = [a for a in sys.argv[1:] if not a.startswith("--")]
    if not args:
        print(f"Bigshare par {len(comps)} IPO:")
        for cid, name in comps:
            print(f"  {cid:>6}  {name}")
        return

    company_id = args[0]
    pan = DUMMY_PAN
    if "--ask-pan" in sys.argv:
        pan = getpass.getpass("PAN (dikhega nahi, save nahi hoga): ").strip().upper()
        if not re.fullmatch(r"[A-Z]{5}[0-9]{4}[A-Z]", pan):
            print("PAN ka format galat hai.")
            return

    d = check(s, company_id, pan)
    print(f"Status: {d.get('Status')}  Message: {d.get('Message')}  MatchCount: {d.get('MatchCount')}")
    if d.get("Status") == "OK" or d.get("Records"):
        records = d.get("Records") or [d]
        for rec in records:
            print(f"  Name: {rec.get('Name')}  Applied: {rec.get('APPLIED')}  Alloted: {rec.get('ALLOTED')}")
    # Status ke maane (page ke apne code se): OK, NOTFOUND, RATELIMIT (30s ruko), WARMING (10s ruko)


if __name__ == "__main__":
    main()
