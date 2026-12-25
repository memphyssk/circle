"""Offline smoke test. All Safari-sized Chromium requests terminate in the fixture."""
import json
import os
import time
from pathlib import Path
from playwright.sync_api import sync_playwright, expect


def test_mobile_review():
    origin = "https://192.168.68.2:51234/"
    root = Path(__file__).parent
    card = dict(ID="A", Rev=1, Kind="post", Channel="x", Account="@tester",
                Title="An X thread", Body="An example", Image=True, Alt="One pixel",
                Thread=["One follow-up"], Comment="Source https://example.org/",
                When="On approval")
    referral = dict(Name="maya", Why="Maya benchmarked SIMD <img src='unsafe'>",
                    Profile="https://x.com/maya", Source="https://x.com/maya/status/125")
    reply = dict(ID="B", Rev=1, Kind="comment", Channel="x", Account="@tester",
                 Title="SIMD advice", Name="Taylor", Body="Try @maya for SIMD.", Referral=referral,
                 When="On approval")
    cards = [reply, card]
    decisions, errors = [], []
    paired = connected = revising = False

    def intercept(route):
        nonlocal paired, revising
        req = route.request
        assert req.url.startswith(origin)
        path = req.url[len(origin):]
        if req.method == "GET":
            assert path in ("", "review.css", "review.js")
            return route.fulfill(path=root / (path or "index.html"), headers={"Referrer-Policy":"no-referrer", "Content-Security-Policy":"default-src 'none'; script-src 'self'; style-src 'self'; img-src data:; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'"})
        assert req.method == "POST" and req.headers["x-circle"] == "review"
        assert req.headers["origin"] == origin[:-1]
        data = req.post_data_json
        result, status = {}, 200
        if path == "session":
            if not paired:
                status = 401
            result = dict(expires=int((time.time()+150)*1000), connected=connected, compare="045678")
        elif path == "pair":
            assert data == {"Code": "0123456789"}
            paired = True
        else:
            assert path == "review" and connected
            op = data["Action"]
            if op == "queue":
                result = dict(Day="day", Cards=[dict(c, Revising=revising) for c in cards], Revising=revising, Cloud=True)
                if revising:
                    card.update(Rev=2, Thread=["What does this change for a founder?"])
                    revising = False
            else:
                assert data["Day"] == "day" and data["ID"] == "A" and data["Rev"] == card["Rev"]
                if op == "image":
                    result = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
                elif op == "revise":
                    assert data == dict(Action="revise", Day="day", ID="A", Rev=1, Feedback="Ask founders a question in the second post.")
                    revising = True
                else:
                    assert op == "approve" and data["Rev"] == 2
                    decisions.append(data)
                    cards.clear()
        route.fulfill(status=status, content_type="application/json", body=json.dumps(result))

    with sync_playwright() as pw:
        browser = pw.webkit.launch(headless=True) if os.getenv("WEBKIT") else pw.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"), headless=True, args=["--disable-gpu"])
        page = browser.new_page(viewport={"width": 390, "height": 844}, has_touch=True, is_mobile=True)
        page.set_default_timeout(5000)
        page.on("pageerror", lambda e: errors.append(str(e)))
        page.route("**/*", intercept)
        page.goto(origin)
        def button(label):
            return page.get_by_role("button", name=label, exact=True)
        page.get_by_label("One-time code").fill("0123456789")
        button("Connect").click()
        expect(page.locator(".digits")).to_have_text("045678")
        connected = True
        button("Check connection").click()
        page.locator(".list").first.click()
        expect(page.locator(".preview")).to_have_text(reply["Body"])
        note = page.locator(".hint").filter(has_text="Recommending @maya")
        for value in (referral["Why"], referral["Profile"], referral["Source"]):
            expect(note).to_contain_text(value)
        expect(note.locator("img")).to_have_count(0)
        assert page.evaluate("document.body.scrollWidth <= innerWidth")
        cards.remove(reply)
        button("All cards").click()
        page.locator(".list").click()
        expect(button("Approve")).to_be_enabled()
        assert page.evaluate("document.body.scrollWidth <= innerWidth")
        if os.getenv("PHONE_SNAPSHOT"):
            page.screenshot(path=os.getenv("PHONE_SNAPSHOT"), full_page=True)
        button("Adjust").click()
        expect(page.locator("textarea")).to_have_count(1)
        expect(page.get_by_label("Instructions")).to_have_value("")
        expect(button("Request revision")).to_be_disabled()
        expect(button("Approve")).to_be_hidden()
        page.get_by_label("Instructions").fill("Ask founders a question in the second post.")
        button("Request revision").click()
        expect(page.locator(".list")).to_be_disabled()
        expect(page.locator(".list")).to_contain_text("Revising")
        expect(page.locator(".list")).to_contain_text("Review again")
        page.locator(".list").click()
        expect(page.locator(".thread .preview")).to_have_text("What does this change for a founder?")
        expect(page.locator(".caption")).to_contain_text("Revision 2")
        assert not decisions
        button("Approve").click()
        expect(page.locator("main")).to_contain_text("caught up")
        assert len(decisions) == 1 and not errors
        browser.close()


if __name__ == "__main__":
    test_mobile_review()
