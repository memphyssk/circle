#!/usr/bin/env python3
"""Check public subscriptions in an empty local Circle workspace, including restart."""
import argparse
from datetime import datetime, timezone
from pathlib import Path
import signal
import tempfile
from urllib.parse import urlsplit

from live_news import DEFAULT, helper, require, wait_idle

FEEDS = {
    "YouTube": "UC_x5XG1OV2P6uZZ5FSM9Ttw",
    "Substack": "https://pragmaticengineer.substack.com",
    "Podcast": "https://feeds.npr.org/510289/podcast.xml",
}


def snapshot(request, state):
    records = state["Sources"]["Records"]
    require(len(records) == len(FEEDS) and {r["Kind"] for r in records} == FEEDS.keys(),
            "Subscription list changed.")
    require(not state["Cards"], "The subscription check must not create proposals.")
    saved = {}
    for record in records:
        kind = record["Kind"]
        detail = request("sourcesShow", Live=True, ID=record["ID"])
        items = detail["Items"] or []
        require(detail["Kind"] == kind and detail["URL"] == record["URL"] and
                record["Count"] == len(items) <= 20, f"{kind} details disagree with the list.")
        require(len({item["url"] for item in items}) == len(items), f"{kind} repeated a link.")
        prev = datetime.now(timezone.utc)
        for item in items:
            link = urlsplit(item["url"])
            published = datetime.fromisoformat(item["published"].replace("Z", "+00:00"))
            require(item["title"].strip() and link.scheme == "https" and link.hostname
                    and not link.username and published <= prev, f"Invalid {kind} story.")
            prev = published
        saved[kind] = detail
    return saved


def check(agent, home):
    with helper(agent, home) as request:
        state = request("state")
        if not state["Live"]:
            request("workspace", Live=False)
            state = request("state")
        require(state["Live"] and not state["Sources"]["Records"] and not state["Cards"] and
                not any(state["Config"].get(k) for k in ("Account", "XAccount", "Email",
                                                         "AI", "CloudImages", "Connected", "Bridge")),
                "Expected an isolated workspace.")
        for kind, url in FEEDS.items():
            request("sourcesSubscribe", Live=True, Kind=kind, URL=url)
        request("sourcesRefresh", Live=True, Kind="new")
        first = snapshot(request, wait_idle(request, 75))
        for kind, record in first.items():
            print(kind, len(record["Items"] or []), record["Issue"], flush=True)
    with helper(agent, home) as request:
        require(snapshot(request, request("state")) == first, "A feed changed after restart.")
    print("All saved details survived a helper restart.")
    require(all(r["Items"] and not r["Issue"] for r in first.values()),
            "One or more live feeds failed. See the report above.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--agent", type=Path, default=DEFAULT)
    args = parser.parse_args()

    def timeout(*_):
        raise TimeoutError("Timed out during the subscription check.")

    signal.signal(signal.SIGALRM, timeout)
    signal.alarm(95)
    try:
        with tempfile.TemporaryDirectory(prefix="circle-subscriptions-") as home:
            check(args.agent.resolve(), str(Path(home).resolve()))
    except (OSError, RuntimeError, ValueError, KeyError) as exc:
        raise SystemExit(f"FAIL — {exc}")
    finally:
        signal.alarm(0)
