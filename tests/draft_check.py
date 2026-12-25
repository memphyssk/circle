"""Read-only local editor snapshots in the Mac review window. No live sends."""
from pathlib import Path
import os
from playwright.sync_api import sync_playwright, expect

base = Path(__file__).resolve().parents[1]
mock = r"""
const common={Day:'2026-12-17',Rev:4,Kind:'comment',Comment:'',Body:'Other text on the card',Status:'failed',
 Title:'Reply to Robin',Name:'Robin',CanRetry:true,Result:'Stopped at step 4.'};
window.fixture={Live:true,Day:common.Day,Config:{XAccount:'https://x.com/fixture',XWrite:true,XConnected:true},
 Total:2,DraftChecks:{a:2,b:1},Cards:[
  {...common,ID:'a',Network:'x',URL:'https://x.com/person/status/123'},
  {...common,ID:'b',Status:'sending',Title:'Second draft',Network:''}]};
window.readings=[{Step:3,Visible:'',EnteredByCircle:false,FreshRead:true,Action:'insert'},
 {Step:4,Visible:'\n  a <img src=no> &  b\nc ',Alternate:'a & b',EnteredByCircle:true,Insertions:1,
  FreshRead:true,Action:'stop',Reason:'Unexpected <b>text</b>',Source:'https://private.invalid/'}];
window.calls=[];
document.execCommand=cmd=>{if(cmd==='copy'){window.copied=document.activeElement.value;return true}};
window.webkit={messageHandlers:{circle:{postMessage:async msg=>{
 if(msg.method==='state')return structuredClone(fixture);
 if(msg.method==='loginStatus')return false;
 calls.push(msg);
 if(msg.method!=='draftCheck')throw Error('Unexpected request');
 if(window.fail)throw Error('private underlying error');
 if(window.delay)await new Promise(r=>window.resolveCheck=r);
 if(msg.params.ID==='b')return {Site:'linkedin',Format:'comment',Approved:'Second',
  Readings:[{Step:1,Visible:null,EnteredByCircle:false,FreshRead:false,Action:'observe'}]};
 return {Site:'x',Format:'comment',Approved:'a  b\nc ',Readings:structuredClone(readings),
  URL:'https://private.invalid/',Credential:'private'};
}}}};
"""

with sync_playwright() as pw:
    browser = (pw.webkit.launch(headless=True) if os.getenv("WEBKIT")
               else pw.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"), headless=True))
    page = browser.new_page(viewport={"width": 950, "height": 640})
    page.set_default_timeout(3900)
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.route("http**/*", lambda route: route.abort())
    page.add_init_script(mock + (base / "Mac/Bridge.js").read_text())
    page.goto((base / "web/index.html").as_uri())
    page.locator('.item[data-val="a"]').click()
    inspect = page.get_by_role("button", name="Inspect draft")
    expect(inspect).to_be_visible()
    assert page.evaluate("calls.length") == 0
    inspect.click()
    panel = page.locator(".draft-check")
    copy = panel.get_by_role("button", name="Copy comparison")
    reload = panel.get_by_role("button", name="Refresh")
    step = panel.get_by_label("Agent step")
    expect(copy).to_be_enabled()
    assert page.evaluate("calls[0].params") == {"ID": "a", "Rev": 4, "Live": True}
    assert panel.locator("pre").all_text_contents() == ["a  b\nc ", "\n  a <img src=no> &  b\nc ", "a & b"]
    expect(panel.locator("img,b")).to_have_count(0)
    expect(panel).to_contain_text("Unexpected <b>text</b>")
    expect(panel).to_contain_text("Circle entered text once")
    expect(panel).to_contain_text("Copies the actual")
    assert page.evaluate("window.copied") is None
    copy.click()
    copied = page.evaluate("window.copied")
    assert "\n  a <img src=no> &  b\nc " in copied and "a & b" in copied and "Step 4" in copied
    assert "private" not in copied and "Other text" not in copied and "https://" not in copied
    step.select_option(label="Step 3")
    expect(panel).to_contain_text("Circle had not entered text")
    assert panel.locator("pre").all_text_contents() == ["a  b\nc ", "Empty"]
    page.evaluate("window.fail=true")
    reload.click()
    expect(panel).to_contain_text("unavailable")
    expect(copy).to_be_disabled()
    page.evaluate("""() => {
        window.fail=false;
        readings.push({Step:5,Visible:"new",Source:"Draft.js text blocks",EnteredByCircle:true,
                       Insertions:2,FreshRead:true,Action:"pending"});
    }""")
    reload.click()
    expect(copy).to_be_enabled()
    expect(panel).to_contain_text("Circle entered text 2 times")
    expect(panel).to_contain_text("Draft.js text blocks")
    expect(panel).to_contain_text("new")
    assert panel.evaluate("e=>e.scrollWidth<=e.clientWidth+1")
    page.keyboard.press("Escape")
    expect(panel).to_have_count(0)
    expect(page.get_by_role("button", name="Retry reply")).to_be_visible()

    page.locator('.item[data-val="b"]').click()
    inspect.click()
    expect(panel).to_contain_text("Editor unavailable")
    expect(step).to_be_disabled()
    page.evaluate("fixture.Cards[1].Status='failed';window.refresh()")
    expect(panel).to_be_visible()
    page.evaluate("fixture.Cards[1].Rev++;window.refresh()")
    expect(panel).to_have_count(0)

    page.evaluate("window.delay=true")
    inspect.click()
    page.wait_for_function("!!window.resolveCheck")
    page.evaluate("fixture.DraftChecks={};window.refresh()")
    expect(panel).to_have_count(0)
    page.evaluate("window.resolveCheck()")
    expect(inspect).to_have_count(0)
    assert page.evaluate("calls.every(c=>c.method==='draftCheck')")
    assert not errors, errors
    browser.close()
    print("Draft inspection, refresh, scoped copy, revision changes and late responses passed")
