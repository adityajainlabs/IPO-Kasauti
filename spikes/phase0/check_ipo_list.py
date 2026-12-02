"""Check 1: kya NSE se IPO list (open, upcoming, past) aati hai?

Chalao:  python spikes/phase0/check_ipo_list.py
"""
from nse import NseClient, save_sample


def main() -> None:
    nse = NseClient()

    current = nse.current_issues()
    upcoming = nse.upcoming_issues()
    past = nse.past_issues()

    print(f"OPEN ({len(current)})")
    for i in current:
        times = float(i.get("noOfTime") or 0)
        print(f"  {i['symbol']:<12} {i['companyName']:<40} {i.get('segment') or i.get('series'):<7}"
              f" {i['issueStartDate']} -> {i['issueEndDate']}  {i['issuePrice']}  {times:.2f}x")

    print(f"\nUPCOMING ({len(upcoming)})")
    for i in upcoming:
        print(f"  {i['symbol']:<12} {i['companyName']:<40} {i['issueStartDate']} -> {i['issueEndDate']}  {i['issuePrice']}")

    print(f"\nPAST: {len(past)} rows. Sabse naye 5:")
    for i in past[:5]:
        print(f"  {i['symbol']:<12} {i['company']:<40} {i['securityType']:<7} "
              f"{i['ipoStartDate']} -> {i['ipoEndDate']}  listing: {i['listingDate']}")

    save_sample("nse_current_issues", current)
    save_sample("nse_upcoming_issues", upcoming)
    save_sample("nse_past_issues_first50", past[:50])
    print("\nSamples saved: spikes/phase0/samples/")


if __name__ == "__main__":
    main()
