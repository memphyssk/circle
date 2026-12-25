"""Offline smoke test of the web UI and local agent over stdio.
Substitutes the Swift pipe wrapper. A separate pairing-form check uses a
fixture Chrome identity and captures the UI request before dispatch."""
import json, os, subprocess, tempfile
from pathlib import Path
from playwright.sync_api import sync_playwright
base=Path(__file__).resolve().parents[1]
def main():
 with tempfile.TemporaryDirectory() as d,sync_playwright() as pw:
  env=dict(os.environ,CIRCLE_HOME=d)
  cli=Path(d)/'circle'
  subprocess.run(['go','build','-buildvcs=false','-o',str(cli),'./cmd/circle'],check=True,cwd=base)
  process=subprocess.Popen([str(cli)],stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True,env=env)
  def call(data):
   process.stdin.write(json.dumps(data)+'\n');process.stdin.flush()
   while True:
    line=process.stdout.readline()
    assert line,"Agent stopped unexpectedly"
    r=json.loads(line)
    if 'event' in r:
     if r['event']=='notice':print(r['data'])
     continue
    return r
  try:
   browser=pw.chromium.launch(executable_path=os.environ.get('CHROMIUM_PATH'),headless=True,args=['--disable-gpu'])
   page=browser.new_page(viewport={'width':1320,'height':860})
   errors=[]
   page.on('pageerror',lambda err:errors.append(str(err)))
   page.on('console',lambda msg:print(msg.text) if msg.type=='error' else None)
   page.set_default_timeout(4000)
   page.route('http**/*',lambda route:route.abort())
   page.expose_function('runEngine',call)
   page.add_init_script('''let request=0; window.circle={call:async(method,params={})=>{const x=await runEngine({method,params,id:String(++request)});if(x.error)throw new Error(x.error);return x.result},openExternal:()=>false,getLoginEnabled:()=>false};''')
   page.goto((base/'web'/'index.html').as_uri())
   def snap(name):
    if os.getenv('SNAPS'):
     page.wait_for_timeout(240)
     page.screenshot(path=str(Path(os.getenv('SNAPS'))/(name+'.png')))
   def click(a,v=None):
    if a=="go" and v not in ("today","people","intel","agent","settings"):
     page.locator('#rail [data-a="jump"]').click()
     page.locator('#switcher [data-route="'+v+'"]').click()
     return
    page.click('[data-a="'+a+'"]'+('' if v==None else '[data-val="'+v+'"]'))
   page.wait_for_selector('.start')
   assert page.evaluate('s.Live')
   snap("first-launch")
   click('tryDemo')
   page.locator('.item.post:not(.x-network)').first.click()
   page.wait_for_selector('#hero[src]')
   snap("today")
   page.set_viewport_size({'width':940,'height':610});snap("small")
   page.set_viewport_size({'width':1320,'height':860})
   click('edit');snap("adjust")
   page.fill('#feedback','Shorten')
   assert page.locator('#body,#alt,#comment').count()==0
   click('revise');page.wait_for_timeout(350);page.evaluate('refresh(true)')
   page.wait_for_selector('.foot[data-revision="2"]')
   assert page.evaluate('current().Feedback==="Shorten" && current().Status==="review" && current().PreviousBody!==current().Body')
   click('approve');page.wait_for_timeout(225)
   page.locator('.item.reply',has_text='Maya').click()
   click('deny')
   page.wait_for_selector('.item.email:has-text("Alex")')
   click('go','people');snap('people')
   page.fill('#search','Nora')
   assert page.locator('.person').count()==1
   click('star');page.wait_for_selector('.person .on',state='detached')
   page.locator('.person .grow').first.click()
   page.locator('.contact-settings details').first.locator('summary').click()
   page.select_option('#cc-days','30')
   page.click('#cc-preferences')
   page.wait_for_selector('#modal',state='hidden')
   assert page.evaluate('s.People.find(p=>p.Name.includes("Nora")).Cadence')==30
   page.locator('.person [data-a=outreach]').first.click()
   page.select_option('#actionKind','invitation')
   page.fill('#body','I liked your point about how people use accessible design. Shall we connect?')
   click('saveSocial')
   page.wait_for_selector('.item.invitation.active')
   snap("invite")
   click('approve');page.wait_for_timeout(150)
   assert page.evaluate('s.Cards.at(-1).Status')=='simulated'
   click('go','topics');page.locator('summary').first.click();snap('topics')
   page.locator('.quote [data-a=reaction]').first.click()
   page.select_option('#body','Like')
   click('saveSocial')
   page.wait_for_selector('.item.reaction.active')
   click('edit');page.fill('#feedback','Celebrate instead');click('revise');page.wait_for_timeout(350);page.evaluate('refresh(true)')
   page.wait_for_selector('.postbody:has-text("Celebrate")')
   click('approve');page.wait_for_timeout(150)
   click('go','impact');page.wait_for_selector('.im-cards');snap('impact')
   click('go','studio');page.wait_for_selector('.cv-voice');snap('studio')
   click('story','1');click('draft')
   page.wait_for_timeout(450);page.evaluate('refresh(true)')
   page.wait_for_selector('.item.post')
   # The two channels keep separate writing samples. A story can become
   # an X post using the same one-card review as a LinkedIn package.
   click('go','studio');click('studioNet','x')
   assert page.locator('[data-a=studioNet][aria-pressed=true]').get_attribute('data-val')=='x'
   li_samples=page.evaluate('s.Samples')
   click('samples','x')
   page.fill('#samples','Why does every deployment end with a new spreadsheet?')
   click('saveSamples');page.wait_for_selector('#modal',state='hidden')
   assert page.evaluate('s.Samples')==li_samples
   assert page.evaluate('s.XSamples').startswith('Why does every')
   snap('x-studio')
   click('story','0')
   assert page.locator('[data-a=destination][aria-pressed=true]').get_attribute('data-val')=='x'
   click('destination','');click('destination','x')
   snap('x-destination')
   click('draft')
   page.wait_for_timeout(450);page.evaluate('refresh(true)')
   page.wait_for_selector('.item.post.x-network.active')
   # X drafts waiting for an automatic GIPHY match do not have a local image.
   # The review keeps the pending query visible while that image is absent.
   assert page.evaluate('current().GiphyQuery && !current().GiphyID && !current().Image')
   assert 'Account default' in page.inner_text('.crumb')
   assert 'first reply on X' in page.inner_text('.authorlink')
   assert page.evaluate('current().Comment===current().URL&&!current().Body.includes(current().URL)')
   snap('x-post')
   click('edit')
   assert page.locator('#mention').count()==0
   assert page.locator('#body').count()==0
   page.fill('#feedback','Schedule for 11:59 pm')
   snap('x-adjust');click('revise');page.wait_for_timeout(350);page.evaluate('refresh(true)')
   page.wait_for_selector('.foot[data-revision="2"]')
   assert page.evaluate("current().At>0")
   assert page.evaluate('current().Network')=='x'
   click('approve');page.wait_for_timeout(150)
   # Demo X drafts can wait for an automatic GIPHY match. Approval remains
   # unavailable until the media is present, so the owner can dismiss it.
   assert page.evaluate('current().Status==="review" && current().GiphyQuery && !current().GiphyID')
   click('deny');page.wait_for_timeout(150)
   click('go','topics');page.select_option('#recent-filter','x')
   assert page.locator('.x-evidence [data-a=reaction]').count()==0
   assert page.locator('.x-evidence [data-a=suggestX]').count()>0
   page.locator('#recent-filter').scroll_into_view_if_needed()
   page.evaluate("main.scrollTop=main.scrollHeight")
   snap('x-topics')
   click('go','people');page.select_option('#people-filter','mutual')
   page.fill('#search','@circle_example')
   assert page.locator('.person').count()==1
   snap('x-people')
   page.locator('.person [data-a=xPosts]').first.click()
   page.locator('#modal [data-a=suggestX]').first.click()
   page.wait_for_timeout(450);page.evaluate('refresh(true)')
   page.wait_for_selector('.item.comment.x-network.active')
   assert 'X reply' in page.inner_text('.crumb')
   assert '@circle_example' in page.inner_text('.hint')
   snap('x-reply');click('approve');page.wait_for_timeout(150)
   assert page.evaluate('s.Cards.at(-1).Status')=='simulated'
   click('go','people');page.select_option('#people-filter','x')
   page.fill('#search','');page.locator('[data-a=person][data-val=""]').click()
   page.fill('#name','Example Contact');page.fill('#xprofile','@sample_contact')
   click('savePerson');page.wait_for_selector('#modal',state='hidden')
   assert page.evaluate('s.People.some(p=>p.XProfile==="https://x.com/sample_contact"&&p.Star)')
   click('go','activity');snap('activity')
   # Drafting is one step. No attestations and no implicit approval.
   click('go','amplify')
   page.locator('.am-source',has_text='Maya Chen').first.click()
   assert not page.locator('.am-compose input[type=checkbox]').count()
   page.locator('.am-compose textarea').first.fill('Which test would catch an error in those assumptions?')
   page.get_by_role('button',name='Add to review',exact=True).click()
   page.wait_for_selector(".postbody:has-text('Which test would catch')")
   assert page.evaluate('current().Status === "review" && !!current().Amplify')
   click('go','radar')
   page.locator('.br-controls select').select_option('need')
   assert 'What to verify' not in page.locator('.br-detail').inner_text()
   page.locator('.br-person button',has_text='Draft question').first.click()
   assert not page.locator('#modal input[type=checkbox]').count()
   page.get_by_role('button',name='Add to review',exact=True).click()
   page.wait_for_selector(".postbody:has-text('workarounds')")
   assert page.evaluate('current().Status === "review" && current().Source === "Business Radar"')
   click('go','sources')
   page.locator('.sc-open',has_text='The product demo test').click()
   page.locator('#modal textarea').first.evaluate('t=>t.setSelectionRange(0,19)')
   page.get_by_role('button',name='Use selection',exact=True).click()
   assert not page.locator('#modal input[type=checkbox]').count()
   page.locator('#modal input').first.fill('An excerpt')
   page.get_by_role('button',name='Review in Studio',exact=True).click()
   assert page.locator('#summary').input_value() == 'Take a product demo'
   click('close')
   click('go','settings');snap('sandbox')
   page.locator('.cs-button').first.click()
   page.wait_for_timeout(200)
   snap('settings')
   assert page.evaluate('s.Live')==True
   assert not page.evaluate('s.Cards.length')
   click('go','today');click('new')
   page.fill('#title','Planning an agent deployment')
   click('draft')
   page.wait_for_timeout(460);page.evaluate('refresh(true)')
   print('DEBUG local hero count',page.locator('#hero').count())
   print('DEBUG local focus',page.locator('.focus').inner_text())
   print('DEBUG local current',page.evaluate('JSON.stringify(current())'))
   page.wait_for_selector('#hero[src]')
   click('approve');page.wait_for_timeout(225)
   assert 'Pair' in page.inner_text('#toast')
   assert page.evaluate('s.Cards[0].Status')=='review'
   click('new');click('destination','x')
   page.fill('#title','How do we cut cloud costs?')
   click('draft')
   page.wait_for_timeout(460);page.evaluate('refresh(true)')
   page.wait_for_selector('.item.post.x-network.active')
   click('approve');page.wait_for_timeout(225)
   assert 'Pair' in page.inner_text('#toast')
   assert page.evaluate('current().Status')=='review'
   click('go','settings')
   assert page.get_by_role('switch',name='Request Gmail sending access').is_checked()
   # No connected account. Exercise the setup controls in a detached test form
   # with a fictional Chrome greeting, intercepting the pairing command.
   page.evaluate("""async () => {
     const root=document.querySelector('#panel');
     root.replaceChildren();
     window.act=async (method,params)=>{window.pairing={method,...params};return false};
     await window.renderSettings(root,{Live:true,Jobs:[],Config:{
       Observed:'https://www.linkedin.com/in/test-fixture/',XObserved:'https://x.com/fixture',Bridge:true,Version:'0.10.0'
     }});
   }""")
   pair=page.get_by_role('button',name='Pair this profile')
   assert pair.is_enabled()
   assert page.get_by_role('switch',name='Enable approved LinkedIn actions').is_checked()
   assert page.get_by_role('switch',name='Prepare a daily brief').is_checked()
   assert 'accept the risks' not in page.locator('#panel').inner_text()
   pair.click()
   assert page.evaluate('window.pairing')==dict(method='pair',Account='https://www.linkedin.com/in/test-fixture/',Write=True,Auto=True)
   pair=page.get_by_role('button',name='Pair X account')
   assert pair.is_enabled()
   assert page.get_by_role('switch',name='Enable approved X actions').is_checked()
   assert page.get_by_role('switch',name='Include X in daily checks').is_checked()
   pair.click()
   assert page.evaluate('window.pairing')==dict(method='pairX',Account='https://x.com/fixture',Write=True,Auto=True)
   page.evaluate('''async () => {
     const root=document.querySelector('#panel');
     root.replaceChildren();
     await window.renderSettings(root,{Live:true,Jobs:[],Config:{
       Account:'https://www.linkedin.com/in/test-fixture/',Connected:true,Write:true,Auto:true,Posts:2,
       XAccount:'https://x.com/fixture',XConnected:true,XWrite:true,XPosts:1,Bridge:true,Version:'0.10.0'
     }});
   }''')
   page.get_by_role('button',name='Import followers').click()
   assert page.evaluate('window.pairing')==dict(method='readX',Source='followers')
   page.get_by_role('button',name='Daily routine').click()
   page.locator('.cs-advanced summary').click()
   page.select_option('#cs-xvolume','4')
   page.get_by_role('button',name='Save routine').click()
   settings=page.evaluate('window.pairing')
   assert settings['method']=='options' and settings['XPosts']==4 and settings['Posts']==2
   assert settings['XWrite'] and settings['Write'] and settings['Auto']
   # A separate fixture checks X-only defaults and partial visible counters.
   page.evaluate("""() => {
     s.Config={XAccount:'https://x.com/fixture',XConnected:true,XWrite:true,XPosts:1,Auto:true,Bridge:true,Version:'0.10.0'};
     s.Items=[{Kind:'own',Profile:s.Config.XAccount,URL:s.Config.XAccount+'/status/123',
               Text:'Post with partial metrics',Seen:Date.now(),Impressions:840,Reactions:0}];
     go('activity');
   }""")
   assert 'Views 840 · Likes 0 · Replies —' in page.inner_text('#view')
   assert 'LinkedIn post performance' not in page.inner_text('#view')
   click('go','studio')
   assert page.locator('[data-a=studioNet][aria-pressed=true]').get_attribute('data-val')=='x'
   click('new')
   assert page.locator('[data-a=destination][aria-pressed=true]').get_attribute('data-val')=='x'
   assert '@fixture' in page.inner_text('#destination-account')
   assert not errors,errors
   print("Desktop UI + service smoke test passed")
   browser.close()
  finally:
   process.stdin.close();process.wait(timeout=5)
   if 'errors' in locals():print('Browser errors',errors)
if __name__=='__main__':main()
