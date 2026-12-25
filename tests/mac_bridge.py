#!/usr/bin/env python3
"""Offline native messaging smoke test. Usage: python3 tests/mac_bridge.py [helpers-dir]"""
import argparse
import json
import os
from pathlib import Path
import signal
import struct
import subprocess
import tempfile
import time
import uuid

DEFAULT = Path(__file__).resolve().parents[1] / "dist/Circle.app/Contents/Helpers"
ORIGIN = "chrome-extension://jjodpeaohgfhmjdmkfeijagdakdegppi/"
ACCOUNT = "https://www.linkedin.com/in/circle-offline-fixture/"


def stop(proc):
    if proc:
        try:
            proc.communicate(timeout=2)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.communicate()


def test(helpers, home):
    env = dict(os.environ, HOME=home, CIRCLE_HOME=home, CIRCLE_RELAY_PATH=str(helpers / "relay"))
    pipes = dict(env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE)
    desktop = subprocess.Popen([str(helpers / "circle")], **pipes)
    relay = None

    def request(method="state", **params):
        rid = uuid.uuid4().hex
        packet = dict(id=rid, method=method, params=params)
        desktop.stdin.write(json.dumps(packet).encode() + b"\n")
        desktop.stdin.flush()
        for line in desktop.stdout:
            response = json.loads(line)
            if response.get("event") == "fatal":
                raise RuntimeError(response["data"])
            if response.get("event") == "notice" and "bridge unavailable" in response["data"]:
                raise RuntimeError("No Circle Unix socket. Run on a Mac with local Unix sockets enabled.")
            if response.get("id") == rid:
                if response.get("error"):
                    raise RuntimeError(response["error"])
                return response["result"]
        raise RuntimeError("Circle exited before responding.")

    def check_connection(expected):
        deadline = time.monotonic() + 4
        while time.monotonic() < deadline:
            cfg = request()["Config"]
            if cfg["Bridge"] == expected and cfg["Observed"] == (ACCOUNT if expected else ""):
                if cfg.get("XObserved") != ("https://x.com/fixture" if expected else ""):
                    raise RuntimeError("Missing X identity or stale X session.")
                if cfg["Connected"] or cfg["Write"] or cfg["XConnected"] or cfg["XWrite"]:
                    raise RuntimeError("A hello must not authorize pairing or publishing.")
                return
            if expected and relay.poll() is not None:
                raise RuntimeError("Relay exited. Check local socket access and helper versions.")
            time.sleep(0.05)
        raise RuntimeError("The bridge did not report the expected connection state.")

    try:
        if not request()["Live"]:
            raise RuntimeError("Expected a fresh isolated personal workspace.")
        check_connection(False)
        relay = subprocess.Popen([str(helpers / "relay"), ORIGIN], **pipes)
        hello = json.dumps(dict(type="hello", installation=str(uuid.uuid4()),
                                version="0.10.0", account=ACCOUNT, xAccount="https://x.com/fixture")).encode()
        relay.stdin.write(struct.pack("=I", len(hello)) + hello)
        relay.stdin.flush()
        check_connection(True)
        stop(relay)
        relay = None
        check_connection(False)
    finally:
        stop(relay)
        stop(desktop)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("helpers", type=Path, nargs="?", default=DEFAULT)
    args = parser.parse_args()

    def timeout(*_):
        raise TimeoutError("Timed out waiting for the local Circle helpers.")

    signal.signal(signal.SIGALRM, timeout)
    signal.alarm(20)
    try:
        with tempfile.TemporaryDirectory(prefix="cb-") as directory:
            test(args.helpers.resolve(), str(Path(directory).resolve()))
    except (OSError, RuntimeError, ValueError, KeyError) as error:
        raise SystemExit(f"FAIL — {error}")
    print("PASS — isolated Circle ↔ relay hello, unpaired state and disconnect.")
