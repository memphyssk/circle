"""Mac approval loop with the native JS bridge and a simulated recognizer. All URLs stay offline."""
from pathlib import Path
import os
from playwright.sync_api import sync_playwright
base=Path(__file__).resolve().parents[1]
mock="""
window.actions=[];window.heard=[];
const common={Status:'review',Rev:1,Name:'Taylor',Account:'https://www.linkedin.com/in/sample/',Alt:'',Comment:'',URL:'',Body:'Which design led to less rework?',Target:'We tried two designs before launch.',Kind:'comment',Source:'LinkedIn',Title:'Software design'};
window.fixture={Live:true,Day:'2026-12-17',Config:{Account:common.Account,XAccount:'https://x.com/fixture',AI:true,Connected:true,XConnected:true,Auto:true,Posts:1,XPosts:1,Write:true},
 Review:{Plan:{Time:'09:00',Mode:'full',Minutes:5,Goal:'Reach and engagement across my network'},Order:['3','2','4','1']},
 Cards:[{...common,ID:'1',Title:'A new project'},{...common,ID:'2',Kind:'discussion',Name:'r/programming',Source:'Reddit',Manual:true,Title:'Can good review catch bad assumptions?',URL:'https://www.reddit.com/r/programming/comments/abc123/'},
 {...common,ID:'3',Kind:'reply',Title:'Reply to Taylor',Reason:'Taylor asked about your design review process.'},{...common,ID:'4',Kind:'message',Title:'Follow up on a product demo'}],Total:4};
document.execCommand=op=>{if(op==='copy'){window.copied=document.activeElement.value;return true}return false};
window.webkit={messageHandlers:{circle:{postMessage:async msg=>{
 if(msg.op==='voice'){
   heard.push(msg.action);
   if(msg.action==='start')return {phase:'permission'};
   if(msg.action==='stop')return {phase:'done',text:"Make this more personal."};
   return {phase:'recording',text:'Make this',local:true}
 }
 if(msg.method==='state')return structuredClone(fixture);
 if(msg.method==='perspectives')return {counterpoint:'Make it smaller.',creative:'Try it in reverse.'};
 if(msg.method==='loginStatus')return false;
 actions.push(msg);
 if(msg.method==='rewriteOnMac'){
   if(window.holdPreview)return new Promise(resolve=>{window.finishPreview=resolve});
   return "Which design cut the rework?";
 }
 if(msg.method==='revise'){fixture.Revising=msg.params.ID;fixture.Jobs=['revise']}
 if(msg.method==='approve'){if(msg.params.ID!=='2')throw Error('wrong item');fixture.Cards[1].Status='handoff';fixture.Cards[1].Rev++}
 return true;
}}}};
"""
with sync_playwright() as pw:
 b=pw.webkit.launch(headless=True) if os.getenv("WEBKIT") else pw.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH"),headless=True)
 p=b.new_page(viewport={'width':1090,'height':750})
 p.set_default_timeout(4300)
 errors=[]
 p.on('pageerror',lambda e: errors.append(str(e)))
 p.route('http**/*',lambda r:r.abort())
 p.add_init_script(mock+(base/'Mac/Bridge.js').read_text())
 p.goto((base/'web/index.html').as_uri())
 def snap(name):
  if os.getenv('SNAPS'):p.screenshot(path=str(Path(os.getenv('SNAPS'))/(name+'.png')))
 p.locator('.item.active').wait_for()
 assert p.locator('.item.active').get_attribute('data-val')=='3'
 assert p.locator('.tool-nav').count()==0 and p.locator('#rail nav button').count()==4
 assert p.locator('.queue .item').count()==3
 p.locator('[data-a=remaining]').click()
 assert p.locator('.queue .item').count()==4
 p.locator('[data-a=remaining]').click()
 snap('daily-review')
 p.keyboard.press('e')
 assert p.locator('#modal textarea').count()==1
 assert p.locator('#feedback').input_value()==''
 assert p.locator('[data-a=revise]').is_disabled()
 p.get_by_role('button',name='Record direction').wait_for()
 p.wait_for_timeout(200)
 snap('voice-direction')
 p.get_by_role('button',name='Record direction').click()
 p.get_by_text('Listening',exact=True).wait_for()
 p.locator('.cv-stop').click()
 p.get_by_text('Use direction',exact=True).click()
 f=p.locator('#feedback')
 assert f.input_value()=='Make this more personal.'
 f.fill(f.input_value()+' Ask what she changed after launch.')
 p.locator('[data-a=revise]').click()
 p.locator('.revising').wait_for()
 assert not p.locator('.foot [data-a=approve]').count()
 assert p.evaluate("actions.filter(x=>x.method==='revise').length===1 && actions.find(x=>x.method==='revise').params.Feedback==='Make this more personal. Ask what she changed after launch.' && !('Body' in actions.find(x=>x.method==='revise').params)")
 assert not p.evaluate("actions.some(x=>x.method==='approve'||x.method==='edit')")
 p.evaluate("""()=>{Object.assign(fixture.Cards[2],{Rev:2,Feedback:actions.find(x=>x.method==='revise').params.Feedback,Body:'Taylor, what did you change after launch?'});fixture.Revising='';fixture.Jobs=[];return refresh(true)}""")
 p.locator('.foot[data-revision="2"] [data-a=approve]').wait_for()
 # A local rewrite uses just the selected network's style samples. A late
 # response cannot reopen a cancelled dialog or apply to a newer revision.
 p.evaluate("""()=>{
   Object.assign(fixture.Config,{AI:false,DeviceWriter:true,WorkspaceURL:"https://workspace.example"});
   fixture.Samples='LinkedIn examples';fixture.XSamples='X examples';
   Object.assign(fixture.Cards[2],{Kind:'comment',Day:fixture.Day});
   return refresh(true)
 }""")
 assert p.evaluate("""()=>[{}, {Kind:'message'},{Kind:'email'},{Kind:'invitation'},{Status:'approved'},
   {MentionURL:'x'},{Thread:['second']},{FormatID:'fmt'},{Day:'old'},{Account:'other'},
   {Permalink:'sent'},{Referral:{}},{Campaign:{}},{Idea:{}},{Publish:{}}]
   .map(change=>canRewriteOnMac({...current(),...change}))""")==[True]+[False]*14
 p.evaluate("window.holdPreview=true")
 p.locator('.foot [data-a=edit]').click()
 p.locator('[data-a=macPreview]').click()
 p.wait_for_function("typeof finishPreview==='function'")
 assert p.evaluate("actions.filter(x=>x.method==='rewriteOnMac').at(-1).params.Samples")=='LinkedIn examples'
 p.get_by_role('button',name='Cancel',exact=True).click()
 p.evaluate("finishPreview('Ignore this late response.');window.holdPreview=false")
 p.wait_for_function("!document.querySelector('#modal[open]')")
 p.locator('.foot [data-a=edit]').click()
 p.locator('#feedback').fill('Shorten the opening.')
 p.locator('[data-a=macPreview]').click()
 p.locator('[data-a=macBack]').click()
 assert p.locator('#feedback').input_value()=='Shorten the opening.'
 p.locator('[data-a=macPreview]').click()
 p.locator('[data-a=macKeep]').wait_for()
 p.evaluate("fixture.Cards[2].Rev++;refresh(true)")
 p.locator('[data-a=macKeep]').click()
 p.get_by_text("This review changed. Open the latest card before editing.").wait_for()
 p.get_by_role('button',name='Cancel',exact=True).click()
 assert not p.evaluate("actions.some(x=>x.method==='edit'||x.method==='approve')")
 print('On-device channel isolation, eligibility, cancellation, back and stale revision guards passed.')
 p.locator('.item[data-val="2"]').click()
 p.get_by_role('button',name='Approve & open').click()
 p.wait_for_function("actions.some(x=>x.url===fixture.Cards[1].URL)&&copied===fixture.Cards[1].Body")
 p.locator('[data-a=routineView]').click()
 p.locator('#review-mode').wait_for()
 p.locator('#review-minutes').select_option('3')
 p.locator('#review-time').fill('09:45')
 p.locator('#review-goal').fill('Invite more engineering leaders into the conversation.')
 snap('review-options')
 p.get_by_role('button',name='Save routine').click()
 p.wait_for_function("actions.some(x=>x.method==='options')")
 assert p.evaluate("actions.find(x=>x.method==='options').params.Review")==dict(Minutes=3,Time="09:45",Mode="full",Goal='Invite more engineering leaders into the conversation.')
 assert not errors,errors
 print('Voice direction, fresh revision, approval lock, ranked three, handoff and review budget passed.')
 b.close()
