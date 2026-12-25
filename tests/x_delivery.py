"""Offline Mac review flow for failed deliveries. No provider or network access."""
from pathlib import Path
import os
from playwright.sync_api import sync_playwright

base = Path(__file__).resolve().parents[1]
mock = """
window.calls=[];
const common={Day:'2026-12-17',Rev:4,Network:'x',Kind:'post',Account:'https://x.com/fixture',Body:'What changes when releases are reversible?',Title:'Smaller releases',Comment:'',Alt:'Test image',URL:'',Status:'failed',CanRetry:true};
window.original=common.Account+'/status/333';
window.fixture={Live:true,Day:common.Day,Config:{XAccount:common.Account,XWrite:true,XConnected:true},Total:11,
 Attention:[{ID:'delivery',Target:'today',Text:'Check four deliveries.'}],
 Cards:[{...common,ID:'a',Kind:'comment',Name:'Robin',Day:'2026-12-16',Title:'Reply to Robin',Target:'Small releases help us release daily.',Profile:'https://x.com/robin',URL:'https://x.com/robin/status/123',Result:'X audience or reply participants could not be verified.'},
 {...common,ID:'b',Title:'Missing receipt',Status:'unknown',Result:'Could not verify delivery.',RetryNeedsCheck:false},
 {...common,ID:'c',Title:'Partial result',Status:'partial',Result:'Follow-up held.',Permalink:original,Comment:'https://example.org/study'},
 {...common,ID:'d',Title:'Another failure',CanRetry:false,RetryBlocked:'Reconnect your <b>account</b>',Result:'Other error <img id=injected>'},
 {...common,ID:'e',Status:'confirmed',Title:'Published',Permalink:original,Result:'Verified on X.'},
 {...common,ID:'f',Status:'denied',Title:'Denied action'},
 {...common,ID:'g',Status:'closed',Title:'Closed action'},
 {...common,ID:'h',Status:'manual',Title:'Manual action'},
 {...common,ID:'i',Status:'simulated',Title:'Simulated action'},
 {...common,ID:'j',Status:'approved',Title:'Scheduled post',At:Date.now()+3600000},
 {...common,ID:'k',Status:'sending',Title:'Sending post'},
 {...common,ID:'l',Status:'linking',Title:'Adding source',Permalink:original}]};
window.webkit={messageHandlers:{circle:{postMessage:async msg=>{
 if(msg.method==='state')return structuredClone(fixture);
 if(msg.method==='image')return 'data:image/gif;base64,R0lGODlhAQABAAD/ACwAAAAAAQABAAACADs=';
 calls.push(msg);
 if(msg.method==='retryDelivery'||msg.method==='reconcile'){
  const c=fixture.Cards.find(c=>c.ID===msg.params.ID);
  if(!c||msg.params.Rev!==c.Rev)throw Error('Stale draft.');
  if(msg.method==='retryDelivery'&&(!c.CanRetry || (c.RetryNeedsCheck&&!msg.params.Allow)))throw Error('Cannot retry.');
  c.Rev++;c.Status=msg.method==='retryDelivery'?(c.Permalink?'linking':'approved'):'closed';
  c.CanRetry=false;c.Result='';
 }
 return true;
}}}};
"""
with sync_playwright() as pw:
    browser = (pw.webkit.launch(headless=True) if os.getenv("WEBKIT")
               else pw.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"), headless=True))
    page = browser.new_page(viewport={"width": 940, "height": 610})
    page.set_default_timeout(4500)
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.route("http**/*", lambda route: route.abort())
    page.add_init_script(mock + (base / "Mac/Bridge.js").read_text())
    page.goto((base / "web/index.html").as_uri())

    def stage(name):
        return page.locator(f'.filter [data-val="{name}"]')

    def select(card):
        page.locator(f'.item[data-val="{card}"]').click()

    def fits():
        assert page.evaluate("""()=>{
          const box=document.querySelector('.foot');
          return box.scrollWidth<=box.clientWidth+1&&main.scrollWidth<=main.clientWidth+1;
        }""")

    stage("review").wait_for()
    assert page.locator(".filter button").all_text_contents() == ["Review (7)", "Done (1)"]
    assert not page.locator(".review-alert").count()
    assert not page.get_by_text("Mark checked manually").count()
    assert not page.get_by_text("You’re all caught up").count()
    notice = page.locator(".delivery-issue")
    assert "X audience or reply participants could not be verified." in notice.inner_text()
    assert notice.bounding_box()["y"] < page.locator(".postbody").bounding_box()["y"]
    retry = page.locator('.foot [data-a="retryDelivery"]')
    assert retry.inner_text() == "Retry reply"
    assert not page.locator('.foot [data-a="approve"]').count()
    fits()
    if os.getenv("SNAPS"):
        page.screenshot(path=str(Path(os.getenv("SNAPS")) / "failed-x.png"))

    # No stale or keyboard submission. A positively failed reply retries in one click.
    page.keyboard.press("Meta+Enter")
    page.locator(".foot").evaluate("el=>el.dataset.revision='3'")
    retry.click()
    page.locator('.foot[data-revision="4"]').wait_for()
    assert not page.evaluate("calls.some(m=>m.method==='retryDelivery')")
    retry.click()
    page.wait_for_function("fixture.Cards[0].Status==='approved'")
    assert page.evaluate("calls.filter(m=>m.method==='retryDelivery').map(m=>m.params)") == [
        {"Live":True,"ID":"a","Rev":4,"Allow":False}]
    assert stage("review").get_attribute("aria-pressed") == "true"
    assert page.locator(".item.active").get_attribute("data-val") == "a"
    assert not retry.count()
    assert page.locator('.foot [data-a="cancel"]').count() == 1
    assert stage("done").inner_text() == "Done (1)"
    for item in "jkl":
        select(item)
        assert not retry.count()
        assert not page.locator('.foot [data-a="approve"]').count()
    select("d")
    assert not retry.count()
    assert "Reconnect your <b>account</b>" in notice.inner_text()
    assert not page.locator("#injected").count()
    page.locator('.foot [data-a="reconcile"]').click()
    page.get_by_role("button", name="Review (6)").wait_for()
    assert stage("done").inner_text() == "Done (1)"

    # Confirmed parent stays published. Only the missing link or tail gets retried.
    select("c")
    assert "Only the link reply remains" in notice.inner_text()
    assert retry.inner_text() == "Retry link reply"
    assert page.locator('.published-piece').count() == 1
    assert page.locator('.published-piece').get_attribute('open') is None
    assert "https://example.org/study" in page.locator('.authorlink').inner_text()
    fits()
    if os.getenv("SNAPS"):
        page.locator("#toast").wait_for(state="hidden", timeout=7000)
        page.screenshot(path=str(Path(os.getenv("SNAPS")) / "retry-link.png"))
    page.evaluate("""()=>{
      Object.assign(fixture.Cards[2],{Thread:['Published continuation','Not yet delivered'],ThreadReceipts:[original+'0']});
      return refresh(true);
    }""")
    assert retry.inner_text() == "Resume thread"
    assert "Resume at post 3 of 3" in notice.inner_text()
    retry.click()
    page.wait_for_function("fixture.Cards[2].Status==='linking'")
    assert page.evaluate("calls.filter(m=>m.method==='retryDelivery').at(-1).params.ID") == "c"
    assert stage("done").inner_text() == "Done (1)"

    # A browser retry uses one approval. Its first model turn checks for an earlier delivery.
    select("b")
    assert retry.inner_text() == "Check published post"
    retry.click()
    page.wait_for_function("fixture.Cards[1].Status==='approved'")
    assert page.evaluate("calls.filter(m=>m.method==='retryDelivery'&&m.params.ID==='b').length===1 && !calls.at(-1).params.Allow")
    assert not page.evaluate("calls.some(m=>['approve','manual','restoreXPost'].includes(m.method))")
    assert stage("done").inner_text() == "Done (1)"
    stage("done").click()
    assert page.locator(".queue .item").count() == 1
    assert page.locator(".item.active").get_attribute("data-val") == "e"
    assert not retry.count()
    assert not page.locator('.foot [data-a="approve"]').count()
    assert "Verified on X" in page.locator(".paper").inner_text()

    # A later verified receipt moves the item to Done and leaves History intact.
    page.evaluate("""()=>{
      Object.assign(fixture.Cards[0],{Status:'confirmed',Day:fixture.Day,Result:'Verified on X.',Permalink:original+'9'});
      return refresh(true);
    }""")
    assert stage("done").inner_text() == "Done (2)"
    assert page.locator(".queue .item").count() == 2
    assert stage("review").inner_text() == "Review (5)"
    page.evaluate("go('activity')")
    assert page.locator(".cell").filter(has_text="Verified today").locator("strong").inner_text() == "2"
    page.get_by_role("button", name="Open review").click()
    assert stage("review").get_attribute("aria-pressed") == "true"
    assert not errors, errors
    print("Review and Done, direct retry, deduplication warning, partial deliveries, dismissal and verified receipts passed.")
    browser.close()
