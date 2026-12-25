"""Exercise the public-index route without pairing a browser or using an API key."""
import argparse
from pathlib import Path
import tempfile
from urllib.parse import urlsplit

from live_news import DEFAULT, helper, require, wait_idle


def run(binary, home):
    with helper(binary, home) as request:
        v = request("state")
        if not v["Live"]:
            request("workspace", Live=False)
            v = request("state")
        require(v["Live"] and not v["Research"]["Paid"] and not v["Research"]["Available"],
                "The research check needs an empty workspace with public indexes.")
        key = request("researchRun", Live=True, Research={"Query": "artificial intelligence"})
        state = wait_idle(request, 75)
        require(not state.get("Cards"), "Research unexpectedly consumed an action slot.")
        item = next(r for r in state["Research"]["Items"] if r["Key"] == key)
        require(item["Status"] == "ready" and item["Provider"] == "Public indexes",
                item.get("Issue") or "No public search result.")
        sources = item["Sources"]
        require(1 <= len(sources) <= 8, "Unexpected number of sources.")
        for n, src in enumerate(sources, 1):
            link = urlsplit(src["URL"])
            require(link.scheme == "https" and link.hostname and f"[{n}]" in item["Summary"],
                    "Invalid citation or source.")
        print(len(sources), "cited public leads")
        for line in item["Summary"].splitlines():
            if "index was unavailable" in line or "search was unavailable" in line:
                print(line)
    with helper(binary, home) as request:
        state = request("state")
        require(any(x["Key"] == key and x["Sources"] == sources for x in state["Research"]["Items"]),
                "The source list did not survive restart.")
        print("PASS — public references saved. No account or publishing action used.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--agent", type=Path, default=DEFAULT)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="circle-research-") as home:
        run(args.agent.resolve(), home)
