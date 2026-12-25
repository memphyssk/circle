"""Verify cloud controls, story handoff and edited Substack drafts offline."""
from pathlib import Path
import os
from playwright.sync_api import sync_playwright
base=Path(__file__).resolve().parents[1]
mock="""
window.sent=[];
window.fixture={Live:true,Day:'2026-12-17',Cards:[],Total:0,Config:{AI:true},
 Backup:{Enabled:true,URL:'https://sample.up.railway.app'},Sources:{Records:[]},
 Overnight:{Enabled:true,Checked:Date.now(),Feeds:3,Failed:1,Stories:[{title:"A new telescope",source:"News",summary:"A hydrogen line",published:new Date().toISOString(),url:"https://example.org/telescope"}],
 Edition:{Created:Date.now(),Title:'A weekly note',Body:'An initial draft',Rev:3,Posts:2}}};
window.webkit={messageHandlers:{circle:{postMessage:async msg=>{
 if(msg.method==='state')return structuredClone(fixture);
 sent.push(msg);
 const p=msg.params,n=fixture.Overnight;
 if(msg.method==='editionSave'){
  if(p.Rev!==n.Edition.Rev)throw Error('Stale draft');
  n.Edition.Title=p.Title;n.Edition.Body=p.Body;n.Edition.Rev++;
 }
 if(msg.method==='editionAuto')n.Weekly=p.Enabled;
 if(msg.method==='overnightOptions'){
  n.Enabled=p.Enabled;n.Channels=p.Allow;n.Private=p.Auto;
 }
 return true;
}}}};
"""
with sync_playwright() as pw:
    browser=pw.webkit.launch(headless=True) if os.getenv('WEBKIT') else pw.chromium.launch(executable_path=os.getenv('CHROMIUM_PATH'),headless=True)
    page=browser.new_page(viewport={"width":954,"height":670})
    errors=[]
    page.on("pageerror",lambda e:errors.append(str(e)))
    page.route("http**/*",lambda r:r.abort())
    page.set_default_timeout(4000)
    page.add_init_script(mock+(base/'Mac/Bridge.js').read_text())
    page.goto((base/'web/index.html').as_uri())
    page.wait_for_selector('#rail .nav')
    page.evaluate("openSettingsSection('cloud')")
    page.get_by_text("Overnight reading",exact=True).wait_for()
    page.get_by_role("switch",name="Include subscriptions").click()
    page.get_by_role("switch",name="Match my interests").click()
    page.get_by_role("button",name="Save reading settings").click()
    page.wait_for_function("fixture.Overnight.Private && fixture.Overnight.Channels")
    page.evaluate("go('today')")
    page.locator(".br-list summary").click()
    page.get_by_text("A new telescope",exact=True).click()
    assert page.evaluate("sent.some(r=>r.url==='https://example.org/telescope')")
    page.get_by_role("button",name="Review Substack draft").click()
    body=page.get_by_label("Newsletter body")
    body.fill("Edited offline")
    page.evaluate("refresh(true)")
    assert body.input_value()=="Edited offline"
    page.get_by_role("button",name="Save edits").click()
    page.wait_for_function("fixture.Overnight.Edition.Rev===4")
    page.get_by_role("button",name="Save text file").click()
    assert page.evaluate("sent.some(r=>r.op==='saveFile' && r.text.includes('Edited offline'))")
    page.get_by_role("button",name="Open Substack").click()
    assert page.evaluate("sent.some(r=>r.op==='openExternal' && r.url.startsWith('https://substack.com/'))")
    assert not errors,errors
    print("Overnight cloud options, reading, edits, export and Substack handoff passed.")
    browser.close()
