"""Offline review of a recommended person in X and LinkedIn replies."""
import os
from pathlib import Path
from playwright.sync_api import sync_playwright, expect


base = Path(__file__).resolve().parents[1]
mock = """
window.actions=[];
const li='https://www.linkedin.com/in/sample/';
const common={Status:'review',Rev:1,Name:'Taylor',Alt:'',Comment:'',URL:'',Title:'SIMD advice',
 Target:'Who knows how to measure SIMD latency?'};
window.fixture={Live:true,Day:'2026-12-17',Total:2,
 Config:{Account:li,XAccount:'https://x.com/fixture',AI:true,Connected:true,XConnected:true,Auto:true,Posts:1,XPosts:1,Write:true},
 Review:{Order:['1','2'],Plan:{Time:'09:00',Mode:'full',Minutes:5,Goal:'Reach and engagement across my network'}},
 Cards:[
  {...common,ID:'1',Kind:'comment',Network:'x',Account:'https://x.com/fixture',Source:'X',Body:'Try @maya for SIMD.',
    Referral:{Name:'maya',Profile:'https://x.com/maya',Source:'https://x.com/maya/status/125',
     Why:'Maya benchmarked SIMD <img src=unsafe>',Excerpt:'Latency < 5ms & consistent.',BaseBody:'Try running this on ARM.'}},
  {...common,ID:'2',Kind:'reply',Account:li,Source:'LinkedIn',Body:'Ask @Morgan Reed.',
    Referral:{Name:'Morgan Reed',Profile:'https://www.linkedin.com/in/morgan-reed/',Why:'Morgan ran latency trials.',
     Source:'https://www.linkedin.com/feed/update/urn:li:activity:125/',Excerpt:'I ran the trials.'}}
 ]};
window.webkit={messageHandlers:{circle:{postMessage:async msg=>{
 if(msg.method==='state')return structuredClone(fixture);
 if(msg.method==='loginStatus')return false;
 actions.push(msg);
 if(msg.method==='removeReferral')Object.assign(fixture.Cards[0],{Rev:2,Referral:null,Body:fixture.Cards[0].Referral.BaseBody});
 return true;
}}}};
"""

with sync_playwright() as pw:
    browser = pw.webkit.launch(headless=True) if os.getenv("WEBKIT") else pw.chromium.launch(
        executable_path=os.getenv("CHROMIUM_PATH"), headless=True)
    page = browser.new_page(viewport={"width": 980, "height": 680})
    page.set_default_timeout(4500)
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.route("http**/*", lambda route: route.abort())
    page.add_init_script(mock + (base / "Mac/Bridge.js").read_text())
    page.goto((base / "web/index.html").as_uri())
    note = page.locator(".paper .referral-note")
    remove = note.get_by_role("button", name="Remove recommendation")
    expect(page.locator(".paper .postbody")).to_have_text("Try @maya for SIMD.")
    expect(note).to_contain_text("Recommending @maya")
    expect(note).to_contain_text("Maya benchmarked SIMD <img src=unsafe>")
    expect(note.locator("img")).to_have_count(0)
    note.locator("summary").click()
    expect(note.locator("details")).to_contain_text("Latency < 5ms & consistent.")
    assert note.evaluate("el=>el.scrollWidth<=el.clientWidth")
    for label in ["View profile", "View source"]:
        note.get_by_role("button", name=label).click()
    assert page.evaluate("actions.filter(m=>m.op==='openExternal').map(m=>m.url)") == [
        "https://x.com/maya", "https://x.com/maya/status/125"]

    page.locator(".foot [data-a=pick]").click()
    page.locator("[data-a=batch]").click()
    expect(page.locator(".batchDetail>summary")).to_contain_text("Recommending @maya")
    page.locator(".batchDetail>summary").click()
    expect(page.locator(".batchDetail .referral-note")).to_contain_text("Maya benchmarked SIMD")
    expect(page.locator(".batchDetail [data-a=removeReferral]")).to_have_count(0)
    page.keyboard.press("Escape")
    remove.click()
    expect(page.locator(".paper .postbody")).to_have_text("Try running this on ARM.")
    expect(note).to_have_count(0)
    expect(page.locator('.foot[data-revision="2"] [data-a=approve]')).to_be_enabled()
    expect(page.locator("[data-a=batch]")).to_have_count(0)
    assert page.evaluate("actions.filter(m=>m.method==='removeReferral').map(m=>m.params)") == [
        {"Live": True, "ID": "1", "Rev": 1}]

    page.locator('.item[data-val="2"]').click()
    expect(note).to_contain_text("Recommending @Morgan Reed")
    expect(note.locator(".link")).to_have_count(2)
    page.locator(".foot [data-a=edit]").click()
    expect(page.locator("#feedback")).to_have_value("")
    page.keyboard.press("Escape")
    page.evaluate("""()=>{fixture.Revising='2';fixture.Cards[1].Referral.Source='javascript:alert(1)';return refresh(true)}""")
    expect(page.locator(".revising")).to_be_visible()
    expect(note.locator(".link")).to_have_count(1)
    expect(remove).to_have_count(0)
    page.evaluate("""()=>{fixture.Revising='';fixture.Cards[1].Status='approved';return refresh(true)}""")
    page.locator('.item[data-val="2"]').click()
    expect(note).to_contain_text("Morgan ran latency trials.")
    expect(remove).to_have_count(0)
    assert not page.evaluate("actions.some(m=>['approve','batch','revise','edit'].includes(m.method))")
    assert not errors, errors
    browser.close()
