"""Offline behavior of the two text proposals in Circle's real web UI."""
import os
from pathlib import Path
from playwright.sync_api import sync_playwright


def main():
    with sync_playwright() as pw:
        browser = (pw.webkit.launch() if os.environ.get("WEBKIT")
                   else pw.chromium.launch(executable_path=os.environ.get("CHROMIUM_PATH")))
        page = browser.new_page(viewport={"width": 1180, "height": 900})
        errors = []
        page.on("pageerror", lambda exc: errors.append(str(exc)))
        page.route("http**/*", lambda route: route.abort())
        page.set_default_timeout(5000)
        page.add_init_script("""
            window.sent = [];
            window.fixture = {
              Live:true, Day:'2026-12-16', Posts:0, XPosts:0, Config:{}, Agent:{}, Mission:{}, Radar:{}, Scout:{}, Research:{},
              Interview:{Stage:'waiting'}, Astra:{Enabled:false}, Total:0
            };
            window.circle = {
              call: async (method,params) => {
                if (method === 'state') return structuredClone(fixture);
                sent.push({method,...params});
                if(method==="perspectives"){
                  await new Promise(resolve=>setTimeout(resolve,140));
                  if(window.failure)throw Error("Writer unavailable");
                  return {counterpoint:"I'd test the release on a Friday.",creative:"What would the support queue say?"};
                }
                return true;
              },
              voice: async()=>({}), getLoginEnabled: async()=>false
            };
        """)
        page.goto((Path(__file__).resolve().parents[1] / "web/index.html").as_uri())
        page.locator(".start-head").wait_for()
        page.evaluate("""()=>{
          go("interview");
          fixture.Config={Account:"https://www.linkedin.com/in/fixture/",Connected:true,XAccount:"https://x.com/fixture",XConnected:true,AI:true};
          fixture.Interview={Ready:true,Stage:"complete",DeepAt:1,Reading:{Summary:"Write about releases."},Network:"linkedin",
            Rev:3,Count:1,Questions:[{ID:"opinions",Text:"What would you test?",Label:"Point of view",Kind:"Challenge",PublicAllowed:true}]};
          fixture.Amplify={Writer:true,Sources:[{ID:"123",Name:"Ada Davis",Text:"How should we test a release?",At:1,Kind:"post"}]};
          applyWorkspace(structuredClone(fixture),true);
        }""")
        page.wait_for_timeout(700)
        assert not page.evaluate("sent.length"), page.evaluate("sent")
        page.locator(".iv-interview > summary").click()
        text = page.locator("#iv-answer-opinions")
        text.fill("My own answer.")
        choices = page.locator(".pv-choice")
        choices.first.wait_for()
        assert text.input_value() == "My own answer."
        assert page.evaluate("sent[0].ID==='opinions'&&sent[0].Rev===3&&sent[0].Kind==='interview'")
        choices.first.click()
        assert text.input_value() == "I'd test the release on a Friday."
        assert not page.locator(".iv-check input").first.is_checked()
        page.get_by_role("button", name="Undo", exact=True).click()
        assert text.input_value() == "My own answer."
        choices.last.click()
        assert text.input_value() == "What would the support queue say?"
        page.evaluate("render()")
        choices.last.wait_for()
        assert page.evaluate("sent.length===1")
        assert text.input_value() == "What would the support queue say?"
        page.get_by_role("button", name="New pair", exact=True).click()
        choices.last.wait_for()
        assert page.evaluate("sent[1].Feedback.includes('support queue')")
        page.evaluate("go('amplify')")
        page.locator(".am-source").first.click()
        choices.first.wait_for()
        assert page.evaluate("sent.at(-1).Amplify.Sources[0]==='123'")
        choices.first.click()
        assert page.locator(".am-compose textarea").input_value().startswith("I'd test")
        page.evaluate("makePost({title:'Sales demo',summary:'Source detail.'})")
        page.locator('#modal .pv-choice').last.wait_for()
        page.locator('#modal .pv-choice').last.click()
        assert page.locator('#summary').input_value().startswith('Source detail.\n\nWhat')
        page.locator('#modal .pv-choice').first.click()
        assert page.locator('#summary').input_value() == "Source detail.\n\nI'd test the release on a Friday."
        page.locator('#modal [data-a="destination"][data-val="x"]').click()
        page.locator('#modal .pv-choice').last.wait_for()
        assert page.evaluate("sent.at(-1).Network==='x'")
        page.evaluate("""()=>{
          modal.close(); go('strategy'); window.failure=true;
        }""")
        page.get_by_role("button", name="Opinions", exact=True).click()
        page.locator("#view .pv-status", has_text="Writer unavailable").wait_for()
        page.evaluate("window.failure=false")
        page.locator("#view .pv-offer").get_by_role("button", name="Retry").click()
        page.locator("#view .pv-choice").last.click()
        assert page.locator("[data-opinion]").input_value().startswith("What")
        page.evaluate("s.Formats={Kinds:[{ID:'case',Title:'Case study'}]};go('formats')")
        page.locator('#view [data-field=headline] .pv-choice').first.click()
        page.locator('#view [data-field=audience] .pv-choice').last.click()
        page.locator('#view [data-field=angle] .pv-choice').last.click()
        assert page.evaluate("""sent.some(v=>v.Kind==='angle'&&v.Title.startsWith("I'd test"))""")
        page.evaluate("go('opportunities')")
        page.locator(".oh-tab",has_text="Private backlog").click()
        page.locator('#view [data-field=backlog] .pv-choice').first.click()
        page.locator('#view [data-field=benefit] .pv-choice').last.click()
        assert page.locator(".oh-add textarea").input_value().startswith("What")
        assert page.evaluate("sent.every(v=>v.method==='perspectives')")
        page.evaluate("s.Paused=true;applyWorkspace(s,true)")
        assert not page.locator(".pv-offer").count()
        assert not errors, errors
        browser.close()
        print("Perspective UI checks passed")


if __name__ == "__main__":
    main()
