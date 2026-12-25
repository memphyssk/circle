#!/usr/bin/env python3
"""Read or start the private workspace's 72-hour observation window."""
import argparse
import datetime
import json
import os
from pathlib import Path
import stat
import urllib.error
import urllib.parse
import urllib.request


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


def request(path="/v1/checks", method="GET"):
    root = Path(os.environ.get("CIRCLE_HOME", Path.home() / "Library/Application Support/Circle"))
    p = root / "workspace.json"
    mode = p.lstat().st_mode
    if not stat.S_ISREG(mode) or mode & 0o077:
        raise SystemExit("Expected a private workspace configuration.")
    cfg = json.loads(p.read_bytes())
    u = urllib.parse.urlsplit(cfg["URL"])
    if not u.hostname or u.username or u.password or cfg["URL"] != "https://" + u.netloc:
        raise SystemExit("Invalid workspace address.")
    query = urllib.request.Request(cfg["URL"] + path, method=method,
        headers={"Authorization": "Bearer " + cfg["Token"]})
    opener = urllib.request.build_opener(NoRedirect)
    try:
        with opener.open(query, timeout=60) as reply:
            return json.load(reply)
    except urllib.error.HTTPError as error:
        raise SystemExit(f"Workspace HTTP {error.code}")
    except urllib.error.URLError:
        raise SystemExit("Workspace unavailable")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--start", action="store_true", help="Start once when both accounts are paired.")
    parser.add_argument("--followup", action="store_true", help="Inspect or start a separate 72-hour validation after repairs.")
    parser.add_argument("--json", action="store_true")
    parser.add_argument("--rehearse", action="store_true", help="Verify an isolated, encrypted copy without sending any jobs.")
    parser.add_argument("--all", action="store_true", help="Include recent scan metrics.")
    args = parser.parse_args()
    if args.rehearse:
        print(json.dumps(request("/v1/history/rehearsal", method="POST"), indent=2))
        raise SystemExit(0)
    report = request("/v1/checks/followup" if args.followup else "/v1/checks", method="POST" if args.start else "GET")
    if not args.json:
        for key in ["Start", "Due", "Last"]:
            if report[key]:
                report[key] = datetime.datetime.fromtimestamp(report[key] / 1000).astimezone().isoformat()
        report["Latest"].pop("Scans", None)
        if not args.all:
            report.pop("Recent", None)
    print(json.dumps(report, indent=None if args.json else 2))
