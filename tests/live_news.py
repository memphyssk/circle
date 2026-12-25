#!/usr/bin/env python3
"""Read public feeds through Circle, then validate a local review card and its recovery."""
import argparse
import base64
from collections import Counter
from contextlib import contextmanager
from datetime import datetime, timedelta, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import signal
import struct
import subprocess
import tempfile
import time
from urllib.parse import urlsplit
import zlib

DEFAULT = Path(__file__).resolve().parents[1] / "dist/Circle.app/Contents/Helpers/circle"
PROVIDERS = ("TechCrunch", "VentureBeat", "Hacker News")


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


@contextmanager
def helper(binary, home):
    # A fresh home means empty credentials, no paired bridge and no personal data.
    env = {k: v for k, v in os.environ.items()
           if k in ("PATH", "TMPDIR", "TZ", "LANG", "SSL_CERT_FILE", "SSL_CERT_DIR")
           or k.lower() in ("https_proxy", "no_proxy")}
    env.update(HOME=home, CIRCLE_HOME=home)
    proc = subprocess.Popen([str(binary)], env=env, stdin=subprocess.PIPE,
                            stdout=subprocess.PIPE, text=True, encoding="utf-8")
    number = 0

    def request(method, **params):
        nonlocal number
        require(method in ("state", "workspace", "news", "generate", "image", "researchRun",
                           "sourcesSubscribe", "sourcesRefresh", "sourcesShow"),
                "The public feed checks cannot issue that command.")
        number += 1
        packet = dict(id=str(number), method=method, params=params)
        proc.stdin.write(json.dumps(packet) + "\n")
        proc.stdin.flush()
        for line in proc.stdout:
            msg = json.loads(line)
            if msg.get("event") == "fatal":
                raise RuntimeError(msg.get("data", "Agent failed to start."))
            if msg.get("id") == packet["id"]:
                require(not msg.get("error"), msg.get("error"))
                return msg["result"]
        raise RuntimeError("The Circle agent exited unexpectedly.")

    try:
        yield request
    finally:
        try:
            proc.communicate(timeout=3)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.communicate()


def wait_idle(request, seconds):
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        state = request("state")
        if not state.get("Jobs"):
            return state
        time.sleep(0.20)
    raise TimeoutError("Timed out waiting for Circle.")


def illustration(request, card):
    uri = request("image", ID=card["ID"], Rev=card["Rev"], Live=True)
    require(uri.startswith("data:image/png;base64,"), "No PNG preview.")
    data = base64.b64decode(uri.split(",", 1)[1], validate=True)
    require(data[:8] == b"\x89PNG\r\n\x1a\n" and 33 <= len(data) <= 8 << 20,
            "Invalid preview size or file type.")
    offset = 8
    chunks = []
    while offset + 12 <= len(data):
        size, kind = struct.unpack_from(">I4s", data, offset)
        end = offset + 8 + size
        require(end + 4 <= len(data), "Truncated PNG chunk.")
        require(zlib.crc32(data[offset+4:end]) == struct.unpack_from(">I", data, end)[0],
                "PNG checksum failed.")
        chunks.append(kind)
        offset = end + 4
    require(offset == len(data) and chunks[0] == b"IHDR" and chunks[-1] == b"IEND" and
            b"IDAT" in chunks, "Incomplete PNG.")
    width, height = struct.unpack_from(">II", data, 16)
    require(min(width, height) > 0, "Invalid PNG dimensions.")
    return width, height, hashlib.sha256(data).digest()


