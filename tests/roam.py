"""Exercise discussion discovery on the actual UI with an offline Mac bridge."""
import os
from pathlib import Path
from playwright.sync_api import sync_playwright

base=Path(__file__).resolve().parents[1]
mock="""
window.sent=[];
window.copyValue='';
document.execCommand=op=>{
 if(op!=='copy')return false;
 window.copyValue=document.activeElement.value;
 return true;
};
const example={ID:'a',Rev:1,Community:'r/startups',Title:'How do I measure if onboarding is working?',Excerpt:'We have more trial users but weekly conversions are flat.',
  Why:'You write about subscription businesses and activation.',Query:'trial activation',
  Gap:'Compare the first useful action across cohorts before testing a new flow.',
  Reply:'Which action means someone has gotten real value? I would compare cohorts on time to that first result, then look at paid conversion.',
  Published:Date.now()-3600000,Comments:8,Replies:['Consider shorter trials.', 'Maybe different pricing?'],Checked:true,
  URL:'https://www.reddit.com/r/startups/comments/abc123/'};
window.fixture={Live:true,Day:'2026-12-17',Config:{AI:true,Auto:true},Roam:{
  Enabled:true,Available:true,Mode:'Chrome',Last:Date.now(),Next:Date.now()+4*3600000,
  ThreadsReady:true,ThreadsLimited:false,Scanned:41,Communities:8,Queries:['trial activation','code review','launch day'],
  Muted:[],Items:[example,{...example,ID:'b',Title:'Do AI code reviews catch the right bugs?',Community:'Threads',URL:'https://www.threads.com/@sample/post/abc123',Comments:-1,Replies:[]},
  {...example,ID:'c',Title:'What is your launch day checklist?',Community:'r/product',URL:'https://www.reddit.com/r/product/comments/bbb999/'}]}};
window.webkit={messageHandlers:{circle:{postMessage:async msg=>{
 if(msg.method==='state')return structuredClone(fixture);
 sent.push(msg);
 const p=msg.params,d=fixture.Roam;
 if(msg.op==='openExternal')return true;
 if(!msg.method?.startsWith('roam'))return true;
 if(!p.Live)throw Error('Wrong workspace');
 const item=d.Items.find(v=>v.ID===p.ID);
 if(p.ID&&p.Rev!==item.Rev)throw Error('Old revision');
 switch(msg.method){
 case 'roamScan':d.Busy=true;break;
 case 'roamOptions':if('Allow' in p)throw Error('Unexpected search approval');d.Enabled=p.Enabled;break;
 case 'roamUseful':item.Useful=!item.Useful;item.Rev++;break;
 case 'roamSave':item.Reply=p.Body;item.Rev++;break;
 case 'roamMute':d.Muted.push(p.Name);d.Items=d.Items.filter(v=>v.Community!==p.Name);break;
 case 'roamUnmute':d.Muted=[];break;
 case 'roamDismiss':d.Items=d.Items.filter(v=>v.ID!==p.ID);break;
 default:throw Error('Unsupported method');
 }
 return true
}}}};
"""

with sync_playwright() as pw:
    b=pw.webkit.launch(headless=True) if os.getenv('WEBKIT') else pw.chromium.launch(executable_path=os.getenv('CHROMIUM_PATH'),headless=True)
    p=b.new_page(viewport={'width':1100,'height':820})
    errors=[]
    p.on("pageerror",lambda err:errors.append(str(err)))
    p.route("http**/*",lambda r:r.abort())
    p.set_default_timeout(3500)
    p.add_init_script(mock+(base/'Mac/Bridge.js').read_text())
    p.goto((base/'web/index.html').as_uri())
    p.locator('.rm-jump').click()
    p.locator('.rm-detail').wait_for()
    if os.getenv('SNAPS'):p.screenshot(path=str(Path(os.getenv('SNAPS'))/'roam.png'))
    def click(label):
        p.locator('.rm-page').get_by_role('button',name=label,exact=True).click()
    click('r/startups')
    assert p.evaluate("sent.some(v=>v.url==='https://www.reddit.com/r/startups/')")
    p.locator('.rm-sample summary').click()
    p.get_by_text('Consider shorter trials.',exact=True).wait_for()
    p.locator('.rm-tile').nth(1).click()
    reply=p.get_by_label("Your reply",exact=True)
    reply.fill("Which review found the most expensive mistake?")
    p.evaluate("refresh(true)")
    assert 'most expensive' in reply.input_value()
    click('Useful')
    p.wait_for_function('fixture.Roam.Items[1].Useful')
    assert 'most expensive' in reply.input_value()
    click('Save edits')
    p.wait_for_function("fixture.Roam.Items[1].Reply.includes('most expensive')")
    click('Copy & open thread')
    assert p.evaluate("sent.some(v=>v.url===fixture.Roam.Items[1].URL)&&copyValue===fixture.Roam.Items[1].Reply")
    click('Dismiss')
    p.wait_for_function("fixture.Roam.Items.length===2")
    click('Mute r/startups')
    assert p.get_by_text('Recent searches',exact=False).count()==0
    click('Settings')
    click('Unmute r/startups')
    assert p.get_by_label('Include Threads').count()==0
    assert 'threads_keyword_search' not in p.locator('.rm-page').inner_text()
    p.get_by_text('Recent searches · trial activation · code review · launch day',exact=True).wait_for()
    p.get_by_text('Threads search is included automatically.',exact=True).wait_for()
    p.get_by_label('Scan automatically').uncheck()
    p.wait_for_function('!fixture.Roam.Enabled')
    click('Scan now')
    p.wait_for_function('fixture.Roam.Busy')
    assert p.get_by_role('button',name='Scanning…').is_disabled()
    p.evaluate("""()=>{Object.assign(fixture.Roam.Items[0],{Title:'<img src=x onerror=alert(1)>',URL:'https://example.com/untrusted'});return refresh(true)}""")
    assert p.locator('.rm-title img').count()==0
    assert p.get_by_role('button',name='Copy & open thread').is_disabled()
    p.evaluate("""()=>{Object.assign(fixture.Roam,{Mode:'',Busy:false,Items:[]});return refresh(true)}""")
    assert p.get_by_text('Chrome setup',exact=True).count()==0
    assert p.get_by_role('button',name='Scan now').is_enabled()
    p.evaluate("""()=>{Object.assign(fixture.Roam,{Mode:'Chrome',ThreadsReady:false,ThreadsLimited:true});return refresh(true)}""")
    p.get_by_text('Threads search is temporarily unavailable. Reddit scans continue.',exact=True).wait_for()
    assert p.get_by_role('button',name='Scan now').is_enabled()
    p.evaluate("""()=>{Object.assign(fixture.Roam,{Available:false,Mode:'',ThreadsLimited:false});return refresh(true)}""")
    p.get_by_role('button',name='Connect Threads',exact=True).wait_for()
    p.get_by_text("Chrome setup",exact=True).wait_for()
    assert p.get_by_role('button',name='Scan now').is_disabled()
    assert not errors,errors
    print("Discovery, draft persistence, feedback, external handoff, filters and offline state passed.")
    b.close()
