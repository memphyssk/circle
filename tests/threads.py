"""Threads account and approval UI. All native calls stay in this fixture."""
import os
from pathlib import Path
from playwright.sync_api import sync_playwright

base = Path(__file__).resolve().parents[1]
script = """
window.ops=[];
window.workspace={Live:true,Config:{},Threads:{},Day:"2026-12-17",Cards:[],Total:0};
window.webkit={messageHandlers:{circle:{postMessage:async msg=>{
 const {method,params}=msg;
 const w=workspace;
 if(method==="state")return structuredClone(w);
 ops.push([method,params]);
 if(method==="threadsConnect"){
   w.Threads={Connected:true,Username:"fixture",Daily:params.Auto,Posts:0};
 }
 if(method==="threadsDaily")w.Threads.Daily=params.Auto;
 if(method==="threadsCompose"){
   w.Cards.push({Network:"threads",Name:"@fixture",Account:"1234",Body:params.Body,Rev:1,
     Kind:"post",Title:"Test draft",Status:"review",ID:"t1",Comment:"",Alt:"",Source:"Your draft"});
   w.Total=1;w.Threads.Posts++;
 }
 if(method==="revise"){
   if(params.Body||params.Feedback!=="Make the question punchier")throw Error("Wrong adjustment");
   w.Cards[0].Rev++;w.Cards[0].Body="What if we could replace this form with a single sentence?"
 }
 if(method==="threadsDisconnect")w.Threads={};
 return true;
}}}};
"""
def main():
    with sync_playwright() as pw:
        browser = pw.webkit.launch() if os.getenv('WEBKIT') else pw.chromium.launch(executable_path=os.getenv('CHROMIUM_PATH'))
        page = browser.new_page(viewport={"width": 982, "height": 690})
        page.set_default_timeout(3000)
        errors=[]
        page.on("pageerror", lambda e: errors.append(str(e)))
        page.route("http**/*", lambda route: route.abort())
        page.add_init_script(script+(base/'Mac/Bridge.js').read_text())
        page.goto((base/'web/index.html').as_uri())
        page.wait_for_selector("#rail .nav")
        page.evaluate("go('settings')")
        panel=page.locator("#threads-settings")
        panel.get_by_text("Connect Threads",exact=True).click()
        panel.locator('input[type=password]').fill('test-token')
        panel.get_by_text("Verify & connect",exact=True).click()
        panel.get_by_text("@fixture",exact=True).wait_for()
        assert not panel.locator('input[type=password]').input_value()
        assert panel.locator('input[type=checkbox]').is_checked()
        panel.locator('input[type=checkbox]').click()
        page.wait_for_function("workspace.Threads.Daily===false")
        panel.get_by_text("Test connection",exact=True).click()
        page.wait_for_function("ops.filter(([m])=>m==='threadsConnect').length===2")
        panel.get_by_text("Write a post",exact=True).click()
        page.locator("#body").fill("X"*501)
        assert page.locator('[data-a=threadsCompose]').is_disabled()
        page.locator("#body").fill("Can a single sentence replace this entire form?")
        page.locator('[data-a=threadsCompose]').click()
        page.locator('.foot[data-card="t1"]').wait_for()
        assert "From @fixture" in page.locator(".paper").inner_text()
        assert "Threads post" in page.locator(".paper").inner_text()
        assert not page.locator(".paper img,.postTools").count()
        page.locator('.foot [data-a=edit]').click()
        assert not page.locator('#comment,#alt,#mention').count()
        assert page.locator("#body").count()==0
        page.locator("#feedback").fill("Make the question punchier")
        page.locator('[data-a=revise]').click()
        page.locator('.foot[data-revision="2"]').wait_for()
        page.locator('[data-a=pick]').click()
        page.locator('[data-a=batch]').click()
        assert not page.locator(".batchDetail img").count()
        assert "@fixture" in page.locator(".batchDetail").text_content()
        page.locator('#modal [data-a=close]').first.click()
        page.evaluate("go('studio')")
        page.locator('[data-a=studioNet][data-val=threads]').click()
        page.locator('[data-a=threadsText]').wait_for()
        page.evaluate("makePost({title:'Test post'})")
        assert "Text only" in page.locator('#destination-note').inner_text()
        page.locator('#modal [data-a=close]').first.click()
        page.evaluate("go('settings')")
        panel.get_by_text('Manage connection',exact=True).click()
        panel.get_by_text('Disconnect',exact=True).click()
        panel.get_by_text('Disconnect Threads',exact=True).click()
        panel.get_by_text("Not connected",exact=True).wait_for()
        assert page.evaluate("ops.every(([m])=>!['approve','batch','image'].includes(m))")
        assert not errors,errors
        print("Threads account, compose, edit, batch preview, Studio and disconnect passed")
        browser.close()

if __name__ == "__main__":
    main()
