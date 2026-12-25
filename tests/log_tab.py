"""Simulated Mac events for the local live log. No network or provider activity."""
import os
from pathlib import Path
from playwright.sync_api import sync_playwright

base=Path(__file__).resolve().parents[1]
mock="""
window.rows=[]; window.last=0; window.calls=[];window.saved='';
window.fixture={Live:true,Day:'2026-12-17',Jobs:['feedScan'],Config:{XConnected:true,XWrite:true},Total:1,
  Cards:[{ID:'1',Rev:1,Kind:'message',Status:'review',Title:'An example',Name:'Example',Body:'First example',Comment:'',Day:'2026-12-17'}]};
window.add=(Site,Tool,Page,Action,Status,Detail='')=>{
  rows.push({ID:++window.last,When:new Date().setHours(10,28,21,last*1265),Site,Tool,Page,Action,Status,Detail,
    Raw:'PRIVATE_KEY_FORBIDDEN'});
  window.rows=rows.slice(-800);
};
add('circle','Agent','','Prepare daily review','start');
add('chrome','Feed','','Scan feeds','start');
add('linkedin','Navigation','Feed','Open page','start');
add('linkedin','Page','Feed','Page ready','done');
add('linkedin','Reader','Recent','Read page','info','12 posts');
add('linkedin','Scroll','Recent','Scroll down','done','520 px');
add('linkedin','Reader','Recent','Read page','info','8 posts');
add('x','Page','Home','Page ready','done');
add('openai','Agent','','Analyze profile','done','4 s');
add('x','Publisher','Composer','Inspect controls','done','Step 1');
add('x','Publisher','Composer','Enter approved text','start','Step 2');
add('x','Tool','Composer','Attach approved media','done','1 image');
add('x','Browser','Composer','Post stopped','blocked','The audience changed before submission.');
add('reddit','Reader','Discussion','Read page','failed','The page did not load.');
add('linkedin','Reader','Notifications','Read page','done','6 items');
window.webkit={messageHandlers:{circle:{postMessage:async msg=>{
 if(msg.method==='state')return structuredClone(fixture);
 calls.push(msg);
 if(msg.method==='clearLog'){window.rows=[];window.last++;return true;}
 if(msg.method==='logTail'){
   if(window.drop){window.drop=false;throw Error('offline');}
   const after=msg.params.After;
   const reply={Live:fixture.Live,Last:last,Reset:after===0||after<last-rows.length||after>last,Rows:rows.filter(r=>r.ID>after)};
   if(window.hold){window.hold=false;await new Promise(r=>window.finishLog=r);}
   return reply;
 }
 return true;
}}}};
document.execCommand=cmd=>{if(cmd==='copy'){window.saved=document.activeElement.value;return true}return false};
"""
with sync_playwright() as pw:
    browser=pw.webkit.launch() if os.getenv("WEBKIT") else pw.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"))
    p=browser.new_page(viewport={"width":1280,"height":808})
    p.set_default_timeout(3900)
    errors=[]
    p.on("pageerror",lambda e: errors.append(str(e)))
    p.route("http**/*",lambda route:route.abort())
    p.add_init_script(mock+(base/'Mac/Bridge.js').read_text())
    p.goto((base/'web/index.html').as_uri())
    p.locator('.log-shortcut').click()
    p.get_by_role('button',name='Log',exact=True).first.wait_for()
    p.locator('.lg-event[data-id="15"]').wait_for()
    assert p.locator('.lg-event').count()==15
    def snap(name):
        if os.getenv("SNAPS"):
            p.screenshot(path=str(Path(os.getenv("SNAPS"))/(name+'.png')))
    def fits():
        assert p.evaluate("""() => [...document.querySelectorAll('body,#rail,#view,.lg,.lg-body,.lg-scroll,.lg-title,.lg-tools')]
        .every(el=>el.clientWidth+1>=el.scrollWidth)""")
    fits()
    snap('live-log')
    p.set_viewport_size({'width':940,'height':610})
    p.wait_for_function("() => {const e=document.querySelector('.lg-scroll');return e.scrollHeight-e.scrollTop-e.clientHeight<2}")
    fits()
    snap('live-log-small')
    p.locator('#lg-site').select_option('x')
    assert p.locator('.lg-event').count()==5
    p.locator('#lg-status').select_option('issues')
    assert p.locator('.lg-event').count()==1
    p.locator('#lg-copy').click()
    text=p.evaluate('saved')
    assert 'Post stopped' in text and 'PRIVATE_KEY' not in text and 'LinkedIn' not in text
    search=p.get_by_role('searchbox')
    search.fill('secret')
    assert p.locator('#lg-reset').is_visible()
    p.locator('#lg-reset').click()
    search.fill('scroll')
    p.evaluate("add('x','Scroll','Feed','Scroll down','done','810 px'); window.refresh(true)")
    p.locator('.lg-event[data-id="16"]').wait_for()
    assert search.evaluate("e=>e===document.activeElement&&e.value==='scroll'")
    assert p.evaluate("calls.filter(v=>v.method==='logTail').at(-1).params.After===15")
    search.fill('')
    p.locator('#lg-pause').click()
    p.evaluate("add('x','Tool','Home','<img id=injected>','info');window.refresh(true)")
    n=p.evaluate("calls.length")
    p.wait_for_timeout(690)
    assert p.evaluate("calls.length")==n and p.locator('.lg-event').count()==16
    p.locator('#lg-pause').click()
    p.locator('.lg-event[data-id="17"]').wait_for()
    assert not p.locator('#injected').count()
    p.locator('.lg-scroll').evaluate('e=>e.scrollTop=0')
    p.locator('#lg-jump').wait_for()
    p.evaluate("add('reddit','Tool','Search','Search discussions','start')")
    p.locator('.lg-event[data-id="18"]').wait_for()
    assert p.locator('.lg-scroll').evaluate('e=>e.scrollTop===0')
    p.locator('#lg-jump').click()
    assert p.locator('.lg-scroll').evaluate('e=>e.scrollHeight-e.scrollTop-e.clientHeight<2')
    p.evaluate("for(let i=0;i<800;i++)add('chrome','Reader','Feed','Read page','done');")
    p.locator('.lg-event[data-id="818"]').wait_for()
    assert p.locator('.lg-event').count()==800
    p.once('dialog',lambda dialog:dialog.accept())
    p.locator('#lg-clear').click()
    p.locator('.lg-empty').wait_for()
    assert p.evaluate("calls.find(m=>m.method==='clearLog').params.Live")
    p.evaluate("add('x','Page','Home','Page ready','done')")
    p.locator('.lg-event[data-id="820"]').wait_for()
    p.evaluate("window.rows=[];window.last++")
    p.locator('.lg-empty').wait_for()
    assert not p.locator('.lg-event').count()
    p.evaluate("window.drop=true")
    p.locator('.lg-state[data-mode=error]').wait_for()
    p.locator('.lg-state[data-mode=following]').wait_for()
    p.evaluate("window.hold=true")
    p.wait_for_function("() => typeof window.finishLog==='function'")
    p.evaluate("go('today');window.finishLog()")
    n=p.evaluate('calls.length')
    p.wait_for_timeout(690)
    assert n==p.evaluate('calls.length')
    p.keyboard.press('Meta+k')
    p.locator('#switcher input').fill('Log')
    p.keyboard.press('Enter')
    p.locator('.lg-state').wait_for()
    p.evaluate("add('openai','Planner','','Plan actions','start')")
    p.locator('.lg-event[data-id="822"]').wait_for()
    search.fill('plan')
    p.evaluate("fixture.Live=false;window.refresh()")
    p.get_by_text("Switch to your personal workspace",exact=False).wait_for()
    assert not p.locator('.lg-event').count()
    assert not errors,errors
    print("Live log polls, filters, copy, pause, scroll, 800-row bound, reset, navigation and demo isolation passed.")
    browser.close()
