"""Automatic author setup on Today, My agent and Studio. All accounts are fixtures."""
import json
import os
from pathlib import Path
from playwright.sync_api import sync_playwright


def main():
    version = json.loads((Path(__file__).resolve().parents[1] / "Extension/manifest.json").read_text())["version"]
    with sync_playwright() as pw:
        browser = (pw.webkit.launch() if os.environ.get("WEBKIT")
                   else pw.chromium.launch(executable_path=os.environ.get("CHROMIUM_PATH")))
        page = browser.new_page(viewport={"width": 1180, "height": 820})
        errors = []
        page.on("pageerror", lambda exc: errors.append(str(exc)))
        page.route("http**/*", lambda route: route.abort())
        page.set_default_timeout(4000)
        page.add_init_script("""
            window.sent = [];
            window.fixture = {
              Live:true, Day:'2026-12-16', Config:{}, Agent:{}, Mission:{}, Radar:{}, Scout:{}, Research:{},
              Interview:{Stage:'waiting'}, Astra:{Enabled:false}, Total:0
            };
            window.circle = {
              call: async (method,params) => {
                if (method === 'state') return structuredClone(fixture);
                sent.push({method,...params});
                return true;
              },
              getLoginEnabled: async()=>false
            };
        """)
        page.goto((Path(__file__).resolve().parents[1] / "web/index.html").as_uri())
        home = page.locator(".start-head")
        home.wait_for()

        def view(config, d, name="today", paused=False):
            page.evaluate("""([config,d,name,paused])=>{
              fixture.Config=config;
              fixture.Interview=d;
              fixture.Paused=paused;
              applyWorkspace(structuredClone(fixture),true);
              go(name);
            }""", [config, d, name, paused])

        def snap(key):
            if os.environ.get('SNAPS'):
                page.screenshot(path=str(Path(os.environ['SNAPS']) / (key+'.png')))

        def no_connect():
            text = page.locator("#view").inner_text()
            assert not any(term in text for term in [
                "Connect accounts", "Connect your accounts", "Connect LinkedIn", "Paste my profile",
                "Use local analysis", "Edit samples", "add original English examples", "or paste"
            ]), text

        assert "Set up LinkedIn or X" in home.inner_text()
        x = dict(XAccount="https://x.com/fixture", XConnected=True)
        li = "https://www.linkedin.com/in/fixture/"
        both = dict(**x, Account=li, Connected=True, AI=True)
        view(x, dict(Network="x", Stage="readingPosts"))
        no_connect()
        assert "Reading your X posts" in home.inner_text()
        view(dict(**x, Observed=li), dict(Network="linkedin", Stage="waiting"))
        no_connect()
        assert "Ready to pair" in home.inner_text()
        assert "Confirm your LinkedIn profile" in home.inner_text()
        view(dict(**x, Account=li), dict(Stage="waiting"))
        no_connect()
        assert "Paired · waiting for Chrome" in home.inner_text()
        snap("paired-offline")
        managed = dict(Bridge=True, CircleVersion=version, Version=version, XAccount=x["XAccount"], LinkedInState="discovering")
        view(dict(managed, XState="noScript"), dict(Stage="waiting", Network="x"))
        assert "Finding profile" in home.inner_text()
        assert "Paired · bridge didn’t load" in home.inner_text()
        assert "Connect X" not in home.inner_text()
        assert "Page unreadable" not in home.inner_text()
        assert "x.com" in home.inner_text()
        view(dict(managed, XState="discovering"), dict(Stage="waiting", Network="x"))
        assert "Paired · finding profile" in home.inner_text()
        assert "Finding profile" in page.locator("#rail .health").inner_text()
        snap("managed")
        view(dict(**x, Account=li, Observed="https://www.linkedin.com/in/other/"), dict(Stage="waiting"))
        assert "Profile mismatch" in home.inner_text()
        for stage, label in [
            ("readingProfile", "Reading your LinkedIn profile"),
            ("readingPosts", "Reading your LinkedIn posts"),
            ("analyzing", "Building your writing profile"),
            ("partial", "Part of your history is ready"),
            ("error", "The profile check needs attention")
        ]:
            view(both, dict(Stage=stage, Detail="<b>Original text</b>"))
            no_connect()
            assert label in home.inner_text()
            assert not home.locator("b").count()
            if stage == "readingPosts":
                snap("both-connected")
        view(both, dict(Stage="waiting"), paused=True)
        assert "Resume agent" in home.inner_text()
        needs_ai = dict(Stage="needsAI", Ready=True, DeepAt=0, Count=2)
        view(dict(both, AI=False), needs_ai)
        assert "Connect OpenAI" in home.inner_text()
        assert not page.locator('[data-a="go"][data-val="interview"] .count').count()
        page.evaluate("go('settings')")
        page.get_by_role("button", name="Daily routine").click()
        page.evaluate("go('today')")
        home.get_by_role("button", name="Connect OpenAI").click()
        page.locator(".cs-panel.astra").wait_for()
        assert page.get_by_role("button", name="Accounts", exact=True).get_attribute("aria-pressed") == "true"
        view(both, dict(Stage="readingProfile"), "agent")
        assert "Reading your LinkedIn profile" in page.locator(".planner-banner").inner_text()
        no_connect()
        view(both, dict(Stage="readingPosts"), "studio")
        no_connect()
        assert not page.locator('[data-a="samples"]').count()
        done = dict(DeepAt=12345678, Stage="complete", Ready=True, Count=1, Next="Question", Reading={"Summary":"Account-based summary."})
        view(dict(both, Connected=False, XConnected=False), done)
        page.locator(".planner-page").wait_for()
        assert "Your daily plan" in page.locator(".planner-page").inner_text()
        no_connect()
        assert "Account-based summary." in page.locator(".planner-banner").inner_text()
        assert "1 optional question" in page.locator(".planner-banner").inner_text()
        view(x, dict(done, Network="x", Ready=False, XReady=True, XPostCount=13), "studio")
        no_connect()
        assert "Account-based summary." in page.locator(".cv-voice").inner_text()
        assert "13 X posts" in page.locator(".cv-voice").inner_text()
        view(both, dict(done, Network="linkedin", XReading={"Summary":"X account summary."}), "studio")
        page.locator('[data-a="studioNet"][data-val="x"]').click()
        assert "X account summary." in page.locator(".cv-voice").inner_text()
        assert "Account-based summary." not in page.locator(".cv-voice").inner_text()
        view(both, dict(done, Stage="partial", Detail="The About section was unavailable."))
        assert "Account-based summary." in page.locator(".planner-banner").inner_text()
        assert "The About section was unavailable." in page.locator(".planner-banner").inner_text()
        view(dict(both, Connected=False), dict(Stage="readingPosts"), "activity")
        no_connect()
        assert "Paired · waiting for Chrome" in page.locator("#view").inner_text()
        page.set_viewport_size({"width": 920, "height": 635})
        view(both, dict(Stage="readingPosts"))
        assert page.evaluate("main.scrollWidth <= main.clientWidth")
        assert not page.evaluate("sent"), "Rendering account status must not dispatch jobs"
        assert not errors, errors
        print("Profile progress, saved accounts, X-only and AI gates passed.")
        browser.close()


if __name__ == "__main__":
    main()
