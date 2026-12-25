"""Offline multi-file LinkedIn export, new tabs, studio tools and batch decisions."""
import zipfile
from datetime import datetime, timezone, timedelta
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
    if a in ('newArt','alternatives','adapt','thread') and not page.locator('[data-a="'+a+'"]').first.is_visible():
     page.get_by_text("More draft tools",exact=True).click()
    if a=="go" and v not in ("today","people","intel","agenda","agent","settings"):
     page.locator('#rail [data-a="jump"]').click()
     page.locator('#switcher [data-route="'+v+'"]').click()
     return
    page.click('[data-a="'+a+'"]'+('' if v==None else '[data-val="'+v+'"]'))
   page.wait_for_selector('.start')
   assert page.evaluate('s.Live')
   path=Path(d)/'LinkedIn-export.zip'
   stamp=(datetime.now(timezone.utc)-timedelta(hours=8)).isoformat()
   with zipfile.ZipFile(path,'w') as z:
    z.writestr("Data/Connections.csv","Notes:\nRead before importing.\n\nFirst Name,Last Name,URL,Email Address,Company,Position,Connected On\nAda,Lovelace,https://www.linkedin.com/in/ada-fixture/,ada@example.org,Analytical Engines,Founder,20 Oct 2021\nAlex,Chen,https://www.linkedin.com/in/alex-fixture/,,Orchard Research,Director,1 May 2024\n")
    z.writestr("Shares.csv",f"Date,ShareLink,ShareCommentary,Visibility\n{stamp},https://www.linkedin.com/feed/update/urn:li:activity:123456789/,We tried a smaller model for the same task. The queue finally disappeared.,PUBLIC\n{stamp},https://www.linkedin.com/feed/update/urn:li:activity:223456789/,Private words about a deal.,CONNECTIONS_ONLY\n")
    z.writestr("Reactions.csv",f"Date,Type,Link\n{stamp},LIKE,https://www.linkedin.com/feed/update/urn:li:activity:123456789/")
   page.evaluate("f=>window.circle.pickFile=async()=>f",str(path))
   def choose(s):
    page.get_by_role('button',name=s,exact=True).first.click()
   click('go','settings')
   page.get_by_text('Continue with ChatGPT',exact=True).first.scroll_into_view_if_needed()
   snap('openai')
   choose('Daily routine')
   page.get_by_text('Publishing, frequency and writing',exact=True).click()
   page.select_option('#cs-monitor','30')
   choose('Save routine')
   page.wait_for_function("s.Config.MonitorMinutes===30")
   choose('This Mac')
   snap("phone")
   click('go','sources')
   for i in range(2):
    choose('Choose LinkedIn file')
    page.locator('.ar-groups input[value="reaction"]').check()
    if i==0:snap('export-preview')
    choose('Import selected')
    page.wait_for_selector('.ar-receipt')
    page.wait_for_function('s.ArchiveInfo?.Count===2')
    if i==1:assert page.evaluate("s.Archive.New===0 && s.Archive.Activities===0")
   snap('archive')
   assert page.evaluate("s.People.length===2 && !s.People[0].Star && !s.Samples.includes('Private words') && s.Samples.includes('smaller model')")
   click('archiveBrowse')
   page.select_option('#liType','post')
   page.fill('#liFind','deal')
   page.wait_for_selector('#liHistory:has-text("1 records")')
   assert page.locator('#liHistory .optionText').count()==1
   click('close')
   click('go','people')
   page.fill('#search','engines')
   assert page.locator('.person').count()==1
   click('go','today')
   click('tryDemo')
   page.locator('.item.post:not(.x-network)').first.click()
   page.wait_for_selector('#hero[src]')
   for key in ['strategy','relations','agenda','sources']:
    click('go',key)
    page.wait_for_function('document.querySelector("#panel").innerText.length>60')
    snap(key)
   click('go','today')
   page.wait_for_selector('#hero[src]')
   # Visual generation is disabled. Existing artwork stays available and
   # GIPHY matching is the only automatic media path.
   assert not page.locator('[data-a="newArt"]').count()
   click('alternatives')
   page.wait_for_selector('.optionText')
   assert page.locator('.optionText').count()==3
   click('pickText','2')
   # Text alternatives advance the current card from its initial revision.
   # The removed visual-generation step no longer consumes a revision.
   page.wait_for_function('current().Rev===2')
   click('adapt')
   page.wait_for_timeout(200);page.evaluate('refresh(true)')
   page.wait_for_function('current().Network==="x" && current().Kind==="post"')
   click('thread')
   page.wait_for_function('current().Thread?.length===2')
   snap('thread')
   # GIPHY-only posts do not enter batch selection. Select a non-post card
   # before using the keyboard shortcut, then add a post with the pick button.
   page.locator('.item:not(.post)').first.click()
   page.keyboard.press('s')
   page.wait_for_selector('.batchHead')
   page.locator('.item:not(.post):not(.active)').first.click()
   click('pick')
   click('batch')
   page.wait_for_selector('.batchDetail')
   assert page.locator('.batchDetail').count()==2
   snap("batch")
   click('commitBatch')
   page.wait_for_function("s.Cards.filter(c=>c.Status==='simulated').length===2")
   assert not errors,errors
   click('go','ideas')
   choose('Find opportunities')
   page.wait_for_timeout(200);page.evaluate("refresh(true)")
   page.wait_for_selector('.id-result')
   snap('ideas')
   assert page.evaluate("s.Ideas.Cards.length>0 && s.Ideas.Cards.length<=2 && s.Ideas.Cards.every(v=>v.Status==='review')")
   choose("Review")
   page.wait_for_function('!!current().Idea')
   assert page.evaluate("current().Body.endsWith(current().Idea.URL)")
   snap('opportunity')
   print("Multi-file import, reimport, history, account settings, tabs, artwork, variants, thread and batch passed")
   browser.close()
  finally:
   process.stdin.close();process.wait(timeout=5)
   if 'errors' in locals():print('Browser errors',errors)
if __name__=='__main__':main()
