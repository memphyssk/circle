"""Offline desktop voice workflow using the packaged WK script bridge and a simulated recognizer."""
import os
from pathlib import Path
from playwright.sync_api import sync_playwright

base = Path(__file__).resolve().parents[1]
mock = """
window.sent = []; window.audio = [];
window.fixture = {
  Live:true, Day:'2026-12-16', Config:{AI:true,Account:'https://www.linkedin.com/in/fixture/',Connected:true},
  Interview:{Network:'linkedin',Ready:true,Stage:'complete',Pace:'one',Count:1,
    Reading:{Summary:"Designer."},DeepAt:1785912345000,
    Questions:[{ID:'goal',Kind:'Question',Text:'What do you want to do?',Label:'Your goal',PublicAllowed:true}]}
};
window.webkit={messageHandlers:{circle:{postMessage:async msg=>{
 if(msg.op==='voice'){
   audio.push(msg);
   if(msg.action==='start')return {phase:'permission'};
   if(msg.action==='cancel')return {phase:'closed'};
   if(msg.action==='stop')return {phase:'done',text:"Take your time."};
   if(window.rejectMic)return {phase:'done',error:'Allow microphone access.'};
   if(window.slow)return new Promise(done=>window.later=done);
   return {phase:'recording',text:'Take',local:true};
 }
 if(msg.op==='dictate')return false;
 if(msg.method==='state')return structuredClone(fixture);
 if(msg.method==='perspectives')return {counterpoint:'Make it smaller.',creative:'Try it in reverse.'};
 sent.push(msg);
 return true;
}}}};
"""

def main():
    with sync_playwright() as pw:
        browser = (pw.webkit.launch(headless=True) if os.getenv("WEBKIT")
                   else pw.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"), headless=True))
        page = browser.new_page(viewport={"width":940, "height":610}, locale="ru-RU")
        errors = []
        page.on("pageerror", lambda err: errors.append(str(err)))
        page.route("http**/*", lambda route: route.abort())
        page.set_default_timeout(4000)
        page.add_init_script(mock + (base / 'Mac/Bridge.js').read_text())
        page.goto((base / 'web/index.html').as_uri())
        page.wait_for_selector("#rail .nav")
        page.evaluate("go('interview')")
        page.locator(".iv-interview > summary").click()
        field = page.locator("#iv-answer-goal")
        record = page.locator(".iv-interview .cv-record")
        state = page.locator("#cv-recorder")
        transcript = state.locator("textarea")
        def snap(file):
            if os.environ.get("SNAPS"):
                page.screenshot(path=str(Path(os.getenv("SNAPS")) / (file + ".png")))
        assert page.evaluate("audio.length===0")
        assert record.count() == 1
        field.fill("Start here.")
        record.click()
        state.get_by_text("Listening", exact=True).wait_for()
        assert transcript.input_value() == "Take"
        assert not transcript.is_editable()
        assert field.input_value() == "Start here."
        snap('recorder')
        page.evaluate("refresh()")
        assert state.is_visible()
        state.locator(".cv-stop").click()
        assert transcript.is_editable()
        assert transcript.input_value() == "Take your time."
        transcript.fill("Fix <b>this</b>.")
        state.locator(".cv-more").click()
        state.get_by_text("Listening", exact=True).wait_for()
        state.locator(".cv-stop").click()
        state.locator(".cv-use").click()
        expected = "Start here. Fix <b>this</b>. Take your time."
        assert field.input_value() == expected
        assert page.evaluate("sent.length===0")
        assert not page.locator(".iv-check input").is_checked()
        page.evaluate("refresh(true)")
        assert field.input_value() == expected
        record.scroll_into_view_if_needed()
        snap('answer')
        page.evaluate("window.slow=true")
        record.click()
        page.wait_for_function("typeof window.later==='function'")
        page.keyboard.press("Escape")
        page.wait_for_function("audio.at(-1).action==='cancel'")
        page.evaluate("""() => {window.later({phase:"done",text:"stale"});window.slow=false}""")
        assert not state.count()
        assert field.input_value() == expected
        page.evaluate("window.rejectMic=true")
        record.click()
        state.get_by_text("Allow microphone access.").wait_for()
        state.locator(".cv-fallback").click()
        state.get_by_text("Enable Dictation", exact=False).wait_for()
        state.locator(".cv-cancel").click()
        page.evaluate("window.rejectMic=false")
        # Selected text is only replaced on explicit insertion.
        field.evaluate("e=>e.setSelectionRange(0,5)")
        record.click()
        state.get_by_text("Listening", exact=True).wait_for()
        state.locator(".cv-stop").click()
        transcript.fill("A"*1201)
        assert not state.locator(".cv-use").is_enabled()
        transcript.fill("End")
        state.get_by_text("Replace selection", exact=True).click()
        assert field.input_value() == "End" + expected[5:]
        assert page.evaluate("sent.length===0")
        # Amplify's actual perspective editor is created dynamically.
        page.evaluate("""()=>{
          fixture.Amplify={Writer:true,Sources:[{ID:'1',Kind:'post',Text:'An idea.',Name:'Sam',Topic:'Ideas',At:Date.now()}]};
          return refresh(true).then(()=>go("amplify"))
        }""")
        page.locator(".am-source").first.click()
        angle = page.locator(".am-compose textarea")
        angle.wait_for()
        page.locator(".am-compose .cv-record").click()
        state.get_by_text("Listening", exact=True).wait_for()
        state.locator(".cv-stop").click()
        state.locator(".cv-use").click()
        assert angle.input_value()=="Take your time."
        page.wait_for_timeout(500)
        snap('angle')
        # A forced redraw drops the ongoing capture instead of using a stale target.
        page.locator(".am-compose .cv-record").click()
        page.evaluate("refresh(true)")
        page.wait_for_function("audio.at(-1).action==='cancel'")
        assert angle.input_value()=="Take your time."
        assert not state.count()
        # Recording in a composer leaves its modal and unpublished draft open.
        page.evaluate("makePost()")
        page.locator("#modal .cv-record").last.click()
        state.get_by_text("Listening", exact=True).wait_for()
        state.locator(".cv-stop").click()
        state.locator(".cv-use").click()
        assert page.locator("#modal").is_visible()
        assert page.locator("#summary").input_value()=="Take your time."
        assert not page.evaluate("sent.length")
        assert not errors, errors
        print("PASS voice recording, cancel, editable transcript, length, selection, interview, Amplify and composer.")
        browser.close()

if __name__=="__main__":
    main()
