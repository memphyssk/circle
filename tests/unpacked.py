"""Offline smoke test for full Chrome for Testing (not chromium-headless-shell).

Run with Circle closed. The browser has a fresh profile, a temporary extension
copy and no external destinations. All page content comes from fixtures here.
"""
import os
import shutil
import tempfile
import time
from pathlib import Path

from playwright.sync_api import sync_playwright


extension = Path(__file__).resolve().parents[1] / "Extension"
origin = "chrome-extension://jjodpeaohgfhmjdmkfeijagdakdegppi/"
linkedin = "https://www.linkedin.com/feed/"
x = "https://x.com/home"
personal = x + "?fixture=personal"
pages = {
    linkedin: """<!doctype html>
        <div class="global-nav__me"><a href="/in/test-account/">My profile</a></div>
        <main>Local test fixture</main>""",
    x: """<!doctype html>
        <a data-testid="AppTabBar_Profile_Link" href="/test_user">My profile</a>
        <main>Local test fixture</main>""",
    personal: """<!doctype html><main>Personal tab</main>""",
}


def fixture(route):
    request = route.request
    if request.url in pages and request.resource_type == "document":
        return route.fulfill(status=200, content_type="text/html", body=pages[request.url])
    route.abort()


def run(browser, worker):
    """Drive the same read-only commands used by the popup and the Mac."""
    assert worker.url == origin + "worker.js", worker.url
    assert worker.evaluate("chrome.runtime.getManifest().name") == "Circle Bridge"
    assert worker.evaluate("chrome.action.getPopup({})") == origin + "popup.html"

    def command(action, site=None, enabled=None):
        data = worker.evaluate("req => control(req)", dict(action=action, site=site, enabled=enabled))
        assert not data.get("error"), data
        return data

    def wait_ready():
        until = time.monotonic() + 10
        while True:
            status = command("status")
            if status["linkedin"]["state"] == status["x"]["state"] == "ready":
                return status
            assert time.monotonic() < until, status
            time.sleep(0.1)

    def verify_tabs(*expected):
        result = worker.evaluate("""async () => {
          const tabs = await chrome.tabs.query({
            url:["https://www.linkedin.com/*","https://x.com/*"], windowType:"normal"
          });
          return tabs.map(t=>({url:t.url,id:t.id,windowId:t.windowId,active:t.active}));
        }""")
        assert sorted(t["url"] for t in result) == sorted(expected), result
        return {t["url"]:t for t in result}

    # One working window with its own selected tab. The browser's original
    # window must remain separate so ordinary browsing can continue.
    status = wait_ready()
    assert status["linkedin"]["account"] == "https://www.linkedin.com/in/test-account/", status
    assert status["x"]["account"] == "https://x.com/test_user", status
    assert status["linkedin"]["keep"] and status["x"]["keep"]
    before = verify_tabs(linkedin, x)
    working = before[linkedin]["windowId"]
    assert before[x]["windowId"] == working, before
    assert sum(t["active"] for t in before.values()) == 1, before
    original = worker.evaluate("""async working => {
      const windows = await chrome.windows.getAll({windowTypes:['normal']});
      return windows.find(w=>!w.incognito && w.id!==working)?.id;
    }""", working)
    assert isinstance(original, int)
    for url, name in [(linkedin, "CircleBridge"), (x, "CircleX")]:
        tab = next(p for p in browser.pages if p.url == url)
        assert tab.locator("main").text_content() == "Local test fixture"
        assert tab.evaluate("key => typeof window[key]", name) == "undefined"

    # Hidden account controls force one in-place repair. The new document
    # receives the fixture's original signed-in navigation automatically.
    marker = next(p for p in browser.pages if p.url == x).locator("[data-testid]")
    marker.evaluate("link => { link.hidden = true }")
    repairing = command("check", "x")
    assert repairing["x"]["state"] == "discovering" and not repairing["x"]["account"], repairing
    assert repairing["linkedin"]["state"] == "ready"
    assert wait_ready()["x"]["account"] == "https://x.com/test_user"
    assert verify_tabs(linkedin, x)[x]["id"] == before[x]["id"]

    # A same-host personal tab must not be used, moved, focused or closed.
    with browser.expect_page(timeout=5000) as opened:
        personal_id = worker.evaluate("""async info => (await chrome.tabs.create(info)).id""",
                                      dict(windowId=original, url="about:blank", active=False))
    # Register interception before navigating a Chrome-created background tab.
    opened.value.goto(personal, wait_until="domcontentloaded", timeout=7000)
    assert opened.value.url == personal
    assert opened.value.locator("main").text_content() == "Personal tab"
    command("open", "x")
    selected = verify_tabs(linkedin, x, personal)
    assert selected[x]["active"] and not selected[personal]["active"]
    next(p for p in browser.pages if p.url == linkedin).close()
    wait_ready()
    after = verify_tabs(linkedin, x, personal)
    assert after[x]["id"] == before[x]["id"] and after[x]["active"], after
    assert after[linkedin]["id"] != before[linkedin]["id"], after
    assert after[linkedin]["windowId"] == working

    # Pausing a single home does not close it. After the user closes it,
    # even concurrent maintenance passes must respect that preference.
    result = command("keep", "x", False)
    assert result["linkedin"]["keep"] and not result["x"]["keep"], result
    verify_tabs(linkedin, x, personal)
    next(p for p in browser.pages if p.url == x).close()
    worker.evaluate("Promise.all(Array.from({length:3}, () => control({action:'maintain'})))")
    assert command("status")["x"]["state"] == "missing"
    verify_tabs(linkedin, personal)
    command("keep", "x", True)
    wait_ready()
    final = verify_tabs(linkedin, x, personal)
    assert final[personal]["id"] == personal_id and final[personal]["windowId"] == original
    assert final[personal] == selected[personal]
    assert final[x]["windowId"] == working and final[x]["id"] != before[x]["id"]
    print("PASS — managed window, dual identity, visibility repair, user tab isolation and restore")


def main():
    with tempfile.TemporaryDirectory() as temp, sync_playwright() as pw:
        base = Path(temp).resolve()
        source = shutil.copytree(extension, base / "Extension")
        path = os.environ.get("CHROMIUM_PATH")
        browser = pw.chromium.launch_persistent_context(
            base / "profile",
            executable_path=path,
            channel=None if path else "chromium",
            env=dict(os.environ, HOME=str(base), CIRCLE_HOME=str(base / "Circle")),
            headless=True,
            ignore_default_args=["--disable-extensions"],
            args=["--disable-gpu", "--host-resolver-rules=MAP * ~NOTFOUND",
                  f"--disable-extensions-except={source}", f"--load-extension={source}"],
        )
        try:
            browser.route("https://**/*", fixture)
            worker = next(iter(browser.service_workers), None) or browser.wait_for_event("serviceworker", timeout=7000)
            run(browser, worker)
        finally:
            browser.close()


if __name__ == "__main__":
    main()