def run(binary, home, strict):
    with helper(binary, home) as request:
        state = request("state")
        if not state["Live"]:
            request("workspace", Live=False)
            state = request("state")
        require(state["Live"] and not state["Cards"], "Expected an empty personal workspace.")
        require(not any(state["Config"].get(key) for key in
                        ("Account", "XAccount", "Email", "AI", "CloudImages", "Connected", "Bridge")),
                "This check needs an isolated, unpaired workspace.")
        start = datetime.now(timezone.utc)
        request("news", Live=True)
        state = wait_idle(request, 30)
        stories = state["News"] or []
        latest = (state.get("History") or [{}])[0].get("Detail", "")
        print("Feed report —", latest)
        require(stories, "No live stories. Check the feed report.")
        counts = Counter(s["source"] for s in stories)
        require(set(counts) <= set(PROVIDERS), "Unexpected source.")
        print("Stories after merging duplicate URLs —",
              ", ".join(f"{name} {counts[name]}" for name in PROVIDERS))
        seen = set()
        for story in stories:
            date = datetime.fromisoformat(story["published"].replace("Z", "+00:00"))
            require(start - timedelta(hours=48) <= date <= datetime.now(timezone.utc),
                    "A story fell outside the live window.")
            link = urlsplit(story["url"])
            require(link.scheme == "https" and link.hostname and not link.username and
                    story["title"].strip() and story["url"] not in seen,
                    "Malformed or duplicate story.")
            seen.add(story["url"])
        story = next((s for s in stories if "@" not in s["url"]), None)
        require(story, "No suitable source URL for a first comment.")
        request("generate", Live=True, Title=story["title"], Source=story["source"],
                URL=story["url"], Summary=story.get("summary", ""))
        state = wait_idle(request, 10)
        require(len(state["Cards"]) == 1 and state["Total"] == 1,
                "Expected one card for the full post package.")
        card = state["Cards"][0]
        require(card["Kind"] == "post" and card["Status"] == "review" and
                card["Body"].strip() and card["GiphyQuery"] == "reaction" and
                not card.get("GiphyID") and not card.get("Image"), "Incomplete GIPHY post package.")
        require(not re.search(r"https?://|www\.", card["Body"], re.I),
                "Source appeared in body or alt text.")
        require(card["URL"] == story["url"] and card["Source"] == story["source"] and
                re.findall(r"https?://\S+", card["Comment"]) == [story["url"]],
                "Source comment did not preserve the original URL.")
        print(f"Review card — {card['Source']}, pending GIPHY query and exact source link in author comment")
        request("generate", Live=True, Network="x", Title=story["title"], Source=story["source"],
                URL=story["url"], Summary=story.get("summary", ""))
        state = wait_idle(request, 10)
        require(state["Total"] == 2 and len(state["Cards"]) == 2, "Expected two independent approvals.")
        x = state["Cards"][1]
        weight = sum(1 if ord(c) <= 4351 or 8192 <= ord(c) <= 8205 or 8208 <= ord(c) <= 8223 or
                     8242 <= ord(c) <= 8247 else 2 for c in x["Body"])
        require(x["Kind"] == "post" and x["Network"] == "x" and x["Status"] == "review" and
                0 < weight <= 280 and x["GiphyQuery"] == "reaction" and
                not x.get("GiphyID") and not x.get("Image") and x["Comment"] == story["url"] and
                x["Body"] != card["Body"] and "https://" not in x["Body"] and x["ID"] != card["ID"],
                "Invalid X draft or URL-only source reply.")
        print(f"X card — {weight}/280 units, pending GIPHY query, separate URL-only reply")
    with helper(binary, home) as request:
        state = request("state")
        require(state["Cards"] == [card, x], "The review cards changed after restarting Circle.")
        require(state["Cards"][0]["GiphyQuery"] == "reaction" and
                state["Cards"][1]["GiphyQuery"] == "reaction",
                "The pending GIPHY requests changed after restart.")
    print("PASS — public ingestion, GIPHY-only draft, source comment and local recovery. Nothing published.")
    if strict:
        require(all(counts[p] for p in PROVIDERS), "Some sources contributed no distinct stories.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--agent", type=Path, default=DEFAULT, help="path to the Circle helper")
    parser.add_argument("--require-all", action="store_true",
                        help="require a distinct recent story from each provider")
    args = parser.parse_args()

    def timeout(*_):
        raise TimeoutError("Timed out during the public news check.")

    signal.signal(signal.SIGALRM, timeout)
    signal.alarm(60)
    try:
        with tempfile.TemporaryDirectory(prefix="circle-public-") as home:
            run(args.agent.resolve(), str(Path(home).resolve()), args.require_all)
    except (OSError, RuntimeError, ValueError, KeyError) as exc:
        raise SystemExit(f"FAIL — {exc}")
    finally:
        signal.alarm(0)
