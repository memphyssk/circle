"""Offline source subscriber and draft handoff against the Mac page and WK bridge."""
import os
from pathlib import Path

from playwright.sync_api import sync_playwright

base = Path(__file__).resolve().parents[1]
mock = """
window.sent = [];
window.fixture = {
  Live:true, Day:'2026-12-17', Config:{AI:true, Account:'https://www.linkedin.com/in/fixture/',Connected:true},
  Overnight:{Edition:{}}, Sources:{Records:[],Fresh:0}, Overnight:{Weekly:false,Edition:{}}
};
window.webkit={messageHandlers:{circle:{postMessage:async msg=>{
 if(msg.method==='state')return structuredClone(fixture);
 if(msg.method==='perspectives')return {counterpoint:'Make it smaller.',creative:'Try it in reverse.'};
 sent.push(msg);
 const p=msg.params;
 if(msg.method==='sourcesSubscribe'){
    const id=p.Kind;
    fixture.Sources.Records.push({ID:id,Kind:id,Title:id+' fixture',URL:p.URL,At:1785912345000,Count:1});
    fixture.Sources.Fresh++;
 }
 if(msg.method==='sourcesKeep') fixture.Sources.Records.find(r=>r.ID===p.ID).AutoSince=0;
 if(msg.method==='sourcesMute'){
    fixture.Sources.MutedFeeds=[fixture.Sources.Records.find(r=>r.ID===p.ID).URL];
    fixture.Sources.Records=fixture.Sources.Records.filter(r=>r.ID!==p.ID);
 }
 if(msg.method==='sourcesUnmute') fixture.Sources.MutedFeeds=[];
 if(msg.method==='sourcesReddit'){
   fixture.RedditAccess=p.Clear?null:{ClientID:p.ClientID,Username:p.Name};
 }
 if(msg.method==='sourcesShow'){
    return {...fixture.Sources.Records.find(r=>r.ID===p.ID),Items:[
      {title:'How queues fail',summary:'Queue <b>release</b> notes.',url:'https://brief.substack.com/p/queues',source:p.ID,published:'2026-12-16T02:11:00Z'}
    ]};
 }
 return true;
}}}};
"""

def check():
    with sync_playwright() as driver:
        browser = (driver.webkit.launch(headless=True) if os.getenv("WEBKIT")
                   else driver.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"),headless=True))
        page = browser.new_page(viewport={"width":940, "height":640})
        errors = []
        page.on("pageerror", lambda err: errors.append(str(err)))
        page.route("http**/*", lambda route: route.abort())
        page.set_default_timeout(4000)
        page.add_init_script(mock + (base / 'Mac/Bridge.js').read_text())
        page.goto((base / 'web/index.html').as_uri())
        page.wait_for_selector("#rail .nav")
        page.evaluate("go('sources')")
        page.locator(".br-edition summary").wait_for()
        dialog=page.locator("#modal")
        # A document import sends the entire file for extraction. Distinguish
        # the hosted workspace from a local engine before a file is selected.
        for online in [False, True]:
            page.evaluate("online=>{fixture.Config.WorkspaceURL=online?'https://workspace.example':'';return refresh(true)}",online)
            page.get_by_role('button',name='Import file',exact=True).click()
            assert ("uploads the entire selected file" in dialog.inner_text()) == online
            dialog.get_by_label('File type').select_option('Telegram')
            assert 'local snapshots' not in dialog.inner_text()
            dialog.get_by_role('button',name='Close',exact=True).click()
            assert not page.evaluate("sent.some(m=>m.method==='sourcesBegin')")
        def snap(name):
            if os.getenv("SNAPS"):
                page.screenshot(path=str(Path(os.getenv("SNAPS")) / (name+".png")))
        for source,address in [("YouTube","@GoogleDevelopers"),("Reddit","r/programming"),("Substack","brief.substack.com")]:
            page.get_by_role("button", name="Follow "+source,exact=True).click()
            assert dialog.locator("select").input_value()==source
            field=dialog.locator(".field input").first
            field.fill(address)
            if source=="Reddit":
                dialog.get_by_text("Set up Reddit API access",exact=True).click()
                dialog.get_by_label("Installed app client ID").fill("client_demo")
                dialog.get_by_label("Developer username").fill("sample")
                dialog.get_by_text("Save access",exact=True).click()
                assert field.input_value()==address
                assert dialog.get_by_text("Manage Reddit API access").is_visible()
                snap("source-reddit")
            dialog.get_by_role("button",name="Subscribe",exact=True).click()
            page.locator(".sc-open",has_text=source+" fixture").wait_for()
            assert page.evaluate("sent.filter(m=>m.method==='sourcesSubscribe').at(-1).params.URL")==address
        assert page.evaluate("sent.filter(m=>m.method==='sourcesRefresh').length") == 3
        assert page.evaluate("sent.filter(m=>m.method==='sourcesRefresh').every(m=>m.params.Kind==='new')")
        page.evaluate("""async()=>{fixture.Sources.Records.push(
          {ID:"trial",Kind:"Substack",URL:"https://trial.substack.com/feed",Title:"Trial publication",AutoSince:Date.now(),Until:Date.now()+604800000,At:Date.now(),Count:1},
          {ID:"pin",Kind:"Substack",URL:"https://pin.substack.com/feed",Title:"Pinned publication",AutoSince:Date.now(),Until:Date.now()+604800000,At:Date.now(),Count:1}
        );await refresh(true)}""")
        page.locator(".sc-open",has_text="Pinned publication").click()
        dialog.get_by_role("button",name="Keep permanently").click()
        page.locator(".sc-open",has_text="Pinned publication").get_by_text("Substack · Public subscription",exact=True).wait_for()
        snap("source-screen")
        page.get_by_role("button",name="Mute Trial publication",exact=True).click()
        page.get_by_text("Muted sources (1)",exact=True).click()
        page.get_by_role("button",name="Unmute",exact=True).click()
        page.wait_for_function("fixture.Sources.MutedFeeds.length===0")
        assert page.evaluate("sent.filter(m=>m.method==='sourcesUnmute').at(-1).params.URL")== "https://trial.substack.com/feed"
        page.locator(".sc-open",has_text="Substack fixture").click()
        assert dialog.locator(".sc-entry b").count()==0
        dialog.get_by_text("Prepare post",exact=True).click()
        assert dialog.locator("#title").input_value()=="How queues fail"
        assert dialog.locator("#url").input_value()=="https://brief.substack.com/p/queues"
        assert dialog.locator("#summary").input_value()=="Queue <b>release</b> notes."
        assert not errors,errors
        browser.close()

if __name__=="__main__":
    check()
