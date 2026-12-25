"""Exercise the offline Chrome publishing handoff and six new desktop views."""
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
    if a=="go" and v not in ("today","people","intel","agenda","agent","settings"):
     page.locator('#rail [data-a="jump"]').click()
     page.locator('#switcher [data-route="'+v+'"]').click()
     return
    page.click('[data-a="'+a+'"]'+('' if v==None else '[data-val="'+v+'"]'))
   page.wait_for_selector('.start')
   assert page.evaluate('s.Live')
   click("tryDemo")
   page.wait_for_function('!s.Live')
   def choose(label):page.get_by_role("button",name=label,exact=True).first.click()
   for name in ["memory","agenda","intel","amplify","opportunities","formats"]:
    click("go",name)
    assert page.locator("#panel").inner_text().strip(),name
    snap(name)
    assert page.evaluate("document.body.scrollWidth<=innerWidth"),name
   assert page.evaluate("s.Hub.Items.length<=20 && s.Hub.Items.length>3")
   assert page.evaluate("s.Formats.Kinds.length===12")
   assert page.locator('[data-a=go][data-val=trips]').count()==0
   offer=page.evaluate('s.Hub.Items.find(x=>x.Area==="trips")')
   assert offer and offer["Label"]=="Plan meeting"
   page.evaluate('o=>window.openOpportunity(o)',offer)
   page.wait_for_selector(".ag-visit")
   assert page.get_by_label("Invite",exact=True).input_value()==offer["PersonID"]
   assert "Meet in London" in page.locator(".ag-visit").inner_text()
   page.get_by_label("Meet for",exact=True).select_option("Dinner")
   page.get_by_label("Send via",exact=True).select_option("email")
   snap("calendar-meeting")
   choose("Draft invitation")
   page.wait_for_function('s.Cards.some(c=>c.Trip && c.Status==="review" && c.Source==="Calendar" && c.Trip.Kind==="Dinner")')
   assert not page.locator('text=New trip').count()
   def package(fmt,dest,kind):
    click("go","formats")
    if page.get_by_role("button",name="New package",exact=True).count():choose("New package")
    page.locator('.fm-pair select').nth(0).select_option(fmt)
    page.locator('.fm-pair select').nth(1).select_option(dest)
    page.locator('.fm-pair input').first.fill({"poll":"developer tools","video":"self-service onboarding","carousel":"code reviews"}[fmt])
    choose("Create draft")
    page.get_by_role("button",name="Add to review",exact=True).wait_for()
    if kind=="video":snap("format-video")
    choose("Add to review")
    page.wait_for_function('s.Cards.some(c=>c.Publish && c.Publish.Kind==="'+kind+'" && (c.Network||"")==="'+dest+'")',timeout=35000)
    choose("Review in Today")
    page.wait_for_selector('.foot [data-a=approve]:enabled',timeout=12000)
    assert page.evaluate('current().Publish.Kind')==kind
    if kind=="video":
     assert page.evaluate('''() => {
       const video=document.querySelector('#pubPreview video');
       const next=JSON.parse(JSON.stringify(s));
       next.Feed={...next.Feed,Pending:(next.Feed?.Pending||0)+1};
       applyWorkspace(next,false);
       return video && video.isConnected && video===document.querySelector('#pubPreview video');
     }'''), "background refresh replaced the review player"

    if fmt=="carousel":assert page.locator(".pubGrid img").count()>=2
    if fmt=="poll":assert page.locator(".pubChoice").count()>=2
    if fmt=="video":assert page.evaluate("document.querySelector('.pubGrid video').duration>=3")
    assert not page.locator('.foot [data-a=pick]').count()
    page.locator('#pubPreview').scroll_into_view_if_needed()
    snap(("x-" if dest else "li-")+kind)
    click("approve")
    page.wait_for_function('s.Cards.some(c=>c.Publish && c.Publish.Kind==="'+kind+'" && (c.Network||"")==="'+dest+'" && c.Status!=="review")')
    print("Review passed",fmt,dest,kind,flush=True)
   try:
    for net in ["","x"]:
     package("poll",net,"poll")
     package("carousel",net,"gallery" if net else "document")
     package("video",net,"video")
   except Exception:
    print(page.locator("#toast").inner_text(),page.locator("#view").inner_text()[-700:])
    snap('release-failure')
    raise
   assert not errors,errors
   print("All six native packages passed Mac UI simulation with genuine media and the Go pipe.")
   browser.close()
  finally:
   process.stdin.close();process.wait(timeout=5)
   if 'errors' in locals():print('Browser errors',errors)
if __name__=='__main__':main()
