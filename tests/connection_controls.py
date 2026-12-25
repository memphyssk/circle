"""Mac Settings with simulated Chrome page reports, offline."""
import json
import os
from pathlib import Path
from playwright.sync_api import sync_playwright


def main():
    version = json.loads((Path(__file__).resolve().parents[1] / "Extension/manifest.json").read_text())["version"]
    with sync_playwright() as pw:
        browser = (pw.webkit.launch(headless=True) if os.getenv("WEBKIT")
                   else pw.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"), headless=True))
        page = browser.new_page(viewport={"width": 1220, "height": 850})
        errors = []
        page.on("pageerror", lambda err: errors.append(str(err)))
        page.set_default_timeout(4000)
        page.route("http**/*", lambda route: route.abort())
        page.add_init_script("""
            window.sent = [];
            window.fixture = {Live:true, Day:'2026-12-16', Config:{CircleVersion:__VERSION__}};
            window.circle = {
              call: async (method,params) => {
                if (method === 'state') return structuredClone(fixture);
                sent.push({method,...params});
                if (method === 'install') fixture.Config.Registered = true;
                if (method === 'browserTab' && !fixture.Config.Bridge) throw Error('Open Circle Bridge');
                return true;
              },
              openChrome: async site => sent.push({method:'openChrome',site}),
              getLoginEnabled: async()=>false
            };
            window.report = patch => {
              Object.assign(fixture.Config, patch);
              dispatchEvent(new CustomEvent('circle-event', {detail:{event:'changed'}}));
            };
        """.replace("__VERSION__", json.dumps(version)))
        page.goto((Path(__file__).resolve().parents[1] / "web/index.html").as_uri())
        page.wait_for_selector(".start")
        page.evaluate("go('settings')")
        li = page.locator('[data-site="linkedin"]')
        x = page.locator('[data-site="x"]')

        def snap(name):
            if os.getenv("SNAPS"):
                page.screenshot(path=str(Path(os.getenv("SNAPS")) / (name + ".png")))

        snap("setup")
        for panel, site, key in [(li, "LinkedIn", "linkedin"), (x, "X", "x")]:
            panel.get_by_role("button", name="Connect " + site).click()
            assert page.evaluate("sent.splice(0)") == [
                {"method": "install", "Live": True}, {"method": "openChrome", "site": key}]
        assert not li.get_by_role("button", name="Check now").count()
        page.evaluate("""report({Bridge:true,BridgeSession:1,Version:'0.12.0',LinkedInState:'unidentified',
            XState:'unavailable',XAccount:'https://x.com/fixture'})""")
        upgrade = page.get_by_text(f"Update Circle Bridge to {version}", exact=False)
        upgrade.wait_for()
        assert not x.get_by_role("button", name="Connect X").count()
        assert not li.get_by_role("button", name="Retry detection").count()
        page.evaluate("report({Version:'65535.65535.65535'})")
        page.get_by_text("Update Circle on your Mac to 65535.65535.65535", exact=False).wait_for()
        assert not upgrade.count()
        page.evaluate("report({Version:'0.24.0'})")
        page.get_by_text(f"Circle {version} · Bridge 0.24.0", exact=True).wait_for()
        upgrade.wait_for()
        assert not x.get_by_role("switch", name="Keep X tab open").count()
        assert not li.get_by_role("button", name="Retry detection").count()
        page.evaluate("""report({Bridge:true,BridgeSession:1,Version:fixture.Config.CircleVersion,LinkedInState:'signedOut',
            XState:'missing',LinkedInKeep:true,XKeep:false,LastProbe:Math.floor(Date.now()/1000)})""")
        page.get_by_text(f"Circle {version} · Bridge {version}", exact=True).wait_for()
        assert not upgrade.count()
        assert x.get_by_role("switch", name="Keep X tab open").is_enabled()
        li.get_by_text("Sign-in needed").wait_for()
        x.get_by_text("Tab closed").wait_for()
        page.get_by_text("Circle uses a separate Chrome window", exact=False).wait_for()
        nav = page.locator(".cs-navigator")
        nav.get_by_text("OpenAI needed").wait_for()
        assert "Allow AI screenshots" in nav.inner_text()
        snap("unpaired")
        li.get_by_role("button", name="Sign in to LinkedIn").click()
        assert page.evaluate("sent.at(-1)") == dict(method="browserTab", Site="linkedin", Action="open", Enabled=False, Live=True)
        x.get_by_role("switch", name="Keep X tab open").check()
        assert page.evaluate("sent.at(-1)") == dict(method="browserTab", Site="x", Action="keep", Enabled=True, Live=True)
        # A tab response arrives after the command has returned.
        page.evaluate("report({XKeep:true,XState:'loading'})")
        x.get_by_text("Loading tab").wait_for()
        assert x.get_by_role("switch", name="Keep X tab open").is_checked()
        x.get_by_role("button", name="Check now").click()
        assert page.evaluate("sent.at(-1)") == dict(method="browserTab", Site="x", Action="check", Enabled=False, Live=True)
        # A saved X pairing can briefly lose its identity while a different
        # LinkedIn account is still being discovered. Neither is a reconnect.
        page.evaluate("report({LinkedInState:'unidentified',XState:'unavailable'})")
        li.get_by_text("Profile unverified").wait_for()
        x.get_by_text("Paired", exact=True).wait_for()
        x.get_by_text("Tab unavailable").wait_for()
        snap("saved")
        page.evaluate("""fixture.Astra={Busy:true,Label:'Local templates',Accounts:[]};
                      report({WorkspaceURL:'https://workspace.example',NavigatorEnabled:false})""")
        page.get_by_text("Checking OpenAI account", exact=True).wait_for()
        login = page.get_by_role("button", name="Continue with ChatGPT")
        assert login.is_disabled()
        assert not page.get_by_role("button", name="Verify and use API writing").count()
        page.evaluate("fixture.Astra.Busy=false;report({})")
        page.get_by_text("Checking OpenAI account", exact=True).wait_for(state="hidden")
        login.click()
        assert page.evaluate("sent.at(-1)") == dict(method="astraLogin", ID="", Live=True)
        page.evaluate("delete fixture.Astra;report({WorkspaceURL:''})")
        for term in ["Page visible", "Page unreadable", "Connect X", "Check page", "View Profile", "Reload the feed"]:
            assert term not in li.inner_text() + x.inner_text()
        li.get_by_role("button", name="Retry detection").click()
        assert page.evaluate("sent.at(-1)") == dict(method="browserTab", Site="linkedin", Action="check", Enabled=False, Live=True)
        page.evaluate("""report({LinkedInState:'discovering',XState:'noAccess',
            NavigatorEnabled:true,NavigatorSite:'linkedin',NavigatorStep:2,
            NavigatorStatus:'Checking <b>profile</b> controls',NavigatorVision:false})""")
        li.get_by_text("Finding profile").wait_for()
        nav.get_by_text("LinkedIn · Step 2 · Text and controls").wait_for()
        assert "Checking <b>profile</b> controls" in nav.inner_text()
        assert not nav.locator("b").count()
        assert "approval" in nav.inner_text() and "credits" in nav.inner_text()
        x.get_by_text("Site access needed").wait_for()
        assert "allow access to x.com" in x.inner_text()
        assert not x.get_by_role("button", name="Show tab").count()
        page.evaluate("report({XState:'noScript',NavigatorVision:true,NavigatorStep:3,NavigatorStatus:'Looking for the profile menu'})")
        x.get_by_text("Bridge didn’t load").wait_for()
        nav.get_by_text("LinkedIn · Step 3 · Text and screenshot").wait_for()
        snap("navigator")
        page.evaluate("report({NavigatorPublishing:true,NavigatorVision:false,NavigatorSite:'x',NavigatorStep:8,NavigatorStatus:'Checking the audience'})")
        nav.get_by_text("X · Step 8 of 16 · Publishing").wait_for()
        nav.get_by_text("Checking the audience").wait_for()
        page.evaluate("report({NavigatorVerifying:true,NavigatorStep:9,NavigatorStatus:'Checking previous attempt'})")
        nav.get_by_text("X · Step 9 · Verifying delivery").wait_for()
        page.evaluate("report({NavigatorPublishing:false,NavigatorVerifying:false,NavigatorFeedProgress:true,NavigatorStep:2,NavigatorStatus:'Reading more'})")
        nav.get_by_text("X · Step 2 of 6 · Text and controls").wait_for()
        page.evaluate("report({NavigatorFeedProgress:false,NavigatorPublishing:false,NavigatorStep:0,NavigatorStatus:''})")
        assert not x.get_by_role("button", name="Connect X").count()
        page.evaluate("""report({LinkedInState:'ready',Observed:'https://www.linkedin.com/in/fixture/',
                                  XState:'ready',XObserved:'https://x.com/fixture',XAccount:'',
                                  NavigatorVision:false,NavigatorSite:'',NavigatorStep:0,NavigatorStatus:''})""")
        li.get_by_text("Profile detected").wait_for()
        assert not nav.locator(".cs-navigation-progress").count()
        snap("visible")
        li.get_by_role("button", name="Show tab").click()
        pair = li.get_by_role("button", name="Pair this profile")
        assert pair.is_enabled()
        li.get_by_role("switch", name="Enable approved LinkedIn actions").uncheck()
        x.get_by_role("button", name="Check now").click()
        page.evaluate("report({XState:'conflict',XObserved:''})")
        x.get_by_text("Multiple profiles").wait_for()
        assert pair.is_enabled()
        assert not li.get_by_role("switch", name="Enable approved LinkedIn actions").is_checked()
        page.evaluate("report({Observed:'https://www.linkedin.com/in/other/'})")
        li.get_by_text("Detected · https://www.linkedin.com/in/other/").wait_for()
        assert pair.is_enabled()
        # Pairing options belong to the displayed profile and tab session.
        actions = li.get_by_role("switch", name="Enable approved LinkedIn actions")
        assert actions.is_checked()
        actions.uncheck()
        page.evaluate("document.activeElement.blur();report({BridgeSession:2,XState:'sleeping'})")
        x.get_by_text("Tab asleep").wait_for()
        assert actions.is_checked()
        assert pair.is_enabled()
        page.evaluate("report({Account:'https://www.linkedin.com/in/fixture/',XState:'unavailable'})")
        x.get_by_text("Tab unavailable").wait_for()
        li.get_by_text("Profile mismatch").wait_for()
        assert not pair.count()
        page.evaluate("""report({Observed:fixture.Config.Account,Connected:true,Write:true,
          XState:'ready',XObserved:'https://x.com/fixture',XAccount:'https://x.com/fixture',XConnected:true})""")
        li.get_by_text("Live approvals").wait_for()
        x.get_by_text("Read only").wait_for()
        snap("paired")
        page.set_viewport_size({"width": 940, "height": 650})
        assert page.evaluate("main.scrollWidth <= main.clientWidth")
        snap("compact")
        assert not page.evaluate("sent.some(p => ['pair','pairX','read','readX'].includes(p.method))")
        assert not errors, errors
        print("Chrome connection controls and asynchronous account reports passed.")
        browser.close()


if __name__ == "__main__":
    main()
