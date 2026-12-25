"""Offline Ask Me states. All account, browser and AI reports are simulated."""
import json
import os
from pathlib import Path
from playwright.sync_api import sync_playwright


def main():
    version = json.loads((Path(__file__).resolve().parents[1] / "Extension/manifest.json").read_text())["version"]
    with sync_playwright() as pw:
        browser = (pw.webkit.launch(headless=True) if os.getenv("WEBKIT")
                   else pw.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"), headless=True))
        page = browser.new_page(viewport={"width": 1316, "height": 854})
        page.route("http**/*", lambda route: route.abort())
        errors = []
        page.on("pageerror", lambda err: errors.append(str(err)))
        page.set_default_timeout(4000)
        page.add_init_script("""
            window.sent = [];
            window.fixture = {Live:true, Day:'2026-12-16', Config:{Bridge:true,CircleVersion:__VERSION__,Version:__VERSION__,XAccount:"https://x.com/robin",
              XConnected:true,XObserved:"https://x.com/robin",XState:"ready",LinkedInState:"unidentified"},
              Interview:{Network:"x",Automatic:true,Stage:"readingPosts",Writer:true}};
            window.circle = {
              call: async (method,params) => {
                if(method === 'state') return structuredClone(fixture);
                sent.push({method,...params});
                return true;
              }
            };
        """.replace("__VERSION__", json.dumps(version)))
        page.goto((Path(__file__).resolve().parents[1] / "web/index.html").as_uri())
        page.wait_for_selector("#rail .nav")
        page.evaluate("go('interview')")
        profile = page.locator(".iv-page")
        li = profile.locator('[data-network="linkedin"]')
        x = profile.locator('[data-network="x"]')

        def render(config, data):
            page.evaluate("""async ([c,d])=>{
              Object.assign(fixture.Interview,d);
              Object.assign(fixture.Config,c);
              await refresh(true);
            }""", [config, data])

        def snap(name):
            if os.getenv("SNAPS"):
                page.screenshot(path=str(Path(os.getenv("SNAPS")) / (name + ".png")))

        def absent(*items):
            body = profile.inner_text()
            for item in items:
                assert item not in body, body

        x.get_by_text("Connected", exact=True).wait_for()
        assert "Profile unverified" in li.inner_text()
        assert not profile.locator("textarea,input").count()
        snap("x-only")
        absent("Connect X", "Pair X", "Paste", "Analyze on this Mac", "local analysis", "Me → View Profile")
        assert not page.evaluate("sent.length")
        li.get_by_role("button", name="Retry LinkedIn detection").click()
        assert page.evaluate("sent.pop()") == {"method":"browserTab", "Live":True, "Action":"check", "Site":"linkedin"}
        render({"LinkedInState":"discovering", "XState":"noScript", "XObserved":"", "XConnected":False}, {})
        li.get_by_text("Finding profile").wait_for()
        x.get_by_text("Paired · bridge didn’t load").wait_for()
        absent("Connect X", "Pair X", "Reload the feed", "Page unreadable", "Check page")
        render({"LinkedInState":"signedOut", "XState":"noAccess"}, {})
        x.get_by_text("Paired · site access needed").wait_for()
        li.get_by_role("button", name="Sign in to LinkedIn").click()
        assert page.evaluate("sent.pop()") == {"method":"browserTab", "Live":True, "Action":"open", "Site":"linkedin"}
        reading = dict(Summary="You care about reducing friction in product teams.", Voice="Direct and conversational.",
                       Topics="Developer tools and hiring", Audience="Engineering leaders", Insights=[])
        render({"LinkedInState":"ready","Observed":"https://www.linkedin.com/in/fixture/",
                "XConnected":True, "XObserved":"https://x.com/robin", "XState":"ready"},
               {"Stage":"complete","XReady":True,"XPostCount":18,"Reading":reading,"DeepAt":1785912345000})
        x.get_by_text("18 posts found").wait_for()
        li.get_by_text("Ready to pair").wait_for()
        assert reading["Audience"] in profile.inner_text()
        assert not profile.locator(".iv-interview").count()
        snap("x-ready")
        render({"Account":"https://www.linkedin.com/in/fixture/","Connected":True},
               {"Network":"linkedin","Stage":"readingProfile","DeepAt":0,"Reading":{}, "Busy":True})
        absent("Pair LinkedIn", "Connect LinkedIn", "Connect X", "Open Accounts", reading["Summary"])
        assert profile.locator(".iv-indicator.working").count() == 1
        render({}, {"HasProfile":True,"Stage":"readingPosts","Detail":"Circle is checking the posts visible in Chrome."})
        snap("reading")
        render({}, {"HasPosts":True,"PostCount":58,"Stage":"needsAI","Writer":False,"Busy":False,
                    "Detail":"", "Ready":True,"Report":{"Summary":"Hidden local interpretation."}})
        profile.get_by_role("button",name="Open OpenAI settings").wait_for()
        absent("Hidden local", "Use local", "Paste", "Open Accounts", "Pair LinkedIn")
        assert not profile.locator("textarea,input").count()
        render({}, {"Stage":"error","Writer":True,"Detail":"<b>Writer unavailable.</b>"})
        assert "<b>" in profile.inner_text() and not profile.locator("b").count()
        profile.get_by_role("button",name="Retry analysis").click()
        assert page.evaluate("sent.pop().method") == "analyzeOwner"
        render({}, {"Stage":"partial","DeepAt":1785912445000,"Reading":reading,"Name":"Robin Clark",
                    "Ready":False, "Coverage":"58 LinkedIn posts and 18 X posts.",
                    "Detail":"Some parts of the profile were unavailable."})
        assert reading["Summary"] in profile.inner_text()
        assert "58 LinkedIn posts" in profile.inner_text()
        assert not profile.locator(".iv-interview").count()
        render({"Connected":False,"Observed":"","LinkedInState":"unidentified"},
               {"Stage":"complete","Detail":"","Ready":True,"Count":1,
                "Questions":[{"Label":"Your voice","ID":"voice","Text":"What would you edit?"}]})
        assert reading["Voice"] in profile.inner_text()
        absent("Pair LinkedIn","Connect LinkedIn","What would you edit?")
        snap("saved")
        render({"Connected":True, "Observed":"https://www.linkedin.com/in/fixture/","LinkedInState":"ready"}, {})
        snap("complete")
        profile.locator(".iv-interview > summary").click()
        profile.locator(".iv-question").wait_for()
        profile.locator("textarea").first.fill("Keep paragraphs short")
        render({}, {"XPostCount":24})
        assert profile.locator("textarea").first.input_value() == "Keep paragraphs short"
        assert profile.locator("textarea").first.is_visible()
        profile.get_by_role("button",name="Refresh from Chrome").click()
        assert page.evaluate("sent.pop().method") == "captureOwner"
        page.set_viewport_size({"width":940, "height":610})
        assert page.evaluate("main.scrollWidth<=main.clientWidth")
        snap("compact")
        assert not page.evaluate("sent.length")
        assert not errors, errors
        print("PASS automatic profile status, evidence, AI retry, optional refinement and account identity states")
        browser.close()


if __name__ == "__main__":
    main()
